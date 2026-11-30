---
tags:
  - journal
  - version
---

# Compatibility

!!! info "Level: Journal and operations"
    Before this page: [The journal](the-journal.md).

This page tells you what each release of the library can change. It also explains the version on each [event](../glossary.md#event), and what to do before an upgrade.

## What each release can change

Before `v1.0.0`, the library gives no compatibility guarantee, with one exception for the stored format:

- Any release, a patch release included, can change an exported identifier or a behavior.
- A minor release can also change a stored format. A patch release never changes a stored format.
- A release gives no migration path for such a change.
- `CHANGELOG.md` names each change.

Two facts hold for each release:

- Each event carries the version of the package that wrote it. `sagas.CheckEvent` refuses an event of another minor release before `v1.0.0`. [The version on each event](#the-version-on-each-event) gives the rule.
- From `v1.0.0` on, a break needs a new module path that ends in `/v2`.

A stored format is data that a [journal](../glossary.md#journal) keeps and a reader reads later. These are the stored formats:

- The fields of `sagas.Event` and the meaning of each field.
- The text values of `EventKind`, `Zone`, `Status`, `Phase` and `FailurePolicy`.
- The name of each `KindError`.
- The form of the [idempotency key](../glossary.md#idempotency-key).
- The rule for the names of a [saga](../glossary.md#saga), a [step](../glossary.md#step) and an [execution](../glossary.md#execution).
- The rules that encode the [state](../glossary.md#state).

The text of `Mermaid`, of each `Error()` message and of extra log fields is not a stored format, and any release can change it. Do not parse it.

## The version on each event

Each event carries in `Version` the semantic version of the package that wrote it. The library sets it from `sagas.EventVersion`, now `v0.2.0`. `sagas.CheckEvent` accepts a version with the same `0.minor` before `v1.0.0`, and the same major version from `v1.0.0` on. A patch release never changes a stored format, so `CheckEvent` does not compare the patch number. `CheckEvent` refuses each other version, and an empty one, with an error that wraps `sagas.ErrInvalidEvent`.

A journal refuses an event that `CheckEvent` refuses. Your own reader calls `CheckEvent` on an event before it reads any other field. So a reader never reads a missing field of an unfamiliar format as a zero value.

## Before you upgrade

`Run` always starts a new execution, and the library has no call that resumes one. So an execution that an upgrade cuts stays half done. After an upgrade to a new minor release before `v1.0.0`, a reader that calls `CheckEvent` refuses the events of the older release.

1. Stop new runs.
2. Let each running execution end.
3. Read and repair each execution that waits for a person. [A run that needs a person](a-run-that-needs-a-person.md) shows how.
4. Upgrade the library.
5. Run the tests of your journal and of your secret store again. [Write a journal](write-a-journal.md#how-do-i-prove-the-journal) shows them.

## A renamed state field

Each event names a field of the state by its Go name. If you rename a field of the state, the events in a journal that outlives the process keep the old name. A reader that rebuilds the state from those events must map the old name to the new one. The library has no alias for a field name.

If the journal outlives the process, also set `Name` on each step, as [A step is a type](../core-model/steps-and-compensations.md#a-step-is-a-type) explains.

## A new execution for each run

`Run` always starts a new execution. If the journal of the saga already holds events for the [execution ID](../glossary.md#execution-id), `Run` returns an error that wraps `sagas.ErrExecutionExists`. Without `sagas.WithJournal`, each run gets a fresh journal in memory, so a repeated ID does not return that error.

## Go 1.27

The module requires Go 1.27, because the rules of the state use the `encoding/json/v2` package of that release. The Go 1.26 toolchain cannot build the module. With the default `GOTOOLCHAIN=auto`, the `go` command downloads a newer toolchain.

## The old tags

`v0.1.0` replaced the whole old API, with the same module path. The old tags, such as `v.0.0.11a`, do not follow semantic versioning. They stay in place, because a deleted tag breaks each user who still uses it.
