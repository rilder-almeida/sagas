package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/rilder-almeida/sagas"
)

const (
	exitFailure      = 1
	exitWriteFailure = 2
)

// --8<-- [start:state]

type (
	stockID  string
	chargeID string
)

type order struct {
	ID       string `sagas:"id"`
	StockID  stockID
	ChargeID chargeID
}

// --8<-- [end:state]

// --8<-- [start:provider]

var errBusy = errors.New("provider busy")

type provider struct {
	mu   sync.Mutex
	seen map[string]bool
}

func newProvider() *provider { return &provider{seen: map[string]bool{}} }

func (p *provider) charge(key string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.seen[key] {
		p.seen[key] = true

		return errBusy
	}

	return nil
}

// --8<-- [end:provider]

// --8<-- [start:steps]

type reserve struct{ sagas.Step[order, stockID] }

func (reserve) Execute(ctx context.Context, _ order) (stockID, error) {
	return stockID(sagas.IdempotencyKey(ctx)), ctx.Err()
}

type charge struct {
	sagas.Step[order, chargeID]

	provider *provider
}

func (c *charge) Execute(ctx context.Context, _ order) (chargeID, error) {
	key := sagas.IdempotencyKey(ctx)
	if err := c.provider.charge(key); err != nil {
		return "", err
	}

	return chargeID(key), ctx.Err()
}

// --8<-- [end:steps]

// --8<-- [start:slog]

func newLogger(w io.Writer) *slog.Logger {
	drop := func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey || a.Key == "duration" {
			return slog.Attr{}
		}

		return a
	}

	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{ReplaceAttr: drop}))
}

// --8<-- [end:slog]

// --8<-- [start:requestlog]

type requestKey struct{}

func withRequest(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestKey{}, id)
}

type requestLog struct {
	logger *slog.Logger
}

func (r requestLog) Wrap(ctx context.Context, info sagas.CallInfo, call sagas.Call) error {
	id, ok := ctx.Value(requestKey{}).(string)
	if !ok {
		id = "none"
	}

	return sagas.Slog{Logger: r.logger.With("request_id", id)}.Wrap(ctx, info, call)
}

// --8<-- [end:requestlog]

// --8<-- [start:observer]

type eventLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *eventLog) Observe(_ context.Context, e *sagas.Event) {
	line := "observed " + string(e.Kind)
	if e.Step != "" {
		line += " " + e.Step
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.lines = append(l.lines, line)
}

func (l *eventLog) print(w io.Writer) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, line := range l.lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}

	return nil
}

// --8<-- [end:observer]

// --8<-- [start:spans]

type spanKey struct{}

type span struct {
	name   string
	parent string
}

func startSpan(ctx context.Context, name string) (context.Context, span) {
	s := span{name: name, parent: "none"}
	if parent, ok := ctx.Value(spanKey{}).(span); ok {
		s.parent = parent.name
	}

	return context.WithValue(ctx, spanKey{}, s), s
}

type tracer struct {
	w io.Writer

	mu  sync.Mutex
	err error
}

func (t *tracer) Wrap(ctx context.Context, info sagas.CallInfo, call sagas.Call) error {
	ctx, s := startSpan(ctx, fmt.Sprintf("%s %s attempt %d", info.Step, info.Phase, info.Attempt))

	err := call(ctx)
	t.end(s, err)

	return err
}

func (t *tracer) end(s span, err error) {
	status := "ok"
	if err != nil {
		status = err.Error()
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if _, writeErr := fmt.Fprintf(t.w, "span %s, parent %s: %s\n", s.name, s.parent, status); writeErr != nil {
		t.err = errors.Join(t.err, writeErr)
	}
}

func (t *tracer) failure() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.err
}

// --8<-- [end:spans]

// --8<-- [start:saga]

const (
	attempts   = 2
	retryDelay = time.Millisecond
)

func newSaga(
	logger *slog.Logger, spans *tracer, observer *eventLog, queue sagas.EventQueue,
) (*sagas.Saga[order], error) {
	retry := sagas.RetryPolicy{Attempts: attempts, Initial: retryDelay, NoJitter: true}
	flow := sagas.Sequence(&reserve{}, &charge{RetryPolicy: retry, provider: newProvider()})

	return sagas.New[order]("order", flow,
		sagas.WithMiddleware(spans, requestLog{logger: logger}),
		sagas.WithObserver(observer),
		sagas.WithEventQueue(queue),
	)
}

// --8<-- [end:saga]

// --8<-- [start:run]

type watchedWriter struct {
	w io.Writer

	mu  sync.Mutex
	err error
}

func (w *watchedWriter) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	if err != nil {
		w.mu.Lock()
		w.err = errors.Join(w.err, err)
		w.mu.Unlock()
	}

	return n, err
}

func (w *watchedWriter) failure() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.err
}

func run(w io.Writer) error {
	out := &watchedWriter{w: w}
	spans := &tracer{w: w}
	observed := &eventLog{}
	queue := sagas.NewMemoryEventQueue()

	saga, err := newSaga(newLogger(out), spans, observed, queue)
	if err != nil {
		return errors.Join(err, queue.Close(context.Background()))
	}

	ctx, sagaSpan := startSpan(withRequest(context.Background(), "req-7"), "saga order")

	runErr := saga.Run(ctx, &order{ID: "order-1"})
	spans.end(sagaSpan, runErr)

	if closeErr := queue.Close(context.Background()); closeErr != nil {
		return errors.Join(runErr, out.failure(), spans.failure(), closeErr)
	}

	return errors.Join(runErr, out.failure(), spans.failure(), observed.print(w))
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
