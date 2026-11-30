---
tags:
  - idempotency
  - step
---

# Idempotency

!!! info "Level: Core model"
    Before this page: [Steps and compensations](steps-and-compensations.md).

This page explains why the library can call a [step](../glossary.md#step) method twice. It also explains how the [idempotency key](../glossary.md#idempotency-key) lets a service see the repeat.

## A call can run twice

Not every [action](../glossary.md#action) and [compensation](../glossary.md#compensation) runs. A [skipped step](../glossary.md#skipped-step) never runs, a step does not start after an earlier step [failed](../glossary.md#failure) or ended [unknown](../glossary.md#unknown), and a [completed](../glossary.md#completed) run runs no compensation. When the library calls a method that runs, it can call it more than once. A retry after a timeout repeats a call. A compensation after an [unknown](../glossary.md#unknown) [outcome](../glossary.md#outcome) runs although the action perhaps never applied. The library cannot know whether the first call changed anything outside. So it asks one thing of each step method: a second call has the same effect as the first one. This property is idempotency.

## The key

The library gives each step an idempotency key. A step method reads it with `sagas.IdempotencyKey(ctx)`, and [middleware](../glossary.md#middleware) reads it with `info.IdempotencyKey()`. The key has the form `saga/execution/step`: the name of the [saga](../glossary.md#saga), the [execution ID](../glossary.md#execution-id) and the name of the step, joined with `/`. In the trip, the `flight` step of `trip-42` gets the key `trip/trip-42/flight`.

The key is the same on every [attempt](../glossary.md#attempt) of the step. A step that sends the key to its service lets the service see a repeat and return its first answer. The key is also the same in the compensation of the step, so the compensation finds the effect to undo with it. The `flight` compensation of the trip cancels by the key, not by the flight ID in the [state](../glossary.md#state). If the reply of the airline got lost, the state holds no flight ID, but the key still finds the booking.

The execution ID comes from the state, so a repeated request gets the same key. Use a business value, such as an order number, for the execution ID. A random ID makes each request a new [execution](../glossary.md#execution) with a new key. The saga name is in the key, so two sagas that share a business ID and a step name still send two different keys.

## A separate key for the undo request

Some providers refuse a key that comes back with other parameters. Stripe is one. It compares each request with the first request of its key. If the parameters differ, it returns an error. A charge and its refund are two requests with different parameters. If the compensation sends the key of its step on the refund, Stripe refuses it.

For such a provider, the compensation sends the key plus a suffix on the undo request. For the `hotel` step of the trip, that key is `trip/trip-42/hotel/compensate`. It still uses the plain key to find the effect to undo.

## The retention window

A provider keeps a key only for a time, its retention window. Stripe can drop a key once the key is 24 hours old, and a request with that key after that is a new request. A repeat that comes after the window is then not a repeat to the provider. It can apply the effect a second time. A person can finish a run by hand the next day, after the window of the provider. If a step can run again that late, the step must find the first effect another way, such as a search by its own reference.

## The three compensation cases

A compensation must be correct in three cases. Each case can happen in production.

1. The action never applied. The call timed out or failed before it changed anything, and the compensation still runs. It finds nothing and returns `nil`. The trip services answer `errNotFound` for this case, and the compensation returns `nil` for that answer.
2. The compensation runs twice. A retry repeats it, and the second run has the same effect as the first.
3. The action lands after its compensation. A slow call that the library gave up on still reaches the service later. The compensation tolerates this, usually because the service refuses an action whose key it already canceled. The trip services answer `errCanceled` for this case.

`sagastest` runs the three cases on each compensation of your saga, as [Test a saga](test-a-saga.md) shows.

## Sources

- Stripe, [Idempotent requests](https://docs.stripe.com/api/idempotent_requests): the parameter check and the 24 hour window.
- McCaffrey, Kingsbury and Narula, ["Distributed sagas"](https://github.com/aphyr/dist-sagas/blob/master/sagas.pdf) (2016), treat the unknown outcome of a call as a normal case.
