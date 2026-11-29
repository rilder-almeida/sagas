# Glossary

This glossary is the vocabulary of the library. Each term has one meaning in the code, the tests, the errors and the documents. The last column names the code that carries the term.

| Term | Meaning | Code name |
|---|---|---|
| Saga | A business operation split into steps. Either every step completes, or the library undoes the part that ran. Past the pivot, the saga finishes instead. | `*sagas.Saga[S]` |
| Definition | The checked, fixed description of a saga: its steps, their order and its options. You build it once and run it many times. | `sagas.New[S]` |
| Execution | One run of a definition over one state value. An execution ID names it. | `(*Saga[S]).Run` |
| Execution ID | The name of one execution. The state sets it, so a repeated request is recognizable. Without it, the library draws a random one. | the field tagged `sagas:"id"`, else random |
| State | The typed value that an execution reads and writes. All steps and compensations share it. | `*S` |
| Step | A named unit of work. Most steps change something outside the saga. A step can also only read. It has a name, an action and settings. | a type that embeds `sagas.Step[S, R]` |
| Action | The method that a step runs forward. | `Execute(ctx, S) (R, error)`, or `Execute(ctx, S) error` for the output `sagas.None` |
| Dependency | A step that must finish before another step starts. | the order of `sagas.Sequence`, read back in `StepReport.After` |
| Outcome | How one attempt of a step ended: success, failure or unknown. | `EventStepSucceeded`, `EventStepFailed`, `EventStepUnknown` |
| Success | The call returned `nil`. | `nil` |
| Failure | The call returned an error that is not a timeout, a cancel or a panic. | `*sagas.Error`, usually of kind `ErrFailed`. A failed commit carries `ErrInvalidState`. |
| Unknown | The call timed out, stopped on a cancel or panicked. Nobody knows whether the effect outside happened. | `*sagas.Error` of kind `ErrUnknown`, or `ErrPanic` for a panic |
| Compensation | The method that undoes the effect of a step in business terms. It adds a new fact and does not erase the old one. It runs for every started step of the compensable zone that has one. | `Compensate(ctx, S) error`, or `Compensate(ctx, S) (R, error)` for an output other than `sagas.None` |
| Compensable step | A step in the compensable zone that has a compensation. | a step with `Compensate`, in `ZoneCompensable` |
| Step without compensation | A step in the compensable zone that has nothing to undo, such as a validation or a query. | a step with no `Compensate` |
| Pivot | The point of no return. It is atomic: it applies whole or not at all. A failure means that it did not apply. After it succeeds, the saga only moves forward. | a type that embeds `sagas.Pivot[S, R]`, `ZonePivot` |
| Compensable zone | The steps before the pivot. In a saga with no pivot, every step. A failure or an unknown outcome here undoes them. | `ZoneCompensable` |
| Forward-only zone | The steps after the pivot. A failure or an unknown outcome here never undoes anything. | `ZoneForwardOnly` |
| Grace period | The time that recovery gets after the caller's context ends. When it ends, the library ends the context of each call that still runs and starts nothing new. The default is five minutes. | `sagas.WithRecoveryTimeout(d)`, `sagas.DefaultRecoveryTimeout`, `ErrGraceEnded` |
| Concurrency limit | The most steps or compensations of one run that run at the same time. | `sagas.WithMaxConcurrency` |
| Backward recovery | If the run stops before the pivot applies, the library runs the compensations in reverse order. If another `Run` call appended to the execution first, it does not run them. Example causes are a failure or an unknown outcome of a step, a caller cancel, a journal fault, and a failure of the pivot. | `PhaseCompensate` |
| Block | The default answer of a saga to a failed compensation. It blocks every compensation that waits on the failed one. Other branches go on. | `sagas.Block`, in `Step.FailurePolicy` |
| BlockAll | When the compensation of a step that has this policy fails, the saga blocks every compensation that did not start. | `sagas.BlockAll`, in `Step.FailurePolicy` |
| Forward recovery | What the library does after a caller cancel once the pivot started: it goes forward instead of undoing anything. It runs the started pivot to its end. If the pivot fails, it did not apply, so backward recovery runs. If the pivot succeeds, it finishes the forward-only zone. A failure, an unknown outcome or a journal fault in that zone, or the end of the grace period, stops the run. The rest stays pending. | no code name |
| Retry policy | How many attempts a call gets and how long to wait between them. `Step.RetryPolicy` holds the policy of the action before the pivot. `Step.RecoveryPolicy` holds the policy of the compensation and of the action after the pivot. | `sagas.RetryPolicy`, `sagas.RecoveryPolicy` |
| Idempotency key | A key that is unique for each execution and step. It is the same on every attempt and on the compensation. The step sends it to the outside service. | `sagas.IdempotencyKey(ctx)`, `CallInfo.IdempotencyKey()` |
| Attempt | One call of an action or of a compensation. | `CallInfo.Attempt`, `sagastest.Attempt` |
| Permanent error | An error that stops the retries at once. | `sagas.Permanent(err)` |
| Journal | The append-only record of what an execution intends and did. The library writes each intent before the call. | `sagas.Journal` |
| Event | One record in the journal. The library never consumes, removes or acknowledges it. | `sagas.Event` |
| Observer | A value that gets each event after the journal recorded it. It runs apart from the run, so a slow observer does not delay the run. | `sagas.Observer`, `sagas.WithObserver` |
| Expected sequence | The condition on a journal write. The journal refuses an event whose sequence number does not follow the last one of its execution. An exact resend by the same `Run` call is the one exception. The condition keeps one writer, one `Run` call, per execution. It is not an acknowledgment. | `Event.Seq` |
| Commit | The output of a successful step enters the committed state. The committed state is the state that the successful steps so far produced. Each commit is a journal event. | no code name |
| Handler | The function that runs one action or one compensation. | `sagas.Call` |
| Middleware | A value that wraps a handler to add behavior, such as logging, a limit or fault injection. | `sagas.Middleware` |
| Services under test | The test type that holds the fakes of one case and gives its flow and its check. | `sagastest.Services`, `sagastest.CompensationServices` |
| Fakes | The stand-ins that a test writes for the outside services of a saga. The steps of a case call them, and the check reads them after the run. | held by a `sagastest.Services` value |
| Contract | The rules that a saga, a journal or a secret store must keep. A test suite proves them. | `sagastest.ErrJournalContract`, `sagastest.ErrSecretStoreContract` |
| Case list | The named cases that prove one contract. | `sagastest.CompensationCases`, `sagastest.PivotCases`, `sagastest.JournalCases`, `sagastest.SecretStoreCases`, `sagastest.Case` |
| Test suite | A function of `sagastest` that runs each case of one case list in its own subtest. It is not the `Suite` type of `testify`. | `sagastest.TestCompensations`, `sagastest.TestPivot`, `sagastest.TestJournal`, `sagastest.TestSecretStore` |
| Result | What `Run` reports. It is `nil` for a completed run whose end the journal recorded, else a `*RunError`. The `*RunError` names the kind of end and the pending steps. It holds one `*sagas.Error` for each action or compensation that did not succeed: the action errors in step order, then the compensation errors in step order. If another writer appended to the execution first, the kind is `ErrConcurrentWriter`, whatever the end. If every step succeeded but the journal did not record the end, the kind is `ErrJournal` or `ErrGraceEnded`. A run that did not begin returns its own error, such as `ErrInvalidRun` or `ErrExecutionExists`. | the error of `Run`: `nil` or `*sagas.RunError` |
| Completed | Every step succeeded, or the library skipped it, and the journal recorded the end. | `nil`, `StatusCompleted` |
| Compensated | Backward recovery ran, and every compensation succeeded. | `ErrCompensated` |
| Compensation failed | A compensation failed or ended unknown after its attempts, and the execution is suspended. A person must finish the undo. | `ErrCompensationFailed` |
| Incomplete | The saga passed the pivot and stopped before the end, or the outcome of the pivot stayed unknown. A person must finish it. The library never undoes it. | `ErrIncomplete` |
| Suspended | An execution that ended neither completed nor compensated. It waits for a person to repair it. | `EventSagaSuspended` |
| Pending | A step that a person must still finish, undo or look into after a run. One case is a step whose outcome stayed unknown, unless the step is in the compensable zone and has no compensation. A successful compensation clears an unknown step. Another case is a step whose compensation failed, or whose compensation a failed compensation stopped. After the pivot succeeded, a third case is a forward-only step that failed or did not start. | `RunError.Pending` |
