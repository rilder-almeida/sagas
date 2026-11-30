---
tags:
  - saga
  - pivot
---

# What is a saga

!!! info "Level: Basics"
    Before this page: no other page.

## The problem

A business operation often changes several systems. A sign-up for a hosted service, for example, creates an account, starts a server, charges a card and sends a welcome mail. No one database transaction covers all four systems. If the third call fails, the first two already changed something.

## The saga idea

A [saga](../glossary.md#saga) splits the operation into [steps](../glossary.md#step). A step that changes something can have a [compensation](../glossary.md#compensation), a method that undoes its effect in business terms. If a step fails, the library runs the compensations of the steps that started, in reverse order.

A saga is not a database transaction. No lock holds the steps together, and other readers see the effect of each step as soon as it ends. The promise is smaller: when the run ends, either every step is done or the library undoes the part that ran, up to the pivot.

## The pivot

The [pivot](../glossary.md#pivot) is the point of no return, one step that applies whole or not at all. Before it, a failure undoes the steps that ran. If the pivot itself fails, it did not apply, so the library undoes the steps before it too. After the pivot succeeds, the library never undoes anything. It retries the remaining steps. If they still fail, the run stops [incomplete](../glossary.md#incomplete) for a person to finish.

## The promise holds while the process lives

The library keeps this promise while the process that runs the saga lives. If the process dies in the middle of a run, the execution stays half done, and the library does not resume it. The [journal](../glossary.md#journal), the record of what a run intends and did, then shows a person what remains. This works only with a journal that keeps its events outside the process. The default journal lives in memory and ends with the process.

## The shape of the library

You build a saga once with `sagas.New`. It checks the whole definition and returns every problem it finds as one error. The saga that it returns is fixed, and each call of `Run` starts a new execution of it. Many executions can run at the same time, so one saga value serves every request. A saga object that you configure and run in place cannot run twice at once.

Each saga has one state type. Every step reads the state, and the output of a step goes into its own field of the state. The compiler checks these types, so a type error does not wait for a run.

The core imports only the Go standard library. A store, a transport or a telemetry system plugs in through a [port](../glossary.md#port), a small interface that the core defines and that you implement. So the library adds no vendor client to your project.

Each task has one way in the API. Every option of a saga carries the `With` prefix, such as `WithJournal` and `WithRecoveryTimeout`. You pass options to `New` after the flow, and only the functions of the package make an `Option`. The steps are the content of the saga, so they carry no prefix.

Each value that you can configure has an exported constant for its default, such as `DefaultAttempts` and `DefaultRecoveryTimeout`. A zero value means the default, so `RetryPolicy{}` is the default policy. A constant cannot change at run time, so no package can change a default for the whole program.

Every enum of the package is a string type whose value is its own lowercase text, such as `"forward-only"`. The text in a journal or a log reads without a table of names.

## Papers

The design follows four papers and articles. Garcia-Molina and Salem introduce the saga and its compensations in ["Sagas"](https://www.cs.cornell.edu/andru/cs711/2002fa/reading/sagas.pdf) (1987). McCaffrey, Kingsbury and Narula treat the unknown outcome of a call as a normal case in ["Distributed sagas"](https://github.com/aphyr/dist-sagas/blob/master/sagas.pdf) (2016). Sookocheff describes the pattern for services in ["Fault tolerance and data consistency using distributed sagas"](https://sookocheff.com/post/architecture/fault-tolerance-and-data-consistency-using-distributed-sagas/) (2018). Mehrotra, Rastogi, Silberschatz and Korth give the terms compensatable, retriable and pivot in ["A transaction model for multidatabase systems"](https://doi.org/10.1109/ICDCS.1992.235055) (1992). This library maps them to the compensable zone, the forward-only zone and the pivot.

To write a saga, go to [your first saga](first-saga.md).
