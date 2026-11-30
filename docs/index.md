# sagas

`sagas` is a Go library that runs a saga. A [saga](glossary.md#saga) is a series of [steps](glossary.md#step). If the run [stops](core-model/steps-and-compensations.md#why-a-run-stops) before the [pivot](glossary.md#pivot), `sagas` undoes the steps that ran. If an undo does not succeed, the run stops and waits for a person to [repair](glossary.md#compensation-failed) it. Past the pivot, it never undoes. It retries the remaining steps. If the run still stops, it stops [incomplete](glossary.md#incomplete) for a person to finish.

To learn in order, start with [the basics](basics/index.md) and read each level in turn. If you have a task, find the page that answers your question in [the task list](tasks.md).
