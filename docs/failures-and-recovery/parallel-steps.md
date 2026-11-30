---
tags:
  - parallel
  - concurrency-limit
---

# Parallel steps

!!! info "Level: Failures and recovery"
    Before this page: [Steps and compensations](../core-model/steps-and-compensations.md).

A [step](../glossary.md#step) of a `Parallel` [group](../glossary.md#group) can make the run [stop](../core-model/steps-and-compensations.md#why-a-run-stops). This page tells you what the library then does, and how the [concurrency limit](../glossary.md#concurrency-limit) changes the order of the calls.

## Run the program

The program `examples/order` runs an order [saga](../glossary.md#saga). The saga reserves the item and checks for fraud at the same time, then charges the card and ships the item. From the root of a clone of the repository, run it:

```console
$ go run ./examples/order
ord-1: completed
ord-2: compensated, pending: [], compensated: [reserve], failed: fraud-check
ord-2 attempts: reserve execute, fraud-check execute, reserve compensate
ord-3: completed
ord-3 attempts: reserve execute, fraud-check execute, charge pivot, ship execute
```

The `reserve` step and the `fraudCheck` step are the two [branches](../glossary.md#branch) of the `Parallel` group:

```go
--8<-- "examples/order/order.go:parallel"
```

`newSaga` builds the [flow](../glossary.md#flow). The `opts` argument passes the options of the saga to `sagas.New`:

```go
--8<-- "examples/order/order.go:saga"
```

The program runs three orders, each one with its own saga:

- `ord-1` is a small order with no limit.
- `ord-2` is a large order with the limit 1. The fraud check refuses it.
- `ord-3` is the small order of `ord-1` with the limit 1.

For each order with the limit 1, the `attemptLog` [middleware](../glossary.md#middleware) writes down each [attempt](../glossary.md#attempt) as it begins:

```go
--8<-- "examples/order/order.go:attempt-log"
```

The program then prints the step and the [phase](../glossary.md#phase) of each attempt, in that order:

??? example "The runs"

    ```go
    --8<-- "examples/order/order.go:run"
    ```

## When a parallel step does not succeed

In `ord-2`, the [action](../glossary.md#action) of `fraud-check` [failed](../glossary.md#failure). Before the [pivot](../glossary.md#pivot), the library stops the forward work before it undoes anything:

1. It cancels the context of each step that still runs. The cause of that context is the error "sagas: stopped because the run failed".
2. It starts no new step.
3. It waits for each running step to return.
4. It runs the [compensations](../glossary.md#compensation) of the started steps, along the reversed flow.

If the run stops after the pivot, the library undoes nothing. The other steps that run go on to their end, no new step starts, and the run stops [incomplete](../glossary.md#incomplete). [Forward recovery](../glossary.md#forward-recovery) gives that rule.

A compensation that runs while a [sibling](../glossary.md#sibling) still runs forward mixes the two directions in the [journal](../glossary.md#journal). So the compensations wait for every running step.

With no limit, the moment of the stop matters. It decides which siblings had already ended, which ones the cancel stopped, and which ones never started. Two runs of the same order can differ here. The [result](../glossary.md#result) of `Run` reports what this run did:

- `RunError.Steps` holds one error for each action or compensation that did not [succeed](../glossary.md#success). It reports every step error, not only the first one.
- `RunError.Pending` lists each [pending](../glossary.md#pending) step.
- `RunError.Compensated` lists each step whose compensation succeeded.

The journal records the order in which the events happened. Each [event](../glossary.md#event) has the next sequence number of its [execution](../glossary.md#execution).

## Siblings do not share outputs

Each attempt works on its own copy of the [state](../glossary.md#state). A step reads the outputs of the steps that it waits for, and never the output of a sibling. `sagas.New` refuses a flow in which two steps that can run at the same time produce the same output type. So two parallel steps never write the same field of the state. [The state](../core-model/the-state.md) explains these rules.

## The concurrency limit

`sagas.WithMaxConcurrency(n)` is an option of `sagas.New`. It sets the most steps or compensations of one run that run at the same time. It holds for every run of that saga. With no option, the saga has no limit.

- `New` refuses a limit below 1.
- The option can repeat, and the smallest limit holds.
- The same limit holds for the steps forward and for the compensations backward.
- With a limit above 1, the steps begin in the order of the flow as the running ones end.
- Only the limit 1 gives the same result on every run. Each step then runs alone, in the order of the flow.
- If a step of the saga uses [`BlockAll`](../glossary.md#blockall), the [level](compensation-failures.md#the-pace-of-the-compensations) of each step decides which compensations can begin. The limit then caps how many of them begin at once.

The limit applies to the whole saga. The library has no limit on one `Parallel` group.

A limit on the calls that run at the same time across runs, or across several sagas, is middleware that your application writes. For example, a buffered channel can hold one slot for each call: each call takes a slot and gives it back at its end. The rate limit of [Middleware recipes](middleware-recipes.md) limits the rate of the calls, not how many of them run at the same time. It shows the shape of such a middleware.

## With and without the limit

`ord-1` and `ord-3` run the same small order. `ord-1` has no limit, and `ord-3` has the limit 1. Both runs print the same result line: `completed`. Only the order of the attempts differs.

With the limit 1, the order is fixed. `ord-3` runs `reserve`, then `fraud-check`, then the pivot `charge`, then `ship`. The program prints it on every run.

With no limit, `reserve` and `fraud-check` run at the same time, so the order of their attempts depends on timing. That is why the program prints no attempt order for `ord-1`.

For `ord-2`, the limit 1 also fixes the failure. `reserve` succeeds first, then `fraud-check` fails, then the library compensates `reserve`. The `charge` step never runs.

A test that checks exact calls or events runs the saga with the limit 1. The [test suites](../glossary.md#test-suite) of `sagastest` add `sagas.WithMaxConcurrency(1)` to the saga that they build. [Test a saga](../core-model/test-a-saga.md) shows them.
