package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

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
	stockID   string
	invoiceID string
	packID    string
)

type order struct {
	ID        string `sagas:"id"`
	Fault     string
	StockID   stockID
	InvoiceID invoiceID
	PackID    packID
}

// --8<-- [end:state]

// --8<-- [start:steps]

type reserve struct {
	sagas.Step[order, stockID]

	stock *store
}

func (r *reserve) Execute(ctx context.Context, _ order) (stockID, error) {
	id, err := r.stock.put(ctx, sagas.IdempotencyKey(ctx))

	return stockID(id), err
}

func (r *reserve) Compensate(ctx context.Context, _ order) error {
	return r.stock.removeIfPresent(ctx, sagas.IdempotencyKey(ctx))
}

const faultInvoiceUndo = "invoice-undo"

var errRefused = errors.New("invoice service refused the undo")

type invoice struct {
	sagas.Step[order, invoiceID]

	ledger *store
}

func (i *invoice) Execute(ctx context.Context, _ order) (invoiceID, error) {
	id, err := i.ledger.put(ctx, sagas.IdempotencyKey(ctx))

	return invoiceID(id), err
}

func (i *invoice) Compensate(ctx context.Context, o order) error {
	if o.Fault == faultInvoiceUndo {
		return sagas.Permanent(errRefused)
	}

	return i.ledger.removeIfPresent(ctx, sagas.IdempotencyKey(ctx))
}

type pack struct {
	sagas.Step[order, packID]

	dock *store
}

func (p *pack) Execute(ctx context.Context, _ order) (packID, error) {
	id, err := p.dock.put(ctx, sagas.IdempotencyKey(ctx))

	return packID(id), err
}

func (p *pack) Compensate(ctx context.Context, _ order) error {
	return p.dock.removeIfPresent(ctx, sagas.IdempotencyKey(ctx))
}

const (
	faultSlowUndo = "slow-undo"
	giveUpAfter   = time.Minute
)

var errGaveUp = errors.New("label service gave up waiting")

type tag struct {
	sagas.Step[order, sagas.None]

	labels *store
}

func (t *tag) Execute(ctx context.Context, _ order) error {
	if _, err := t.labels.put(ctx, sagas.IdempotencyKey(ctx)); err != nil {
		return err
	}

	<-ctx.Done()

	return ctx.Err()
}

func (t *tag) Compensate(ctx context.Context, o order) error {
	if o.Fault == faultSlowUndo {
		giveUp := time.NewTimer(giveUpAfter)
		defer giveUp.Stop()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-giveUp.C:
			return sagas.Permanent(errGaveUp)
		}
	}

	return t.labels.removeIfPresent(ctx, sagas.IdempotencyKey(ctx))
}

// --8<-- [end:steps]

// --8<-- [start:saga]

type services struct {
	stock  *store
	ledger *store
	dock   *store
	labels *store
}

func newServices() *services {
	return &services{
		stock:  newStore("STK"),
		ledger: newStore("INV"),
		dock:   newStore("PCK"),
		labels: newStore("LBL"),
	}
}

func newSaga(s *services, grace time.Duration, policy sagas.FailurePolicy) (*sagas.Saga[order], error) {
	return sagas.New[order]("deadline", sagas.Sequence(
		&reserve{stock: s.stock},
		sagas.Parallel(
			&invoice{FailurePolicy: policy, ledger: s.ledger},
			sagas.Sequence(
				&pack{dock: s.dock},
				&tag{labels: s.labels},
			),
		),
	), sagas.WithRecoveryTimeout(grace))
}

// --8<-- [end:saga]

// --8<-- [start:scenario]

type scenario struct {
	name   string
	grace  time.Duration
	policy sagas.FailurePolicy
	fault  string
}

// --8<-- [end:scenario]

// --8<-- [start:grace]

const (
	longGrace  = 5 * time.Second
	shortGrace = 100 * time.Millisecond
)

func graceRuns() []scenario {
	return []scenario{
		{name: "grace-long", grace: longGrace},
		{name: "grace-short", grace: shortGrace, fault: faultSlowUndo},
	}
}

// --8<-- [end:grace]

// --8<-- [start:policies]

func policyRuns() []scenario {
	return []scenario{
		{name: "block", grace: longGrace, policy: sagas.Block, fault: faultInvoiceUndo},
		{name: "continue", grace: longGrace, policy: sagas.Continue, fault: faultInvoiceUndo},
		{name: "block-all", grace: longGrace, policy: sagas.BlockAll, fault: faultInvoiceUndo},
	}
}

// --8<-- [end:policies]

// --8<-- [start:run]

const callerTimeout = 100 * time.Millisecond

func run(w io.Writer) error {
	for _, sc := range slices.Concat(graceRuns(), policyRuns()) {
		svc := newServices()

		saga, err := newSaga(svc, sc.grace, sc.policy)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(context.Background(), callerTimeout)
		o := order{ID: sc.name, Fault: sc.fault}
		runErr := saga.Run(ctx, &o)

		cancel()

		if reportErr := report(w, &o, runErr); reportErr != nil {
			return reportErr
		}
	}

	return nil
}

func report(w io.Writer, o *order, runErr error) error {
	var failed *sagas.RunError

	if runErr == nil {
		_, err := fmt.Fprintf(w, "%s: completed\n", o.ID)

		return err
	}

	if !errors.As(runErr, &failed) {
		return fmt.Errorf("run %s: want a *sagas.RunError: %w", o.ID, runErr)
	}

	_, err := fmt.Fprintf(w, "%s: %s, pending: %v, compensated: %v%s\n",
		o.ID, failed.Kind.Name(), failed.Pending, failed.Compensated, graceNote(runErr))

	return err
}

func graceNote(runErr error) string {
	if errors.Is(runErr, sagas.ErrGraceEnded) {
		return ", grace ended"
	}

	return ""
}

// --8<-- [end:run]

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
