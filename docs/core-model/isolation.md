---
tags:
  - isolation
  - saga
---

# Isolation

!!! info "Level: Core model"
    Before this page: [The pivot](the-pivot.md), [The state](the-state.md).

This page explains what a [saga](../glossary.md#saga) gives up with no isolation, and the three anomalies that follow. It then shows how to write a countermeasure for each anomaly with [steps](../glossary.md#step) and [zones](../glossary.md#zone).

## A saga has no isolation

A database transaction can hide its changes from other readers until it ends. A saga cannot. Each step changes an outside service at once, and every other reader of that service sees the change. If the saga later undoes the step, its [compensation](../glossary.md#compensation) runs with no notice to the readers that saw the first effect.

Inside one run, the library keeps the steps apart. A step never reads the output of a [sibling](../glossary.md#sibling). Two steps that run at the same time never write the same field of the [state](../glossary.md#state). The anomalies on this page happen between two runs, or between a run and any other reader of the same service.

## The three anomalies

- Lost update. Two sagas read the same value, and each one writes a new value from what it read. The second write erases the first one. Example: two trips read the free rooms of a hotel as 2, and each one writes 1. Two rooms are taken, but the count says 1.
- Dirty read. A saga reads a value that another saga wrote and then undoes. Example: trip A takes the last room in Lisbon. Trip B reads no free room and refuses its customer. Then the charge of trip A [fails](../glossary.md#failure), and its compensation frees the room. Trip B refused a customer for a room that was free in the end.
- Fuzzy read, also called a nonrepeatable read. Two steps of one saga read the same value and get different answers, because another saga changed it between the reads. Example: one step reads the price of a room, and a later step charges that price. Between the two steps, the hotel changes the price.

## Write the countermeasures

The library puts no countermeasure in its core, because each one depends on the data of your application. You write each one with steps and zones.

### Semantic lock

A semantic lock is a mark of work in progress that a step sets on a record and a later step clears. Other sagas that see the mark wait, or refuse.

1. In the [compensable zone](../glossary.md#compensable-zone), a step sets the mark on the record, for example a room as held. Its compensation clears the mark.
2. A step in the [forward-only zone](../glossary.md#forward-only-zone) turns the mark into the final value, for example the room as booked.
3. Every other saga that reads the record treats a held record as taken.

A semantic lock answers the dirty read and the lost update. Another saga that sees the mark does not read the value or write over it until the mark clears. A saga that the library undoes leaves no final value behind, only a mark that its compensation clears. This pairing is the reasoning of this page, not a statement of the sources below.

### Pessimistic view

A pessimistic view puts a risky update after the [pivot](../glossary.md#pivot). The library never undoes a step in the forward-only zone. So a value that such a step writes is never taken back, and no other saga can read a value that disappears later.

For example, a step that credits loyalty points to the customer goes after the charge, not before it. If the charge fails, the library never credited the points, so no other saga saw them.

A pessimistic view answers the dirty read. The Azure saga pattern page gives this pairing.

### Reread

A reread checks the data again before a write. The step that writes reads the value again, at the moment of the write, and compares it with the value that the saga used.

1. A step reads the price and puts it into the state.
2. The step that charges reads the price again from the service.
3. If the two prices differ, the step returns an error wrapped with `sagas.Permanent`, which stops its retries. If the step is the pivot or comes before it, the library then compensates the steps that ran. After the pivot, the run stops [incomplete](../glossary.md#incomplete) instead. Unlike the reread that the Azure page describes, a step cannot restart the saga.

A reread answers the fuzzy read, because the step acts only on a value that is the same at the moment of the write. Some services take the value that the step read together with the write. If that value changed, they refuse the write. With such a service, a reread also answers the lost update, because a service refuses a write over a changed value. These pairings are the reasoning of this page, not a statement of the sources below.

## Sources

- Garcia-Molina and Salem, ["Sagas"](https://www.cs.cornell.edu/andru/cs711/2002fa/reading/sagas.pdf) (1987), note that a compensation runs with no notice to the readers that saw the first effect.
- Microsoft, ["Saga design pattern"](https://learn.microsoft.com/en-us/azure/architecture/patterns/saga), gives the names of the three anomalies and of the countermeasures. It also pairs the pessimistic view with the dirty read.
- Kleppmann, *Designing Data-Intensive Applications*, chapter 7, explains what the lost update, the dirty read and the read skew are. The fuzzy read is the Azure name for the read skew.
