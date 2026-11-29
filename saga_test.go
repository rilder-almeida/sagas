package sagas

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type (
	Hotel  string
	Rate   float64
	Charge float64
)

type tripState struct {
	Hotel Hotel
	Rate  Rate
	Fee   Charge
}

type otherState struct {
	Car string
}

type hotelIDState struct {
	ID Hotel `sagas:"id"`
}

const (
	tripName = "trip"
	sagaTrip = `saga "trip"`
	noReach  = "neither before nor after"
	quotedB  = `"b"`
	stopText = "sagas: stopped because the run failed"

	nilOptionText     = "nil Option"
	retryAfterPivot   = "RetryPolicy on a step after the pivot"
	timeoutAfterPivot = "AttemptTimeout on a step after the pivot"
	recoveryNoEffect  = "RecoveryPolicy on a step without Compensate that is not after the pivot"
	outputNamedText   = "want a type declared with a name"
)

type Car string

var errAlwaysFails = errors.New("sagas: test: the action always fails")

func okAction(context.Context, tripState) error { return nil }

func alwaysFails(context.Context, tripState) error { return errAlwaysFails }

func twoSecondCall(ctx context.Context, _ tripState) error {
	select {
	case <-time.After(2 * time.Second):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func callOnce(tb testing.TB, call callFunc[tripState]) outcome {
	tb.Helper()

	return call(context.Background(), &callMeta{execution: infoExecution}, baseOf(tb, tripState{}))
}

func okPredicate(context.Context, tripState) bool { return true }

func okMiddleware() MiddlewareFunc {
	return func(ctx context.Context, _ CallInfo, call Call) error { return call(ctx) }
}

type pointerJournal struct{}

func (*pointerJournal) Append(context.Context, *Event) error { return nil }

func twice[T any](v T) []T { return []T{v, v} }

func oneStep() (*Saga[tripState], error) {
	return New[tripState](tripName, act("a", okAction))
}

type otherStringStep struct{ Step[otherState, string] }

func (otherStringStep) Execute(context.Context, otherState) (string, error) { return "", nil }

type stringOutput struct{ Step[tripState, string] }

func (stringOutput) Execute(context.Context, tripState) (string, error) { return "", nil }

type sliceOutput struct{ Step[tripState, []Hotel] }

func (sliceOutput) Execute(context.Context, tripState) ([]Hotel, error) { return nil, nil }

type carOutput struct{ Step[tripState, Car] }

func (carOutput) Execute(context.Context, tripState) (Car, error) { return "", nil }

type otherStateStep struct{ Step[otherState, None] }

func (otherStateStep) Execute(context.Context, otherState) error { return nil }

func makeOf[R any](v R) func(context.Context, tripState) (R, error) {
	return func(context.Context, tripState) (R, error) { return v, nil }
}

func Test_New(t *testing.T) {
	t.Parallel()

	journal := NewMemoryJournal()
	a := act("a", okAction)
	threeEnds := Parallel(
		Sequence(act("a1", okAction), producing("a2", makeHotel)),
		Sequence(act("b1", okAction), producing("b2", makeHotel)),
	)

	retriedAfter := act("z", okAction)
	retriedAfter.RetryPolicy = RetryPolicy{NoJitter: true}
	timedAfter := act("z", okAction)
	timedAfter.AttemptTimeout = time.Second
	recoveringAfter := act("z", okAction)
	recoveringAfter.RecoveryPolicy = RecoveryPolicy{Attempts: 2}
	recoveringBefore := act("b", okAction)
	recoveringBefore.RecoveryPolicy = RecoveryPolicy{NoJitter: true}
	recoveringUndo := undoing("b", okAction, okAction)
	recoveringUndo.RecoveryPolicy = RecoveryPolicy{Attempts: 2}

	tests := []struct {
		name         string
		saga         string
		flow         Flow
		opts         []Option
		wantErrs     []error
		wantContains []string
	}{
		{
			name: "[Success] When: the saga is valid ; Should: return a saga",
			saga: tripName, flow: a,
		},
		{
			name: "[Fail] When: a step after the pivot sets RetryPolicy ; Should: refuse it naming the step",
			saga: tripName, flow: Sequence(paying("p", okAction), retriedAfter),
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`step "z"`, retryAfterPivot},
		},
		{
			name: "[Fail] When: a step after the pivot sets AttemptTimeout ; Should: refuse it naming the step",
			saga: tripName, flow: Sequence(paying("p", okAction), timedAfter),
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`step "z"`, timeoutAfterPivot},
		},
		{
			name: "[Fail] When: a step before the pivot without Compensate sets RecoveryPolicy ; Should: refuse it",
			saga: tripName, flow: Sequence(recoveringBefore, paying("p", okAction)),
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{stepB, recoveryNoEffect},
		},
		{
			name: "[Fail] When: a saga without a pivot has a step without Compensate that sets RecoveryPolicy ; " +
				"Should: refuse it",
			saga: tripName, flow: recoveringBefore,
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{stepB, recoveryNoEffect},
		},
		{
			name: "[Success] When: a step after the pivot sets RecoveryPolicy ; Should: build",
			saga: tripName, flow: Sequence(paying("p", okAction), recoveringAfter),
		},
		{
			name: "[Success] When: a step with Compensate before the pivot sets RecoveryPolicy ; Should: build",
			saga: tripName, flow: Sequence(recoveringUndo, paying("p", okAction)),
		},
		{
			name:         "[Fail] When: the saga name is empty ; Should: reject it naming the saga",
			flow:         a,
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`saga ""`, "empty name"},
		},
		{
			name: "[Fail] When: the saga name is outside the allowed set ; Should: reject it naming the saga",
			saga: "a\tb", flow: a,
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`saga "a\tb"`, badName},
		},
		{
			name: "[Fail] When: an Option is nil ; Should: reject it",
			saga: tripName, flow: a, opts: []Option{nil},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{sagaTrip, nilOptionText},
		},
		{
			name: "[Fail] When: WithJournal is nil ; Should: reject it",
			saga: tripName, flow: a, opts: []Option{WithJournal(nil)},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{sagaTrip, "WithJournal journal is nil"},
		},
		{
			name: "[Fail] When: WithMiddleware holds a nil entry ; Should: reject it",
			saga: tripName, flow: a, opts: []Option{WithMiddleware(okMiddleware(), nil)},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{sagaTrip, "nil Middleware"},
		},
		{
			name: "[Fail] When: WithRecoveryTimeout is negative ; Should: reject it",
			saga: tripName, flow: a, opts: []Option{WithRecoveryTimeout(-time.Second)},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{sagaTrip, "WithRecoveryTimeout is negative"},
		},
		{
			name: "[Fail] When: WithJournal is given twice ; Should: reject it",
			saga: tripName, flow: a, opts: twice(WithJournal(journal)),
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{"WithJournal given more than once"},
		},
		{
			name: "[Success] When: WithMiddleware is given twice ; Should: build",
			saga: tripName, flow: a, opts: twice(WithMiddleware(okMiddleware())),
		},
		{
			name: "[Fail] When: WithRecoveryTimeout is given twice ; Should: reject it",
			saga: tripName, flow: a, opts: twice(WithRecoveryTimeout(time.Second)),
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{"WithRecoveryTimeout given more than once"},
		},
		{
			name:         "[Fail] When: the flow is nil ; Should: return the Inspect error for a saga without steps",
			saga:         tripName,
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{noStepsText},
		},
		{
			name: "[Fail] When: a step name breaks the name rule ; Should: return the Inspect error naming the step",
			saga: tripName, flow: act("a b", okAction),
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`step "a b"`, badName},
		},
		{
			name: "[Fail] When: the flow holds a cycle ; Should: return the Inspect ErrCycle",
			saga: tripName, flow: Sequence(a, a),
			wantErrs:     []error{ErrCycle},
			wantContains: []string{quotedA, "form a cycle"},
		},
		{
			name: "[Fail] When: two steps share a name ; Should: return the Inspect ErrDuplicateStep",
			saga: tripName, flow: Parallel(a, act("a", okAction)),
			wantErrs:     []error{ErrDuplicateStep},
			wantContains: []string{`step "a": declared more than once`},
		},
		{
			name: "[Fail] When: the saga and a step are both bad ; Should: join both errors",
			flow: &idleStep{}, opts: []Option{nil},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`saga ""`, nilOptionText, noExecuteText},
		},
		{
			name:         "[Fail] When: two concurrent steps produce one type ; Should: refuse it naming both steps",
			saga:         tripName,
			flow:         threeEnds,
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`steps "a2" and "b2"`, "sagas.Hotel"},
		},
		{
			name: "[Fail] When: two parallel steps produce one output type ; Should: refuse the saga naming both steps",
			saga: tripName, flow: Sequence(a, Parallel(producing("b", makeHotel), napping("c", "plaza"))),
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`steps "b" and "c"`, "sagas.Hotel"},
		},
		{
			name: "[Success] When: two steps in sequence produce one type ; Should: build",
			saga: tripName, flow: Sequence(producing("a", makeHotel), producing("b", backHotel)),
		},
		{
			name:     "[Fail] When: a known method has a shape the embed refuses ; Should: name the accepted shapes",
			saga:     tripName,
			flow:     &oldShapes{make: makeHotel},
			wantErrs: []error{ErrInvalidStep},
			wantContains: []string{
				`step "old-shapes"`, "method Compensate",
				"want func(context.Context, sagas.tripState) error or func(context.Context, sagas.tripState) " +
					"(sagas.Hotel, error)",
			},
		},
		{
			name: "[Fail] When: the step has no Execute ; Should: refuse it naming the step",
			saga: tripName, flow: &idleStep{},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{`step "idle-step"`, noExecuteText},
		},
		{
			name: "[Fail] When: the embed state type differs from the saga state ; Should: name both types",
			saga: tripName, flow: &otherStateStep{},
			wantErrs: []error{ErrInvalidStep},
			wantContains: []string{
				`step "other-state-step"`,
				"embeds sagas.Step[sagas.otherState, sagas.None]",
				"want the state sagas.tripState",
			},
		},
		{
			name: "[Fail] When: the embed has another state and a predeclared output ; Should: report both problems",
			saga: tripName, flow: &otherStringStep{},
			wantErrs: []error{ErrInvalidStep},
			wantContains: []string{
				"embeds sagas.Step[sagas.otherState, string]", "output type string", outputNamedText,
			},
		},
		{
			name: "[Fail] When: the output type is predeclared ; Should: refuse it naming the type",
			saga: tripName, flow: &stringOutput{Name: "a"},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{stepA, "output type string", outputNamedText},
		},
		{
			name: "[Fail] When: the output type has no name ; Should: refuse it naming the type",
			saga: tripName, flow: &sliceOutput{Name: "a"},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{stepA, "output type []sagas.Hotel", outputNamedText},
		},
		{
			name: "[Fail] When: no state field has the output type ; Should: name the type and the state",
			saga: tripName, flow: &carOutput{Name: "a"},
			wantErrs:     []error{ErrInvalidStep},
			wantContains: []string{stepA, "output type sagas.Car", "no field in state sagas.tripState"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, err := New[tripState](tt.saga, tt.flow, tt.opts...)
			_, inspectErr := Inspect[tripState](tt.flow)

			requireErrs(t, err, tt.wantErrs, nil)
			requireText(t, err, tt.wantContains, nil)
			assert.Contains(t, errText(err), errText(inspectErr))
			assert.Equal(t, err == nil, s != nil)
		})
	}
}

func sagaRefusal[S any](t *testing.T) error {
	t.Helper()

	s, err := New[S](tripName, &hotelStep[S]{})
	assert.Nil(t, s)

	return err
}

func Test_New_stateType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		build        func(*testing.T) error
		wantErr      error
		wantContains []string
	}{
		{
			name:         "[Fail] When: the state keeps the old execution ID method ; Should: refuse it, name the tag",
			build:        sagaRefusal[valueMethodState],
			wantErr:      ErrInvalidState,
			wantContains: []string{"valueMethodState", tagLiteral},
		},
		{
			name:         "[Fail] When: two state fields have the output type ; Should: refuse the step naming both",
			build:        sagaRefusal[twoHotelState],
			wantErr:      ErrInvalidStep,
			wantContains: []string{"output type sagas.Hotel: fields Booked and Wanted of state sagas.twoHotelState"},
		},
		{
			name:         "[Fail] When: a state field has the type None ; Should: refuse the state naming the field",
			build:        sagaRefusal[noneFieldState],
			wantErr:      ErrInvalidState,
			wantContains: []string{"noneFieldState.Nothing", "rejected type sagas.None"},
		},
		{
			name:    "[Fail] When: a step output has the type of the id field ; Should: refuse it naming the field",
			build:   sagaRefusal[hotelIDState],
			wantErr: ErrInvalidStep,
			wantContains: []string{
				`step "hotel-step"`, "output type sagas.Hotel", "field ID of state sagas.hotelIDState",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			requireErrs(t, tt.build(t), []error{tt.wantErr}, tt.wantContains)
		})
	}
}

func Test_New_stepSettings(t *testing.T) {
	t.Parallel()

	given := RetryPolicy{Attempts: 5, Initial: time.Second, Max: 2 * time.Second, Multiplier: 1.5, NoJitter: true}

	tests := []struct {
		name         string
		settings     Step[tripState, None]
		execute      func(context.Context, tripState) error
		changed      Step[tripState, None]
		wantAttempts int
		wantElapsed  time.Duration
		wantErr      error
		wantErrTries int
	}{
		{
			name:     "[Fail] When: RetryPolicy is NoRetry and Execute fails ; Should: run it once",
			settings: Step[tripState, None]{RetryPolicy: NoRetry()}, execute: alwaysFails,
			wantAttempts: 1, wantErr: errAlwaysFails, wantErrTries: 1,
		},
		{
			name: "[Fail] When: RetryPolicy gives two attempts ; Should: stop an always failing step after two",
			settings: Step[tripState, None]{
				RetryPolicy: RetryPolicy{Attempts: 2, NoJitter: true},
			},
			execute:      alwaysFails,
			wantAttempts: 2,
			wantElapsed:  200 * time.Millisecond,
			wantErr:      errAlwaysFails,
			wantErrTries: 2,
		},
		{
			name:     "[Fail] When: RetryPolicy sets every field ; Should: wait its exact delays",
			settings: Step[tripState, None]{RetryPolicy: given}, execute: alwaysFails,
			wantAttempts: 5, wantElapsed: 6500 * time.Millisecond, wantErr: errAlwaysFails, wantErrTries: 5,
		},
		{
			name:         "[Fail] When: RetryPolicy is zero apart from NoJitter ; Should: wait the default delays",
			settings:     Step[tripState, None]{RetryPolicy: RetryPolicy{NoJitter: true}},
			execute:      alwaysFails,
			wantAttempts: DefaultAttempts,
			wantElapsed:  600 * time.Millisecond,
			wantErr:      errAlwaysFails,
			wantErrTries: DefaultAttempts,
		},
		{
			name:         "[Fail] When: the multiplier is exactly one ; Should: wait a constant delay",
			settings:     Step[tripState, None]{RetryPolicy: RetryPolicy{Multiplier: 1, NoJitter: true}},
			execute:      alwaysFails,
			wantAttempts: DefaultAttempts,
			wantElapsed:  400 * time.Millisecond,
			wantErr:      errAlwaysFails,
			wantErrTries: DefaultAttempts,
		},
		{
			name: "[Fail] When: AttemptTimeout is shorter than Execute ; Should: end it with DeadlineExceeded",
			settings: Step[tripState, None]{
				RetryPolicy:    NoRetry(),
				AttemptTimeout: time.Second,
			},
			execute:      twoSecondCall,
			wantAttempts: 1,
			wantElapsed:  time.Second,
			wantErr:      context.DeadlineExceeded,
			wantErrTries: 1,
		},
		{
			name:     "[Success] When: AttemptTimeout is longer than Execute ; Should: let it finish",
			settings: Step[tripState, None]{AttemptTimeout: time.Minute}, execute: twoSecondCall,
			wantAttempts: 1, wantElapsed: 2 * time.Second,
		},
		{
			name: "[Success] When: AttemptTimeout is zero and Execute takes 2s ; " +
				"Should: let it finish under DefaultAttemptTimeout",
			settings:     Step[tripState, None]{},
			execute:      twoSecondCall,
			wantAttempts: 1,
			wantElapsed:  2 * time.Second,
		},
		{
			name:     "[Fail] When: the step value changes after New ; Should: run with the settings New copied",
			settings: Step[tripState, None]{RetryPolicy: NoRetry()}, execute: alwaysFails,
			changed: Step[tripState, None]{
				Name: "x", RetryPolicy: RetryPolicy{Attempts: 9, NoJitter: true}, AttemptTimeout: time.Nanosecond,
			},
			wantAttempts: 1, wantErr: errAlwaysFails, wantErrTries: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				step := act("a", tt.execute)
				step.RetryPolicy, step.AttemptTimeout = tt.settings.RetryPolicy, tt.settings.AttemptTimeout

				journal := newScriptJournal(nil)

				s, err := New[tripState](tripName, step, WithJournal(journal))
				require.NoError(t, err)

				step.Step = tt.changed

				start := time.Now()
				runErr := s.Run(t.Context(), &tripState{})
				elapsed := time.Since(start)

				res := journal.results(t)[0]

				require.ErrorIs(t, runErr, tt.wantErr)
				assert.Equal(t, tt.wantErr == nil, runErr == nil)
				require.Len(t, res.Steps, 1)
				assert.Equal(t, "a", res.Steps[0].Name)
				events := storedEvents(t, journal.MemoryJournal, res.Execution)
				assert.Equal(t, tt.wantAttempts, outcomeOf(events, "a").Attempts)
				assert.Equal(t, tt.wantElapsed, elapsed)

				errTries := 0
				if stepErr, ok := errors.AsType[*Error](runErr); ok {
					errTries = stepErr.Attempts
				}

				assert.Equal(t, tt.wantErrTries, errTries)
			})
		})
	}
}

func requireText(t *testing.T, err error, contains, absent []string) {
	t.Helper()

	for _, want := range contains {
		require.ErrorContains(t, err, want)
	}

	for _, no := range absent {
		require.NotContains(t, errText(err), no)
	}
}

func Test_WithJournal(t *testing.T) {
	t.Parallel()

	var nilJournal *pointerJournal

	tests := []struct {
		name        string
		opts        func(j *scriptJournal) []Option
		wantAppends int
		wantErr     error
	}{
		{
			name:        "[Success] When: a journal is given ; Should: append every event of the run to it",
			opts:        func(j *scriptJournal) []Option { return []Option{WithJournal(j)} },
			wantAppends: 4,
		},
		{
			name: "[Success] When: no journal is given ; Should: run on a journal of its own",
			opts: func(*scriptJournal) []Option { return nil },
		},
		{
			name:    "[Fail] When: the journal is nil ; Should: reject it",
			opts:    func(*scriptJournal) []Option { return []Option{WithJournal(nil)} },
			wantErr: ErrInvalidStep,
		},
		{
			name:    "[Fail] When: the journal holds a nil pointer ; Should: reject it",
			opts:    func(*scriptJournal) []Option { return []Option{WithJournal(nilJournal)} },
			wantErr: ErrInvalidStep,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			j := newScriptJournal(nil)

			s, err := New[tripState](tripName, act("a", okAction), tt.opts(j)...)
			require.ErrorIs(t, err, tt.wantErr)

			if s != nil {
				runErr := s.Run(t.Context(), &tripState{})
				require.NoError(t, runErr)
			}

			assert.Len(t, j.ctxs, tt.wantAppends)
		})
	}
}

func Test_WithSecretStore(t *testing.T) {
	t.Parallel()

	var nilStore *MemorySecretStore

	tests := []struct {
		name    string
		opts    func(s *MemorySecretStore) []Option
		wantErr error
		wantGet error
	}{
		{
			name:    "[Success] When: a secret store is given ; Should: put the secret values of the run into it",
			opts:    func(s *MemorySecretStore) []Option { return []Option{WithSecretStore(s)} },
			wantGet: nil,
		},
		{
			name:    "[Success] When: no secret store is given ; Should: run on a secret store of its own",
			opts:    func(*MemorySecretStore) []Option { return nil },
			wantGet: ErrNoSecret,
		},
		{
			name:    "[Fail] When: the secret store is nil ; Should: reject it",
			opts:    func(*MemorySecretStore) []Option { return []Option{WithSecretStore(nil)} },
			wantErr: ErrInvalidStep,
		},
		{
			name:    "[Fail] When: the secret store holds a nil pointer ; Should: reject it",
			opts:    func(*MemorySecretStore) []Option { return []Option{WithSecretStore(nilStore)} },
			wantErr: ErrInvalidStep,
		},
		{
			name: "[Fail] When: two secret stores are given ; Should: reject them",
			opts: func(s *MemorySecretStore) []Option {
				return []Option{WithSecretStore(s), WithSecretStore(s)}
			},
			wantErr: ErrInvalidStep,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			secrets := NewMemorySecretStore()

			journal := NewMemoryJournal()

			s, err := New[ledgerState]("ledger", &cardStep{Name: "card"},
				append(tt.opts(secrets), WithJournal(journal))...)
			require.ErrorIs(t, err, tt.wantErr)

			if s == nil {
				return
			}

			require.NoError(t, s.Run(t.Context(), &ledgerState{ID: ledgerID, Card: visa4111}))

			events, err := journal.Events(t.Context(), ledgerID)
			require.NoError(t, err)

			key := SecretKey{Execution: ledgerID, Writer: events[0].Writer, Seq: 1, Field: cardField}
			got, getErr := secrets.Get(t.Context(), key)
			require.ErrorIs(t, getErr, tt.wantGet)

			if tt.wantGet == nil {
				assert.Equal(t, jsontext.Value(cardJSON), got)
			}
		})
	}
}

type graceJournal struct {
	waited time.Duration
}

func (j *graceJournal) Append(ctx context.Context, e *Event) error {
	if e.Kind != EventStepUnknown {
		return nil
	}

	start := time.Now()

	<-ctx.Done()

	j.waited = max(j.waited, time.Since(start))

	return context.Cause(ctx)
}

func Test_WithRecoveryTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		opts     []Option
		wantWait time.Duration
		wantErr  error
	}{
		{
			name: "[Success] When: a timeout is given ; Should: keep the journal context alive for it",
			opts: []Option{WithRecoveryTimeout(time.Second)}, wantWait: time.Second,
		},
		{
			name:     "[Success] When: the option is absent ; Should: use the default",
			wantWait: DefaultRecoveryTimeout,
		},
		{
			name: "[Success] When: the timeout is zero ; Should: use the default",
			opts: []Option{WithRecoveryTimeout(0)}, wantWait: DefaultRecoveryTimeout,
		},
		{
			name: "[Fail] When: the timeout is negative ; Should: reject it",
			opts: []Option{WithRecoveryTimeout(-1)}, wantErr: ErrInvalidStep,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				j := &graceJournal{}
				waits := once("a", func(ctx context.Context, _ tripState) error {
					<-ctx.Done()

					return ctx.Err()
				})

				s, err := New[tripState](tripName, waits, append([]Option{WithJournal(j)}, tt.opts...)...)
				require.ErrorIs(t, err, tt.wantErr)

				if s != nil {
					ctx, cancel := context.WithCancel(t.Context())
					time.AfterFunc(pause, cancel)

					runErr := s.Run(ctx, &tripState{})
					require.ErrorIs(t, runErr, ErrGraceEnded)
				}

				assert.Equal(t, tt.wantWait, j.waited)
			})
		})
	}
}

func Test_WithMaxConcurrency(t *testing.T) {
	t.Parallel()

	const belowOne = "WithMaxConcurrency is below 1"

	tests := []struct {
		name         string
		opts         []Option
		wantErr      error
		wantContains []string
	}{
		{
			name: "[Success] When: the limit is 1 ; Should: build the saga",
			opts: []Option{WithMaxConcurrency(1)},
		},
		{
			name: "[Success] When: the limit is 3 ; Should: build the saga",
			opts: []Option{WithMaxConcurrency(3)},
		},
		{
			name: "[Success] When: the option repeats with 5 then 1 ; Should: build the saga",
			opts: []Option{WithMaxConcurrency(5), WithMaxConcurrency(1)},
		},
		{
			name: "[Fail] When: the limit is 0 ; Should: refuse it",
			opts: []Option{WithMaxConcurrency(0)}, wantErr: ErrInvalidStep, wantContains: []string{belowOne},
		},
		{
			name: "[Fail] When: the limit is -1 ; Should: refuse it",
			opts: []Option{WithMaxConcurrency(-1)}, wantErr: ErrInvalidStep, wantContains: []string{belowOne},
		},
		{
			name: "[Fail] When: the option repeats with 2 then 0 ; Should: refuse the 0",
			opts: []Option{WithMaxConcurrency(2), WithMaxConcurrency(0)}, wantErr: ErrInvalidStep,
			wantContains: []string{belowOne},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, err := New[tripState](tripName, once("a", okAction), tt.opts...)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantErr == nil, s != nil)

			for _, part := range tt.wantContains {
				assert.ErrorContains(t, err, part)
			}
		})
	}
}

func middlewaresOf(rec *recorder, names []string) []Middleware {
	mws := make([]Middleware, 0, len(names))

	for _, n := range names {
		mws = append(mws, phased(rec, n))
	}

	return mws
}

const (
	outerMW   = "outer"
	closeOut  = "<outer"
	closeMW   = "<mw"
	mwExecute = "mw>pay:execute"
)

func phased(r *recorder, name string) MiddlewareFunc {
	return func(ctx context.Context, info CallInfo, call Call) error {
		r.add(name + ">" + info.Step + ":" + string(info.Phase))

		err := call(ctx)

		r.add("<" + name)

		return err
	}
}

func overwrite(given [][]Middleware) {
	for _, mws := range given {
		for i := range mws {
			mws[i] = okMiddleware()
		}
	}
}

func Test_checkSaga(t *testing.T) {
	t.Parallel()

	queue := NewMemoryEventQueue(WithQueueSize(1))

	t.Cleanup(func() { assert.NoError(t, queue.Close(context.Background())) })

	tests := []struct {
		name      string
		opts      []Option
		wantRules []string
	}{
		{
			name: "[Fail] When: WithEventQueue is nil ; Should: report it",
			opts: []Option{WithEventQueue(nil)}, wantRules: []string{"WithEventQueue queue is nil"},
		},
		{
			name: "[Fail] When: WithEventQueue is given twice ; Should: report it",
			opts: twice(WithEventQueue(queue)), wantRules: []string{"WithEventQueue given more than once"},
		},
		{
			name:      "[Fail] When: the second WithObserver holds a nil entry ; Should: report it",
			opts:      []Option{WithObserver(&eventLog{}), WithObserver(nil)},
			wantRules: []string{"nil Observer in WithObserver"},
		},
		{
			name: "[Success] When: WithObserver is given twice with a queue ; Should: report nothing",
			opts: []Option{WithObserver(&eventLog{}), WithObserver(&eventLog{}), WithEventQueue(queue)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := &definition{given: map[string]int{}}
			for _, opt := range tt.opts {
				opt(d)
			}

			errs := checkSaga(tripName, d, 0)
			require.Len(t, errs, len(tt.wantRules))

			for i, rule := range tt.wantRules {
				require.ErrorIs(t, errs[i], ErrInvalidStep)
				assert.ErrorContains(t, errs[i], rule)
			}
		})
	}
}

func observerGroups(calls, perCall int) ([]Option, []*eventLog) {
	opts := make([]Option, 0, calls+2)
	logs := make([]*eventLog, 0, calls*perCall)

	for range calls {
		group := make([]Observer, 0, perCall)

		for range perCall {
			log := &eventLog{}
			logs = append(logs, log)
			group = append(group, log)
		}

		opts = append(opts, WithObserver(group...))
	}

	return opts, logs
}

func Test_WithObserver(t *testing.T) {
	t.Parallel()

	plainKinds := []EventKind{EventSagaStarted, EventStepSucceeded}

	tests := []struct {
		name              string
		steps             []Flow
		calls             int
		perCall           int
		appendErrs        map[int]error
		wantRunErr        error
		wantFailedAppends int
		wantSecretKinds   []EventKind
	}{
		{
			name:  "[Success] When: one observer ; Should: see every recorded event in order, secrets left out",
			steps: plainLedger(), calls: 1, perCall: 1, wantSecretKinds: plainKinds,
		},
		{
			name:  "[Success] When: two WithObserver calls ; Should: give both observers every recorded event",
			steps: plainLedger(), calls: 2, perCall: 1, wantSecretKinds: plainKinds,
		},
		{
			name:  "[Success] When: one call holds two observers ; Should: give both every recorded event",
			steps: plainLedger(), calls: 1, perCall: 2, wantSecretKinds: plainKinds,
		},
		{
			name:  "[Fail] When: an append fails ; Should: not deliver the event that the journal refused",
			steps: plainLedger(), calls: 1, perCall: 1, appendErrs: map[int]error{3: errJournalDown},
			wantRunErr: ErrJournal, wantFailedAppends: 1, wantSecretKinds: []EventKind{EventSagaStarted},
		},
		{
			name:  "[Fail] When: a compensation replaces a secret field ; Should: leave its value out of the event",
			steps: refundedLedger(), calls: 1, perCall: 1, wantRunErr: ErrCompensated,
			wantSecretKinds: []EventKind{EventSagaStarted, EventStepSucceeded, EventCompensationSucceeded},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				q := NewMemoryEventQueue()
				journal := newScriptJournal(tt.appendErrs)
				opts, logs := observerGroups(tt.calls, tt.perCall)
				execution := newID()

				s := ledgerOf(t, ledgerName, tt.steps, append(opts, WithJournal(journal), WithEventQueue(q))...)

				_, runErr := runTimed(t, s, execution)
				require.ErrorIs(t, runErr, tt.wantRunErr)
				require.NoError(t, q.Close(t.Context()))

				want := journalEvents(t, journal, execution)

				assert.Len(t, journal.ctxs, len(want)+tt.wantFailedAppends)

				for _, log := range logs {
					assert.Equal(t, want, log.seen())
					assert.Equal(t, tt.wantSecretKinds, secretKinds(t, log.seen()))
				}
			})
		})
	}
}

func secretKinds(tb testing.TB, events []Event) []EventKind {
	tb.Helper()

	var kinds []EventKind

	for i := range events {
		for _, v := range events[i].Values {
			if v.Field == "Card" {
				kinds = append(kinds, events[i].Kind)

				assert.Empty(tb, v.Value)
			}
		}
	}

	return kinds
}

type rawSubscriber string

const (
	rawNone rawSubscriber = "none"
	rawFree rawSubscriber = "free"
	rawHeld rawSubscriber = "held"
)

type queueRow struct {
	name      string
	size      int
	names     []string
	observed  bool
	raw       rawSubscriber
	wantDrops int
}

func (r *queueRow) observerWant(events []Event) []Event {
	if !r.observed {
		return nil
	}

	return events
}

func (r *queueRow) rawWant(events []Event) []Event {
	if r.raw == rawNone {
		return nil
	}

	return events
}

type sharedQueue struct {
	queue   *MemoryEventQueue
	raw     *eventLog
	rawWant []Event
}

func newSharedQueue(tb testing.TB, row *queueRow) *sharedQueue {
	tb.Helper()

	shared := &sharedQueue{queue: NewMemoryEventQueue(WithQueueSize(row.size)), raw: &eventLog{}}

	if row.raw == rawFree {
		shared.raw = &eventLog{delay: time.Second}
	}

	if row.raw == rawHeld {
		shared.raw = heldLog()
	}

	if row.raw != rawNone {
		shared.queue.Subscribe(shared.raw)
	}

	if row.raw == rawHeld {
		primer := Event{Saga: "primer", Seq: 1}
		require.NoError(tb, shared.queue.Enqueue(tb.Context(), &primer))
		synctest.Wait()

		shared.rawWant = append(shared.rawWant, primer)
	}

	return shared
}

type sharedRun struct {
	journal *MemoryJournal
	log     *eventLog
}

func (q *sharedQueue) run(tb testing.TB, row *queueRow, name, execution string) sharedRun {
	tb.Helper()

	r := sharedRun{journal: NewMemoryJournal(), log: &eventLog{delay: time.Second}}
	opts := []Option{WithJournal(r.journal), WithEventQueue(q.queue)}

	if row.observed {
		opts = append(opts, WithObserver(r.log))
	}

	elapsed, err := runTimed(tb, namedLedger(tb, name, opts...), execution)
	require.NoError(tb, err)
	assert.Zero(tb, elapsed)

	return r
}

func Test_WithEventQueue(t *testing.T) {
	t.Parallel()

	tests := []queueRow{
		{
			name:  "[Success] When: two sagas of different names share a queue ; Should: give each observer its saga",
			names: []string{ledgerName, "audit"}, observed: true, raw: rawNone,
		},
		{
			name: "[Fail] When: a queue of size 1 is blocked ; Should: drop events, log each drop and return at once",
			size: 1, names: []string{ledgerName}, observed: true, raw: rawHeld, wantDrops: 5,
		},
		{
			name:  "[Success] When: a saga has a queue and no observer ; Should: publish every event to the queue",
			names: []string{ledgerName}, raw: rawFree,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				shared := newSharedQueue(t, &tt)
				execution := newID()

				runs := make([]sharedRun, 0, len(tt.names))
				for _, name := range tt.names {
					runs = append(runs, shared.run(t, &tt, name, execution))
				}

				shared.raw.release()
				require.NoError(t, shared.queue.Close(t.Context()))

				var dropped []Event

				for _, r := range runs {
					want := journalEvents(t, r.journal, execution)
					kept := len(want) - tt.wantDrops
					dropped = append(dropped, want[kept:]...)
					shared.rawWant = append(shared.rawWant, want[:kept]...)

					assert.Equal(t, tt.observerWant(want[:kept]), r.log.seen())
				}

				assert.Equal(t, tt.rawWant(shared.rawWant), shared.raw.seen())
				assertDropLogs(t, defaultLog(t).records(t, execution, slog.LevelWarn.String()), dropped)
			})
		})
	}
}

func assertDropLogs(tb testing.TB, logged []map[string]any, dropped []Event) {
	tb.Helper()

	require.Len(tb, logged, len(dropped))

	for i, rec := range logged {
		assert.Equal(tb, "sagas: event not observed", rec["msg"])
		assert.Equal(tb, dropped[i].Saga, rec["saga"])
		assert.InDelta(tb, float64(dropped[i].Seq), rec["seq"], 0)
		assert.Equal(tb, errQueueFull.Error(), rec["error"])
	}
}

func middlewareCalls(rec *recorder, calls [][]string, extra []Middleware) [][]Middleware {
	given := make([][]Middleware, 0, len(calls))

	for _, names := range calls {
		given = append(given, middlewaresOf(rec, names))
	}

	last := len(given) - 1
	given[last] = append(given[last], extra...)

	return given
}

func Test_WithMiddleware(t *testing.T) {
	t.Parallel()

	both := []string{
		"outer>a:execute", "inner>a:execute", "<inner", closeOut,
		"outer>b:execute", "inner>b:execute", "<inner", closeOut,
	}

	tests := []struct {
		name           string
		calls          [][]string
		extra          []Middleware
		changeAfterNew bool
		pivot          bool
		wantTrace      []string
		wantErr        error
	}{
		{
			name:  "[Success] When: the second step is the pivot ; Should: give the middleware the phase pivot for it",
			calls: [][]string{{outerMW}}, pivot: true,
			wantTrace: []string{"outer>a:execute", closeOut, "outer>b:pivot", closeOut},
		},
		{
			name:  "[Success] When: two middlewares are given in one call ; Should: wrap each step call in order",
			calls: [][]string{{outerMW, "inner"}}, wantTrace: both,
		},
		{
			name:  "[Success] When: the caller changes its slice after New ; Should: run the original ones",
			calls: [][]string{{outerMW, "inner"}}, changeAfterNew: true, wantTrace: both,
		},
		{
			name:  "[Success] When: two calls give a and then b and c ; Should: run a, b and c with a outermost",
			calls: [][]string{{"a"}, {"b", "c"}},
			wantTrace: []string{
				"a>a:execute", "b>a:execute", "c>a:execute", "<c", "<b", "<a",
				"a>b:execute", "b>b:execute", "c>b:execute", "<c", "<b", "<a",
			},
		},
		{
			name:  "[Fail] When: an entry is nil ; Should: reject it",
			calls: [][]string{{}}, extra: []Middleware{nil}, wantErr: ErrInvalidStep,
		},
		{
			name:  "[Fail] When: an entry is a nil MiddlewareFunc ; Should: reject it",
			calls: [][]string{{}}, extra: []Middleware{MiddlewareFunc(nil)}, wantErr: ErrInvalidStep,
		},
		{
			name:  "[Fail] When: an entry is a nil pointer middleware ; Should: reject it",
			calls: [][]string{{}}, extra: []Middleware{(*tagMiddleware)(nil)}, wantErr: ErrInvalidStep,
		},
		{
			name:  "[Fail] When: the second call holds a nil entry ; Should: reject it",
			calls: [][]string{{outerMW}, {}}, extra: []Middleware{nil}, wantErr: ErrInvalidStep,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := &recorder{}

			given := middlewareCalls(rec, tt.calls, tt.extra)

			opts := make([]Option, 0, len(given))
			for _, mws := range given {
				opts = append(opts, WithMiddleware(mws...))
			}

			var second Flow = act("b", okAction)
			if tt.pivot {
				second = paying("b", okAction)
			}

			s, err := New[tripState](tripName, Sequence(act("a", okAction), second), opts...)
			require.ErrorIs(t, err, tt.wantErr)

			if tt.changeAfterNew {
				overwrite(given)
			}

			if s != nil {
				runErr := s.Run(t.Context(), &tripState{})
				require.NoError(t, runErr)
			}

			assert.Equal(t, tt.wantTrace, rec.snapshot())
		})
	}
}

func Test_stepNode_buildCalls(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		pivot            bool
		undo             bool
		wrap             bool
		wantCompensation bool
		wantTrace        []string
	}{
		{
			name:      "[Success] When: a step without a compensation ; Should: run it as execute, no compensation",
			wantTrace: []string{mwExecute, "do", closeMW},
		},
		{
			name:      "[Success] When: a pivot step ; Should: run the action as pivot and build no compensation",
			pivot:     true,
			wantTrace: []string{"mw>pay:pivot", "do", closeMW},
		},
		{
			name:             "[Success] When: a step with a compensation ; Should: wrap it as compensate",
			undo:             true,
			wantCompensation: true,
			wantTrace:        []string{mwExecute, "do", closeMW, "mw>pay:compensate", "undo", closeMW},
		},
		{
			name:      "[Success] When: a step has its own Wrap ; Should: run it inside the saga middleware",
			wrap:      true,
			wantTrace: []string{mwExecute, "own>pay:execute", "do", "<own", closeMW},
		},
		{
			name:             "[Success] When: a step with a compensation has its own Wrap ; Should: wrap both calls",
			undo:             true,
			wrap:             true,
			wantCompensation: true,
			wantTrace: []string{
				mwExecute, "own>pay:execute", "do", "<own", closeMW,
				"mw>pay:compensate", "own>pay:compensate", "undo", "<own", closeMW,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := &recorder{}
			methods := &stepMethods[tripState]{call: func(context.Context, *tripState) (encodedOutput, error) {
				rec.add("do")

				return encodedOutput{}, nil
			}}

			if tt.undo {
				methods.compensate = func(context.Context, *tripState) (encodedOutput, error) {
					rec.add("undo")

					return encodedOutput{}, nil
				}
			}

			if tt.wrap {
				methods.wrap = phased(rec, "own")
			}

			report := &StepReport{Name: payStep, Pivot: tt.pivot, RetryPolicy: NoRetry()}

			n := stepNode[tripState]{zone: ZoneCompensable}

			n.buildCalls(tripName, report, methods, []Middleware{phased(rec, "mw")})

			require.Equal(t, outcomeSuccess, callOnce(t, n.action).kind)
			require.Equal(t, tt.wantCompensation, n.compensation != nil)

			if n.compensation != nil {
				require.Equal(t, outcomeSuccess, callOnce(t, n.compensation).kind)
			}

			assert.Equal(t, tt.wantTrace, rec.snapshot())
		})
	}
}

func Test_checkRepeats(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		given      map[string]int
		nilOptions int
		want       []string
	}{
		{
			name:  "[Success] When: each option is given once ; Should: find nothing",
			given: map[string]int{"WithJournal": 1, "WithSecretStore": 1},
			want:  nil,
		},
		{
			name:       "[Fail] When: an option is nil ; Should: report a nil Option",
			given:      map[string]int{},
			nilOptions: 2,
			want:       []string{nilOptionText},
		},
		{
			name:  "[Fail] When: two options repeat ; Should: report each one in name order",
			given: map[string]int{"WithRecoveryTimeout": 2, "WithJournal": 3, "WithSecretStore": 1},
			want:  []string{"WithJournal given more than once", "WithRecoveryTimeout given more than once"},
		},
		{
			name:       "[Fail] When: an option is nil and another repeats ; Should: report the nil Option first",
			given:      map[string]int{"WithJournal": 2},
			nilOptions: 1,
			want:       []string{nilOptionText, "WithJournal given more than once"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, checkRepeats(tt.given, tt.nilOptions))
		})
	}
}

func Test_isNilValue(t *testing.T) {
	t.Parallel()

	var (
		nilPointer *int
		nilMap     map[string]int
		nilSlice   []int
		nilFunc    func()
		nilChan    chan int
		number     = 1
	)

	tests := []struct {
		name  string
		value any
		want  bool
	}{
		{name: "[Success] When: the value is an untyped nil ; Should: report nil", value: nil, want: true},
		{name: "[Success] When: the value is a nil pointer ; Should: report nil", value: nilPointer, want: true},
		{name: "[Success] When: the value is a nil map ; Should: report nil", value: nilMap, want: true},
		{name: "[Success] When: the value is a nil slice ; Should: report nil", value: nilSlice, want: true},
		{name: "[Success] When: the value is a nil func ; Should: report nil", value: nilFunc, want: true},
		{name: "[Success] When: the value is a nil chan ; Should: report nil", value: nilChan, want: true},
		{name: "[Success] When: the value is a set pointer ; Should: report not nil", value: &number},
		{name: "[Success] When: the value is a set map ; Should: report not nil", value: map[string]int{}},
		{name: "[Success] When: the value is a set slice ; Should: report not nil", value: []int{}},
		{name: "[Success] When: the value is a set func ; Should: report not nil", value: func() {}},
		{name: "[Success] When: the value is a set chan ; Should: report not nil", value: make(chan int)},
		{name: "[Success] When: the value is an int ; Should: report not nil", value: number},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, isNilValue(tt.value))
		})
	}
}

type fuzzGraph struct {
	deps  [][]int
	pivot []bool
	comp  []bool
}

func decodeFuzzGraph(b []byte) fuzzGraph {
	at := func(i int) byte {
		if i < len(b) {
			return b[i]
		}

		return 0
	}

	n := 1 + int(at(0))%6
	g := fuzzGraph{deps: make([][]int, n), pivot: make([]bool, n), comp: make([]bool, n)}

	for i := range n {
		for j := range n {
			if at(1+i)>>j&1 == 1 {
				g.deps[i] = append(g.deps[i], j)
			}
		}

		g.pivot[i] = at(1+n+i)&1 == 1
		g.comp[i] = at(1+n+i)&2 == 2
	}

	return g
}

func (g fuzzGraph) items() []Flow {
	steps := make([]Flow, len(g.deps))

	for i := range g.deps {
		name := fmt.Sprintf("s%d", i)

		switch {
		case g.pivot[i] && g.comp[i]:
			steps[i] = &pivotUndoStep{Name: name, do: okAction, undo: okAction}
		case g.pivot[i]:
			steps[i] = paying(name, okAction)
		case g.comp[i]:
			steps[i] = undoing(name, okAction, okAction)
		default:
			steps[i] = act(name, okAction)
		}
	}

	items := slices.Clone(steps)

	for i, deps := range g.deps {
		for _, j := range deps {
			items = append(items, Sequence(steps[j], steps[i]))
		}
	}

	return items
}

func (g fuzzGraph) reaches(from, to int) bool {
	seen := make([]bool, len(g.deps))

	var walk func(int) bool

	walk = func(at int) bool {
		for _, next := range g.deps[at] {
			if next == to {
				return true
			}

			if !seen[next] {
				seen[next] = true

				if walk(next) {
					return true
				}
			}
		}

		return false
	}

	return walk(from)
}

func (g fuzzGraph) cyclic() bool {
	for i := range g.deps {
		if g.reaches(i, i) {
			return true
		}
	}

	return false
}

func (g fuzzGraph) pivotBroken() bool {
	var pivots []int

	for i, isPivot := range g.pivot {
		if isPivot {
			pivots = append(pivots, i)
		}
	}

	switch {
	case len(pivots) > 1:
		return true
	case len(pivots) == 0:
		return false
	case g.comp[pivots[0]]:
		return true
	case g.cyclic():
		return false
	}

	return g.reachBroken(pivots[0])
}

func (g fuzzGraph) reachBroken(p int) bool {
	for i := range g.deps {
		ancestor, descendant := g.reaches(p, i), g.reaches(i, p)

		if i != p && !ancestor && !descendant {
			return true
		}

		if descendant && g.comp[i] {
			return true
		}
	}

	return false
}

func FuzzNew(f *testing.F) {
	f.Add([]byte{4, 0, 0, 0, 7, 8, 2, 2, 2, 1, 0})
	f.Add([]byte{1, 2, 1, 0, 0})
	f.Add([]byte{1, 0, 0, 1, 0})
	f.Add([]byte{1, 0, 1, 1, 2})

	f.Fuzz(func(t *testing.T, b []byte) {
		g := decodeFuzzGraph(b)

		_, err := New[tripState](tripName, Parallel(g.items()...))

		cyclic := g.cyclic()
		assert.Equal(t, cyclic || g.pivotBroken(), err != nil, "error: %v", err)

		if cyclic {
			require.ErrorIs(t, err, ErrCycle)
		}
	})
}
