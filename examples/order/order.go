package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/rilder-almeida/sagas"
)

const (
	exitFailure      = 1
	exitWriteFailure = 2
)

// --8<-- [start:store]

type store struct {
	mu     sync.Mutex
	prefix string
	byKey  map[string]string
	issued int
}

func newStore(prefix string) *store {
	return &store{prefix: prefix, byKey: map[string]string{}}
}

func (s *store) put(ctx context.Context, key string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if id, ok := s.byKey[key]; ok {
		return id, nil
	}

	s.issued++
	id := fmt.Sprintf("%s-%d", s.prefix, s.issued)
	s.byKey[key] = id

	return id, nil
}

func (s *store) removeIfPresent(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.byKey, key)

	return nil
}

// --8<-- [end:store]

// --8<-- [start:state]

type (
	risk          string
	reservationID string
	chargeID      string
	shipmentID    string
)

type order struct {
	ID            string `sagas:"id"`
	Item          string
	Amount        int
	Risk          risk
	ReservationID reservationID
	ChargeID      chargeID
	ShipmentID    shipmentID
}

// --8<-- [end:state]

// --8<-- [start:parallel]

type reserve struct {
	sagas.Step[order, reservationID]

	warehouse *store
}

func (r *reserve) Execute(ctx context.Context, _ order) (reservationID, error) {
	id, err := r.warehouse.put(ctx, sagas.IdempotencyKey(ctx))

	return reservationID(id), err
}

func (r *reserve) Compensate(ctx context.Context, _ order) error {
	return r.warehouse.removeIfPresent(ctx, sagas.IdempotencyKey(ctx))
}

const fraudLimit = 1000

var errFlagged = errors.New("order flagged as fraud")

type fraudCheck struct{ sagas.Step[order, risk] }

func (*fraudCheck) Execute(_ context.Context, o order) (risk, error) {
	if o.Amount > fraudLimit {
		return "", sagas.Permanent(errFlagged)
	}

	return "low", nil
}

// --8<-- [end:parallel]

// --8<-- [start:steps]

type charge struct {
	sagas.Pivot[order, chargeID]

	payments *store
}

func (c *charge) Execute(ctx context.Context, _ order) (chargeID, error) {
	id, err := c.payments.put(ctx, sagas.IdempotencyKey(ctx))

	return chargeID(id), err
}

type ship struct {
	sagas.Step[order, shipmentID]

	carrier *store
}

func (s *ship) Execute(ctx context.Context, _ order) (shipmentID, error) {
	id, err := s.carrier.put(ctx, sagas.IdempotencyKey(ctx))

	return shipmentID(id), err
}

// --8<-- [end:steps]

// --8<-- [start:saga]

type services struct {
	warehouse *store
	payments  *store
	carrier   *store
}

func newServices() *services {
	return &services{
		warehouse: newStore("SKU"),
		payments:  newStore("PAY"),
		carrier:   newStore("SHP"),
	}
}

func newSaga(s *services, opts ...sagas.Option) (*sagas.Saga[order], error) {
	return sagas.New[order]("order", sagas.Sequence(
		sagas.Parallel(&reserve{warehouse: s.warehouse}, &fraudCheck{}),
		&charge{payments: s.payments},
		&ship{carrier: s.carrier},
	), opts...)
}

// --8<-- [end:saga]

// --8<-- [start:attempt-log]

type attemptLog struct {
	mu    sync.Mutex
	calls []string
}

func (l *attemptLog) Wrap(ctx context.Context, info sagas.CallInfo, call sagas.Call) error {
	l.mu.Lock()
	l.calls = append(l.calls, info.Step+" "+string(info.Phase))
	l.mu.Unlock()

	return call(ctx)
}

// --8<-- [end:attempt-log]

// --8<-- [start:run]

const (
	smallAmount = 80
	hugeAmount  = 5000
)

func run(w io.Writer) error {
	orders := []struct {
		order   order
		limited bool
	}{
		{order: order{ID: "ord-1", Item: "lamp", Amount: smallAmount}},
		{order: order{ID: "ord-2", Item: "lamp", Amount: hugeAmount}, limited: true},
		{order: order{ID: "ord-3", Item: "lamp", Amount: smallAmount}, limited: true},
	}

	for i := range orders {
		var (
			opts []sagas.Option
			log  *attemptLog
		)

		if orders[i].limited {
			log = &attemptLog{}
			opts = []sagas.Option{sagas.WithMaxConcurrency(1), sagas.WithMiddleware(log)}
		}

		saga, err := newSaga(newServices(), opts...)
		if err != nil {
			return err
		}

		runErr := saga.Run(context.Background(), &orders[i].order)

		if reportErr := report(w, &orders[i].order, runErr); reportErr != nil {
			return reportErr
		}

		if log == nil {
			continue
		}

		_, err = fmt.Fprintf(w, "%s attempts: %s\n", orders[i].order.ID, strings.Join(log.calls, ", "))
		if err != nil {
			return err
		}
	}

	return nil
}

// --8<-- [end:run]

// --8<-- [start:report]

func report(w io.Writer, o *order, runErr error) error {
	var failed *sagas.RunError

	if runErr == nil {
		_, err := fmt.Fprintf(w, "%s: completed\n", o.ID)

		return err
	}

	if !errors.As(runErr, &failed) {
		return runErr
	}

	step := failed.StepOf(sagas.ErrFailed)
	if step == nil {
		return runErr
	}

	_, err := fmt.Fprintf(w, "%s: %s, pending: %v, compensated: %v, failed: %s\n",
		o.ID, failed.Kind.Name(), failed.Pending, failed.Compensated, step.Step)

	return err
}

// --8<-- [end:report]

func execute(stdout, stderr io.Writer) int {
	err := run(stdout)
	if err == nil {
		return 0
	}

	if _, writeErr := fmt.Fprintln(stderr, err); writeErr != nil {
		return exitWriteFailure
	}

	return exitFailure
}
