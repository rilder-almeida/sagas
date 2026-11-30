---
tags:
  - step
  - compensation
  - pivot
---

# Your first saga

!!! info "Level: Basics"
    Before this page: [What is a saga](what-is-a-saga.md).

In this tutorial, you run a program that signs up two accounts with a [saga](../glossary.md#saga). The first sign-up [completes](../glossary.md#completed). In the second one, a [step](../glossary.md#step) [fails](../glossary.md#failure), and the saga undoes the steps that ran. The program is `examples/quickstart` in the repository.

## Run the program

From the root of a clone of the repository, run the program:

```console
$ go run ./examples/quickstart
acct-1: completed
acct-2: compensated, pending: []
```

The rest of this page walks through that program part by part.

## 1. A stand-in service

A real saga calls outside services. This program uses one small stand-in for all of them, the `store` type. Its `put` method issues an ID for a key and keeps it. If the key is already there, it returns the same ID and makes nothing new. It refuses each value in its `refused` list with `errNoCapacity`. Its `removeIfPresent` method deletes the entry of a key.

??? example "The stand-in service"

    ```go
    --8<-- "examples/quickstart/quickstart.go:store"
    ```

The key that each step sends is its [idempotency key](../glossary.md#idempotency-key), the same on every [attempt](../glossary.md#attempt) and on the [compensation](../glossary.md#compensation). So a repeated call finds its first effect instead of making a second one.

## 2. The state

The [state](../glossary.md#state) is the typed value that every step reads and writes. Here it is one `account`.

```go
--8<-- "examples/quickstart/quickstart.go:state"
```

The field tagged `sagas:"id"` holds the [execution ID](../glossary.md#execution-id), the name of one run. Each step writes its output into one field. So each output has its own named type, such as `accountID`, and exactly one field of the state holds it. `sagas.New` refuses an output type that no field holds or that two fields hold.

## 3. The steps

A step is a type that embeds `sagas.Step[S, R]`, where `S` is the state and `R` the output. Its `Execute` method is the [action](../glossary.md#action). Its `Compensate` method is the compensation.

??? example "The four steps"

    ```go
    --8<-- "examples/quickstart/quickstart.go:steps"
    ```

The program has four steps:

1. The `register` step creates the account, and its compensation removes it.
2. The `provision` step starts a server, and its compensation removes it. If the store refuses the plan, the step wraps the error with `sagas.Permanent`. A [permanent error](../glossary.md#permanent-error) stops the retries at once, because a retry cannot make room.
3. The `charge` step embeds `sagas.Pivot`, so it is the [pivot](../glossary.md#pivot). It has no compensation.
4. The `welcome` step runs after the pivot, in the [forward-only zone](../glossary.md#forward-only-zone). It has no compensation either, because the library never undoes a step there.

## 4. The saga

`sagas.New` takes a name and a [flow](../glossary.md#flow), the steps and their order. `sagas.Sequence` runs the steps one after another.

```go
--8<-- "examples/quickstart/quickstart.go:saga"
```

A step without a `Name` gets the name of its type in kebab case, lowercase words joined by hyphens: the type `fraudCheck` becomes `fraud-check`.

## 5. The runs

`Run` runs one [execution](../glossary.md#execution) on a pointer to the state. For a run that completes, it returns `nil`. Any other end of a started run returns a `*sagas.RunError`. Its `Kind` names the end, and its `Pending` field lists the steps that a person must still look into.

??? example "Two runs and their report"

    ```go
    --8<-- "examples/quickstart/quickstart.go:run"
    ```

## What happened

For `acct-1`, each of the four steps succeeded, so the run completed.

For `acct-2`, the `register` step succeeded. The `provision` step asked for the `dedicated` plan, which the server store refuses. The permanent error stopped the retries, and the step failed before the pivot. The library then ran the compensations of the started steps in reverse order: first `provision`, then `register`. Each one succeeded, so the run ended [compensated](../glossary.md#compensated) with no [pending](../glossary.md#pending) step. The `charge` step never ran, so the card was never charged.

To learn how steps, the pivot and the state work together, go to [the core model](../core-model/index.md).
