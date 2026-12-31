package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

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

func Test_run(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		newWriter  writerFactory
		wantOutput string
		wantErr    error
	}{
		{
			name:      "[Success] When: the writer accepts all writes ; Should: print the five runs",
			newWriter: bufferWriter,
			wantOutput: "grace-long: compensated, pending: [], compensated: [reserve invoice pack tag]\n" +
				"grace-short: compensation-failed, pending: [reserve pack tag], compensated: [invoice], grace ended\n" +
				"block: compensation-failed, pending: [reserve invoice], compensated: [pack tag]\n" +
				"continue: compensation-failed, pending: [invoice], compensated: [reserve pack tag]\n" +
				"block-all: compensation-failed, pending: [reserve invoice pack], compensated: [tag]\n",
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

			var err error

			synctest.Test(t, func(*testing.T) { err = run(out.writer) })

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

const (
	invoiceStep = "invoice"
	packStep    = "pack"
	reserveStep = "reserve"
	tagStep     = "tag"
)

func Test_newSaga(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		grace        time.Duration
		policy       sagas.FailurePolicy
		fault        string
		wantReport   string
		wantHeld     []string
		wantGraceEnd bool
	}{
		{
			name:       "[Success] When: the grace period is long enough ; Should: undo every step after the deadline",
			grace:      longGrace,
			wantReport: "t-1: compensated, pending: [], compensated: [reserve invoice pack tag]\n",
			wantHeld:   []string{},
		},
		{
			name:  "[Fail] When: a compensation outlasts the grace ; Should: end with ErrGraceEnded",
			grace: shortGrace,
			fault: faultSlowUndo,
			wantReport: "t-1: compensation-failed, pending: [reserve pack tag], compensated: [invoice], " +
				"grace ended\n",
			wantHeld:     []string{packStep, reserveStep, tagStep},
			wantGraceEnd: true,
		},
		{
			name:       "[Fail] When: a compensation fails under block ; Should: block the steps that wait on it",
			grace:      longGrace,
			policy:     sagas.Block,
			fault:      faultInvoiceUndo,
			wantReport: "t-1: compensation-failed, pending: [reserve invoice], compensated: [pack tag]\n",
			wantHeld:   []string{invoiceStep, reserveStep},
		},
		{
			name:       "[Fail] When: a compensation fails under continue ; Should: undo every other step",
			grace:      longGrace,
			policy:     sagas.Continue,
			fault:      faultInvoiceUndo,
			wantReport: "t-1: compensation-failed, pending: [invoice], compensated: [reserve pack tag]\n",
			wantHeld:   []string{invoiceStep},
		},
		{
			name:       "[Fail] When: a compensation fails under block-all ; Should: block each one not started",
			grace:      longGrace,
			policy:     sagas.BlockAll,
			fault:      faultInvoiceUndo,
			wantReport: "t-1: compensation-failed, pending: [reserve invoice pack], compensated: [tag]\n",
			wantHeld:   []string{invoiceStep, packStep, reserveStep},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc := newServices()

			saga, err := newSaga(svc, tt.grace, tt.policy)
			require.NoError(t, err)

			o := order{ID: "t-1", Fault: tt.fault}

			var runErr error

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), callerTimeout)
				defer cancel()

				runErr = saga.Run(ctx, &o)

				require.Error(t, ctx.Err())
			})

			var out bytes.Buffer

			require.NoError(t, report(&out, &o, runErr))
			assert.Equal(t, tt.wantReport, out.String())
			assert.Equal(t, tt.wantGraceEnd, errors.Is(runErr, sagas.ErrGraceEnded))

			held := []string{}

			for _, probe := range []struct {
				step  string
				store *store
				first string
			}{
				{invoiceStep, svc.ledger, "INV-1"},
				{packStep, svc.dock, "PCK-1"},
				{reserveStep, svc.stock, "STK-1"},
				{tagStep, svc.labels, "LBL-1"},
			} {
				key := sagas.CallInfo{Saga: "deadline", Execution: o.ID, Step: probe.step}.IdempotencyKey()
				id, putErr := probe.store.put(t.Context(), key)

				require.NoError(t, putErr)

				if id == probe.first {
					held = append(held, probe.step)
				}
			}

			assert.Equal(t, tt.wantHeld, held)
		})
	}
}

func Test_newSaga_blockAllRepeat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		scenario string
		runs     int
		timeout  time.Duration
		want     []string
	}{
		{
			name:     "[Success] When: the block-all scenario runs many times ; Should: print one report line",
			scenario: "block-all",
			runs:     100,
			timeout:  2 * time.Second,
			want:     []string{"block-all: compensation-failed, pending: [reserve invoice pack], compensated: [tag]\n"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			runs := policyRuns()
			sc := runs[slices.IndexFunc(runs, func(s scenario) bool { return s.name == tt.scenario })]
			lines := make([]string, tt.runs)
			errs := make([]error, tt.runs)

			synctest.Test(t, func(t *testing.T) {
				var wg sync.WaitGroup

				for i := range lines {
					wg.Go(func() {
						svc := newServices()

						saga, err := newSaga(svc, sc.grace, sc.policy)
						if err != nil {
							errs[i] = err

							return
						}

						ctx, cancel := context.WithTimeout(t.Context(), tt.timeout)
						defer cancel()

						o := order{ID: sc.name, Fault: sc.fault}
						runErr := saga.Run(ctx, &o)

						var out bytes.Buffer

						errs[i] = report(&out, &o, runErr)
						lines[i] = out.String()
					})
				}

				wg.Wait()
			})

			require.NoError(t, errors.Join(errs...))

			slices.Sort(lines)
			assert.Equal(t, tt.want, slices.Compact(lines))
		})
	}
}

func runOnce(t *testing.T, grace time.Duration, st *order) error {
	t.Helper()

	saga, err := newSaga(newServices(), grace, sagas.Block)
	require.NoError(t, err)

	var runErr error

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), callerTimeout)
		defer cancel()

		runErr = saga.Run(ctx, st)
	})

	return runErr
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

	longErr := runOnce(t, longGrace, &order{ID: "t-2"})
	shortErr := runOnce(t, shortGrace, &order{ID: "t-2", Fault: faultSlowUndo})
	nilStateErr := runOnce(t, longGrace, nil)

	tests := []struct {
		name           string
		runErr         error
		wantOutput     string
		wantErrIs      error
		wantErrPattern string
		wantSame       bool
	}{
		{
			name:       "[Success] When: report gets no run error ; Should: print the completed line",
			wantOutput: "t-2: completed\n",
			wantSame:   true,
		},
		{
			name:       "[Success] When: the grace period is long enough ; Should: print the line with no grace note",
			runErr:     longErr,
			wantOutput: "t-2: compensated, pending: [], compensated: [reserve invoice pack tag]\n",
		},
		{
			name:   "[Success] When: a compensation outlasts the grace ; Should: print the line with the grace note",
			runErr: shortErr,
			wantOutput: "t-2: compensation-failed, pending: [reserve pack tag], compensated: [invoice], " +
				"grace ended\n",
		},
		{
			name:           "[Fail] When: Run refuses a nil state ; Should: name the order and print nothing",
			runErr:         nilStateErr,
			wantErrIs:      nilStateErr,
			wantErrPattern: exactly("run t-2: want a *sagas.RunError: " + nilStateErr.Error()),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			reportErr := report(&out, &order{ID: "t-2"}, tt.runErr)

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

			assert.Equal(t, tt.wantOutput, out.String())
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

	first, err := s.put(t.Context(), key)
	require.NoError(t, err)

	compensateErr := compensate(ctx, order{})

	again, err := s.put(t.Context(), key)
	require.NoError(t, err)

	return again == first, compensateErr
}

type compensation func(context.Context, order) error

func Test_newSaga_compensations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		compensate func(s *store) compensation
		newContext func(t *testing.T) context.Context
		wantHeld   bool
		wantErr    error
	}{
		{
			name:       "[Success] When: the reserve store holds the key ; Should: remove the key",
			compensate: func(s *store) compensation { return (&reserve{stock: s}).Compensate },
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: reserve gets a canceled context ; Should: return its error, keep the key",
			compensate: func(s *store) compensation { return (&reserve{stock: s}).Compensate },
			newContext: canceledContext,
			wantHeld:   true,
			wantErr:    context.Canceled,
		},
		{
			name:       "[Success] When: the invoice store holds the key ; Should: remove the key",
			compensate: func(s *store) compensation { return (&invoice{ledger: s}).Compensate },
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: invoice gets a canceled context ; Should: return its error, keep the key",
			compensate: func(s *store) compensation { return (&invoice{ledger: s}).Compensate },
			newContext: canceledContext,
			wantHeld:   true,
			wantErr:    context.Canceled,
		},
		{
			name:       "[Success] When: the pack store holds the key ; Should: remove the key",
			compensate: func(s *store) compensation { return (&pack{dock: s}).Compensate },
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: pack gets a canceled context ; Should: return its error, keep the key",
			compensate: func(s *store) compensation { return (&pack{dock: s}).Compensate },
			newContext: canceledContext,
			wantHeld:   true,
			wantErr:    context.Canceled,
		},
		{
			name:       "[Success] When: the tag store holds the key ; Should: remove the key",
			compensate: func(s *store) compensation { return (&tag{labels: s}).Compensate },
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: tag gets a canceled context ; Should: return its error, keep the key",
			compensate: func(s *store) compensation { return (&tag{labels: s}).Compensate },
			newContext: canceledContext,
			wantHeld:   true,
			wantErr:    context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newStore("KEY")

			held, err := compensateHeld(tt.newContext(t), t, s, tt.compensate(s))

			requireExactError(t, tt.wantErr, err)
			assert.Equal(t, tt.wantHeld, held)
		})
	}
}
