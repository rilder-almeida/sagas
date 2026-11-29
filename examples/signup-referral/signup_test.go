package main

import (
	"bytes"
	"context"
	"io"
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
			name:      "[Success] When: the writer accepts all writes ; Should: print the three runs",
			newWriter: bufferWriter,
			wantOutput: "acct-1: completed, referral credited\n" +
				"acct-2: completed, referral skipped\n" +
				"acct-3: compensated, pending: [], compensated: [register provision]\n",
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
				require.ErrorIs(t, err, tt.wantErr)
				require.Regexp(t, writeFailure, err.Error())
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

const (
	firstReferral  referralID = "REF-1"
	secondReferral referralID = "REF-2"
)

func Test_newSaga(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		referral     string
		plan         string
		wantReport   string
		wantReferral referralID
	}{
		{
			name:         "[Success] When: the account has a code ; Should: credit the referral and undo nothing",
			referral:     "FRIEND",
			plan:         "basic",
			wantReport:   "acct-9: completed, referral credited\n",
			wantReferral: firstReferral,
		},
		{
			name:         "[Success] When: the account has no code ; Should: skip the referral and never compensate it",
			plan:         "basic",
			wantReport:   "acct-9: completed, referral skipped\n",
			wantReferral: firstReferral,
		},
		{
			name:         "[Fail] When: no code and provision fails ; Should: not compensate the skipped referral",
			plan:         "dedicated",
			wantReport:   "acct-9: compensated, pending: [], compensated: [register provision]\n",
			wantReferral: firstReferral,
		},
		{
			name:         "[Fail] When: a code and provision fails ; Should: compensate the referral too",
			referral:     "FRIEND",
			plan:         "dedicated",
			wantReport:   "acct-9: compensated, pending: [], compensated: [register referral provision]\n",
			wantReferral: secondReferral,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := newServices()

			saga, err := newSaga(svc)
			require.NoError(t, err)

			a := account{ID: "acct-9", Email: "cai@example.com", Plan: tt.plan, Referral: tt.referral}
			runErr := saga.Run(t.Context(), &a)

			var out bytes.Buffer

			require.NoError(t, report(&out, &a, runErr))
			assert.Equal(t, tt.wantReport, out.String())

			key := sagas.CallInfo{Saga: "signup", Execution: a.ID, Step: "referral"}.IdempotencyKey()
			id, putErr := svc.referrals.put(t.Context(), key, "FRIEND")

			require.NoError(t, putErr)
			assert.Equal(t, tt.wantReferral, referralID(id))
		})
	}
}

func runAccount(t *testing.T, st *account) error {
	t.Helper()

	saga, err := newSaga(newServices())
	require.NoError(t, err)

	return saga.Run(t.Context(), st)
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

func Test_report(t *testing.T) {
	t.Parallel()

	provisionErr := runAccount(t, &account{ID: "acct-9", Email: "cai@example.com", Plan: "dedicated"})
	nilStateErr := runAccount(t, nil)

	var failed *sagas.RunError

	require.ErrorAs(t, provisionErr, &failed, "the provision fixture must be a *sagas.RunError")
	require.NotErrorAs(t, nilStateErr, &failed, "the nil-state fixture must not be a *sagas.RunError")

	tests := []struct {
		name           string
		newWriter      writerFactory
		referral       referralID
		runErr         error
		wantOutput     string
		wantErrIs      error
		wantErrPattern string
		wantSame       bool
	}{
		{
			name:       "[Success] When: the run completes with a referral ; Should: print the credited line",
			newWriter:  bufferWriter,
			referral:   firstReferral,
			wantOutput: "acct-9: completed, referral credited\n",
			wantSame:   true,
		},
		{
			name:       "[Success] When: the run completes with no referral ; Should: print the skipped line",
			newWriter:  bufferWriter,
			wantOutput: "acct-9: completed, referral skipped\n",
			wantSame:   true,
		},
		{
			name:       "[Success] When: provision fails the run ; Should: print the compensated steps in step order",
			newWriter:  bufferWriter,
			runErr:     provisionErr,
			wantOutput: "acct-9: compensated, pending: [], compensated: [register provision]\n",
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
			name:           "[Fail] When: the writer fails on the credited line ; Should: return the write error",
			newWriter:      failingWriter,
			referral:       firstReferral,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: writeFailure,
		},
		{
			name:           "[Fail] When: the writer fails on the skipped line ; Should: return the write error",
			newWriter:      failingWriter,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: writeFailure,
		},
		{
			name:           "[Fail] When: the writer fails on the compensated line ; Should: return the write error",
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

			reportErr := report(out.writer, &account{ID: "acct-9", ReferralID: tt.referral}, tt.runErr)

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
		{
			name:       "[Success] When: the referral store holds the key ; Should: remove the key",
			prefix:     "REF",
			compensate: func(s *store) compensation { return (&referral{referrals: s}).Compensate },
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: referral gets a canceled context ; Should: return its error, keep the key",
			prefix:     "REF",
			compensate: func(s *store) compensation { return (&referral{referrals: s}).Compensate },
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
