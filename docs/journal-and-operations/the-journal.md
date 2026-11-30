---
tags:
  - journal
  - event
---

# The journal

!!! info "Level: Journal and operations"
    Before this page: [The error of Run](../failures-and-recovery/the-error-of-run.md) and [When a compensation does not succeed](../failures-and-recovery/compensation-failures.md).

This page explains what the [journal](../glossary.md#journal) records, why the library writes to it before each call, and how far you can trust it.

## What the journal records

The journal is the append-only record of what an [execution](../glossary.md#execution) intends and did. Each record is an [event](../glossary.md#event). The library never removes, changes or acknowledges an event. The journal is a [port](../glossary.md#port): `sagas.Journal` has one method, `Append`.

Each run begins with the [saga-started event](../glossary.md#saga-started-event). Each [step](../glossary.md#step) then gets a `step-started` event before its call, and one event for its [outcome](../glossary.md#outcome) after the call. A [skipped step](../glossary.md#skipped-step) gets one `step-skipped` event instead. Each [compensation](../glossary.md#compensation) gets the same pair of events, or one `compensation-blocked` or `compensation-failed` event. If the journal records the end, the last event is `saga-finished` or `saga-suspended`. A [suspended](../glossary.md#suspended) run, one that waits for a person, ends with `saga-suspended`. [How a run ends](../core-model/the-pivot.md#how-a-run-ends) gives the four ends. It also gives the two rare cases: the journal did not record the end, or another call owns the execution. In both cases, no end event follows.

A run writes events and never reads them back. Your own code reads them through `sagas.EventReader`, a second port with one method, `Events`.

## Why the library writes first

The library writes the intent of each call before it runs the call. If the journal does not store the intent, the call does not run. So the journal never misses a call that ran.

If the journal does not store the outcome of a step, the library counts the step as [unknown](../glossary.md#unknown). Before the [pivot](../glossary.md#pivot), it then undoes the step with the others. A pivot that [failed](../glossary.md#failure) is the one exception. A failure means that the pivot did not apply. The pivot counts as failed whether or not the journal stores its event.

The append of the start or the end of a compensation can return an error. That compensation then does not [succeed](../glossary.md#success), unless a resend of that same event succeeds right after. [The cases](../failures-and-recovery/compensation-failures.md#the-cases) lists it with the others.

The other design goes on in memory while the journal is down. It leaves a silent gap in the record, and a person who reads the journal later sees less than what happened.

## One writer for each execution

Each event carries a sequence number in `Event.Seq`, from 1 in each execution, and a [writer token](../glossary.md#writer-token). The journal stores an event only at the next number of its execution. This rule is the [expected sequence](../glossary.md#expected-sequence).

If the number holds a different event, the journal refuses the event. At number 1, the error wraps `sagas.ErrExecutionExists`. At a later number, it wraps `sagas.ErrConcurrentWriter`. The [writer](../glossary.md#writer) that gets the refusal stops and undoes nothing after the refusal, because the other writer owns the execution. A compensation that ended before the refusal stays done.

The rule is a condition on the write. It is not an acknowledgment.

## The resend

If `Append` returns an error, the library does not know whether the journal stored the event. A lost reply looks the same as a lost write. So before its next append, the library sends the exact same event again. This is the [resend](../glossary.md#resend). If the journal holds that event already, it stores nothing and returns `nil`. `sagas.SameEvent` tells whether two events are the same.

```mermaid
sequenceDiagram
  participant Run
  participant Journal
  Run->>Journal: Append event 4
  Note over Journal: stores event 4
  Journal--xRun: error, the reply is lost
  Run->>Journal: resend event 4
  Journal-->>Run: nil, nothing new stored
  Run->>Journal: Append event 5
  Journal-->>Run: nil
```

A resend can store a `step-started` event for a step that never ran, because the call waits for its intent. The library then appends a [closing failure](../glossary.md#closing-failure) for that step. So the record does not show a call that did not happen.

## When the result owes more than the journal

After an append that returned an error, the [result](../glossary.md#result) of `Run` and the journal can disagree. `RunError.Pending` can list more [pending](../glossary.md#pending) steps than the journal shows, and never fewer. The library keeps each decision that it made. The other design changes an earlier decision to match a late event. But a [`BlockAll`](../glossary.md#blockall) policy that already [blocked](../glossary.md#block) the other compensations cannot take that back.

A repeat of a compensation that the journal shows as done is safe. Each compensation must be idempotent: a second call has the same effect as the first.

One shape of the journal looks odd. A compensation succeeds, but the append of its end returns an error, and the resend right after it returns an error too. The library then counts that compensation as one that does not succeed, and the run ends [compensation failed](../glossary.md#compensation-failed). A later append resends the event, and this time the journal stores it. So the journal can end with `saga-suspended` while it shows a `compensation-succeeded` event for each [compensable step](../glossary.md#compensable-step) that ran, and nothing owed. The result of `Run` still lists the step in `Pending`. This is one case of the rule above: the result owes more than the journal.

One case goes the other way. A resend stores the `step-started` event of a step that never ran, and the append of its closing failure returns an error. If no later append stores that closing failure, the journal shows a step that started and has no end. Its outcome looks unknown. Here the result of `Run` is the accurate source, because the step never ran. Before you repeat such a step from the journal, read the result of `Run`.

## While the process lives

The library keeps the [four ends of a run](../core-model/the-pivot.md#how-a-run-ends) only while the process that calls `Run` lives. If the process stops before `Run` returns, nothing undoes the steps that ran, and the execution stays half done. The library has no call that resumes an execution. A person reads the journal to see what remains. [A run that needs a person](a-run-that-needs-a-person.md) shows how.

## What the journal holds

The journal receives the [state](../glossary.md#state). The saga-started event holds each field of the state. Each `step-succeeded` event holds the output of its step. So the journal can hold the data of your customers, such as names and addresses. Encrypt the journal at rest. The library adds no encryption.

A field tagged `sagas:"secret"` appears in each event with its name and no value. The library puts its value in the secret store, the port `sagas.SecretStore`, before it appends the event that names the field. An [observer](../glossary.md#observer), the `sagas.Slog` [middleware](../glossary.md#middleware) and the text of an error never show the value. If the secret store does not store the value, the library counts it as an append that returned an error.

A value that you derive from a secret is a new field, such as the last four digits of a card number. Tag that field too, or the journal holds its value in clear.

Without `sagas.WithSecretStore`, a run keeps its secret values in a `sagas.MemorySecretStore`, only for the length of the run. If your journal outlives the process, give the [saga](../glossary.md#saga) a secret store that outlives it too. The key of a secret value names the execution, the writer token, the sequence number of the event and the field. So the journal and the secret store together hold every value of the state, and a reader that has both can rebuild it.

Each event names a field of the state by its Go name. [Compatibility](compatibility.md#a-renamed-state-field) explains what a rename does to old events.
