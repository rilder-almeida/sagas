---
tags:
  - step
  - enabled
---

# Run a step only for some requests

!!! info "Level: Core model"
    Before this page: [Steps and compensations](steps-and-compensations.md), [The state](the-state.md).

This page answers one question: how do I run a [step](../glossary.md#step) for some requests and skip it for the others? The example signs up three accounts, and only the first one brings a referral code. The program is `examples/signup-referral` in the repository.

## Steps

1. Give the step an [`Enabled`](../glossary.md#enabled) method. If the step must run, the method returns true. If the [state](../glossary.md#state) holds a referral code, the `referral` step runs:

    ```go
    --8<-- "examples/signup-referral/signup.go:referral"
    ```

2. Put the step in the [flow](../glossary.md#flow) like any other step:

    ```go
    --8<-- "examples/signup-referral/signup.go:saga"
    ```

3. Run the [saga](../glossary.md#saga). The program runs three accounts and prints how each run ended:

    ??? example "Three sign-ups and their report"

        ```go
        --8<-- "examples/signup-referral/signup.go:run"
        ```

    ```console
    $ go run ./examples/signup-referral
    acct-1: completed, referral credited
    acct-2: completed, referral skipped
    acct-3: compensated, pending: [], compensated: [register provision]
    ```

## What happened

For `acct-1`, `Enabled` returned true, so the `referral` step ran and credited the code. For `acct-2`, `Enabled` returned false. The step became a [skipped step](../glossary.md#skipped-step): it never started, and the steps after it still ran. The run [completed](../glossary.md#completed).

For `acct-3`, `Enabled` also returned false. The server store then refused the `dedicated` plan, and the `provision` step [failed](../glossary.md#failure). The library ran the [compensations](../glossary.md#compensation) of the started steps, `provision` and `register`. A skipped step never started, so the library did not compensate `referral`. The run ended [compensated](../glossary.md#compensated). [How a run ends](the-pivot.md#how-a-run-ends) lists the four ends of a run.

## Rules for `Enabled`

- `Enabled` is a fast decision from the state. The context of `Enabled` serves trace, log and cancel. Work on the network belongs in a step, not in `Enabled`.
- `Enabled` runs once, in the goroutine of the step, after the steps that the step waits for end. It reads the state with their outputs. The library records the answer and never asks again.
- If `Enabled` panics, the step fails.
- The [pivot](../glossary.md#pivot) has no `Enabled`. `sagas.New` refuses a pivot that has one.

## Why `Enabled` is a method

The rejected designs were a special error that means "skip", and an [action](../glossary.md#action) that returns `nil` with no work. The first one starts the step before it skips it. The second one reports a false [success](../glossary.md#success), and the library then compensates a step that did nothing.
