---
tags:
  - step
  - compensation
---

# Steps and compensations

!!! info "Level: Core model"
    Before this page: [Book a trip](book-a-trip.md).

This page explains what a [step](../glossary.md#step) is in code and what each of its methods does. It also tells you which steps the library [compensates](../glossary.md#compensation).

## A step is a type

A step is a pointer to a type of your own. The type embeds `sagas.Step[S, R]`, where `S` is the [state](../glossary.md#state) type and `R` is the type of the output of the step. The type of the [pivot](../glossary.md#pivot) embeds `sagas.Pivot[S, R]` instead. A step keeps its outside services in its own fields, such as the `airline` field of the `flight` step in the trip.

The settings of a step are the fields of the embedded `sagas.Step`:

| Field | What it sets |
|---|---|
| `Name` | The name of the step. Empty means the name of the type in kebab case, lowercase words joined by hyphens: the type `fraudCheck` becomes `fraud-check`. |
| `Description` | Free text that `sagas.Inspect` reports. |
| `RetryPolicy` | The [retry policy](../glossary.md#retry-policy) of the [action](../glossary.md#action) of a step before the pivot. |
| `AttemptTimeout` | The bound of each [attempt](../glossary.md#attempt) of the action of a step before the pivot. Zero means `DefaultAttemptTimeout`, 30 seconds. |
| `RecoveryPolicy` | The retry policy of the compensation, and of the action of a step after the pivot. |
| `FailurePolicy` | The answer of the [saga](../glossary.md#saga) to a compensation of this step that does not succeed. Empty means [`Block`](../glossary.md#block). |

`sagas.Pivot` has the fields `Name`, `Description`, `RetryPolicy` and `AttemptTimeout`. It has no `RecoveryPolicy` and no `FailurePolicy`, because a pivot has no compensation.

If the [journal](../glossary.md#journal) of a saga outlives the process, set `Name` on each step. A rename of the type then keeps the names that the journal stored.

## The methods

A step has methods with fixed names. `sagas.New` finds each method by its name and checks its shape.

| Method | Shape | What it does |
|---|---|---|
| `Execute` | `Execute(ctx, s S) (R, error)`. For the output `sagas.None`: `Execute(ctx, s S) error`. | The action. Every step has one. Its output goes into the field of the state that has the type `R`. |
| `Compensate` | `Compensate(ctx, s S) error`. For an output other than `sagas.None`, also `Compensate(ctx, s S) (R, error)`. | Optional. It undoes the effect of the action. The first shape puts the output field back to its value before the step. The second shape sets the output field to the value that it returns. |
| [`Enabled`](../glossary.md#enabled) | `Enabled(ctx, s S) bool` | Optional. It decides from the state whether the step runs. A step whose `Enabled` returns false is a [skipped step](../glossary.md#skipped-step). [Run a step only for some requests](conditional-steps.md) shows how. |
| `Wrap` | `Wrap(ctx, info, call) error` | Optional. It is [middleware](../glossary.md#middleware) for this one step. It runs inside the middleware of the saga, next to the call. |

Each method gets the state by value. `Compensate` gets the same input as `Execute`. If `Execute` returned an output, `Compensate` gets that output too. A method changes the state only through the output that it returns.

Each method must be idempotent, safe for concurrent use, and honor its context. Idempotent means that a second call has the same effect as the first one. [Idempotency](idempotency.md) explains why the library asks for it.

If a method has a known name and a wrong shape, `New` refuses the step. A method with a misspelled name, such as `Compenstate`, is an ordinary method. `New` does not see it, and the step runs without it. `sagas.Inspect` reports which methods `New` found, in the fields `Pivot`, `Compensate`, `Enabled` and `Wrap` of each `StepReport`. Neither function sees a method that a field of the same name hides, or that two embedded types both have.

## Why a step is a type

The methods of a type show what a step can do. The compiler checks that `Run` gets a pointer to the state of the saga. `New` checks every step as it builds the saga. Each step embeds the state type of the saga. Each output has exactly one field of its type in the state, and each step method has the right shape. `New` refuses a wrong [definition](../glossary.md#definition), before any run. The rejected design built a step from functional options. The behavior then spread over closures, one for each option, and each option needed its own check against a repeat.

## Why `Enabled` is a method

The rejected designs were a special error that means "skip", and an action that returns `nil` with no work. The first one starts the step before it skips it. The second one reports a false [success](../glossary.md#success), and the library then compensates a step that did nothing.

## When a compensation runs

If a run [stops](#why-a-run-stops) before the pivot applies, the library runs the compensation of every started step of the [compensable zone](../glossary.md#compensable-zone) that has one. A started step is a step whose call succeeded, [failed](../glossary.md#failure) or ended [unknown](../glossary.md#unknown). A call that timed out can still reach the service later. A library that compensates only the steps that succeeded never cancels a hotel booking that the service accepts late.

A skipped step never started, so the library never compensates it.

### Why a run stops

A run stops before its end for one of these causes:

- The call of a step [fails](../glossary.md#failure) after its attempts.
- The call of a step ends [unknown](../glossary.md#unknown) after its attempts.
- The context of the caller ends before the library starts the next step.
- The output of a step does not encode, or the state does not copy before its `Enabled` or its call.
- The `Enabled` of a step panics or exits its goroutine.
- The [journal](../glossary.md#journal) or the secret store does not store an [event](../glossary.md#event) of a step.

If the run stops before the pivot applies, the library undoes the started steps. A pivot that ends unknown counts as applied, so the library does not undo it. If the run stops after the pivot applied, it stops [incomplete](../glossary.md#incomplete). After the pivot, the end of the context of the caller stops the run only at the end of the [grace period](../glossary.md#grace-period). Another [writer](../glossary.md#writer) that appends to the [execution](../glossary.md#execution) first also stops the run, and then the library undoes nothing after the refusal. A compensation whose success the journal stored before the refusal stays done.

Before the compensations start, the library stops the forward work. It cancels the context of the running steps and starts no new step. Then it waits for each running step to return. A compensation that runs while a [sibling](../glossary.md#sibling) still runs forward mixes the two directions in the journal.

The library then undoes the steps along the reversed [flow](../glossary.md#flow). A compensation starts only after the compensations of the started steps that depend on its step end. Steps with no [dependency](../glossary.md#dependency) between them compensate at the same time, up to the [concurrency limit](../glossary.md#concurrency-limit). This holds unless a step of the saga uses [`BlockAll`](../glossary.md#blockall). [The pace of the compensations](../failures-and-recovery/compensation-failures.md#the-pace-of-the-compensations) shows that case. A business order between two steps is a dependency in the flow. With `sagas.WithMaxConcurrency(1)`, the compensations run one at a time.

If a compensation does not succeed, the run ends [compensation failed](../glossary.md#compensation-failed), and a person must finish the undo. [How a run ends](the-pivot.md#how-a-run-ends) lists the four ends of a run. The level [Failures and recovery](../failures-and-recovery/index.md) covers that case.

The pivot and the steps after it have no compensation. [The pivot](the-pivot.md) explains why.

## What `New` refuses

`New` checks the whole definition and returns every problem that it finds, joined in one error. For the steps and the flow, it refuses:

- A saga with no step, and a `Sequence` or a `Parallel` with no item.
- A nil item in the flow, and a value that is not a pointer to a struct that embeds `sagas.Step` or `sagas.Pivot`.
- A step that embeds `sagas.Step` or `sagas.Pivot` with another state type.
- Two steps with the same name.
- A saga name or a step name with a character other than an ASCII letter, a digit, `-`, `_` or `.`.
- A saga name or a step name that starts with `-`, `_` or `.`.
- A method with a known name and a wrong shape.
- An output type with no name of its own, such as `string`.
- An output type that no field of the state holds, or that two fields hold.
- Two steps that have the same output type and can run at the same time.
- An unknown `FailurePolicy`.

The pivot has rules of its own, on [the pivot](the-pivot.md). The state type has rules too, on [the state](the-state.md).
