# Contributing

This file is for the people who change the library. The user documentation is the site, built from `docs/`.

## The gate

Three tasks make up the gate. Run each one from the root of the repository before you push:

- `task ci` runs `go vet`, `golangci-lint` and `actionlint`, then the tests with the race detector, then `govulncheck`. Last, it looks for a newer version of each direct Go module dependency of the library module. If one exists, the task exits non-zero.
- `task docs` builds the site into `site/` in strict mode. A warning or a broken link stops the build. The task installs the pinned Python tools into `.venv/` from `docs/requirements.txt`.
- `task api` lists the changes of the public API since the last release tag. It needs a clean tree, so run it after your git commit.

The CI workflow runs `task ci` and then `task api` on each push and each pull request.

## The tools module

The Go tools have their versions pinned in module files under `tools/`. These files are not part of the library module, so a user of the library never downloads a tool.

- `tools/golangci-lint.mod` holds only `golangci-lint`. The `golangci-lint` docs advise against `go tool`. For a project that uses it anyway, they advise a module file of its own. The reason is that the Go module dependencies of one tool can change another tool.
- `tools/go.mod` holds `actionlint`, `govulncheck` and `gorelease`.

Each task runs a tool with `go tool -modfile=<file>`, for example `GOWORK=off go tool -modfile=tools/go.mod actionlint`. The `go` command refuses `-modfile` in workspace mode, and the root `go.work` turns on workspace mode. So each tool call sets `GOWORK=off`. The workspace holds only the library module, so the tools see the same packages.

The Go module dependency check of `task ci` covers only the library module. You update a tool by hand. Run the commands of the tool from the root of the repository, with the new version in place of `<version>`.

For `actionlint`:

```console
cd tools
GOWORK=off go get -tool github.com/rhysd/actionlint/cmd/actionlint@<version>
GOWORK=off go mod tidy
```

For `govulncheck`:

```console
cd tools
GOWORK=off go get -tool golang.org/x/vuln/cmd/govulncheck@<version>
GOWORK=off go mod tidy
```

For `gorelease`:

```console
cd tools
GOWORK=off go get -tool golang.org/x/exp/cmd/gorelease@<version>
GOWORK=off go mod tidy
```

For `golangci-lint`, give its own module file to both commands:

```console
cd tools
GOWORK=off go get -modfile=golangci-lint.mod -tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint@<version>
GOWORK=off go mod tidy -modfile=golangci-lint.mod
```

The CI cache of Go builds uses `go.sum`, `tools/go.sum` and `tools/golangci-lint.sum` as its key. A tool update changes a sum file, so CI then builds the tools again.

`actionlint` v1.7.12 does not know the `queue` key of `concurrency`, which `.github/workflows/docs.yml` uses. `task lint` tells `actionlint` to ignore that one message. If a later release of `actionlint` knows the key, remove the ignore.

## The Go version

The module requires Go 1.27, and CI runs on Go 1.27. The rules of the state use the `encoding/json/v2` package of that release. The Go 1.26 toolchain cannot build the module.

## The API report

`task api` runs `gorelease` against the newest tag of the form `vX.Y.Z`. The old tags, such as `v.0.0.11a`, do not have that form, so the task skips them. The task sets `GONOPROXY` for this module, so `gorelease` reads its versions from GitHub. The Go module proxy can take some minutes to list a new tag. Before `v1.0.0`, the task reports each change and exits 0, also for a breaking change. Before `v1.0.0`, any release can break the API, a patch release never changes a stored format, and `CHANGELOG.md` names each change. [Compatibility](docs/journal-and-operations/compatibility.md) gives the rules.

## Go module dependencies

The core module imports only the Go standard library. The `depguard` rule `stdlib-only` in `.golangci.yml` refuses any other import in a file that is not a test. Tests can use `testify`, which is a test-only Go module dependency. The repository ships the ports that the core defines, and no adapter for a vendor. An adapter for a transport, a store or a telemetry system lives in its own repository. A Go tool goes in the tools module, never in the library `go.mod`.

## Two lint rules that shape the API

The lint configuration is `.golangci.yml`. Fix a finding in the code. A rule exception in `.golangci.yml` is narrow: one linter, one path or text, with a comment that gives the reason.

- `ireturn` refuses a function that returns an interface. So `Option` and `QueueOption` are function types, `Chain` returns `MiddlewareFunc`, and `Sequence` and `Parallel` return `*Group`. The method `Flow` of `sagastest.Services` also returns `*sagas.Group`, so a type that implements it passes `ireturn` in the repository of a user too.
- The `revive` rule `function-result-limit` refuses a function with more than three return values. A function that needs more returns a struct.

## Names

Each task has one way in the public API. An option that configures a saga carries the `With` prefix, such as `WithJournal` and `WithMaxConcurrency`. The steps declare the content of a saga, so they carry no prefix. Two other rules were rejected. "Never use `With`" makes option names collide with the `Journal` and `Middleware` types. "Use `With` only on a collision" makes each new option guess. A new feature that adds a second way to do a task must also remove one of the two ways.

## Tests

Each test file declares the internal package of its directory. A file that holds only `Example` functions declares the external test package, such as `package sagas_test`. A reader who copies a published example then gets code that compiles, with the package named as a caller names it.

`sagastest` exports no journal that stores an event and then returns an error. The caller of such a journal cannot tell whether the journal stored the event. The tests of the core already prove how the library handles that fault. A journal proves its own behavior with `sagastest.TestJournal`, which runs the cases of the journal contract.

## The docs site

A push to `main` publishes the `dev` version of the site. A tag push publishes that version and moves `latest` to it. The workflow is `.github/workflows/docs.yml`, and it declares its own write permission. Only the owner of the repository can turn on GitHub Pages, with the `gh-pages` git branch as its source. The owner does this once.
