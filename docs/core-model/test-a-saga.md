---
tags:
  - testing
  - compensation
  - pivot
---

# Test a saga

!!! info "Level: Core model"
    Before this page: [Steps and compensations](steps-and-compensations.md), [The pivot](the-pivot.md), [Idempotency](idempotency.md).

This page answers four questions about the tests of your own [saga](../glossary.md#saga). The answers use the package `sagastest`. The examples come from `examples/trip/trip_test.go`, the tests of the trip of [Book a trip](book-a-trip.md). That file proves the trip saga, and you write the same tests for your saga.

??? example "The whole test file of the trip"

    ```go
    --8<-- "examples/trip/trip_test.go"
    ```

`canceledContext`, a helper in `services_test.go`, returns a context that is already canceled.

## How do I give my fakes to a test suite?

A [test suite](../glossary.md#test-suite) of `sagastest` builds the saga itself, once for each case. It needs your [fakes](../glossary.md#fakes), fresh for each case, through a type that you write: the [services under test](../glossary.md#services-under-test).

1. Write a type that holds the fakes of one case. The trip uses `tripServices`, which holds one `services` value.
2. Give it a `Flow() *sagas.Group` method. It returns the [flow](../glossary.md#flow) over those fakes. The trip wraps its flow in `sagas.Sequence`.
3. Give it a `Check(ctx, final *S) error` method. It looks at the fakes and the final [state](../glossary.md#state) after the run, and returns an error for an effect that stays behind. The trip `Check` accepts one flight and one room after a charge, and no booking without a charge.
4. For `sagastest.TestCompensations`, give it an `ExecuteLate(ctx, state *S, step, key string) error` method. It runs the [action](../glossary.md#action) of the named [step](../glossary.md#step) again on the fakes, with the key that it gets. The trip books the flight or the hotel again with that key.
5. Write a function that takes a `*testing.T` and returns a fresh value of the type, over fresh fakes, on each call. The trip uses `newTripServices`.

If your saga needs options, such as a [journal](../glossary.md#journal), give the type an `Options() []sagas.Option` method. The test suite builds the saga with those options, and adds its own [middleware](../glossary.md#middleware) after them. It also adds `sagas.WithMaxConcurrency(1)`, so each case runs one step or [compensation](../glossary.md#compensation) at a time.

## How do I prove the compensations?

Call `sagastest.TestCompensations` in a test. Give it the `*testing.T`, the name of the saga, and a state for a run in which every step [succeeds](../glossary.md#success). Give it also your function from step 5. In the trip file, `Test_newServices` makes this call with `"trip"`, `newTrips()[0]` and `newTripServices`.

The test suite runs a clean run first, a run with no fault. Then it runs three cases for each step that has a compensation, each case in its own subtest named after the step and the case:

- `never applied`: the action [fails](../glossary.md#failure) before it calls the service. The compensation must find nothing and return `nil`.
- `compensation runs twice`: the action reaches the service and then panics, so its [outcome](../glossary.md#outcome) is [unknown](../glossary.md#unknown). The compensation then runs twice, and the second run must change nothing.
- `step lands after its compensation`: after the run, the test suite calls `ExecuteLate` with the [idempotency key](../glossary.md#idempotency-key) of the step. The service must refuse the late action, or `Check` must accept its effect.

Each case must end [compensated](../glossary.md#compensated), and then `Check` decides. The error of `ExecuteLate` counts only through `Check`. If `Check` returns an error, the message also shows the error of `ExecuteLate`. [Idempotency](idempotency.md#the-three-compensation-cases) explains the three cases.

## How do I prove the pivot and the steps after it?

Call `sagastest.TestPivot` with the same arguments. `Test_newServices` in the trip file does this too.

For this suite, your type needs only `Flow` and `Check`. After the clean run, it runs these cases:

- `unknown outcome`, on the [pivot](../glossary.md#pivot): the first [attempt](../glossary.md#attempt) of the pivot runs, and then its reply looks lost. If `Pivot.RetryPolicy` gives two or more attempts, the run must [complete](../glossary.md#completed), and its final state must equal the state of the clean run. If it gives one attempt, the run must end [incomplete](../glossary.md#incomplete), with only the pivot [pending](../glossary.md#pending) and no compensation.
- `step repeated`, on each step of the [forward-only zone](../glossary.md#forward-only-zone): the action runs twice in one run. The run must complete, and `Check` must pass.

[The pivot](the-pivot.md#how-a-run-ends) lists the four ends of a run. Your `Check` must accept each end that these cases make: compensated, completed and incomplete.

## How do I read an error of a test suite?

Each error of a test suite wraps one sentinel error, one fixed error value of `sagastest` that you match with `errors.Is`. Find it in this table:

| The error wraps | What it means |
|---|---|
| `ErrCleanRun` | The clean run went wrong. It returned an error, or recorded no call because every step is disabled in the state, or ran a step that `Flow` does not name. Fix this one first. |
| `ErrNoStepToTest` | The flow has no step with a compensation, or no pivot, so the suite has nothing to test. |
| `ErrNotStarted` | A step that the case exercises did not start. The run [stopped](steps-and-compensations.md#why-a-run-stops) before it, or its [`Enabled`](../glossary.md#enabled) returned false. |
| `ErrOutcome` | The run ended the wrong way, or left the wrong pending steps. Or a compensation ran after an unknown pivot. Or the final state differs from the state of the clean run. |
| `ErrCheck` | `Check` found an effect that stayed behind. |

A common cause of `ErrOutcome` in the compensation cases is a compensation that returns an error for a step that never applied.

## Inject a fault in your own test

The test suites cover the cases above. For any other case, build the saga yourself and pass a fault as middleware with `sagas.WithMiddleware`:

- `sagastest.Fail(step, err)` returns `err` for the step without running its call.
- `sagastest.Unknown(step)` runs the call, and then returns `context.DeadlineExceeded` as a lost reply.
- `sagastest.Panic(step)` runs the call, and then panics.

`sagastest.OnPhase` limits a fault to one [phase](../glossary.md#phase), and `sagastest.OnAttempts` limits it to the listed attempt numbers. A `sagastest.Recorder` is middleware that records each call. Its `Attempts` method returns one `sagastest.Attempt` for each call, with the step, the phase, the attempt number and the error. In the trip file, `tryTrip` shows this, and its `Example` functions show what each fault does to the trip.

## Run the cases from your own runner

`sagastest.CompensationCases` and `sagastest.PivotCases` return the [case lists](../glossary.md#case-list) that the two test suites run. Each `sagastest.Case` has a `Name` and a `Run` method, so a test runner of your own can run them.
