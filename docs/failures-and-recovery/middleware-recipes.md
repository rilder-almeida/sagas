---
tags:
  - middleware
---

# Middleware recipes

!!! info "Level: Failures and recovery"
    Before this page: [Retries](retries.md).

This page tells you how [middleware](../glossary.md#middleware) wraps the calls of a [saga](../glossary.md#saga), and shows two recipes: a rate limit and a circuit breaker.

## How middleware runs

Middleware is a value with the method `Wrap(ctx context.Context, info sagas.CallInfo, call sagas.Call) error`. A function with that signature becomes middleware through `sagas.MiddlewareFunc`. The library calls `Wrap` once for each [attempt](../glossary.md#attempt). `info` names the saga, the [execution](../glossary.md#execution), the [step](../glossary.md#step), the [phase](../glossary.md#phase) and the attempt number. Middleware never gets the [state](../glossary.md#state).

Your `Wrap` must obey three rules:

1. Run `call` with `ctx`, or with a context made from `ctx`.
2. Return only after every `call` that you started returned.
3. Never run `call` twice at the same time.

If `Wrap` returns while `call` still runs, the attempt ends with `sagas.ErrCallUnfinished`, and its [outcome](../glossary.md#outcome) is [unknown](../glossary.md#unknown). If `Wrap` starts `call` while an earlier `call` still runs, the second `call` does not run and returns `sagas.ErrCallConcurrent`.

You can put middleware in two places:

- To wrap every step of a saga, pass it to `sagas.WithMiddleware` in `sagas.New`. The option can repeat. The first middleware is the outermost one.
- To wrap one step, give the step type a `Wrap` method with the same signature. It runs inside the middleware of the saga, next to the call.

## What the library does with the error of Wrap

`Wrap` can return without a run of `call`. The attempt then ends with the error that `Wrap` returns:

- A context error, such as `context.Canceled` or `context.DeadlineExceeded`, gives an unknown outcome. Nobody knows whether the effect outside happened.
- Another error is a [failure](../glossary.md#failure).
- If `Wrap` returns `nil` without a run of `call`, the attempt fails with `sagas.ErrCallNotRun`. The step makes no more attempts.

Middleware cannot turn an error of the call into a [success](../glossary.md#success). If `Wrap` returns `nil` after `call` returned an error, the attempt ends with the error of the call. Some answers of a service mean success, such as "already booked" on a repeated request. Put that rule in the [action](../glossary.md#action): the action reads the answer and returns `nil`.

If the call panics, the library turns the panic into a `*sagas.PanicError` with the panic value and the stack. Your middleware gets it as an ordinary error. The outcome is unknown, and the library makes no more attempts. A layer outside your middleware also catches a panic of the middleware itself.

## The order of the layers

Each attempt runs through a fixed order of layers. The core layers come first, and you cannot remove them:

1. The retries of the [retry policy](../glossary.md#retry-policy).
2. The timeout of the attempt.
3. The panic catch.
4. A guard that checks that the chain ran the call and waited for its end.
5. The middleware of the saga, in the order of `sagas.WithMiddleware`.
6. The `Wrap` method of the step.
7. The call.

So the time that your middleware takes counts in the timeout of the attempt. [Retries](retries.md) gives the timeout of each kind of call.

## Where a concern goes

Middleware carries a concern that has three properties. It acts on one call. It needs neither the order of the steps nor the state. It changes from one application to the next. Logging, a rate limit and a circuit breaker are examples. Everything else stays in the core.

The core limits the steps of one run with `sagas.WithMaxConcurrency`. [Parallel steps](parallel-steps.md) explains it.

A limit on the calls that run at the same time across runs, or across several sagas, is middleware that your application writes. For example, a buffered channel can hold one slot for each call: each call takes a slot and gives it back at its end. The rate limit below limits the rate of the calls, not how many of them run at the same time. It shows the shape of such a middleware.

## Run the program

The program `examples/flaky-payments` charges four cards through a payment provider that has faults. It uses both recipes. From the root of a clone of the repository, run it:

```console
$ go run ./examples/flaky-payments
pay-1: completed, provider calls: 3, refunds: 0
pay-2: compensated, pending: [], outcome: failed, provider calls: 1, refunds: 1
pay-3: compensated, pending: [], outcome: unknown, provider calls: 3, refunds: 1
pay-4: compensated, pending: [], outcome: failed, provider calls: 0, refunds: 1
```

[Retries](retries.md) explains the first three runs. The fourth run is the circuit breaker below.

??? example "The `pay` step and its retries"

    ```go
    --8<-- "examples/flaky-payments/payments.go:steps"
    ```

    ```go
    --8<-- "examples/flaky-payments/payments.go:retry"
    ```

## How do I limit how fast calls start?

A rate limit keeps a fixed interval between the starts of two calls.

1. Write a type with a `Wrap` method that waits for the next free slot, or for the end of the context:

    ```go
    --8<-- "examples/flaky-payments/payments.go:ratelimit"
    ```

2. Make one value with the interval, and pass it to `sagas.WithMiddleware`. Here the saga gets a rate limit of one call each 2 milliseconds:

    ```go
    --8<-- "examples/flaky-payments/payments.go:saga"
    ```

One saga runs all four orders, so the four runs share the same rate limit. Pass the same value to several sagas to share it across them too.

The wait for a slot counts in the timeout of the attempt. If the context ends during the wait, the attempt returns the context error, and its outcome is unknown. If the step ends unknown before the [pivot](../glossary.md#pivot), the library [compensates](../glossary.md#compensation) it, although the call never ran. So the compensation must accept a step that never applied.

## How do I pause the calls to a broken service?

A circuit breaker counts the attempts that do not succeed. After a limit, it opens: for a cooldown, it refuses each call and does not run it. A breaker belongs to one service, so you put it on the steps that call that service, through their `Wrap` method.

1. Write the breaker. It lets every compensation through:

    ```go
    --8<-- "examples/flaky-payments/payments.go:breaker"
    ```

2. Give the step a field that holds the breaker, and a `Wrap` method that calls it. The `pay` step above has both.
3. Make one breaker for each service, and give it to each step that calls that service. In the program, the breaker opens after four attempts that do not succeed, and stays open for a minute.

In the program, `pay-1` resets the count with its success. `pay-2` adds one, and the three timeouts of `pay-3` add three more. So the breaker is open for `pay-4`. It refuses each of the three attempts, and the provider gets no call. A refused call is a failure, so the [retry policy](../glossary.md#retry-policy) of the step decides whether to try again. The breaker lets the refund through, because a refused compensation leaves the undo for a person.
