---
tags:
  - saga
  - pivot
---

# What is a saga

!!! info "Level: Basics"
    Before this page: nothing. Start here.

## The problem

A business operation often changes several systems. A sign-up for a hosted service, for example, creates an account, starts a server, charges a card and sends a welcome mail. No one database transaction covers all four systems. If the third call [fails](../glossary.md#failure), the first two already changed something.

## The saga idea

A [saga](../glossary.md#saga) splits the operation into [steps](../glossary.md#step). A step that changes something can have a [compensation](../glossary.md#compensation), a method that undoes its effect in business terms. If the run [stops](../core-model/steps-and-compensations.md#why-a-run-stops) before the [pivot](../glossary.md#pivot), the library runs the compensations of the steps that started, in reverse order.

A saga is not a database transaction. No lock holds the steps together, and other readers see the effect of each step as soon as it ends. The promise is smaller. A run ends in one of four ways. Every step is [done](../glossary.md#completed), or the part that ran is [undone](../glossary.md#compensated). Otherwise a compensation [did not succeed](../glossary.md#compensation-failed), or the run [stopped at or after the pivot, before the end](../glossary.md#incomplete). The last two wait for a person. The [result](../glossary.md#result) of `Run` also covers two rare cases: the [journal](../glossary.md#journal) did not record the end, or another call owns the [execution](../glossary.md#execution).

## The pivot

The pivot is the point of no return, one step that applies whole or not at all. If the run stops before it, the library undoes the steps that ran. If the pivot itself fails, it did not apply, so the library undoes the steps before it too. After the pivot [succeeds](../glossary.md#success), the library never undoes anything. It retries the remaining steps. If the run still stops, it stops incomplete for a person to finish.

## The promise holds while the process lives

The library keeps this promise while the process that runs the saga lives. If the process dies in the middle of a run, the execution stays half done, and the library does not resume it. The journal, the record of what a run intends and did, then shows a person what remains. This works only with a journal that keeps its [events](../glossary.md#event) outside the process. The default journal lives in memory and ends with the process.

## The shape of the library

You build a saga once with `sagas.New`. It checks the whole [definition](../glossary.md#definition) and returns every problem it finds as one error. The saga that it returns is fixed, and each call of `Run` starts a new execution of it. Many executions can run at the same time, so one saga value serves every request. A design that configures and runs one object in place cannot run it twice at once. `sagas` avoids that by keeping the definition apart from its runs.

Each saga has one [state](../glossary.md#state) type. Every step reads the state, and the output of a step goes into its own field of the state. The compiler checks that `Run` gets a pointer to the state of the saga. `New` checks every step as it builds the saga. Each step embeds the state type of the saga. Each output has exactly one field of its type in the state, and each step method has the right shape. `New` refuses a wrong definition, before any run.

The core imports only the Go standard library. A store, a transport or a telemetry system plugs in through a [port](../glossary.md#port), a small interface that the core defines and that you implement. So the library adds no vendor client to your project.

Each task has one way in the API. Every option of a saga carries the `With` prefix, such as `WithJournal` and `WithRecoveryTimeout`. You pass options to `New` after the [flow](../glossary.md#flow), and only the functions of the package make an `Option`. The steps are the content of the saga, so they carry no prefix.

Most values that you can configure have an exported constant for their default, such as `DefaultAttempts` and `DefaultRecoveryTimeout`. A zero value means that default, so `RetryPolicy{}` is the default policy. An option with no default, such as `WithMaxConcurrency`, is off until you set it. `New` refuses a value that it cannot use. A constant cannot change at run time, so no package can change a default for the whole program.

Every enum of the package is a string type whose value is its own lowercase text, such as `"forward-only"`. The text in a journal or a log reads without a table of names.

## Papers

The design follows these papers and articles:

- Garcia-Molina and Salem, ["Sagas"](https://www.cs.cornell.edu/andru/cs711/2002fa/reading/sagas.pdf) (1987), introduce the saga and its compensations.
- McCaffrey, Kingsbury and Narula, ["Distributed sagas"](https://github.com/aphyr/dist-sagas/blob/master/sagas.pdf) (2016), treat the [unknown](../glossary.md#unknown) [outcome](../glossary.md#outcome) of a call as a normal case.
- Sookocheff, ["Fault tolerance and data consistency using distributed sagas"](https://sookocheff.com/post/architecture/fault-tolerance-and-data-consistency-using-distributed-sagas/) (2018), describes the pattern for services.
- Mehrotra, Rastogi, Silberschatz and Korth, ["A transaction model for multidatabase systems"](https://doi.org/10.1109/ICDCS.1992.235055) (1992), give the terms compensatable, retriable and pivot.

This library maps the three terms of 1992 to the [compensable zone](../glossary.md#compensable-zone), the [forward-only zone](../glossary.md#forward-only-zone) and the pivot.

To write a saga, go to [your first saga](first-saga.md).
