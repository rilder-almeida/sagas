---
tags:
  - journal
  - testing
---

# Write a journal

!!! info "Level: Journal and operations"
    Before this page: [The journal](the-journal.md) and [Test a saga](../core-model/test-a-saga.md).

This page shows how to write a [journal](../glossary.md#journal) that keeps its [events](../glossary.md#event) after the process ends. The code comes from `examples/filejournal`. It writes one file of JSON lines for each [execution](../glossary.md#execution).

## Run the program

The program runs a booking [saga](../glossary.md#saga) on the file journal. Then it reads the events back and counts each kind:

```go
--8<-- "examples/filejournal/journal.go:saga"
```

??? example "The rest of the program"

    ```go
    --8<-- "examples/filejournal/journal.go:state"
    ```

    ```go
    --8<-- "examples/filejournal/journal.go:steps"
    ```

    ```go
    --8<-- "examples/filejournal/journal.go:run"
    ```

From the root of a clone of the repository, run the program:

```console
$ go run ./examples/filejournal
saga-finished: 1
saga-started: 1
step-started: 3
step-succeeded: 3
```

The journal value holds a lock and an `os.Root`, the directory of the files:

```go
--8<-- "examples/filejournal/journal.go:journal"
```

## How do I write `Append`?

The library calls `Append` once for each event, and once more for a [resend](../glossary.md#resend). Write it this way:

1. Call `sagas.CheckEvent` on the event, and return its error. It refuses a nil event, a sequence number below 1 and a `Version` that this release does not accept.
2. If the context is done, store nothing and return its error.
3. If `Seq` is the next number of the execution, store the event.
4. If the journal holds an event at that number and `sagas.SameEvent` reports the two as the same, store nothing and return `nil`.
5. Otherwise, refuse the event. At number 1, return an error that wraps `sagas.ErrExecutionExists`. At a later number, return an error that wraps `sagas.ErrConcurrentWriter`.
6. Return `nil` only after the event outlives a crash of the process. The file journal syncs the file, and it syncs the directory after the first event.

Store a copy of the event, never the pointer that you get. The file journal writes the event as JSON, so it keeps no pointer.

??? example "`Append` of the file journal"

    ```go
    --8<-- "examples/filejournal/journal.go:append"
    ```

## How do I write `Events`?

`Events` is the one method of `sagas.EventReader`. Your code and the [test suite](../glossary.md#test-suite) read the events through it. Write it this way:

1. If the context is done, return its error.
2. Return the events of the execution in `Seq` order.
3. If the journal holds no event for the execution, return an error that wraps `sagas.ErrNoEvents`. Do not return an empty list.

`sagas.ErrNoEvents` says only that the journal holds no event for that [execution ID](../glossary.md#execution-id). It does not say that the execution does not exist. The file journal also calls `sagas.CheckEvent` on each line that it reads, and refuses a last line that has no end.

??? example "`Events` of the file journal"

    ```go
    --8<-- "examples/filejournal/journal.go:events"
    ```

## How do I give the journal to a saga?

1. Pass the journal to `sagas.New` with `sagas.WithJournal`.
2. If the [state](../glossary.md#state) has a field tagged `sagas:"secret"`, also pass a secret store that outlives the process, with `sagas.WithSecretStore`.
3. Encrypt the journal at rest, because it holds the state.

[What the journal holds](the-journal.md#what-the-journal-holds) explains the secret store.

## How do I prove the journal?

Call `sagastest.TestJournal` in a test. Give it the `*testing.T` and a function that returns a fresh, empty journal on each call. The test of the file journal gives each call its own empty directory from `t.TempDir()`.

The test suite runs each rule of the [contract](../glossary.md#contract) of a journal in its own subtest. It reads each event back through `Events` and compares every field with the event that it sent. Each error wraps `sagastest.ErrJournalContract`. A journal must therefore implement `sagas.Journal` and `sagas.EventReader`.

To prove your secret store, call `sagastest.TestSecretStore` the same way. Each error wraps `sagastest.ErrSecretStoreContract`.

Run both again after each upgrade of the library, because a new release can add a field to `sagas.Event`.

The test suite does not crash the process, so it cannot prove that an event outlives a crash. `sagastest` also has no journal that stores an event and then returns an error. A caller cannot tell whether such a journal stored the event, and the tests of the library prove how the library handles that case.

## One journal value for each directory

The lock of a file journal value orders the appends of that value only. The files have no lock. So open one journal value for each directory, in one process. Two values on one directory can both store an event at the same number.
