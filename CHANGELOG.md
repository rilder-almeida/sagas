# Changelog

This file lists the notable changes of each release. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.2] - 2026-12-31

The package `sagas` and the package `sagastest` do not change in this release.

### Fixed

- The tests of `examples/deadline` and the rate limit test of `examples/flaky-payments` no longer fail on a slow machine. They run on a fake clock.

## [0.2.1] - 2026-11-30

### Removed

- The README no longer shows the flow diagram at the top. It starts with the badges and the title.

## [0.2.0] - 2026-11-30

### Added

- `sagas.Pivot[S, R]` declares the pivot. A pivot is a type that embeds it and has an `Execute` method.
- `sagas.None` is the output type of a step that produces nothing.
- `sagas.FailurePolicy` sets the answer of a saga to a compensation of a step that does not succeed. `sagas.Block` is the default and blocks every compensation that waits on that one. `sagas.Continue` goes on with the compensations that remain. `sagas.BlockAll` blocks every compensation that did not start.
- `sagas.RecoveryPolicy`, in the field `Step.RecoveryPolicy`, sets how a step retries its compensation and its action after the pivot. Its zero value retries without a limit.
- `sagas.UnlimitedAttempts` is the `Attempts` value that sets no limit on the attempts of a call.
- `sagas.DefaultAttemptTimeout` bounds each attempt of a call whose `AttemptTimeout` is zero.
- `StepReport.RetryPolicy`, `StepReport.RecoveryPolicy` and `StepReport.FailurePolicy` report the policies of a step.
- `RunError.Compensated` lists each step whose compensation succeeded. `RunError.StepOf` returns the first step error of a kind. If no step error has that kind, it returns nil.
- `Event.Attempts` counts the attempts of a call. `Event.Values` holds each state field on saga-started and the output of a success, each one as a `sagas.FieldValue`.
- `sagas.EventSagaSuspended` ends a run that neither completed nor was compensated. That run waits for a person to repair it.
- `sagas.CheckEvent` reports an invalid event with an error that wraps `sagas.ErrInvalidEvent`. `sagas.SameEvent` reports whether an event is an equal resend of a stored one.
- `sagas.Observer` gets each event after the journal recorded it, apart from the run. `sagas.WithObserver` adds observers to a saga. `sagas.EventQueue` carries the events to the observers, and `sagas.WithEventQueue` sets the queue of a saga.
- `sagas.MemoryEventQueue` is an `EventQueue` in memory, made with `sagas.NewMemoryEventQueue`. It holds `sagas.DefaultEventQueueSize` events, unless `sagas.WithQueueSize`, a `sagas.QueueOption`, sets another size.
- `sagas.SecretStore` keeps the value of each state field tagged `sagas:"secret"` apart from the journal, under a `sagas.SecretKey`. `sagas.WithSecretStore` sets the store of a saga. `sagas.MemorySecretStore`, made with `sagas.NewMemorySecretStore`, keeps the values in memory. If the store holds no value for a key, `Get` returns an error that wraps `sagas.ErrNoSecret`.
- `sagas.WithMaxConcurrency(n)` sets the most steps or compensations of one run that run at the same time. Only the limit 1 gives the same result on every run. The option can repeat, and the smallest limit holds.
- The example programs `examples/deadline`, `examples/filejournal`, `examples/flaky-payments`, `examples/observability`, `examples/operator`, `examples/order`, `examples/quickstart` and `examples/signup-referral`.
- `examples/observability` also prints one span line for each attempt and one for the whole run. After `Close` on its queue, it prints the events that its observer got.
- `examples/order` prints the attempt order of each run with the limit 1. The first and third runs take the same small order, without and with the limit 1. Only the third of the two prints its attempt order, because without the limit the attempt order depends on timing.
- `sagastest.Attempt` is one recorded call. It holds the `sagas.CallInfo` of the call and the error that the call returned.
- `sagastest.Recorder.Wrap` makes `*sagastest.Recorder` a middleware value. `sagastest.Recorder.Attempts` returns a copy of the recorded attempts, in the order the calls returned.
- `sagastest.Services` is the test type that holds the fakes of one case. Its method `Flow() *sagas.Group` gives the flow, and its method `Check` checks the fakes and the final state.
- `sagastest.CompensationServices` is a `sagastest.Services` with the method `ExecuteLate`, which runs an action again after its compensation.
- `sagastest.Case` is one named case. Its field `Name` names the case. If the case passes, its method `Run` returns nil. Otherwise, `Run` returns an error that wraps a sentinel. `Run` panics on a `Case` that no case list built.
- `sagastest.CompensationCases`, `sagastest.PivotCases`, `sagastest.JournalCases` and `sagastest.SecretStoreCases` return the cases of a contract.
- `sagastest.TestCompensations`, `sagastest.TestPivot`, `sagastest.TestJournal` and `sagastest.TestSecretStore` run each case of a contract in its own subtest.
- The error of a case wraps one of seven sentinel errors: `sagastest.ErrCleanRun`, `sagastest.ErrNoStepToTest`, `sagastest.ErrNotStarted`, `sagastest.ErrOutcome`, `sagastest.ErrCheck`, `sagastest.ErrJournalContract` and `sagastest.ErrSecretStoreContract`.
- The docs site, at https://rilder-almeida.github.io/sagas/. Its pages sit in four levels: Basics, Core model, Failures and recovery, and Journal and operations. A box at the top of each content page names its level and the pages to read first.
- The task list of the site gives each task as a question, with a link to the page that answers it. The tag page lists the pages for each concept.
- The site has a version for each release tag. The `dev` version shows the `main` branch, with a notice that it is not released.
- The tutorial that books a trip, the page on testing a saga and the middleware recipes moved into the levels. The glossary moved into Basics. The other pages of the site are new. Each one takes a single subject, such as isolation, the grace period or the journal.
- New how-to pages show how to finish a run that waits for a person, how to write a journal, and how to trace a saga.
- `CONTRIBUTING.md` holds the rules for the people who change the library: the gate, the tools, the lint rules, the names and the tests.

### Changed

- `sagas.Step` is now the generic type `sagas.Step[S, R]`, for state `S` and output `R`. The action is `Execute(ctx, S) (R, error)`, or `Execute(ctx, S) error` for the output `sagas.None`, and the saga writes the output into the state. The compensation is `Compensate(ctx, S) error`, or `Compensate(ctx, S) (R, error)` for an output other than `sagas.None`. The field `Retry` is now `RetryPolicy`, and the field `CompensationFailure` is now `FailurePolicy`. A step has no `Pivot` method. The pivot embeds `sagas.Pivot[S, R]` instead.
- `New` refuses a flow in which two steps that can run at the same time produce the same output type. The error wraps `sagas.ErrInvalidStep`.
- `Event.Version` and `sagas.EventVersion` are now strings. The version is the semantic version of the package that wrote the event, such as `v0.2.0`.
- `sagas.WithMiddleware` can repeat, and each call appends to the list of middlewares.
- `sagas.Slog` also logs the idempotency key of each attempt, under the key `idempotency_key`.
- The name of each error kind, which `KindError.Name` returns and the journal stores, is now in kebab case, such as `grace-ended`. Before, it was in snake case, such as `grace_ended`.
- A zero `AttemptTimeout` now means `sagas.DefaultAttemptTimeout`. Before, it meant no timeout.
- A compensation, and the action of a step after the pivot, retry under `Step.RecoveryPolicy`. Its zero value sets no limit on the attempts. Before, they retried under `Step.Retry`.
- `Run` reads the execution ID from the string field of the state that has the tag `sagas:"id"`. `New` refuses a state that has an `ExecutionID() string` method, with an error that wraps `sagas.ErrInvalidState`.
- `RunError.Steps` holds the action errors in step order, then the compensation errors in step order. Before, it held them in the order they happened.
- A step reads only the outputs of the steps that it waits for, directly or not.
- `sagastest.TestCompensations`, `sagastest.TestPivot` and the cases of `sagastest.CompensationCases` and `sagastest.PivotCases` build the saga with `sagas.WithMaxConcurrency(1)`. Each case runs one step or compensation at a time.
- `sagastest.Fail`, `sagastest.Unknown` and `sagastest.Panic` panic on a nil `sagastest.FaultOption`, and on a repeated `sagastest.OnPhase` or `sagastest.OnAttempts`.
- The package doc links the docs site and its glossary. Before, it linked the tutorial page of the repository. It also says what the library does past the pivot: it never undoes, and it retries the remaining steps.
- The README is new. It shows the flow as a diagram, the features and short parts of the quickstart program. A toggle holds the full program. It names the limits of a saga and the cases where a saga is the wrong tool, and it links to the docs site. Before, it held the full trip program and the contract text.
- The compatibility policy changed. Before `v1.0.0`, any release can change an exported identifier or a behavior, with no migration path. This rule includes a patch release, and this file names each change. Only a minor release can change a stored format. Before, a patch release never broke the API, and each break came with the steps to move. An old form that still worked also stayed deprecated for a time first.
- `golangci-lint`, `actionlint`, `govulncheck` and `gorelease` run through `go tool`. Their versions are pinned in module files under `tools/`, apart from the library module. `task lint` also checks the workflows with `actionlint`.

### Removed

- `sagas.CompensationFailurePolicy`, `sagas.CompensationBlock` and `sagas.CompensationContinue`. Use `sagas.FailurePolicy`, `sagas.Block` and `sagas.Continue`.
- `sagas.CompensationHalt` and `sagas.EventCompensationHalted`. Use `sagas.BlockAll`. A run that stops for repair ends with `sagas.EventSagaSuspended`.
- `sagas.ErrConflict`. `New` refuses a flow in which a conflict can occur, so a run cannot meet one.
- `Event.Attempt` and `Event.Changed`. Use `Event.Attempts` and `Event.Values`.
- `StepReport.Retry` and `StepReport.CompensationFailure`. Use `StepReport.RetryPolicy` and `StepReport.FailurePolicy`.
- `StepReport.Execute`. Every step has an `Execute` method, and `StepReport.Pivot` tells the pivot from the other steps.
- `sagastest.Call`, `sagastest.Recorder.Middleware` and `sagastest.Recorder.Calls`. Use `sagastest.Attempt`, `sagastest.Recorder.Wrap` and `sagastest.Recorder.Attempts`.
- `sagastest.Setup` and the old `sagastest.Case` struct, which held one saga under test. Use a type that implements `sagastest.Services`. To give the saga options, add a method `Options() []sagas.Option` to that type.
- `sagastest.Compensations`, `sagastest.Pivot` and `sagastest.Journal`. Use `sagastest.TestCompensations`, `sagastest.TestPivot` and `sagastest.TestJournal`.
- The pages `docs/tutorial/book-a-trip.md`, `docs/how-to/test-a-saga.md`, `docs/how-to/middleware-recipes.md`, `docs/explanation/guarantees.md` and `docs/explanation/design-decisions.md`. The pages of the docs site and `CONTRIBUTING.md` hold their content.

## [0.1.0] - 2026-11-23

This release rewrites the library. The API breaks with every earlier tag. Most code that uses an earlier tag does not compile against this release.

### Added

- `sagas.New` builds a saga from a name, a `Flow` and functional options. It checks the flow before the first run.
- A step is a type that embeds `sagas.Step`. Its methods `Execute`, `Pivot`, `Compensate`, `Enabled` and `Wrap` give its behavior.
- `sagas.Sequence` and `sagas.Parallel` put the steps in order.
- The pivot and the two zones. `New` rejects a flow that breaks a pivot rule.
- One retry policy, `sagas.RetryPolicy`, for each action and compensation. `sagas.NoRetry()` makes one attempt, and `sagas.Permanent(err)` stops the retries at once.
- The grace period after the caller's context ends, set with `sagas.WithRecoveryTimeout`.
- The journal port, `sagas.Journal`, with an expected sequence on each append. Without `sagas.WithJournal`, each run uses a fresh in-memory journal.
- Middleware, a value with a `Wrap(ctx, info, call)` method. `sagas.Slog` logs each attempt.
- `sagas.IdempotencyKey(ctx)` for a step method and `CallInfo.IdempotencyKey()` for middleware.
- `Run` returns nil for a completed run and a `*sagas.RunError` for any other end that began.
- The saga-started event carries `StepZone.Compensable` for each step, so a journal records whether the step has a compensation.
- Every event carries `Version`, set to `sagas.EventVersion`. The version names the format of the event, which is its set of fields and their meaning. The library never reads stored events back. Your own code reads them, so it checks `Version` first and refuses a version that it does not know. A journal refuses an event with an unknown version.
- Version 1 events hold no state values, so a later release cannot resume a version 1 execution.
- The `sagas.EventReader` port reads the events of one execution back from a journal. `MemoryJournal` implements it, and `sagastest.Journal` requires it. If the context is done, `Events` returns an error that wraps the error of the context.
- `sagas.ErrNoEvents` reports that the journal holds no event for an execution. `EventReader.Events` returns it instead of an empty list.
- `Run` always starts a new execution. An execution ID that the journal of the saga already holds fails with `sagas.ErrExecutionExists`. Without `sagas.WithJournal`, each run gets a fresh journal, so a repeated ID does not fail.
- The compatibility policy in the README says what each kind of release can change.
- `Mermaid()` draws a saga as a Mermaid flowchart. The label of a step with `Enabled` ends in `(if Enabled)`.
- `sagas.Inspect` runs the checks of `New` on a flow and reports each step.
- The `sagastest` package: contract helpers, fault injection and a call recorder for your own saga.
- The documents under `docs/`: a glossary, a tutorial, two how-to guides and two explanation pages.

### Removed

- Every exported identifier of the old API, as tag `v.0.0.11a` has it:
  - `Action`, `ActionFn` and `NewAction`
  - `BackoffConstant`, `BackoffExponential` and `BackoffLimitedExponential`
  - `Classifier`, `NewClassifier`, `NewClassifierWhitelist` and `NewClassifierBlacklist`
  - `EnderFn`, `ExecutionPlan` and `NewExecutionPlan`
  - `Event`, `Identifier` and `NewIdentifier`
  - `Notification`, `NewNotification`, `Notifier` and `NewNotifier`
  - `Observer`, `NewObserver`, `Retrier` and `NewRetrier`
  - `Saga`, `NewSaga`, `Step` and `NewStep`
  - `State`, with `Idle`, `Running` and `Completed`
  - `Status`, with `Undefined`, `Failed` and `Successed`
- `Saga`, `Step`, `Event` and `Status` return as new types with a different meaning. Old code that uses one of these names can still compile, so read each use again. `Saga` was an interface and is now the generic struct `Saga[S]`. `Step` was an interface and is now a struct that a step type embeds. `Event` was an interface and is now a struct. `Status` was an `int` and is now a `string`.

[Unreleased]: https://github.com/rilder-almeida/sagas/compare/v0.2.2...HEAD
[0.2.2]: https://github.com/rilder-almeida/sagas/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/rilder-almeida/sagas/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/rilder-almeida/sagas/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/rilder-almeida/sagas/releases/tag/v0.1.0
