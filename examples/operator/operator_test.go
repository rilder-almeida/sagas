package main

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"os"
	"regexp"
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

func Test_run(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		newWriter  writerFactory
		wantOutput string
		wantErr    error
	}{
		{
			name:      "[Success] When: the writer accepts all writes ; Should: print the result and each pending step",
			newWriter: bufferWriter,
			wantOutput: incompleteResult + recordedLines +
				"ship: last event step-failed, error: carrier is closed\n" +
				"notify: no event\n",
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

var errWriteRejected = errors.New("write rejected")

type rejectingWriter struct {
	reject int
	writes int
	buf    bytes.Buffer
}

func (w *rejectingWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes == w.reject {
		return 0, errWriteRejected
	}

	return w.buf.Write(p)
}

func rejectingWrite(n int) writerFactory {
	return func(t *testing.T) sink {
		t.Helper()

		w := &rejectingWriter{reject: n}

		return sink{writer: w, written: w.buf.String}
	}
}

const orderID = "order-1"

const writeFailure = "^write /.+/out: bad file descriptor$"

const incompleteResult = "order-1: incomplete, pending: [ship notify]\n"

const recordedLines = "reserve: StockID=\"order/order-1/reserve\"\n" +
	"charge: ChargeID=\"order/order-1/charge\"\n"

func runOrder(t *testing.T, carrier string, runs int) (*sagas.MemoryJournal, error) {
	t.Helper()

	journal := sagas.NewMemoryJournal()

	saga, err := newSaga(journal)
	require.NoError(t, err)

	var runErr error

	for range runs {
		runErr = saga.Run(t.Context(), &order{ID: orderID, Carrier: carrier})
	}

	return journal, runErr
}

func Test_inspectRun(t *testing.T) {
	t.Parallel()

	completedJournal, completedErr := runOrder(t, carrierOpen, 1)
	closedJournal, closedErr := runOrder(t, carrierClosed, 1)
	existsJournal, existsErr := runOrder(t, carrierOpen, 2)
	_, noEventsErr := closedJournal.Events(t.Context(), "order-2")

	var failed *sagas.RunError

	require.NoError(t, completedErr, "the completed fixture must complete")
	require.ErrorAs(t, closedErr, &failed, "the closed-carrier fixture must be a *sagas.RunError")
	require.ErrorIs(t, existsErr, sagas.ErrExecutionExists, "the second run must find the execution")
	require.NotErrorAs(t, existsErr, &failed, "the exists fixture must not be a *sagas.RunError")
	require.ErrorIs(t, noEventsErr, sagas.ErrNoEvents, "the journal must hold no event of order-2")

	tests := []struct {
		name           string
		journal        *sagas.MemoryJournal
		runErr         error
		inspect        string
		newWriter      writerFactory
		wantOutput     string
		wantErrIs      error
		wantErrPattern string
		wantSame       bool
	}{
		{
			name:       "[Success] When: every step succeeded ; Should: say the run completed and list nothing",
			journal:    completedJournal,
			inspect:    orderID,
			newWriter:  bufferWriter,
			wantOutput: "order-1: completed\n",
			wantSame:   true,
		},
		{
			name: "[Success] When: a step past the pivot failed ; " +
				"Should: list each recorded value, then each pending step and its last event",
			journal:   closedJournal,
			runErr:    closedErr,
			inspect:   orderID,
			newWriter: bufferWriter,
			wantOutput: incompleteResult + recordedLines +
				"ship: last event step-failed, error: carrier is closed\n" +
				"notify: no event\n",
		},
		{
			name:           "[Fail] When: the execution already exists ; Should: hand back the run error itself",
			journal:        existsJournal,
			runErr:         existsErr,
			inspect:        orderID,
			newWriter:      bufferWriter,
			wantErrIs:      sagas.ErrExecutionExists,
			wantErrPattern: exactly(existsErr.Error()),
			wantSame:       true,
		},
		{
			name:           "[Fail] When: the journal holds no event of the inspected one ; Should: return its error",
			journal:        closedJournal,
			runErr:         closedErr,
			inspect:        "order-2",
			newWriter:      bufferWriter,
			wantErrIs:      sagas.ErrNoEvents,
			wantErrPattern: exactly(noEventsErr.Error()),
		},
		{
			name:           "[Fail] When: the writer fails on the completed line ; Should: return the write error",
			journal:        completedJournal,
			inspect:        orderID,
			newWriter:      failingWriter,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: writeFailure,
		},
		{
			name:           "[Fail] When: the writer fails on the result line ; Should: return the write error",
			journal:        closedJournal,
			runErr:         closedErr,
			inspect:        orderID,
			newWriter:      failingWriter,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: writeFailure,
		},
		{
			name:           "[Fail] When: the writer fails on the first recorded value ; Should: return the error",
			journal:        closedJournal,
			runErr:         closedErr,
			inspect:        orderID,
			newWriter:      rejectingWrite(2),
			wantOutput:     incompleteResult,
			wantErrIs:      errWriteRejected,
			wantErrPattern: exactly(errWriteRejected.Error()),
		},
		{
			name:           "[Fail] When: the writer fails on the first pending step ; Should: return the write error",
			journal:        closedJournal,
			runErr:         closedErr,
			inspect:        orderID,
			newWriter:      rejectingWrite(4),
			wantOutput:     incompleteResult + recordedLines,
			wantErrIs:      errWriteRejected,
			wantErrPattern: exactly(errWriteRejected.Error()),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := tt.newWriter(t)

			err := inspectRun(t.Context(), out.writer, tt.journal, tt.inspect, tt.runErr)

			if tt.wantErrPattern == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				require.Regexp(t, tt.wantErrPattern, err.Error())
			}

			require.ErrorIs(t, err, tt.wantErrIs)

			if tt.wantSame {
				requireSameError(t, tt.runErr, err)
			} else {
				requireOtherError(t, tt.runErr, err)
			}

			assert.Equal(t, tt.wantOutput, out.written())
		})
	}
}

func Test_currentEvents(t *testing.T) {
	t.Parallel()

	_, noEventsErr := sagas.NewMemoryJournal().Events(t.Context(), orderID)
	require.ErrorIs(t, noEventsErr, sagas.ErrNoEvents, "an empty journal must hold no event")

	tests := []struct {
		name           string
		seed           []sagas.Event
		wantEvents     int
		wantErrIs      error
		wantErrPattern string
	}{
		{
			name:       "[Success] When: the journal holds two events ; Should: return both",
			seed:       []sagas.Event{eventAt(1, sagas.EventSagaStarted), eventAt(2, sagas.EventSagaFinished)},
			wantEvents: 2,
		},
		{
			name:           "[Fail] When: the journal holds no event for the execution ; Should: return its error",
			wantErrIs:      sagas.ErrNoEvents,
			wantErrPattern: exactly(noEventsErr.Error()),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			journal := sagas.NewMemoryJournal()

			for i := range tt.seed {
				require.NoError(t, journal.Append(t.Context(), &tt.seed[i]))
			}

			events, err := currentEvents(t.Context(), journal, orderID)

			requireErrorText(t, tt.wantErrPattern, err)
			require.ErrorIs(t, err, tt.wantErrIs)
			assert.Len(t, events, tt.wantEvents)
		})
	}
}

func eventAt(seq int, kind sagas.EventKind) sagas.Event {
	return sagas.Event{Execution: orderID, Seq: seq, Version: sagas.EventVersion, Kind: kind}
}

func Test_checkEvents(t *testing.T) {
	t.Parallel()

	current := eventAt(1, sagas.EventSagaStarted)
	future := sagas.Event{Execution: orderID, Seq: 2, Version: "v0.3.0", Kind: sagas.EventSagaStarted}
	past := future
	past.Version = "v0.1.0"
	futureErr := sagas.CheckEvent(&future)
	pastErr := sagas.CheckEvent(&past)

	require.Error(t, futureErr, "the newer fixture must be refused")
	require.Error(t, pastErr, "the older fixture must be refused")

	tests := []struct {
		name           string
		events         []sagas.Event
		wantErrIs      error
		wantErrPattern string
	}{
		{
			name:   "[Success] When: every event has the current Version ; Should: return nil",
			events: []sagas.Event{current, current},
		},
		{
			name:   "[Success] When: there are no events ; Should: return nil",
			events: nil,
		},
		{
			name:           "[Fail] When: one event has a newer Version ; Should: return ErrInvalidEvent",
			events:         []sagas.Event{current, future},
			wantErrIs:      sagas.ErrInvalidEvent,
			wantErrPattern: exactly(`execution "order-1" event 2: ` + futureErr.Error()),
		},
		{
			name:           "[Fail] When: one event has an older Version ; Should: return ErrInvalidEvent",
			events:         []sagas.Event{current, past},
			wantErrIs:      sagas.ErrInvalidEvent,
			wantErrPattern: exactly(`execution "order-1" event 2: ` + pastErr.Error()),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := checkEvents(orderID, tt.events)

			requireErrorText(t, tt.wantErrPattern, err)
			require.ErrorIs(t, err, tt.wantErrIs)
		})
	}
}

const shipStep = "ship"

func Test_lastEventOf(t *testing.T) {
	t.Parallel()

	failed := sagas.Event{Step: shipStep, Kind: sagas.EventStepFailed, Err: sagas.EventError{Message: "no truck"}}
	started := sagas.Event{Step: shipStep, Kind: sagas.EventStepStarted}
	other := sagas.Event{Step: "notify", Kind: sagas.EventStepStarted}

	tests := []struct {
		name   string
		events []sagas.Event
		step   string
		want   string
	}{
		{
			name:   "[Success] When: the last event of the step has a message ; Should: show the kind and the message",
			events: []sagas.Event{started, other, failed},
			step:   shipStep,
			want:   "last event step-failed, error: no truck",
		},
		{
			name:   "[Success] When: the last event of the step has no error ; Should: show the kind and none",
			events: []sagas.Event{failed, started},
			step:   shipStep,
			want:   "last event step-started, error: none",
		},
		{
			name:   "[Success] When: another step is asked for ; Should: show the last event of that step",
			events: []sagas.Event{failed, other},
			step:   "notify",
			want:   "last event step-started, error: none",
		},
		{
			name:   "[Success] When: the step has no event ; Should: say no event",
			events: []sagas.Event{other},
			step:   shipStep,
			want:   "no event",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, lastEventOf(tt.events, tt.step))
		})
	}
}

const (
	reservedLine = `reserve: StockID="S-1"`
	chargedLine  = `charge: ChargeID="C-1"`
)

func Test_recordedValues(t *testing.T) {
	t.Parallel()

	value := func(field, json string) []sagas.FieldValue {
		return []sagas.FieldValue{{Field: field, Value: jsontext.Value(json)}}
	}

	started := sagas.Event{Kind: sagas.EventSagaStarted, Values: value("ID", `"order-1"`)}
	reserved := sagas.Event{Step: "reserve", Kind: sagas.EventStepSucceeded, Values: value("StockID", `"S-1"`)}
	charged := sagas.Event{Step: "charge", Kind: sagas.EventStepSucceeded, Values: value("ChargeID", `"C-1"`)}
	failed := sagas.Event{Step: shipStep, Kind: sagas.EventStepFailed}
	empty := sagas.Event{Step: "notify", Kind: sagas.EventStepSucceeded}
	both := sagas.Event{
		Step: "reserve", Kind: sagas.EventStepSucceeded,
		Values: append(value("StockID", `"S-1"`), value("ChargeID", `"C-1"`)...),
	}

	tests := []struct {
		name   string
		events []sagas.Event
		want   []string
	}{
		{
			name:   "[Success] When: two steps succeeded ; Should: give one line per step in journal order",
			events: []sagas.Event{started, reserved, failed, charged},
			want:   []string{reservedLine, chargedLine},
		},
		{
			name:   "[Success] When: one succeeded event holds two values ; Should: give both lines in value order",
			events: []sagas.Event{both},
			want:   []string{reservedLine, `reserve: ChargeID="C-1"`},
		},
		{
			name:   "[Success] When: the steps succeeded in another order ; Should: keep the journal order",
			events: []sagas.Event{charged, reserved},
			want:   []string{chargedLine, reservedLine},
		},
		{
			name:   "[Success] When: only other kinds of event hold values ; Should: give no line",
			events: []sagas.Event{started, failed},
		},
		{
			name:   "[Success] When: a succeeded step recorded no value ; Should: give no line for it",
			events: []sagas.Event{empty, reserved},
			want:   []string{reservedLine},
		},
		{
			name: "[Success] When: there are no events ; Should: give no line",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, recordedValues(tt.events))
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

func requireErrorText(t *testing.T, pattern string, err error) {
	t.Helper()

	if pattern == "" {
		require.NoError(t, err)

		return
	}

	require.Error(t, err)
	require.Regexp(t, pattern, err.Error())
}
