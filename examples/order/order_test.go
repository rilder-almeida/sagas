package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
	"testing"

	"github.com/rilder-almeida/sagas"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

var errWriteRefused = errors.New("write refused")

const acceptedLines = 4

type pipeRead struct {
	text     string
	closeErr error
}

func lastLineRefusingWriter(t *testing.T) sink {
	t.Helper()

	r, w := io.Pipe()
	read := make(chan pipeRead, 1)

	go func() {
		lines := bufio.NewReader(r)

		got := make([]string, 0, acceptedLines)

		for range acceptedLines {
			line, err := lines.ReadString('\n')
			got = append(got, line)

			if err != nil {
				break
			}
		}

		closeErr := r.CloseWithError(errWriteRefused)
		read <- pipeRead{text: strings.Join(got, ""), closeErr: closeErr}
	}()

	return sink{writer: w, written: func() string {
		require.NoError(t, w.Close())

		got := <-read
		require.NoError(t, got.closeErr)

		return got.text
	}}
}

func Test_run(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		newWriter      writerFactory
		wantOutput     string
		wantErrIs      error
		wantErrPattern string
	}{
		{
			name: "[Success] When: the writer accepts all writes ; " +
				"Should: print the three runs and the attempt order of each run with the limit 1",
			newWriter: bufferWriter,
			wantOutput: "ord-1: completed\n" +
				"ord-2: compensated, pending: [], compensated: [reserve], failed: fraud-check\n" +
				"ord-2 attempts: reserve execute, fraud-check execute, reserve compensate\n" +
				"ord-3: completed\n" +
				"ord-3 attempts: reserve execute, fraud-check execute, charge pivot, ship execute\n",
		},
		{
			name:           "[Fail] When: the writer fails ; Should: return the write error and write nothing",
			newWriter:      failingWriter,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: "^write /.+/out: bad file descriptor$",
		},
		{
			name: "[Fail] When: the writer refuses the attempts line of the last run ; " +
				"Should: return the write error after the four lines before it",
			newWriter: lastLineRefusingWriter,
			wantOutput: "ord-1: completed\n" +
				"ord-2: compensated, pending: [], compensated: [reserve], failed: fraud-check\n" +
				"ord-2 attempts: reserve execute, fraud-check execute, reserve compensate\n" +
				"ord-3: completed\n",
			wantErrIs:      errWriteRefused,
			wantErrPattern: exactly(errWriteRefused.Error()),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := tt.newWriter(t)

			err := run(out.writer)

			if tt.wantErrPattern == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				require.Regexp(t, tt.wantErrPattern, err.Error())
			}

			require.ErrorIs(t, err, tt.wantErrIs)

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
		name       string
		amount     int
		wantReport string
		wantHeld   bool
		wantRisk   string
	}{
		{
			name: "[Success] When: the order passes the fraud check ; " +
				"Should: complete and keep the reservation",
			amount:     fraudLimit,
			wantReport: "ord-9: completed\n",
			wantHeld:   true,
			wantRisk:   "low",
		},
		{
			name:       "[Fail] When: the fraud check flags the order ; Should: release the reservation, no charge",
			amount:     fraudLimit + 1,
			wantReport: "ord-9: compensated, pending: [], compensated: [reserve], failed: fraud-check\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := newServices()

			saga, err := newSaga(svc, sagas.WithMaxConcurrency(1))
			require.NoError(t, err)

			o := order{ID: "ord-9", Item: "lamp", Amount: tt.amount}
			runErr := saga.Run(t.Context(), &o)

			var out bytes.Buffer

			require.NoError(t, report(&out, &o, runErr))
			assert.Equal(t, tt.wantReport, out.String())

			key := sagas.CallInfo{Saga: "order", Execution: o.ID, Step: "reserve"}.IdempotencyKey()
			id, putErr := svc.warehouse.put(t.Context(), key)

			require.NoError(t, putErr)
			assert.Equal(t, tt.wantHeld, id == "SKU-1")
			assert.Equal(t, risk(tt.wantRisk), o.Risk)
		})
	}
}

func runOrder(ctx context.Context, t *testing.T, st *order) error {
	t.Helper()

	saga, err := newSaga(newServices(), sagas.WithMaxConcurrency(1))
	require.NoError(t, err)

	return saga.Run(ctx, st)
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

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	fraudErr := runOrder(t.Context(), t, &order{ID: "ord-7", Item: "lamp", Amount: hugeAmount})
	stoppedErr := runOrder(canceled, t, &order{ID: "ord-7", Item: "lamp", Amount: smallAmount})
	nilStateErr := runOrder(t.Context(), t, nil)

	var failed *sagas.RunError

	require.ErrorAs(t, stoppedErr, &failed, "the no-failed-step fixture must be a *sagas.RunError")
	require.Nil(t, failed.StepOf(sagas.ErrFailed), "the no-failed-step fixture must hold no ErrFailed step")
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
			wantOutput: "ord-7: completed\n",
			wantSame:   true,
		},
		{
			name: "[Success] When: the fraud check fails the run ; " +
				"Should: print the compensated steps and the failed step",
			newWriter:  bufferWriter,
			runErr:     fraudErr,
			wantOutput: "ord-7: compensated, pending: [], compensated: [reserve], failed: fraud-check\n",
		},
		{
			name: "[Fail] When: the run stops with no failed step ; " +
				"Should: return the run error and print nothing",
			newWriter:      bufferWriter,
			runErr:         stoppedErr,
			wantErrIs:      stoppedErr,
			wantErrPattern: exactly(stoppedErr.Error()),
			wantSame:       true,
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
			name:           "[Fail] When: the writer fails on the failure line ; Should: return the write error",
			newWriter:      failingWriter,
			runErr:         fraudErr,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: "^write /.+/out: bad file descriptor$",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := tt.newWriter(t)

			reportErr := report(out.writer, &order{ID: "ord-7"}, tt.runErr)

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
	ctx context.Context, t *testing.T, s *store, compensate func(context.Context, order) error,
) (bool, error) {
	t.Helper()

	key := sagas.IdempotencyKey(ctx)

	first, err := s.put(t.Context(), key)
	require.NoError(t, err)

	compensateErr := compensate(ctx, order{})

	again, err := s.put(t.Context(), key)
	require.NoError(t, err)

	return again == first, compensateErr
}

func Test_reserve_Compensate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		newContext func(t *testing.T) context.Context
		wantHeld   bool
		wantErr    error
	}{
		{
			name:       "[Success] When: the store holds the key ; Should: remove the key",
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: the context is canceled ; Should: hand back the store error and keep the key",
			newContext: canceledContext,
			wantHeld:   true,
			wantErr:    context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newStore("SKU")
			step := &reserve{warehouse: s}

			held, err := compensateHeld(tt.newContext(t), t, s, step.Compensate)

			requireExactError(t, tt.wantErr, err)
			assert.Equal(t, tt.wantHeld, held)
		})
	}
}
