---
tags:
  - journal
  - result
  - recovery
---

# A run that needs a person

!!! info "Level: Journal and operations"
    Before this page: [The error of Run](../failures-and-recovery/the-error-of-run.md) and [The journal](the-journal.md).

Two of the [four ends of a run](../core-model/the-pivot.md#how-a-run-ends) wait for a person: [compensation failed](../glossary.md#compensation-failed) and [incomplete](../glossary.md#incomplete). A run can also end with `sagas.ErrConcurrentWriter`. This page tells you what to read and what to do for each of them.

## Run the program

The program `examples/operator` runs an order [saga](../glossary.md#saga). `charge` is the [pivot](../glossary.md#pivot). `ship` refuses a closed carrier with a [permanent error](../glossary.md#permanent-error):

```go
--8<-- "examples/operator/operator.go:saga"
```

```go
--8<-- "examples/operator/operator.go:run"
```

??? example "The rest of the program"

    ```go
    --8<-- "examples/operator/operator.go:state"
    ```

    ```go
    --8<-- "examples/operator/operator.go:steps"
    ```

    ```go
    --8<-- "examples/operator/operator.go:inspect-run"
    ```

From the root of a clone of the repository, run the program:

```console
$ go run ./examples/operator
order-1: incomplete, pending: [ship notify]
reserve: StockID="order/order-1/reserve"
charge: ChargeID="order/order-1/charge"
ship: last event step-failed, error: carrier is closed
notify: no event
```

The run passed the pivot, and then `ship` [failed](../glossary.md#failure). So the run is incomplete, and `ship` and `notify` are [pending](../glossary.md#pending). The [journal](../glossary.md#journal) holds the output of each [step](../glossary.md#step) that [succeeded](../glossary.md#success), such as the charge ID.

## What to read

`inspectRun` reads the run in this order:

1. If `Run` returns `nil`, the run is [completed](../glossary.md#completed), and nothing waits.
2. Read the [result](../glossary.md#result) as a `*sagas.RunError` with `errors.As`. If `errors.As` returns false, the run did not begin, and no step ran.
3. Read `Kind` for the end, and `Pending` for the steps that wait.
4. Read the [events](../glossary.md#event) of the [execution](../glossary.md#execution) through `sagas.EventReader`. Call `sagas.CheckEvent` on each event before you read any other field. It refuses an event in a format that this release does not accept.
5. For each pending step that has an event, find its last event. If that event records an error, its `Err.Message` holds the text.
6. Read the `Values` of each `step-succeeded` event. They hold the outputs of the steps, such as an ID that a service gave back. A secret field shows its name and no value.

The [idempotency key](../glossary.md#idempotency-key) of a step is the saga name, the [execution ID](../glossary.md#execution-id) and the step name, joined by `/`. Use it to ask an outside service about the effect of a step.

## Which source to trust

`RunError.Pending` is the careful list. It can owe more than the journal, and never less, with one exception. [When the result owes more than the journal](the-journal.md#when-the-result-owes-more-than-the-journal) explains both. If the process stopped before `Run` returned, only the journal remains.

## How do I finish an incomplete run?

Past a pivot that applied, you finish the run forward, because the library never undoes a step after the pivot. If the pivot did not apply, either way is open: forward or back.

1. If the pivot is pending, its [outcome](../glossary.md#outcome) stayed [unknown](../glossary.md#unknown). Ask the outside service, with the idempotency key of the pivot, whether the pivot applied.
2. If the pivot did not apply, choose one way. Apply the pivot and the steps after it, with their keys. Or undo each step before the pivot, in the reverse order of the [flow](../glossary.md#flow). These steps are in the [compensable zone](../glossary.md#compensable-zone), so each one that has a compensation can still be undone. The library has no call that runs one compensation. So you run each undo through the outside service, with the idempotency key of its step.
3. If the pivot applied, repair the cause of each error in the last events.
4. Do the work of each pending step after the pivot, in the order of the flow, with its idempotency key.

## How do I finish a run whose compensation did not succeed?

`Pending` lists each step whose [compensation](../glossary.md#compensation) did not succeed, or that the [`Block`](../glossary.md#block) or [`BlockAll`](../glossary.md#blockall) policy then blocked. [A run that waits for repair](../failures-and-recovery/compensation-failures.md#a-run-that-waits-for-repair) gives the procedure.

## What do I do after `ErrConcurrentWriter`?

Another [writer](../glossary.md#writer) appended to the execution first, and it owns the execution. Your run started nothing new, waited for its running steps and undid nothing after the refusal. A compensation whose success the journal stored before the refusal stays done. Its `Pending` list tells you what this run saw. It is not a list of work.

1. Do nothing for this run.
2. Find the other `Run` call with the same execution ID, often in another process, and read its result.
3. If the other run is gone too, read the journal of the execution as above.
