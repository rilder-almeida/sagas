package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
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

var errRefused = errors.New("refused")

func Test_run(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		newWriter  writerFactory
		wantOutput string
		wantErr    error
	}{
		{
			name: "[Success] When: the writer accepts all writes ; " +
				"Should: print each attempt, span and observed event",
			newWriter: bufferWriter,
			wantOutput: `{"level":"INFO","msg":"sagas: attempt","request_id":"req-7","saga":"order",` +
				`"execution":"order-1","idempotency_key":"order/order-1/reserve","step":"reserve",` +
				`"phase":"execute","attempt":1}` + "\n" +
				"span reserve execute attempt 1, parent saga order: ok\n" +
				`{"level":"WARN","msg":"sagas: attempt","request_id":"req-7","saga":"order",` +
				`"execution":"order-1","idempotency_key":"order/order-1/charge","step":"charge",` +
				`"phase":"execute","attempt":1,"error":"provider busy"}` + "\n" +
				"span charge execute attempt 1, parent saga order: provider busy\n" +
				`{"level":"INFO","msg":"sagas: attempt","request_id":"req-7","saga":"order",` +
				`"execution":"order-1","idempotency_key":"order/order-1/charge","step":"charge",` +
				`"phase":"execute","attempt":2}` + "\n" +
				"span charge execute attempt 2, parent saga order: ok\n" +
				"span saga order, parent none: ok\n" +
				"observed saga-started\n" +
				"observed step-started reserve\n" +
				"observed step-succeeded reserve\n" +
				"observed step-started charge\n" +
				"observed step-succeeded charge\n" +
				"observed saga-finished\n",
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

func Test_requestLog_Wrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		request  string
		info     sagas.CallInfo
		callErr  error
		wantLine string
	}{
		{
			name:    "[Success] When: the call succeeds ; Should: log at info with the request ID and the key once",
			request: "req-1",
			info:    sagas.CallInfo{Saga: "s", Execution: "e-1", Step: "a", Phase: sagas.PhaseExecute, Attempt: 1},
			wantLine: `{"level":"INFO","msg":"sagas: attempt","request_id":"req-1","saga":"s","execution":"e-1",` +
				`"idempotency_key":"s/e-1/a","step":"a","phase":"execute","attempt":1}` + "\n",
		},
		{
			name:    "[Fail] When: the call fails ; Should: log at warn with the request ID and error, and return it",
			request: "req-2",
			info:    sagas.CallInfo{Saga: "s", Execution: "e-2", Step: "b", Phase: sagas.PhaseCompensate, Attempt: 3},
			callErr: errRefused,
			wantLine: `{"level":"WARN","msg":"sagas: attempt","request_id":"req-2","saga":"s","execution":"e-2",` +
				`"idempotency_key":"s/e-2/b","step":"b","phase":"compensate","attempt":3,"error":"refused"}` + "\n",
		},
		{
			name: "[Success] When: the context holds no request ID ; Should: log the request ID none",
			info: sagas.CallInfo{Saga: "s", Execution: "e-3", Step: "c", Phase: sagas.PhaseExecute, Attempt: 1},
			wantLine: `{"level":"INFO","msg":"sagas: attempt","request_id":"none","saga":"s","execution":"e-3",` +
				`"idempotency_key":"s/e-3/c","step":"c","phase":"execute","attempt":1}` + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			ctx := t.Context()
			if tt.request != "" {
				ctx = withRequest(ctx, tt.request)
			}

			mw := requestLog{logger: newLogger(&out)}

			err := mw.Wrap(ctx, tt.info, func(context.Context) error { return tt.callErr })

			require.ErrorIs(t, err, tt.callErr)
			assert.Equal(t, tt.wantLine, out.String())
		})
	}
}

func Test_eventLog_print(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		events     []sagas.Event
		newWriter  writerFactory
		wantOutput string
		wantErr    error
	}{
		{
			name: "[Success] When: the events have a step or none ; Should: print the kind, then the step if any",
			events: []sagas.Event{
				{Kind: sagas.EventSagaStarted},
				{Kind: sagas.EventStepStarted, Step: "reserve"},
			},
			newWriter:  bufferWriter,
			wantOutput: "observed saga-started\nobserved step-started reserve\n",
		},
		{
			name:      "[Fail] When: the writer fails ; Should: return the write error and write nothing",
			events:    []sagas.Event{{Kind: sagas.EventSagaFinished}},
			newWriter: failingWriter,
			wantErr:   syscall.EBADF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := tt.newWriter(t)
			log := &eventLog{}

			for i := range tt.events {
				log.Observe(t.Context(), &tt.events[i])
			}

			err := log.print(out.writer)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.wantOutput, out.written())
		})
	}
}

func Test_tracer_Wrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		outer        string
		info         sagas.CallInfo
		callErr      error
		newWriter    writerFactory
		wantLine     string
		wantErr      error
		wantWriteErr error
	}{
		{
			name: "[Success] When: a saga span holds the call and it succeeds ; " +
				"Should: print it under the saga span",
			outer:     "saga s",
			info:      sagas.CallInfo{Saga: "s", Execution: "e-1", Step: "a", Phase: sagas.PhaseExecute, Attempt: 1},
			newWriter: bufferWriter,
			wantLine:  "span a execute attempt 1, parent saga s: ok\n",
		},
		{
			name: "[Fail] When: no span holds the call and it fails ; " +
				"Should: print the error, parent none, return it",
			info:      sagas.CallInfo{Saga: "s", Execution: "e-2", Step: "b", Phase: sagas.PhaseCompensate, Attempt: 3},
			callErr:   errRefused,
			newWriter: bufferWriter,
			wantLine:  "span b compensate attempt 3, parent none: refused\n",
			wantErr:   errRefused,
		},
		{
			name:         "[Fail] When: the writer fails ; Should: return the call result and keep the write error",
			info:         sagas.CallInfo{Saga: "s", Execution: "e-3", Step: "c", Phase: sagas.PhaseExecute, Attempt: 1},
			newWriter:    failingWriter,
			wantWriteErr: syscall.EBADF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := tt.newWriter(t)
			spans := &tracer{w: out.writer}

			ctx := t.Context()
			if tt.outer != "" {
				ctx, _ = startSpan(ctx, tt.outer)
			}

			err := spans.Wrap(ctx, tt.info, func(context.Context) error { return tt.callErr })

			require.ErrorIs(t, err, tt.wantErr)
			require.ErrorIs(t, spans.failure(), tt.wantWriteErr)
			assert.Equal(t, tt.wantLine, out.written())
		})
	}
}
