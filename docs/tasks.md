# Tasks

This page lists each task as a question, with the level of the page that answers it. Each example program of the repository is here too, next to the question that it answers. To learn the levels in order, start with [the basics](basics/index.md) instead.

## Basics

- How do I write and run my first [saga](glossary.md#saga)? Read [Your first saga](basics/first-saga.md). The program is `examples/quickstart`.

## Core model

- How do I build a saga that calls several services, and watch it undo a [step](glossary.md#step)? Read [Book a trip](core-model/book-a-trip.md). The program is `examples/trip`.
- How do I run a step only for some requests? Read [Run a step only for some requests](core-model/conditional-steps.md). The program is `examples/signup-referral`.
- How do I write a countermeasure for each anomaly of a saga with no isolation? Read [Isolation](core-model/isolation.md#write-the-countermeasures).
- How do I give my [fakes](glossary.md#fakes) to a [test suite](glossary.md#test-suite)? Read [Test a saga](core-model/test-a-saga.md#how-do-i-give-my-fakes-to-a-test-suite). The tests are in `examples/trip/trip_test.go`.
- How do I prove the [compensations](glossary.md#compensation)? Read [Test a saga](core-model/test-a-saga.md#how-do-i-prove-the-compensations).
- How do I prove the [pivot](glossary.md#pivot) and the steps after it? Read [Test a saga](core-model/test-a-saga.md#how-do-i-prove-the-pivot-and-the-steps-after-it).
- How do I read an error of a test suite? Read [Test a saga](core-model/test-a-saga.md#how-do-i-read-an-error-of-a-test-suite).
- How do I inject a fault in my own test? Read [Test a saga](core-model/test-a-saga.md#inject-a-fault-in-your-own-test).
- How do I run the cases from my own runner? Read [Test a saga](core-model/test-a-saga.md#run-the-cases-from-your-own-runner).

## Failures and recovery

- How do I retry the calls of a step? Read [Retries](failures-and-recovery/retries.md). The program is `examples/flaky-payments`.
- How do I size the retries? Read [Retries](failures-and-recovery/retries.md#size-the-retries).
- How do I set a deadline on the context of the caller? Read [Retries](failures-and-recovery/retries.md#set-a-deadline-on-the-context-of-the-caller).
- If a step of a parallel [group](glossary.md#group) stops the run, what happens? Read [Parallel steps](failures-and-recovery/parallel-steps.md#when-a-parallel-step-does-not-succeed). The program is `examples/order`.
- How do I limit how many steps run at the same time? Read [Parallel steps](failures-and-recovery/parallel-steps.md#the-concurrency-limit).
- How do I read the error that `Run` returns? Read [The error of Run](failures-and-recovery/the-error-of-run.md#read-the-error). The program is `examples/order`.
- If one compensation does not [succeed](glossary.md#success), what happens to the others? Read [When a compensation does not succeed](failures-and-recovery/compensation-failures.md). The program is `examples/deadline`.
- How long does a run go on after the context of the caller ends? Read [The grace period](failures-and-recovery/grace-period.md). The program is `examples/deadline`.
- How do I limit how fast calls start? Read [Middleware recipes](failures-and-recovery/middleware-recipes.md#how-do-i-limit-how-fast-calls-start). The program is `examples/flaky-payments`.
- How do I pause the calls to a broken service? Read [Middleware recipes](failures-and-recovery/middleware-recipes.md#how-do-i-pause-the-calls-to-a-broken-service).

## Journal and operations

- How do I write a [journal](glossary.md#journal) that keeps its [events](glossary.md#event) after the process ends? Read [Write a journal](journal-and-operations/write-a-journal.md). The program is `examples/filejournal`.
- How do I write `Append`? Read [Write a journal](journal-and-operations/write-a-journal.md#how-do-i-write-append).
- How do I write `Events`? Read [Write a journal](journal-and-operations/write-a-journal.md#how-do-i-write-events).
- How do I give the journal to a saga? Read [Write a journal](journal-and-operations/write-a-journal.md#how-do-i-give-the-journal-to-a-saga).
- How do I prove the journal? Read [Write a journal](journal-and-operations/write-a-journal.md#how-do-i-prove-the-journal).
- How do I log each [attempt](glossary.md#attempt)? Read [Observability](journal-and-operations/observability.md#how-do-i-log-each-attempt). The program is `examples/observability`.
- How do I watch the events? Read [Observability](journal-and-operations/observability.md#how-do-i-watch-the-events).
- How do I read the observed events? Read [Observability](journal-and-operations/observability.md#how-do-i-read-the-observed-events).
- How do I trace each attempt? Read [Trace a saga](journal-and-operations/tracing.md#how-do-i-trace-each-attempt). The program is `examples/observability`.
- How do I trace a whole run? Read [Trace a saga](journal-and-operations/tracing.md#how-do-i-trace-a-whole-run).
- What do I do before I upgrade the library? Read [Compatibility](journal-and-operations/compatibility.md#before-you-upgrade).
- How do I rename a field of the [state](glossary.md#state)? Read [Compatibility](journal-and-operations/compatibility.md#a-renamed-state-field).
- What do I do after `ErrConcurrentWriter`? Read [A run that needs a person](journal-and-operations/a-run-that-needs-a-person.md#what-do-i-do-after-errconcurrentwriter).

Two of the [four ends of a run](core-model/the-pivot.md#how-a-run-ends) wait for a person:

- How do I finish an [incomplete](glossary.md#incomplete) run? Read [A run that needs a person](journal-and-operations/a-run-that-needs-a-person.md#how-do-i-finish-an-incomplete-run). The program is `examples/operator`.
- How do I finish a run whose compensation did not succeed? Read [A run that needs a person](journal-and-operations/a-run-that-needs-a-person.md#how-do-i-finish-a-run-whose-compensation-did-not-succeed).
