---
tags:
  - retry
  - recovery
---

# Retries

!!! info "Level: Failures and recovery"
    Before this page: [The pivot](../core-model/the-pivot.md) and [Idempotency](../core-model/idempotency.md).

This page tells you how a [step](../glossary.md#step) retries its calls, how to size the retries, and why a caller sets a deadline on its context.

## Run the program

The program `examples/flaky-payments` charges four cards through a payment provider that has faults. From the root of a clone of the repository, run it:

```console
$ go run ./examples/flaky-payments
pay-1: completed, provider calls: 3, refunds: 0
pay-2: compensated, pending: [], outcome: failed, provider calls: 1, refunds: 1
pay-3: compensated, pending: [], outcome: unknown, provider calls: 3, refunds: 1
pay-4: compensated, pending: [], outcome: failed, provider calls: 0, refunds: 1
```

The `pay` step charges the card. Its [action](../glossary.md#action) marks a declined card as a [permanent error](../glossary.md#permanent-error):

??? example "The `pay` step"

    ```go
    --8<-- "examples/flaky-payments/payments.go:steps"
    ```

The `newPay` function sets the retries of the step:

```go
--8<-- "examples/flaky-payments/payments.go:retry"
```

- `pay-1`: the provider is busy on the first two calls. The third [attempt](../glossary.md#attempt) [succeeds](../glossary.md#success), and the run is [completed](../glossary.md#completed).
- `pay-2`: the provider declines the card. The action returns `sagas.Permanent(err)`, so the step makes no second attempt. The step [failed](../glossary.md#failure), and the library [compensates](../glossary.md#compensation) it with a refund.
- `pay-3`: the provider never answers. The `AttemptTimeout` of 50 milliseconds cuts each attempt, so each attempt ends [unknown](../glossary.md#unknown). After three attempts, the library compensates the step.
- `pay-4`: a circuit breaker refuses each call. [Middleware recipes](middleware-recipes.md) explains it.

## Three policies

A [retry policy](../glossary.md#retry-policy) sets how many attempts a call gets and how long the library waits between them. Each kind of call has its own policy:

| Call | Policy | Timeout of each attempt |
|---|---|---|
| The action of a step before the [pivot](../glossary.md#pivot) | `Step.RetryPolicy` | `Step.AttemptTimeout` |
| The action of the pivot | `Pivot.RetryPolicy` | `Pivot.AttemptTimeout` |
| The compensation of a step | `Step.RecoveryPolicy` | `RecoveryPolicy.AttemptTimeout` |
| The action of a step after the pivot | `Step.RecoveryPolicy` | `RecoveryPolicy.AttemptTimeout` |

The zero value of `sagas.RetryPolicy` makes three attempts. The first delay is 200 milliseconds, and each delay doubles, up to 30 seconds. Each delay is a random value between zero and that computed value. `NoJitter: true` turns off the random part. `sagas.NoRetry()` returns a `RetryPolicy` of one attempt. It does not change `RecoveryPolicy`.

The zero value of `sagas.RecoveryPolicy` sets no limit on the attempts. Its delays work as in `RetryPolicy`. The reason: a compensation that stops leaves the undo for a person, and a step after the pivot cannot go back. So the library tries again until the call succeeds or one of the rules of [When the retries stop](#when-the-retries-stop) applies.

A zero `AttemptTimeout` means `sagas.DefaultAttemptTimeout`, 30 seconds. An attempt that passes its timeout ends unknown. The policy then decides whether the library tries again.

`sagas.New` refuses a `RetryPolicy` or an `AttemptTimeout` on a step after the pivot, because `RecoveryPolicy` governs that step. It also refuses a `RecoveryPolicy` on a step before the pivot that has no `Compensate`. It refuses a negative timeout, delay or multiplier, a `Multiplier` between 0 and 1, and a `Max` below `Initial`. `Attempts` accepts `sagas.UnlimitedAttempts`, which is -1 and sets no limit. `New` refuses an `Attempts` value below it.

## When the retries stop

The retries of a call stop at the first of these conditions:

- The call succeeds.
- The attempts of the policy run out.
- The call returns an error that `sagas.Permanent(err)` marked. The mark counts at any depth of the error chain, so a wrap with `%w` keeps it.
- The call panics. A panic is a defect in the code, and a retry only repeats it.
- The context of the call ends during the wait before the next attempt.
- The [grace period](../glossary.md#grace-period) ends.

A step before the pivot retries on the context of the caller. When that context ends, its retries stop. The pivot, the compensations and the steps after the pivot go on for the grace period after the context of the caller ends. [The grace period](grace-period.md) gives the exact rules.

## Size the retries

1. Keep the zero `RetryPolicy` for a step that calls a service with short outages. Raise `Attempts` for a service that needs more time to come back.
2. If the action of a step runs longer than 30 seconds, set its own `AttemptTimeout`. Otherwise each attempt ends unknown after 30 seconds. Before the pivot, after the last attempt, the library compensates the step.
3. Set `RecoveryPolicy.AttemptTimeout` the same way for a slow compensation, such as a refund that takes more time than the charge.
4. Keep the zero `RecoveryPolicy` unless a person must look at a stuck compensation sooner. If you set `Attempts`, a compensation that runs out of attempts ends the run [compensation failed](../glossary.md#compensation-failed). An action after the pivot that runs out of attempts ends the run [incomplete](../glossary.md#incomplete).
5. Compare the time of the [recovery](../glossary.md#recovery) calls with the grace period. One recovery attempt takes at most its timeout plus the delay before it. At the end of the grace period, the library cuts the running attempt and starts no new one.

## Set a deadline on the context of the caller

After the context of the caller ends, the grace period starts. If that context never ends, no clock stops the recovery calls. A compensation with the zero `RecoveryPolicy` then retries through an outage for as long as it lasts, and `Run` waits for it.

So give the context of `Run` a deadline, for example with `context.WithTimeout`. Every step, every compensation and the [journal](../glossary.md#journal) must honor their context. A run then takes at most that deadline plus the grace period, unless a step runs another [saga](../glossary.md#saga). [A saga inside a step](grace-period.md#a-saga-inside-a-step) explains that case. [The grace period](grace-period.md) shows a run with a deadline.

## Retries and idempotency

A retry calls the same method again with the same [idempotency key](../glossary.md#idempotency-key). An attempt that ended unknown can still have its effect outside the library. So each step method must be idempotent: a second call has the same effect as the first one. [Idempotency](../core-model/idempotency.md) explains how a step does it.
