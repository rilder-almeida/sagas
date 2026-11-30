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

The field tagged `sagas:"id"` holds the [execution ID](../glossary.md#execution-id). Here it is the trip ID, so two requests for `trip-42` name the same [execution](../glossary.md#execution). Each output has its own named type, such as `flightID`, and exactly one field of the state holds it. [The state](the-state.md) explains these rules.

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

`sagas.New` builds the saga from the flow. `Run` runs one execution on a pointer to the state. The `report` function prints how each run ended. For a run that began and did not complete, the [result](../glossary.md#result) is a `*sagas.RunError`, and `report` prints its `Kind` and its `Pending` field. An error before the [saga-started event](../glossary.md#saga-started-event) is stored returns as it is, and `report` returns it in the `default` case of its `switch`. [How a run ends](the-pivot.md#how-a-run-ends) lists the four kinds of end.

## What happened

For `trip-42`, each of the four steps succeeded, so the run completed.

For `trip-43`, the `flight` step succeeded. The `hotel` step asked for a room in Porto and got `errNoRooms`. The permanent error stopped the retries, and the step [failed](../glossary.md#failure) before the pivot. The library then ran the compensations of the started steps in reverse order: first `hotel`, then `flight`. The hotel never booked, so its compensation got `errNotFound` and returned `nil`. Each compensation succeeded, so the run ended [compensated](../glossary.md#compensated) with no [pending](../glossary.md#pending) step. The `charge` step never ran, so the card was never charged.

## 6. Break a step on purpose

The tests of the program break the trip on purpose with faults from `sagastest`. A fault is [middleware](../glossary.md#middleware), a value that wraps each call of a step. You give it to `sagas.New` with `sagas.WithMiddleware`.

The function `tryTrip` runs the first trip with the faults that it gets. A `sagastest.Recorder` records each call. Then `tryTrip` prints how the run ended, each call, and the number of booked flights.

??? example "The function that runs one trip with faults, and its helpers"

    ```go
    --8<-- "examples/trip/trip_test.go:try-trip"
    ```

    ```go
    --8<-- "examples/trip/services.go:held"
    ```

    ```go
    --8<-- "examples/trip/trip_test.go:err-hotel-down"
    ```

Each scenario below is a Go `Example` function. `go test` runs it and compares what it prints with its `// Output:` comment, so every test run compares each output on this page. Each line of a call shows the step, the [phase](../glossary.md#phase), the attempt number and the error. The phase names the method that ran: `execute`, `pivot` or `compensate`. `<nil>` means that the call succeeded.

### A clean run

```go
--8<-- "examples/trip/trip_test.go:example-clean"
```

With no fault, each step runs once, and the run completes. One flight stays booked.

### The hotel fails

```go
--8<-- "examples/trip/trip_test.go:example-hotel-down"
```

`sagastest.Fail` returns an error from the `hotel` step without a call to the service. `sagastest.OnPhase(sagas.PhaseExecute)` limits the fault to the [action](../glossary.md#action), so the compensation of the hotel still runs. The `hotel` step failed three times, because a step makes three attempts by default. The library then compensated `hotel` and `flight`, in reverse order, and no flight stays booked. [Steps and compensations](steps-and-compensations.md#when-a-compensation-runs) explains which steps the library compensates.

### The reply of the flight gets lost

```go
--8<-- "examples/trip/trip_test.go:example-lost-reply"
```

`sagastest.Unknown` calls the step, and then returns `context.DeadlineExceeded`, so the reply looks lost. The booking landed, but the saga does not know it: the [outcome](../glossary.md#outcome) is [unknown](../glossary.md#unknown). `sagastest.OnAttempts(1)` limits the fault to the first attempt. The second attempt sends the same idempotency key, so the airline returns the first booking and books nothing new. One flight stays booked. [Idempotency](idempotency.md) explains the key.

### The email step panics

```go
--8<-- "examples/trip/trip_test.go:example-crash"
```

`sagastest.Panic` calls the step and then panics. The email went out, but the saga does not know it. A panic stops the retries at once, because a retry only repeats a defect in the code. The `email` step comes after the pivot, so the library undoes nothing. The run ends [incomplete](../glossary.md#incomplete), with `email` pending, and a person must find out whether the email went out. [The pivot](the-pivot.md#after-the-pivot) explains why.

## Run the tests

The program has tests in `examples/trip/trip_test.go`. From the root of the repository, run them:

```console
$ go test ./examples/trip
ok  	github.com/rilder-almeida/sagas/examples/trip	0.363s
```

The tests also run the [test suites](../glossary.md#test-suite) of `sagastest` on the trip. [Test a saga](test-a-saga.md) shows that file, and how to write the same tests for your own saga.

Next, read [steps and compensations](steps-and-compensations.md).
