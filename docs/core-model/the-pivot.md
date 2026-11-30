---
tags:
  - pivot
  - zone
---

# The pivot

!!! info "Level: Core model"
    Before this page: [Steps and compensations](steps-and-compensations.md).

This page explains the [pivot](../glossary.md#pivot), the two [zones](../glossary.md#zone) around it, and what the library does at each side of it.

## A step that you cannot undo

Some effects have no undo. A payment that left the bank, an email that went out, a parcel that shipped: a [compensation](../glossary.md#compensation) for these effects is only a new fact, and sometimes no such fact exists. The pivot is the [step](../glossary.md#step) where a [saga](../glossary.md#saga) passes this point of no return. Its call is atomic: it applies whole or not at all. In the trip, the `charge` step is the pivot.

## The zones

The pivot splits a saga into two zones:

- The [compensable zone](../glossary.md#compensable-zone) holds the steps before the pivot. In a saga with no pivot, it holds every step.
- The [forward-only zone](../glossary.md#forward-only-zone) holds the steps after the pivot.

```mermaid
flowchart LR
  subgraph compensable [Compensable zone]
    flight --> hotel
  end
  charge{{"charge (pivot)"}}
  subgraph forward [Forward-only zone]
    email
  end
  hotel --> charge
  charge --> email
```

## Before the pivot

If the run [stops](steps-and-compensations.md#why-a-run-stops) before the pivot, the library runs the compensations of the started steps in reverse order. If the pivot itself [fails](../glossary.md#failure) after its [attempts](../glossary.md#attempt), it did not apply, so the library undoes the compensable zone too.

## At the pivot

An [unknown](../glossary.md#unknown) [outcome](../glossary.md#outcome) of the pivot is different from a failure. Nobody knows whether the pivot applied, so the library never undoes it. It retries the pivot under `Pivot.RetryPolicy`, with the same [idempotency key](../glossary.md#idempotency-key), so a service that honors the key applies the pivot only once. A cancel in the middle of a pivot leaves its outcome unknown. So these retries go on for the [grace period](../glossary.md#grace-period) after the context of the caller ends. If the attempts run out, the run ends [incomplete](../glossary.md#incomplete), with the pivot [pending](../glossary.md#pending) and no compensation.

## After the pivot

After the pivot [succeeds](../glossary.md#success), the library never undoes anything. It retries each remaining step under `Step.RecoveryPolicy`, whose zero value sets no limit on the attempts. A [permanent error](../glossary.md#permanent-error), a panic or the end of the grace period stops the retries of a step. If the last attempt that `RecoveryPolicy.Attempts` allows does not succeed, the retries stop too. The run then [stops](steps-and-compensations.md#why-a-run-stops) incomplete, and a person must finish the remaining steps.

So the steps of the forward-only zone must be idempotent: a second call has the same effect as the first one. [Idempotency](idempotency.md) explains how a step does it.

## How a run ends

A run ends in one of four ways:

1. Every step is done, and the run is [completed](../glossary.md#completed).
2. The part that ran is undone, and the run is [compensated](../glossary.md#compensated).
3. A compensation did not succeed, and the run ends [compensation failed](../glossary.md#compensation-failed).
4. The run stopped at or after the pivot, before the end, and it is incomplete.

The last two wait for a person. The [result](../glossary.md#result) of `Run` also covers two rare cases: the [journal](../glossary.md#journal) did not record the end, or another call owns the [execution](../glossary.md#execution).

## The rules that `New` enforces

`sagas.New` refuses a saga that breaks one of these rules:

- A saga has at most one pivot.
- Every other step comes before the pivot or after it in the [flow](../glossary.md#flow).
- The pivot has no `Compensate` and no [`Enabled`](../glossary.md#enabled).
- No step after the pivot has `Compensate`.

`New` refuses a wrong saga, so no surprise waits at run time.

## One kind of step

[The 1992 paper on multidatabase transactions](../basics/what-is-a-saga.md#papers) names three kinds of step: compensatable, pivot and retriable. This library has no separate retriable kind. A step is retriable because it sits in the forward-only zone, and the flow already shows that place. A separate kind adds a term for a position that the flow already gives.
