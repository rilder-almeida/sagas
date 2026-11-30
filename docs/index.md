# sagas

`sagas` is a Go library that runs a saga. A [saga](glossary.md#saga) is a series of steps. When a step fails or ends unknown, `sagas` undoes the steps that ran. If an undo fails or ends unknown too, the run stops and waits for a person to [repair](glossary.md#compensation-failed) it. Past the [pivot](glossary.md#pivot), it never undoes. It retries the remaining steps. If they still fail or end unknown, the run stops [incomplete](glossary.md#incomplete) for a person to finish.

To learn in order, start with [the basics](basics/index.md) and read each level in turn. If you have a task, find the page that answers your question in [the task list](tasks.md).
