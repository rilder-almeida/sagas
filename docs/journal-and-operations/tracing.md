---
tags:
  - middleware
  - tracing
---

# Trace a saga

!!! info "Level: Journal and operations"
    Before this page: [Middleware recipes](../failures-and-recovery/middleware-recipes.md) and [Observability](observability.md).

This page tells you where the spans of a trace go in a [saga](../glossary.md#saga). The library imports no tracing package. Your [middleware](../glossary.md#middleware) and your call of `Run` carry the trace.

## How do I trace each attempt?

Write middleware that opens one span for each [attempt](../glossary.md#attempt):

1. In `Wrap`, start a span from `ctx`.
2. Put these values of `info` on the span: `Saga`, `Execution`, `Step`, `Phase`, `Attempt` and `IdempotencyKey()`.
3. Run `call` with the context of the span.
4. If `call` returns an error, record the error on the span.
5. End the span, and return the error of `call` unchanged.
6. Pass the middleware to `sagas.New` with `sagas.WithMiddleware`.

The program `examples/observability` has a `tracer` of its own, with only the standard library. A span holds a name and the name of its parent. The name of an attempt span holds only the [step](../glossary.md#step), the [phase](../glossary.md#phase) and the attempt. When the span ends, the `tracer` prints one line. A real tracer, such as an OpenTelemetry tracer, takes the place of this `tracer` in production:

```go
--8<-- "examples/observability/observability.go:spans"
```

## How do I trace a whole run?

1. Start a saga span before you call `Run`.
2. Pass the context of the span to `Run`.
3. When `Run` returns, record its error on the span, and end the span.

The `run` function of the program does this with `startSpan` and `spans.end`:

```go
--8<-- "examples/observability/observability.go:run"
```

The context of each call keeps the values of the context of `Run`. This holds also for the calls of [recovery](../glossary.md#recovery) after the context of the caller ends. So each attempt span is a child of the saga span. These are the span lines of `go run ./examples/observability`. [Observability](observability.md#run-the-program) shows the whole output:

```console
span reserve execute attempt 1, parent saga order: ok
span charge execute attempt 1, parent saga order: provider busy
span charge execute attempt 2, parent saga order: ok
span saga order, parent none: ok
```

## Why one span for each attempt

The retries of the [retry policy](../glossary.md#retry-policy) run outside your middleware. So the library calls `Wrap` once for each attempt, and no middleware covers a whole step. The wait between two attempts appears in no attempt span. The [OpenTelemetry conventions for HTTP client spans](https://opentelemetry.io/docs/specs/semconv/http/http-spans/) take the same view: one span for each attempt of a request, and no HTTP client span that covers all the attempts.
