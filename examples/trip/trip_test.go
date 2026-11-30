package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"syscall"
	"testing"

	"github.com/rilder-almeida/sagas"
	"github.com/rilder-almeida/sagas/sagastest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	lisbon      = "Lisbon"
	anaAddress  = "ana@example.com"
	flightStep  = "flight"
	hotelStep   = "hotel"
	compensated = "trip-42: compensated, pending: []\n"
)

// --8<-- [start:err-hotel-down]

var errHotelDown = errors.New("hotel service down")

// --8<-- [end:err-hotel-down]

var (
	errLeftBehind    = errors.New("bookings left behind")
	errNoLateAction  = errors.New("no late action for step")
	errNoEarlyCancel = errors.New("no early cancel for step")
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
			wantOutput: "trip-42: completed\ntrip-43: compensated, pending: []\n",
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

func checkBookings(svc *services, got *trip) error {
	want := 0
	if got.ChargeID != "" {
		want = 1
	}

	held, taken := svc.airline.Held(), svc.hotels.Taken()
	if held != want || taken != want {
		return fmt.Errorf("%w: flights held %d, rooms taken %d, want %d of each", errLeftBehind, held, taken, want)
	}

	return nil
}

func bookLate(ctx context.Context, svc *services, t *trip, step, key string) error {
	switch step {
	case "flight":
		_, err := svc.airline.Book(ctx, key, t.Route)

		return err
	case "hotel":
		_, err := svc.hotels.Book(ctx, key, t.City, t.Nights)

		return err
	default:
		return fmt.Errorf("%w: %q", errNoLateAction, step)
	}
}

func cancelEarly(ctx context.Context, svc *services, step, key string) error {
	switch step {
	case flightStep:
		return svc.airline.Cancel(ctx, key)
	case hotelStep:
		return svc.hotels.Cancel(ctx, key)
	default:
		return fmt.Errorf("%w: %q", errNoEarlyCancel, step)
	}
}

type tripServices struct {
	svc *services
}

func newTripServices(t *testing.T) *tripServices {
	t.Helper()

	return &tripServices{svc: newServices()}
}

func (s *tripServices) Flow() *sagas.Group { return sagas.Sequence(s.svc.flow) }

func (s *tripServices) Check(_ context.Context, final *trip) error {
	return checkBookings(s.svc, final)
}

func (s *tripServices) ExecuteLate(ctx context.Context, state *trip, step, key string) error {
	return bookLate(ctx, s.svc, state, step, key)
}

func Test_newServices(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		prove func(*testing.T, string, trip, func(*testing.T) *tripServices)
	}{
		{
			name:  "[Success] When: TestCompensations runs on the trip ; Should: pass three cases per compensation",
			prove: sagastest.TestCompensations[trip, *tripServices],
		},
		{
			name:  "[Success] When: TestPivot runs on the trip ; Should: charge once and repeat the email safely",
			prove: sagastest.TestPivot[trip, *tripServices],
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.prove(t, "trip", newTrips()[0], newTripServices)
		})
	}
}

func Test_newServices_refusals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		city       string
		amount     int
		address    string
		canceled   string
		step       string
		wantReport string
	}{
		{
			name:       "[Success] When: every service accepts the trip ; Should: complete after one charge attempt",
			city:       lisbon,
			amount:     lisbonAmount,
			address:    anaAddress,
			step:       "charge",
			wantReport: "trip-42: completed\n",
		},
		{
			name:       "[Fail] When: the city has no rooms ; Should: compensate after one hotel attempt",
			city:       "Porto",
			amount:     lisbonAmount,
			address:    anaAddress,
			step:       hotelStep,
			wantReport: compensated,
		},
		{
			name:       "[Fail] When: the charge is over the card limit ; Should: compensate after one charge attempt",
			city:       lisbon,
			amount:     cardLimit + 1,
			address:    anaAddress,
			step:       "charge",
			wantReport: compensated,
		},
		{
			name:       "[Fail] When: the address is empty ; Should: end incomplete after one email attempt",
			city:       lisbon,
			amount:     lisbonAmount,
			address:    "",
			step:       "email",
			wantReport: "trip-42: incomplete, pending: [email]\n",
		},
		{
			name:       "[Fail] When: the flight key is already canceled ; Should: compensate after one flight attempt",
			city:       lisbon,
			amount:     lisbonAmount,
			address:    anaAddress,
			canceled:   flightStep,
			step:       flightStep,
			wantReport: compensated,
		},
		{
			name:       "[Fail] When: the hotel key is already canceled ; Should: compensate after one hotel attempt",
			city:       lisbon,
			amount:     lisbonAmount,
			address:    anaAddress,
			canceled:   hotelStep,
			step:       hotelStep,
			wantReport: compensated,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := sagastest.NewRecorder()
			svc := newServices()

			saga, err := sagas.New[trip]("trip", svc.flow, sagas.WithMiddleware(rec))
			require.NoError(t, err)

			state := newTrips()[0]
			state.City, state.Amount, state.Email = tt.city, tt.amount, tt.address

			if tt.canceled != "" {
				key := sagas.CallInfo{Saga: "trip", Execution: state.ID, Step: tt.canceled}.IdempotencyKey()
				require.ErrorIs(t, cancelEarly(t.Context(), svc, tt.canceled, key), errNotFound)
			}

			var out bytes.Buffer

			require.NoError(t, report(&out, state.ID, saga.Run(t.Context(), &state)))
			assert.Equal(t, tt.wantReport, out.String())

			attempts := 0

			for _, attempt := range rec.Attempts() {
				if attempt.Step == tt.step && attempt.Phase != sagas.PhaseCompensate {
					attempts++
				}
			}

			assert.Equal(t, 1, attempts)
		})
	}
}

// --8<-- [start:try-trip]

func tryTrip(w io.Writer, faults ...sagas.Middleware) error {
	rec := sagastest.NewRecorder()
	mw := append([]sagas.Middleware{rec}, faults...)
	svc := newServices()

	saga, err := sagas.New[trip]("trip", svc.flow, sagas.WithMiddleware(mw...))
	if err != nil {
		return err
	}

	state := newTrips()[0]
	if reportErr := report(w, state.ID, saga.Run(context.Background(), &state)); reportErr != nil {
		return reportErr
	}

	for _, attempt := range rec.Attempts() {
		if _, err = fmt.Fprintln(w, attempt.Step, attempt.Phase, attempt.Attempt, attempt.Err); err != nil {
			return err
		}
	}

	_, err = fmt.Fprintln(w, "flights held:", svc.airline.Held())

	return err
}

// --8<-- [end:try-trip]

// --8<-- [start:example-clean]

func Example_clean() {
	if err := tryTrip(os.Stdout); err != nil {
		panic(err)
	}

	// Output:
	// trip-42: completed
	// flight execute 1 <nil>
	// hotel execute 1 <nil>
	// charge pivot 1 <nil>
	// email execute 1 <nil>
	// flights held: 1
}

// --8<-- [end:example-clean]

// --8<-- [start:example-hotel-down]

func Example_hotelDown() {
	hotelDown := sagastest.Fail("hotel", errHotelDown, sagastest.OnPhase(sagas.PhaseExecute))
	if err := tryTrip(os.Stdout, hotelDown); err != nil {
		panic(err)
	}

	// Output:
	// trip-42: compensated, pending: []
	// flight execute 1 <nil>
	// hotel execute 1 hotel service down
	// hotel execute 2 hotel service down
	// hotel execute 3 hotel service down
	// hotel compensate 1 <nil>
	// flight compensate 1 <nil>
	// flights held: 0
}

// --8<-- [end:example-hotel-down]

// --8<-- [start:example-lost-reply]

func Example_lostReply() {
	if err := tryTrip(os.Stdout, sagastest.Unknown("flight", sagastest.OnAttempts(1))); err != nil {
		panic(err)
	}

	// Output:
	// trip-42: completed
	// flight execute 1 context deadline exceeded
	// flight execute 2 <nil>
	// hotel execute 1 <nil>
	// charge pivot 1 <nil>
	// email execute 1 <nil>
	// flights held: 1
}

// --8<-- [end:example-lost-reply]

// --8<-- [start:example-crash]

func Example_crash() {
	if err := tryTrip(os.Stdout, sagastest.Panic("email")); err != nil {
		panic(err)
	}

	// Output:
	// trip-42: incomplete, pending: [email]
	// flight execute 1 <nil>
	// hotel execute 1 <nil>
	// charge pivot 1 <nil>
	// email execute 1 sagas: panic: sagastest: injected panic in step "email"
	// flights held: 1
}

// --8<-- [end:example-crash]

func Test_report(t *testing.T) {
	t.Parallel()

	saga, err := sagas.New[trip]("trip", newServices().flow)
	require.NoError(t, err)

	porto := newTrips()[1]
	noRoomsErr := saga.Run(t.Context(), &porto)
	nilStateErr := saga.Run(t.Context(), nil)

	var failed *sagas.RunError

	require.ErrorAs(t, noRoomsErr, &failed, "the no-rooms fixture must be a *sagas.RunError")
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
			wantOutput: "trip-9: completed\n",
			wantSame:   true,
		},
		{
			name:       "[Success] When: the hotel has no room ; Should: print the kind and the pending steps",
			newWriter:  bufferWriter,
			runErr:     noRoomsErr,
			wantOutput: "trip-9: compensated, pending: []\n",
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
			runErr:         noRoomsErr,
			wantErrIs:      syscall.EBADF,
			wantErrPattern: writeFailure,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out := tt.newWriter(t)

			reportErr := report(out.writer, "trip-9", tt.runErr)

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

func Test_flight_Compensate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		newContext func(t *testing.T) context.Context
		book       bool
		wantHeld   int
		wantErr    error
	}{
		{
			name:       "[Success] When: the key is booked ; Should: cancel the booking",
			newContext: liveContext,
			book:       true,
		},
		{
			name:       "[Success] When: the key was never booked ; Should: treat the missing booking as undone",
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: the context is canceled ; Should: hand back its error and keep the booking",
			newContext: canceledContext,
			book:       true,
			wantHeld:   1,
			wantErr:    context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.newContext(t)
			service := newAirline()
			step := &flight{airline: service}

			if tt.book {
				_, err := service.Book(t.Context(), sagas.IdempotencyKey(ctx), "GRU-LIS")
				require.NoError(t, err)
			}

			err := step.Compensate(ctx, trip{})

			requireExactError(t, tt.wantErr, err)
			assert.Equal(t, tt.wantHeld, service.Held())
		})
	}
}

func Test_hotel_Compensate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		newContext func(t *testing.T) context.Context
		book       bool
		wantHeld   int
		wantErr    error
	}{
		{
			name:       "[Success] When: the key is booked ; Should: cancel the booking",
			newContext: liveContext,
			book:       true,
		},
		{
			name:       "[Success] When: the key was never booked ; Should: treat the missing booking as undone",
			newContext: liveContext,
		},
		{
			name:       "[Fail] When: the context is canceled ; Should: hand back its error and keep the booking",
			newContext: canceledContext,
			book:       true,
			wantHeld:   1,
			wantErr:    context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tt.newContext(t)
			service := newHotels(map[string]int{lisbon: 1})
			step := &hotel{hotels: service}

			if tt.book {
				_, err := service.Book(t.Context(), sagas.IdempotencyKey(ctx), lisbon, 1)
				require.NoError(t, err)
			}

			err := step.Compensate(ctx, trip{})

			requireExactError(t, tt.wantErr, err)
			assert.Equal(t, tt.wantHeld, service.Taken())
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

func requireExactError(t *testing.T, want, got error) {
	t.Helper()

	if want == nil {
		require.NoError(t, got)

		return
	}

	require.ErrorIs(t, got, want)
	require.Regexp(t, exactly(want.Error()), got.Error())
}
