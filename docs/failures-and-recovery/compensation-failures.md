---
tags:
  - compensation
  - recovery
---

# When a compensation does not succeed

!!! info "Level: Failures and recovery"
    Before this page: [Parallel steps](parallel-steps.md) and [The error of Run](the-error-of-run.md).

A [compensation](../glossary.md#compensation) does not always [succeed](../glossary.md#success). This page tells you what the library then does with the other compensations, and what a person must do next.

## The cases

A compensation does not succeed in each of these cases:

- It [fails](../glossary.md#failure) after its [attempts](../glossary.md#attempt).
- It ends [unknown](../glossary.md#unknown) after its attempts.
- The end of the [grace period](../glossary.md#grace-period) cuts it, before it begins or while it runs. A cut while it runs counts as unknown. [The grace period](grace-period.md) shows it.
- The [journal](../glossary.md#journal) or the secret store does not store the [event](../glossary.md#event) of its start. Or it does not store the event of its end, unless a [resend](../glossary.md#resend) of that same event succeeds right after.
- Its output does not encode, so the library cannot [commit](../glossary.md#commit) it.
- The [state](../glossary.md#state) does not copy before its call, so the compensation does not run.

The library gives the same answer in each case. A refusal because another [writer](../glossary.md#writer) appended first is not one of these cases: the run then stops, and no policy applies.

## Run the program

The program `examples/deadline` runs an order [saga](../glossary.md#saga) with four [steps](../glossary.md#step). `reserve` runs first. Then `invoice` runs in one [branch](../glossary.md#branch), and `pack` then `tag` run in the other branch:

```go
--8<-- "examples/deadline/deadline.go:saga"
```

The `tag` step waits until its context ends. So each run stops at the deadline of the caller, and the library undoes the steps. These three runs give the compensation of `invoice` a [permanent error](../glossary.md#permanent-error), each one with another `FailurePolicy`:

```go
--8<-- "examples/deadline/deadline.go:policies"
```

??? example "The steps, the scenario type and the runs"

    ```go
    --8<-- "examples/deadline/deadline.go:steps"
    ```

    ```go
    --8<-- "examples/deadline/deadline.go:scenario"
    ```

    ```go
    --8<-- "examples/deadline/deadline.go:run"
    ```

From the root of a clone of the repository, run the program. The last three lines belong to these runs:

```console
$ go run ./examples/deadline
grace-long: compensated, pending: [], compensated: [reserve invoice pack tag]
grace-short: compensation-failed, pending: [reserve pack tag], compensated: [invoice], grace ended
block: compensation-failed, pending: [reserve invoice], compensated: [pack tag]
continue: compensation-failed, pending: [invoice], compensated: [reserve pack tag]
block-all: compensation-failed, pending: [reserve invoice pack], compensated: [tag]
```

## The three policies

The `FailurePolicy` field of a step sets the answer of the saga to a compensation that does not succeed:

- [`Block`](../glossary.md#block), the default, blocks every compensation that waits on that one. It also blocks a compensation that waits on it through a step with no `Compensate`. The other branches go on. In the `block` run, `reserve` waits on `invoice`, so the library blocks it. `pack` and `tag` are in the other branch, and the library compensates them.
- `Continue` goes on with the compensations that remain. In the `continue` run, only `invoice` stays undone.
- [`BlockAll`](../glossary.md#blockall) blocks every compensation that did not start. In the `block-all` run, the compensation of `tag` already ran, so the library compensated it. `pack` and `reserve` did not start, so the library blocks them.

No policy cancels a compensation that already runs. `sagas.New` refuses a `FailurePolicy` on a step with no `Compensate`.

Each policy ends the run [compensation failed](../glossary.md#compensation-failed). `RunError.Pending` lists each step whose compensation did not succeed or was blocked. [The error of Run](the-error-of-run.md) explains how to read it.

## The pace of the compensations

The library undoes the steps along the reversed [flow](../glossary.md#flow). With `Block` and `Continue`, each compensation begins as soon as the compensations of the steps after it end. So each branch goes at its own pace.

If a step of the saga uses `BlockAll`, the whole saga compensates level by level. The level of a step counts the steps after it that have a `Compensate`:

- If no step after a step, directly or not, has a `Compensate`, the step is at level 0.
- Any other step is one more than the highest level among the steps after it that have a `Compensate`.

The library begins the compensations of level 0 together. It begins the next level only after all of them end. A step with no `Compensate` adds no level, so it never delays a compensation. The [concurrency limit](../glossary.md#concurrency-limit) caps how many compensations of one level begin at once.

In the `deadline` saga, `invoice` and `tag` are at level 0, `pack` is at level 1, and `reserve` is at level 2:

```mermaid
flowchart LR
  subgraph level0 [Level 0]
    invoice
    tag
  end
  subgraph level1 [Level 1]
    pack
  end
  subgraph level2 [Level 2]
    reserve
  end
  level0 --> level1
  level1 --> level2
```

In the `block-all` run, the compensations of `invoice` and `tag` begin together. The compensation of `invoice` fails, so the library blocks the compensations of `pack` and `reserve`, which did not start.

## How the policies compare to the 1987 paper

[The 1987 paper on sagas](../basics/what-is-a-saga.md#papers) stops the whole saga on a stuck compensation, and hands it to a person for repair. It orders the compensations only through the forks and joins of the saga.

- `BlockAll` matches the stuck saga of the paper.
- `Block` applies the order of the paper to each branch: the compensations that wait on the stuck one stop, and the other branches go on.
- `Continue` does not stop on a stuck compensation, so it can undo an earlier step while a later step stays done.

## A run that waits for repair

A run that ends compensation failed is [suspended](../glossary.md#suspended), not finished. The [journal](../glossary.md#journal) records its end with the event `sagas.EventSagaSuspended`. The library has no call that resumes a suspended [execution](../glossary.md#execution).

So a person finishes the undo by hand:

1. Read `RunError.Pending`, or the events of the execution in the journal, to find the steps that stay undone.
2. Repair the cause of the stuck compensation.
3. Undo the effect of each [pending](../glossary.md#pending) step in the outside service, in the reverse order of the flow.
