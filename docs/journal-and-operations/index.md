# Journal and operations

This level tells you how the [journal](../glossary.md#journal) records a run, and how you operate [sagas](../glossary.md#saga) in production. Read its pages in this order:

1. [The journal](the-journal.md) explains what the journal records, why the library writes to it before each call, and how far you can trust it.
2. [Write a journal](write-a-journal.md) shows how to write a journal that keeps its [events](../glossary.md#event) after the process ends, and how to prove it.
3. [A run that needs a person](a-run-that-needs-a-person.md) tells you what to read and what to do for a run that waits for a person.
4. [Observability](observability.md) shows how to log each [attempt](../glossary.md#attempt) and how to watch the events with an [observer](../glossary.md#observer).
5. [Trace a saga](tracing.md) tells you where the spans of a trace go.
6. [Compatibility](compatibility.md) explains what each release can change, and what to do before an upgrade.
