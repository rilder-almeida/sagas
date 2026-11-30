---
tags:
  - grace-period
  - recovery
---

# The grace period

!!! info "Level: Failures and recovery"
    Before this page: [Retries](retries.md) and [When a compensation does not succeed](compensation-failures.md).

This page tells you how long the library goes on after the context of the caller ends, and the exact rules of that time.

## What the grace period is

The [grace period](../glossary.md#grace-period) is the time that [recovery](../glossary.md#recovery) gets after the context of the caller ends. Recovery runs the calls that must finish: the [pivot](../glossary.md#pivot), the [actions](../glossary.md#action) of the [forward-only zone](../glossary.md#forward-only-zone) and the [compensations](../glossary.md#compensation). These calls run on the [grace context](../glossary.md#grace-context). The cancel of the caller does not end it.

After the context of the caller ends, the library starts no new [step](../glossary.md#step) before the pivot and no new pivot. It goes on with a pivot that started, the steps after the pivot and the compensations. The steps before the pivot run on the context of the caller, so the cancel stops them.

`sagas.WithRecoveryTimeout(d)` sets the length of the grace period. Zero means `sagas.DefaultRecoveryTimeout`, five minutes. `sagas.New` refuses a negative length.

## Run the program

The program `examples/deadline` gives each run a deadline of 100 milliseconds. Its `tag` step waits until its context ends, so each run stops at that deadline, and the library undoes the steps in the grace period:

```go
--8<-- "examples/deadline/deadline.go:grace"
```

??? example "The saga, the scenario type and the runs"

    ```go
    --8<-- "examples/deadline/deadline.go:saga"
    ```

    ```go
    --8<-- "examples/deadline/deadline.go:scenario"
    ```

    ```go
    --8<-- "examples/deadline/deadline.go:run"
    ```

From the root of a clone of the repository, run the program. The first two lines belong to these runs:

```console
$ go run ./examples/deadline
grace-long: compensated, pending: [], compensated: [reserve invoice pack tag]
grace-short: compensation-failed, pending: [reserve pack tag], compensated: [invoice], grace ended
block: compensation-failed, pending: [reserve invoice], compensated: [pack tag]
continue: compensation-failed, pending: [invoice], compensated: [reserve pack tag]
block-all: compensation-failed, pending: [reserve invoice pack], compensated: [tag]
```

- `grace-long` has a grace period of five seconds. Each compensation ends in that time, so the run is [compensated](../glossary.md#compensated).
- `grace-short` has a grace period of 100 milliseconds. The compensation of `tag` waits for a minute, so the end of the grace period cuts it. The compensation of `tag` did not succeed, so the library blocks the compensations of `pack` and `reserve`. The run ends [compensation failed](../glossary.md#compensation-failed), and its error matches `sagas.ErrGraceEnded`.

## The rules of the end

Two times decide the end of the grace period:

- D is the deadline of the context of the caller. A context with no deadline has no D.
- t is the first time that `Run` sees the end of the context of the caller. t is never later than D.

These rules apply to the attempts on the grace context:

- Before t, for a caller with a deadline D, the end of the grace period is D plus the period.
- After t, the grace period ends at t plus the period.
- If the context of the caller has no deadline and never ends, no clock runs, and the grace period never starts.
- An [attempt](../glossary.md#attempt) that starts after t gets the end of the grace period as its deadline, unless its own timeout comes earlier.
- An attempt that already runs at t gains no deadline. The end of the grace period still cuts it.
- When the grace period ends, the library cuts each call that still runs and starts nothing new. Its cause is `sagas.ErrGraceEnded`.

```mermaid
flowchart LR
  start["Run starts"] --> ended["t: Run sees the end of the caller context, at most D"]
  ended --> grace["Grace period: pivot, forward-only steps and compensations go on"]
  grace --> cut["t plus the period: the library cuts each running call"]
```

If the grace period ends during [backward recovery](../glossary.md#backward-recovery), the run ends compensation failed. If it ends during [forward recovery](../glossary.md#forward-recovery), the run ends [incomplete](../glossary.md#incomplete). In both cases, `errors.Is(err, sagas.ErrGraceEnded)` is true. [How a run ends](../core-model/the-pivot.md#how-a-run-ends) gives the four ends of a run.

## The journal after the end

A call can return after the end of the grace period. The [journal](../glossary.md#journal) can then miss its [outcome](../glossary.md#outcome), because the appends also run on the grace context. `Run` still reports the call in its [result](../glossary.md#result).

For the same reason, the journal can lack the end [event](../glossary.md#event) of the run. Then the result of `Run` is the complete source, and the journal is not.

The journal, the steps and the compensations must honor their context. Otherwise the grace period does not hold. A call that ignores its context keeps `Run` waiting until it returns.

## A saga inside a step

A step can run another [saga](../glossary.md#saga). The context of the inner `Run` is the context of the step attempt. When the end of the outer grace period cuts that attempt, the inner saga sees its caller end. It then gets its own grace period for its own recovery.

The outer `Run` waits for every call that it started. So it can return up to the inner grace period after its own end.

For example, an outer saga has a deadline of 10:00 and a grace period of five minutes. One of its compensations runs an inner saga with a grace period of five minutes. At 10:05, the outer grace period ends and cuts the compensation. The inner saga then recovers until 10:10 at most. The outer `Run` returns at 10:10 at most, not at 10:05.
