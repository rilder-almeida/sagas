---
tags:
  - middleware
  - observer
  - journal
---

# Observability

!!! info "Level: Journal and operations"
    Before this page: [Middleware recipes](../failures-and-recovery/middleware-recipes.md) and [The journal](the-journal.md).

This page shows two ways to watch a [saga](../glossary.md#saga) at work: a log line for each [attempt](../glossary.md#attempt), and an [observer](../glossary.md#observer) that gets each [event](../glossary.md#event). The code comes from `examples/observability`. The program also prints a span for each attempt and one for the whole run, and [Trace a saga](tracing.md) explains those lines.

## How do I log each attempt?

`sagas.Slog` is [middleware](../glossary.md#middleware) that logs each attempt through `log/slog`. Each line holds the saga, the [execution](../glossary.md#execution), the [idempotency key](../glossary.md#idempotency-key), the [step](../glossary.md#step), the [phase](../glossary.md#phase), the attempt number and the duration. If the call returns an error, the line holds the error, at the level `WARN`. `sagas.Slog` never logs the [state](../glossary.md#state). If its `Logger` field is nil, it logs to `slog.Default()`.

The program adds the ID of the request to each line:

1. Make a logger. The program drops the time and the duration, so that its output stays the same on each run:

    ```go
    --8<-- "examples/observability/observability.go:slog"
    ```

2. Write middleware that reads the request ID from the context, and gives `sagas.Slog` a logger with that ID:

    ```go
    --8<-- "examples/observability/observability.go:requestlog"
    ```

3. Pass the middleware to `sagas.New` with `sagas.WithMiddleware`. [Run the program](#run-the-program) shows the call.
4. Put the request ID in the context that you give to `Run`.

## How do I watch the events?

An observer gets each event after the [journal](../glossary.md#journal) stored it. It has one method, `Observe(ctx, e *sagas.Event)`, and it gets its own copy of the event.

1. Write a type with the method `Observe`. The `eventLog` of the program keeps one line for each event, with its kind and its step:

    ```go
    --8<-- "examples/observability/observability.go:observer"
    ```

2. Pass a value of it to `sagas.New` with `sagas.WithObserver`. The option can repeat, and each call adds observers.
3. If a saga gets many events at once, give it a larger queue. Pass `sagas.NewMemoryEventQueue(sagas.WithQueueSize(n))` to `sagas.New` with `sagas.WithEventQueue`.

A queue carries the events from the run to the observers. One goroutine delivers them, in order. The run never waits for the queue. Without `sagas.WithEventQueue`, a saga with an observer makes its own `sagas.MemoryEventQueue`. It holds `sagas.DefaultEventQueueSize` events, 1024.

If the queue is full, the observers miss the event. The library then logs the message `sagas: event not observed` to `slog.Default()`, at the level `WARN`, with the execution and the sequence number. The journal still holds the event. So the journal is the full record, and an observer is not.

If `Observe` panics, the queue logs the message `sagas: observer panicked` to `slog.Default()` and goes on.

Each `sagas.New` with an observer subscribes once to its queue. So if several `New` calls with the same saga name share one queue, each event reaches the observers once for each call.

## How do I read the observed events?

The queue of a saga never closes by itself. A test or a program then cannot tell the end of the delivery. Do this:

1. Make a queue with `sagas.NewMemoryEventQueue()`.
2. Pass it to `sagas.New` with `sagas.WithEventQueue`, next to `sagas.WithObserver`.
3. Run the saga.
4. Call `Close(ctx)` on the queue. It waits until it delivered each event in it.
5. Read the events that your observer got.

The `run` function of the program does these things in this order:

```go
--8<-- "examples/observability/observability.go:run"
```

## Run the program

The program passes the span middleware, the request log, the observer and the queue to `sagas.New`. The `charge` step gets two attempts:

```go
--8<-- "examples/observability/observability.go:saga"
```

??? example "The rest of the program"

    ```go
    --8<-- "examples/observability/observability.go:state"
    ```

    ```go
    --8<-- "examples/observability/observability.go:provider"
    ```

    ```go
    --8<-- "examples/observability/observability.go:steps"
    ```

    ```go
    --8<-- "examples/observability/observability.go:spans"
    ```

From the root of a clone of the repository, run the program. The provider is busy on the first attempt of `charge`:

```console
$ go run ./examples/observability
{"level":"INFO","msg":"sagas: attempt","request_id":"req-7","saga":"order","execution":"order-1","idempotency_key":"order/order-1/reserve","step":"reserve","phase":"execute","attempt":1}
span reserve execute attempt 1, parent saga order: ok
{"level":"WARN","msg":"sagas: attempt","request_id":"req-7","saga":"order","execution":"order-1","idempotency_key":"order/order-1/charge","step":"charge","phase":"execute","attempt":1,"error":"provider busy"}
span charge execute attempt 1, parent saga order: provider busy
{"level":"INFO","msg":"sagas: attempt","request_id":"req-7","saga":"order","execution":"order-1","idempotency_key":"order/order-1/charge","step":"charge","phase":"execute","attempt":2}
span charge execute attempt 2, parent saga order: ok
span saga order, parent none: ok
observed saga-started
observed step-started reserve
observed step-succeeded reserve
observed step-started charge
observed step-succeeded charge
observed saga-finished
```

The JSON lines come from `sagas.Slog`. The context of each call keeps the values of the context of `Run`. This holds also for the calls of [recovery](../glossary.md#recovery) after the context of the caller ends. So the request ID reaches each line.

The `observed` lines come after `Close`. The first attempt of `charge` [failed](../glossary.md#failure), and it has no event. The journal records one [outcome](../glossary.md#outcome) for each step: the outcome of its last attempt.
