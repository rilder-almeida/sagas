<p align="center">
  <img src="docs/assets/saga-flow.svg" alt="The signup saga: register, provision, then the pivot charge, then welcome" width="240">
</p>

<p align="center">
  <a href="https://pkg.go.dev/github.com/rilder-almeida/sagas"><img src="https://pkg.go.dev/badge/github.com/rilder-almeida/sagas.svg" alt="Go Reference"></a>
  <a href="https://github.com/rilder-almeida/sagas/actions/workflows/ci.yml"><img src="https://github.com/rilder-almeida/sagas/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/rilder-almeida/sagas/actions/workflows/docs.yml"><img src="https://github.com/rilder-almeida/sagas/actions/workflows/docs.yml/badge.svg" alt="Docs"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/rilder-almeida/sagas" alt="Go version">
  <a href="https://github.com/rilder-almeida/sagas/tags"><img src="https://img.shields.io/github/v/tag/rilder-almeida/sagas?sort=semver&amp;filter=v0.*" alt="Release"></a>
  <a href="https://goreportcard.com/report/github.com/rilder-almeida/sagas"><img src="https://goreportcard.com/badge/github.com/rilder-almeida/sagas" alt="Go Report Card"></a>
  <img src="https://img.shields.io/badge/imports-standard%20library%20only-brightgreen" alt="Imports: standard library only">
  <a href="LICENSE.txt"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

# sagas

Multi-step operations across services that end in a known state, in plain Go.

## What is sagas?

sagas is a Go library that runs a saga. A saga is a business operation split into steps, where each step has a compensation that undoes it. No transaction spans a write to two services. If the second write never lands, the first one stays, and the system holds a state nobody chose. A saga closes that gap without a lock.

You declare each step as a Go type and the order of the steps as a flow. If a run stops before the pivot, the step at the point of no return, sagas compensates each step that started. Past the pivot, it never undoes. It retries the remaining steps instead. Whatever it cannot settle on its own, it reports to a person, step by step. sagas runs inside your process and imports only the standard library.

## Features

- [x] Runs in your process and imports only the standard library
- [x] Each step is a Go type: `Execute` does the work, `Compensate` undoes it
- [x] A pivot, the point of no return, after which the saga only moves forward
- [x] Steps in order with `sagas.Sequence`, side by side with `sagas.Parallel`
- [x] Optional steps: an `Enabled` method turns a step on or off for each run
- [x] A retry policy for each step, and a recovery policy for its compensation and for its action after the pivot
- [x] A failure policy for a compensation that does not succeed: `Block`, `BlockAll` or `Continue`
- [x] An idempotency key for each step, from `sagas.IdempotencyKey(ctx)`
- [x] A journal that records each event, and a secret store that keeps `sagas:"secret"` fields out of it
- [x] Observers that get each event through a queue
- [x] Middleware around each call, with a `log/slog` logger included
- [x] A limit on how many calls of one run go at once
- [x] A Mermaid diagram of the flow
- [x] Test suites in `sagastest` for your saga, your journal and your secret store

## Install

sagas needs Go 1.27 or later.

```sh
go get github.com/rilder-almeida/sagas
```

## Quick look

The state is a plain struct. The `sagas:"id"` tag names each execution.

```go
type account struct {
	ID        string `sagas:"id"`
	Email     string
	Plan      string
	AccountID accountID
	ServerID  serverID
	ChargeID  chargeID
	MailID    mailID
}
```

A step is a Go type. `Execute` does the work, and `Compensate` undoes it.

```go
type register struct {
	sagas.Step[account, accountID]

	accounts *store
}

func (r *register) Execute(ctx context.Context, a account) (accountID, error) {
	id, err := r.accounts.put(ctx, sagas.IdempotencyKey(ctx), a.Email)

	return accountID(id), err
}

func (r *register) Compensate(ctx context.Context, _ account) error {
	return r.accounts.removeIfPresent(ctx, sagas.IdempotencyKey(ctx))
}
```

The pivot embeds `sagas.Pivot` and has no compensation.

```go
type charge struct {
	sagas.Pivot[account, chargeID]

	payments *store
}

func (c *charge) Execute(ctx context.Context, a account) (chargeID, error) {
	id, err := c.payments.put(ctx, sagas.IdempotencyKey(ctx), a.Plan)

	return chargeID(id), err
}
```

`New` checks the flow once, and the saga runs many times.

```go
func newSaga(accounts *store) (*sagas.Saga[account], error) {
	return sagas.New[account]("signup", sagas.Sequence(
		&register{accounts: accounts},
		&provision{servers: newStore("SRV", "dedicated")},
		&charge{payments: newStore("PAY")},
		&welcome{mails: newStore("MAIL")},
	))
}
```

Once a run starts, `Run` returns `nil`, or a `*sagas.RunError` that says how the run ended and what is left.

```go
	accounts := []account{
		{ID: "acct-1", Email: "ana@example.com", Plan: "basic"},
		{ID: "acct-2", Email: "bia@example.com", Plan: "dedicated"},
	}

	for i := range accounts {
		if reportErr := report(w, accounts[i].ID, saga.Run(context.Background(), &accounts[i])); reportErr != nil {
			return reportErr
		}
	}
```

```text
acct-1: completed
acct-2: compensated, pending: []
```

A run ends in one of four ways, and [How a run ends](https://rilder-almeida.github.io/sagas/latest/core-model/the-pivot/#how-a-run-ends) lists them.

<details>
<summary>The full program</summary>

```go
// Command quickstart signs up two accounts, one that completes and one that is compensated.
package main

import "os"

func main() { os.Exit(execute(os.Stdout, os.Stderr)) }
```

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"

	"github.com/rilder-almeida/sagas"
)

const (
	exitFailure      = 1
	exitWriteFailure = 2
)

var errNoCapacity = errors.New("no capacity for this plan")

type store struct {
	mu      sync.Mutex
	prefix  string
	refused []string
	byKey   map[string]string
	issued  int
}

func newStore(prefix string, refused ...string) *store {
	return &store{prefix: prefix, refused: refused, byKey: map[string]string{}}
}

func (s *store) put(ctx context.Context, key, value string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if id, ok := s.byKey[key]; ok {
		return id, nil
	}

	if slices.Contains(s.refused, value) {
		return "", fmt.Errorf("%w: %s", errNoCapacity, value)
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

type (
	accountID string
	serverID  string
	chargeID  string
	mailID    string
)

type account struct {
	ID        string `sagas:"id"`
	Email     string
	Plan      string
	AccountID accountID
	ServerID  serverID
	ChargeID  chargeID
	MailID    mailID
}

type register struct {
	sagas.Step[account, accountID]

	accounts *store
}

func (r *register) Execute(ctx context.Context, a account) (accountID, error) {
	id, err := r.accounts.put(ctx, sagas.IdempotencyKey(ctx), a.Email)

	return accountID(id), err
}

func (r *register) Compensate(ctx context.Context, _ account) error {
	return r.accounts.removeIfPresent(ctx, sagas.IdempotencyKey(ctx))
}

type provision struct {
	sagas.Step[account, serverID]

	servers *store
}

func (p *provision) Execute(ctx context.Context, a account) (serverID, error) {
	id, err := p.servers.put(ctx, sagas.IdempotencyKey(ctx), a.Plan)
	if errors.Is(err, errNoCapacity) {
		return "", sagas.Permanent(err)
	}

	return serverID(id), err
}

func (p *provision) Compensate(ctx context.Context, _ account) error {
	return p.servers.removeIfPresent(ctx, sagas.IdempotencyKey(ctx))
}

type charge struct {
	sagas.Pivot[account, chargeID]

	payments *store
}

func (c *charge) Execute(ctx context.Context, a account) (chargeID, error) {
	id, err := c.payments.put(ctx, sagas.IdempotencyKey(ctx), a.Plan)

	return chargeID(id), err
}

type welcome struct {
	sagas.Step[account, mailID]

	mails *store
}

func (w *welcome) Execute(ctx context.Context, a account) (mailID, error) {
	id, err := w.mails.put(ctx, sagas.IdempotencyKey(ctx), a.Email)

	return mailID(id), err
}

func newSaga(accounts *store) (*sagas.Saga[account], error) {
	return sagas.New[account]("signup", sagas.Sequence(
		&register{accounts: accounts},
		&provision{servers: newStore("SRV", "dedicated")},
		&charge{payments: newStore("PAY")},
		&welcome{mails: newStore("MAIL")},
	))
}

func run(w io.Writer) error {
	saga, err := newSaga(newStore("ACC"))
	if err != nil {
		return err
	}

	accounts := []account{
		{ID: "acct-1", Email: "ana@example.com", Plan: "basic"},
		{ID: "acct-2", Email: "bia@example.com", Plan: "dedicated"},
	}

	for i := range accounts {
		if reportErr := report(w, accounts[i].ID, saga.Run(context.Background(), &accounts[i])); reportErr != nil {
			return reportErr
		}
	}

	return nil
}

func report(w io.Writer, id string, runErr error) error {
	var failed *sagas.RunError

	switch {
	case runErr == nil:
		_, err := fmt.Fprintf(w, "%s: completed\n", id)

		return err
	case errors.As(runErr, &failed):
		_, err := fmt.Fprintf(w, "%s: %s, pending: %v\n", id, failed.Kind.Name(), failed.Pending)

		return err
	default:
		return runErr
	}
}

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
```

</details>

The program is in [`examples/quickstart`](examples/quickstart), and `go run ./examples/quickstart` runs it from the root of the repository.

## Where sagas hurt

### An undo that does not succeed

A compensation can also not succeed, and then the system holds half an undo. sagas stops that part of the undo and ends the run compensation failed, with the steps a person must finish. The failure policy of each step sets how far the stop reaches: `Block`, `BlockAll` or `Continue`. No policy cancels a compensation that already runs. See [Compensation failures](https://rilder-almeida.github.io/sagas/latest/failures-and-recovery/compensation-failures/).

### Other runs see each step

A saga holds no lock, so a lost update, a dirty read and a fuzzy read can happen between runs. sagas keeps the steps of one run apart, and [Isolation](https://rilder-almeida.github.io/sagas/latest/core-model/isolation/) shows how to write a countermeasure for each anomaly with steps.

### A process that dies mid-run

The undo needs the process that runs it. If the process dies, the execution stays half done, and sagas does not resume it. A journal that keeps its events outside the process shows a person what remains. See [The journal](https://rilder-almeida.github.io/sagas/latest/journal-and-operations/the-journal/).

## When not to use a saga

- All the data sits in one database. Its transaction gives you more, at a lower cost.
- You need every reader to see the operation done or not started, never half done.
- The operation must continue by itself after the process dies.

## Your part

sagas asks three things of the code that you write.

- Honor the context. Each call gets a context with a deadline. When the context ends, the call returns.
- Be idempotent. Send `sagas.IdempotencyKey(ctx)` with each call. The key joins the saga name, the execution ID and the step name with "/". It is the same on every attempt and on the compensation, so the service can spot a repeat and find what to undo. See [Idempotency](https://rilder-almeida.github.io/sagas/latest/core-model/idempotency/).
- Keep the state plain. The state is a struct of plain data that sagas copies through `encoding/json/v2`. A client or a function goes into a field of the step, never into the state. `New` refuses a state type that breaks a rule and names the field. See [The state](https://rilder-almeida.github.io/sagas/latest/core-model/the-state/).

## Compatibility

Before `v1.0.0`, sagas gives no compatibility guarantee. Any release can change an exported identifier or a behavior, with no migration path, and [`CHANGELOG.md`](CHANGELOG.md) names each change. Only a minor release can change a stored format, such as the fields of a journal event. Each event carries the version of the package that wrote it, so a reader refuses an event of another minor release. See [Compatibility](https://rilder-almeida.github.io/sagas/latest/journal-and-operations/compatibility/).

## Documentation

The docs site has two ways in:

- [Learn in order](https://rilder-almeida.github.io/sagas/latest/basics/): four levels, from what a saga is to the journal in production.
- [I have a task](https://rilder-almeida.github.io/sagas/latest/tasks/): each how-to and example, as a question.

The API reference is on [pkg.go.dev](https://pkg.go.dev/github.com/rilder-almeida/sagas), with the [`sagastest`](https://pkg.go.dev/github.com/rilder-almeida/sagas/sagastest) package. [What is a saga](https://rilder-almeida.github.io/sagas/latest/basics/what-is-a-saga/#papers) lists the papers behind the design. [`CHANGELOG.md`](CHANGELOG.md) lists the changes of each release.

## License

MIT. See [`LICENSE.txt`](LICENSE.txt).
