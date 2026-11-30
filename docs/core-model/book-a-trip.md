---
tags:
  - saga
  - step
  - compensation
  - pivot
---

# Book a trip

!!! info "Level: Core model"
    Before this page: [Your first saga](../basics/first-saga.md).

In this tutorial, you run a program that books a trip with a [saga](../glossary.md#saga). It books a flight and a hotel, charges a card and sends an email. The first trip [completes](../glossary.md#completed). The second trip gets no hotel, and the library undoes the flight. The program is `examples/trip` in the repository.

## Run the program

From the root of a clone of the repository, run the program:

```console
$ go run ./examples/trip
trip-42: completed
trip-43: compensated, pending: []
```

The rest of this page walks through that program part by part.

## 1. The services

The trip calls four outside services. The program uses four stand-ins that keep their data in memory: `airline`, `hotels`, `payments` and `mailer`.

??? example "The four services"

    ```go
    --8<-- "examples/trip/services.go:fakes"
    ```

You need five facts about them:

- Each booking call takes a key. A second call with the same key returns the first booking and books nothing new.
- If the city has no free room, `hotels.Book` returns `errNoRooms`.
- If the amount is above the card limit, `payments.Charge` returns `errOverLimit`. If the address is empty, `mailer.Send` returns `errNoAddress`.
- `airline.Cancel` and `hotels.Cancel` cancel the booking of a key. For a key that never booked, they return `errNotFound`.
- After a cancel of a key, a booking call with that key returns `errCanceled`.

## 2. The state

The [state](../glossary.md#state) holds the trip request, and one field for the output of each [step](../glossary.md#step).

```go
--8<-- "examples/trip/trip.go:state"
```

The field tagged `sagas:"id"` holds the [execution ID](../glossary.md#execution-id). Here it is the trip ID, so two requests for `trip-42` name the same [execution](../glossary.md#execution). Each output has its own named type, such as `flightID`, and exactly one field of the state holds it. The state page, later on this level, explains these rules.

## 3. The steps

??? example "The four steps"

    ```go
    --8<-- "examples/trip/trip.go:steps"
    ```

The trip has four steps, in this order:

1. The `flight` step books a seat. Its [compensation](../glossary.md#compensation) cancels the seat.
2. The `hotel` step books a room. Its compensation cancels the room.
3. The `charge` step charges the card. It embeds `sagas.Pivot`, so it is the [pivot](../glossary.md#pivot). It has no compensation.
4. The `email` step sends a confirmation. It runs after the pivot, so it has no compensation.

Each step sends `sagas.IdempotencyKey(ctx)` to its service. This [idempotency key](../glossary.md#idempotency-key) is the same on every [attempt](../glossary.md#attempt) of the step and on its compensation. So a repeated call finds the first booking, and the compensation cancels by the key, not by an ID in the state. [Idempotency](idempotency.md) explains why.

If the airline answers `errNotFound`, the flight never booked. The compensation then has nothing to cancel, so it returns `nil`.

If another attempt cannot [succeed](../glossary.md#success), a step wraps the error with `sagas.Permanent`. That [permanent error](../glossary.md#permanent-error) stops the retries at once. A city with no free room still has none a moment later, and a canceled key stays canceled.

[Steps and compensations](steps-and-compensations.md) explains the parts of a step.

## 4. The flow

```go
--8<-- "examples/trip/trip.go:saga"
```

`sagas.Sequence` builds a [flow](../glossary.md#flow) that runs the four steps one after another. The `services` value holds the four services and that flow. Lisbon has two free rooms. Porto has none.

## 5. The runs

??? example "Two trips and their report"

    ```go
    --8<-- "examples/trip/trip.go:run"
    ```

`sagas.New` builds the saga from the flow. `Run` runs one execution on a pointer to the state. The `report` function prints how each run ended. For a run that did not complete, the [result](../glossary.md#result) is a `*sagas.RunError`, and `report` prints its `Kind` and its `Pending` field. [How a run ends](the-pivot.md#how-a-run-ends) lists the four kinds of end.

## What happened

For `trip-42`, each of the four steps succeeded, so the run completed.

For `trip-43`, the `flight` step succeeded. The `hotel` step asked for a room in Porto and got `errNoRooms`. The permanent error stopped the retries, and the step [failed](../glossary.md#failure) before the pivot. The library then ran the compensations of the started steps in reverse order: first `hotel`, then `flight`. The hotel never booked, so its compensation got `errNotFound` and returned `nil`. Each compensation succeeded, so the run ended [compensated](../glossary.md#compensated) with no [pending](../glossary.md#pending) step. The `charge` step never ran, so the card was never charged.

## Run the tests

The program has tests in `examples/trip/trip_test.go`. From the root of the repository, run them:

```console
$ go test ./examples/trip
ok  	github.com/rilder-almeida/sagas/examples/trip	0.363s
```

The tests inject a failure, a lost reply and a panic into the trip, and they run the test suites of `sagastest` on it. The page on testing a saga, later on this level, shows that file, and how to write the same tests for your own saga.

Next, read [steps and compensations](steps-and-compensations.md).
