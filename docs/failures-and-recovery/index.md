# Failures and recovery

A run of a [saga](../glossary.md#saga) can [stop](../core-model/steps-and-compensations.md#why-a-run-stops) before its end. This level tells you how the saga then reacts, and how it undoes the work. Read its pages in this order:

1. [Retries](retries.md) explains how a [step](../glossary.md#step) retries its calls, and why a caller sets a deadline.
2. [Parallel steps](parallel-steps.md) explains what happens to the other steps of a `Parallel` [group](../glossary.md#group), and what the [concurrency limit](../glossary.md#concurrency-limit) changes.
3. [The error of Run](the-error-of-run.md) shows how to read the [result](../glossary.md#result) of `Run`.
4. [When a compensation does not succeed](compensation-failures.md) explains what the library does with the other [compensations](../glossary.md#compensation), and what a person does next.
5. [The grace period](grace-period.md) gives the exact rules of the time that [recovery](../glossary.md#recovery) gets after the context of the caller ends.
6. [Middleware recipes](middleware-recipes.md) shows how [middleware](../glossary.md#middleware) wraps each call, with a rate limit and a circuit breaker.
