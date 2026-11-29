package main

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"regexp"
	"syscall"
	"testing"

	"github.com/rilder-almeida/sagas"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const writeFailure = "^write /.+/out: bad file descriptor$"

type sink struct {
	writer  io.Writer
	written func() string
}

type writerFactory func(t *testing.T) sink

func bufferWriter(t *testing.T) sink {
	t.Helper()

	var buf bytes.Buffer

	return sink{writer: &buf, written: buf.String}
}

func failingWriter(t *testing.T) sink {
	t.Helper()

	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)

	t.Cleanup(func() { assert.NoError(t, root.Close()) })

	created, err := root.Create("out")
	require.NoError(t, err)
	require.NoError(t, created.Close())

	f, err := root.Open("out")
	require.NoError(t, err)

	t.Cleanup(func() { assert.NoError(t, f.Close()) })

	return sink{writer: f, written: func() string {
		content, readErr := io.ReadAll(f)
		require.NoError(t, readErr)

		return string(content)
	}}
}

func Test_run(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		newWriter  writerFactory
		wantOutput string
		wantErr    error
	}{
		{
			name:       "[Success] When: the writer accepts all writes ; Should: print both runs",
			newWriter:  bufferWriter,
			wantOutput: "acct-1: completed\nacct-2: compensated, pending: []\n",
		},
		{
			name:      "[Fail] When: the writer fails ; Should: return the write error and write nothing",
			newWriter: failingWriter,
			wantErr:   syscall.EBADF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := tt.newWriter(t)

			err := run(out.writer)

			if tt.wantErr != nil {
				var pathErr *fs.PathError

				require.ErrorAs(t, err, &pathErr)
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.wantOutput, out.written())
		})
	}
}

func Test_execute(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		newStdout  writerFactory
		newStderr  writerFactory
		wantCode   int
		wantStderr bool
	}{
		{
			name:      "[Success] When: both writers accept writes ; Should: return 0 and write nothing to stderr",
			newStdout: bufferWriter,
			newStderr: bufferWriter,
		},
		{
			name:       "[Fail] When: stdout fails and stderr works ; Should: return 1 and report on stderr",
			newStdout:  failingWriter,
			newStderr:  bufferWriter,
			wantCode:   1,
			wantStderr: true,
		},
		{
			name:      "[Fail] When: stdout and stderr fail ; Should: return 2 and report nothing",
			newStdout: failingWriter,
			newStderr: failingWriter,
			wantCode:  2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr := tt.newStdout(t), tt.newStderr(t)

			assert.Equal(t, tt.wantCode, execute(stdout.writer, stderr.writer))
			assert.Equal(t, tt.wantStderr, stderr.written() != "")
		})
	}
}

func Test_newSaga(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		id             string
		plan           string
		wantRegistered bool
	}{
		{
			name:           "[Success] When: the sign-up completes ; Should: keep the registered account",
			id:             "acct-1",
			plan:           "basic",
			wantRegistered: true,
		},
		{
			name: "[Fail] When: provision fails ; Should: undo the registration",
			id:   "acct-2",
			plan: "dedicated",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			accounts := newStore("ACC")

			saga, err := newSaga(accounts)
			require.NoError(t, err)

			a := account{ID: tt.id, Email: "ana@example.com", Plan: tt.plan}
			runErr := saga.Run(t.Context(), &a)

			key := sagas.CallInfo{Saga: "signup", Execution: a.ID, Step: "register"}.IdempotencyKey()
			id, putErr := accounts.put(t.Context(), key, a.Email)

			require.NoError(t, putErr)
			assert.Equal(t, tt.wantRegistered, id == "ACC-1")

			if tt.wantRegistered {
				require.NoError(t, runErr)
			} else {
				require.Error(t, runErr)
			}
		})
	}
}

func Test_store_removeIfPresent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		removeKey   string
		storedKey   string
		wantRemoved bool
	}{
		{
			name:        "[Success] When: the key was stored ; Should: remove it",
			removeKey:   "k3",
			storedKey:   "k3",
			wantRemoved: true,
		},
		{
			name:      "[Success] When: the key never applied ; Should: succeed and keep the other keys",
			removeKey: "k2",
			storedKey: "k1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newStore("ACC")
			stored, err := s.put(t.Context(), tt.storedKey, "v")
			require.NoError(t, err)

			require.NoError(t, s.removeIfPresent(t.Context(), tt.removeKey))

			again, err := s.put(t.Context(), tt.storedKey, "v")
			require.NoError(t, err)
			assert.Equal(t, !tt.wantRemoved, again == stored)
		})
	}
}

func Test_report(t *testing.T) {
	t.Parallel()

	saga, err := newSaga(newStore("ACC"))
	require.NoError(t, err)

	provisionErr := saga.Run(t.Context(), &account{ID: "acct-8", Email: "bia@example.com", Plan: "dedicated"})
	nilStateErr := saga.Run(t.Context(), nil)

	var failed *sagas.RunError

	require.ErrorAs(t, provisionErr, &failed, "the provision fixture must be a *sagas.RunError")
	require.NotErrorAs(t, nilStateErr, &failed, "the nil-state fixture must not be a *sagas.RunError")

	tests := []struct {
		name           string
		newWriter      writerFactory
		runErr         error
		wantOutput     string
		wantErrIs      error
		wantErrPattern string
		wantSame       bool
	}{
		{
			name:       "[Success] When: the run completes ; Should: print the completed line",
			newWriter:  bufferWriter,
			wantOutput: "acct-9: completed\n",
			wantSame:   true,
		},
		{
			name:       "[Success] When: provision fails the run ; Should: print the kind and the pending steps",
			newWriter:  bufferWriter,
			runErr:     provisionErr,
			wantOutput: "acct-9: compensated, pending: []\n",
		},
		{
			name:           "[Fail] When: Run refuses a nil state ; Should: return the error as is and print nothing",
			newWriter:      bufferWriter,
			runErr:         nilStateErr,
			wantErrIs:      nilStateErr,
			wantErrPattern: exactly(nilStateErr.Error()),
			wantSame:       true,
		},
		{
			name:           "[Fail] When: the writer fails on the completed line ; Should: return the write error",
			newWriter:      failingWriter,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: writeFailure,
		},
		{
			name:           "[Fail] When: the writer fails on the failure line ; Should: return the write error",
			newWriter:      failingWriter,
			runErr:         provisionErr,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: writeFailure,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := tt.newWriter(t)

			reportErr := report(out.writer, "acct-9", tt.runErr)

			if tt.wantErrPattern == "" {
				require.NoError(t, reportErr)
			} else {
				require.Error(t, reportErr)
				require.Regexp(t, tt.wantErrPattern, reportErr.Error())
			}

			require.ErrorIs(t, reportErr, tt.wantErrIs)

			if tt.wantSame {
				requireSameError(t, tt.runErr, reportErr)
			} else {
				requireOtherError(t, tt.runErr, reportErr)
			}

			assert.Equal(t, tt.wantOutput, out.written())
		})
	}
}

func requireSameError(t *testing.T, runErr, reportErr error) {
	t.Helper()

	if runErr == nil || reportErr == nil {
		require.True(t, runErr == nil && reportErr == nil, "want the same error, got %v and %v", runErr, reportErr)

		return
	}

	require.Same(t, runErr, reportErr)
}

func requireOtherError(t *testing.T, runErr, reportErr error) {
	t.Helper()

	if runErr == nil || reportErr == nil {
		require.False(t, runErr == nil && reportErr == nil, "want another error, got nil twice")

		return
	}

	require.NotSame(t, runErr, reportErr)
}

func exactly(text string) string { return "^" + regexp.QuoteMeta(text) + "$" }

func liveContext(t *testing.T) context.Context {
	t.Helper()

	return t.Context()
}

func canceledContext(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	return ctx
}

func requireExactError(t *testing.T, want, got error) {
	t.Helper()

	if want == nil {
		require.NoError(t, got)

		return
	}

	require.ErrorIs(t, got, want)
	require.Regexp(t, exactly(want.Error()), got.Error())
}

func compensateHeld(
	ctx context.Context, t *testing.T, s *store, compensate compensation,
) (bool, error) {
	t.Helper()

	key := sagas.IdempotencyKey(ctx)

	first, err := s.put(t.Context(), key, "basic")
	require.NoError(t, err)

	compensateErr := compensate(ctx, account{})

	again, err := s.put(t.Context(), key, "basic")
	require.NoError(t, err)

	return again == first, compensateErr
}

type compensation func(context.Context, account) error

func Test_newSaga_compensations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		prefix     string
		compensate func(s *store) compensation
		newContext func(t *testing.T) context.Context
		wantHeld   bool
		wantErr    error
	}{
		{
			name:       "[Success] When: the register store holds the key ; Should: remove the key",
			prefix:     "ACC",
			compensate: func(s *store) compensation { return (&register{accounts: s}).Compensate },
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: register gets a canceled context ; Should: return its error, keep the key",
			prefix:     "ACC",
			compensate: func(s *store) compensation { return (&register{accounts: s}).Compensate },
			newContext: canceledContext,
			wantHeld:   true,
			wantErr:    context.Canceled,
		},
		{
			name:       "[Success] When: the provision store holds the key ; Should: remove the key",
			prefix:     "SRV",
			compensate: func(s *store) compensation { return (&provision{servers: s}).Compensate },
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: provision gets a canceled context ; Should: return its error, keep the key",
			prefix:     "SRV",
			compensate: func(s *store) compensation { return (&provision{servers: s}).Compensate },
			newContext: canceledContext,
			wantHeld:   true,
			wantErr:    context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newStore(tt.prefix)

			held, err := compensateHeld(tt.newContext(t), t, s, tt.compensate(s))

			requireExactError(t, tt.wantErr, err)
			assert.Equal(t, tt.wantHeld, held)
		})
	}
}
