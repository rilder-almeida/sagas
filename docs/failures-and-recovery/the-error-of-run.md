---
tags:
  - result
  - error
---

# The error of Run

!!! info "Level: Failures and recovery"
    Before this page: [The pivot](../core-model/the-pivot.md) and [Parallel steps](parallel-steps.md).

This page tells you how to read the error that `Run` returns, and which traps to avoid.

## What Run returns

A run ends in one of four ways. Every [step](../glossary.md#step) is done, or the part that ran is undone. Otherwise a [compensation](../glossary.md#compensation) did not [succeed](../glossary.md#success), or the run stopped at or after the [pivot](../glossary.md#pivot), before the end. The last two wait for a person. [How a run ends](../core-model/the-pivot.md#how-a-run-ends) gives the four ends.

The [result](../glossary.md#result) of `Run` has three forms:

- `nil`: every step [succeeded](../glossary.md#success), or the library [skipped](../glossary.md#skipped-step) it, and the [journal](../glossary.md#journal) recorded the end. The run is [completed](../glossary.md#completed).
- An error that returns as it is: the run did not begin. `Run` refused its input, or the journal did not store the [saga-started event](../glossary.md#saga-started-event). Examples are `sagas.ErrInvalidRun` and `sagas.ErrExecutionExists`.
- A `*sagas.RunError`: the run began and did not complete.

The `Kind` field of a `*sagas.RunError` names the end:

| `Kind` | The run |
|---|---|
| `sagas.ErrCompensated` | stopped before the pivot applied, and every compensation succeeded. The run is [compensated](../glossary.md#compensated). |
| `sagas.ErrCompensationFailed` | stopped before the pivot applied, and a compensation did not succeed or was blocked. [When a compensation does not succeed](compensation-failures.md#the-cases) lists the cases. The run ends [compensation failed](../glossary.md#compensation-failed). |
| `sagas.ErrIncomplete` | passed the pivot and stopped before the end, or the [outcome](../glossary.md#outcome) of the pivot stayed [unknown](../glossary.md#unknown). The run is [incomplete](../glossary.md#incomplete). |
| `sagas.ErrConcurrentWriter` | met another [writer](../glossary.md#writer) that appended to the [execution](../glossary.md#execution) first, whatever the end. |
| `sagas.ErrJournal` or `sagas.ErrGraceEnded` | ran every step with success, but the journal did not record the end. |

The other fields of a `*sagas.RunError`:

- `Steps` holds one `*sagas.Error` for each [action](../glossary.md#action) or compensation that did not succeed. The action errors come first, in step order. The compensation errors follow, in step order. One step can appear twice.
- `Pending` lists the [pending](../glossary.md#pending) steps, in step order.
- `Compensated` lists the steps whose compensation succeeded, in step order.

A `*sagas.Error` reports one step. `Step` names the step, and `Compensation` is true for the error of a compensation. `Attempts` counts the [attempts](../glossary.md#attempt). `Err` holds the last error, `Cause` holds the cause of a context that cut the call, and `Previous` holds the errors of the earlier attempts. If [middleware](../glossary.md#middleware) returned another error than the call, `Previous` also holds the error of the call.

The `Kind` of a `*sagas.Error` names the fault:

| `Kind` | The step |
|---|---|
| `sagas.ErrFailed` | The call returned an error. |
| `sagas.ErrUnknown` | The call timed out or stopped on a cancel. |
| `sagas.ErrPanic` | The call or the [`Enabled`](../glossary.md#enabled) method of the step panicked. |
| `sagas.ErrCallNotRun` | Middleware returned without a run of the call. |
| `sagas.ErrCallUnfinished` | Middleware returned while the call still ran. |
| `sagas.ErrCallConcurrent` | Middleware started the call again while it still ran. |
| `sagas.ErrInvalidState` | The [state](../glossary.md#state) or the output of the step did not encode or decode, so the library refused the copy or the [commit](../glossary.md#commit). |
| `sagas.ErrJournal` | The journal or the secret store returned an error or panicked for the start or the end of a compensation. |
| `sagas.ErrGraceEnded` | The [grace period](../glossary.md#grace-period) ended before a compensation began, or while the journal recorded its start or its end. |

## Read the error

The `report` function of `examples/order` reads the error of each run:

??? example "The `report` function"

    ```go
    --8<-- "examples/order/order.go:report"
    ```

1. A `nil` error means that the run completed.
2. To read the fields, use `errors.As` with a `*sagas.RunError`. If `errors.As` returns false, the run did not begin. Return that error as it is.
3. To test the kind of the end, use `errors.Is` with a kind, such as `errors.Is(err, sagas.ErrCompensated)`.
4. To find the step whose call returned an error, call `RunError.StepOf(sagas.ErrFailed)`. It returns the first error of `Steps` whose own `Kind` is that kind, or `nil`.
5. To find every step that did not succeed, read `Steps`. `StepOf(sagas.ErrFailed)` does not find a fault of the middleware or of the state, because that fault has its own kind, such as `sagas.ErrCallNotRun`.
6. To find an error of your own service, use `errors.Is` with that error. It finds the error inside every step error.

`errors.Is` on a `*sagas.RunError` matches its `Kind`, and then each step error and each cause inside it. So `errors.Is(err, sagas.ErrFailed)` matches each run with a step error of the kind `sagas.ErrFailed`, whatever the end of the run. To read the kind of the end itself, read `RunError.Kind`. To read the kind of one step, read the `Kind` field of its `*sagas.Error`.

## A cancel can look like a step error

A step can return an error that carries `context.Canceled` for its own reasons. So a match on `context.Canceled` does not prove that your cancel stopped the run. To learn whether you canceled, test your own `ctx.Err()`, or test `errors.Is(err, sagas.ErrGraceEnded)`.

## A late cancel does not undo a run whose steps all succeeded

A cancel can arrive after the last step started. If every step then succeeds and the journal records the end, the run completes, and `Run` returns `nil`.

A step before the pivot that returns its context error on the cancel does not succeed, so the run compensates. Before the pivot, a cancel also stops each step that did not start, and then the run compensates. The steps after the pivot do not stop for a cancel until the grace period ends.

## Why one typed error

`Run` returns only an error. A second return value, such as a status, gives two ways to read one end, and the two can disagree.

The library never lets a second error replace the first one. If an error comes from an earlier error, it wraps it. If the two errors are independent, it joins them. So `errors.Is` still finds each cause.
