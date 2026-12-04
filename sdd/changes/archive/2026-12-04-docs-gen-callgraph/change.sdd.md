```change
name: docs-gen-callgraph
status: complete
packages: []
issues: ["file:sdd-4vpozo"]
```

## Why

The architecture view draws each flow as an import chain: it shows which package imports which, not which function calls which, so a flow from a `cmd/*` binary can pass through a package that is imported but never called. A flow built from real calls shows what a binary does at run time. Two ways of finding calls trade accuracy against cost: reading the source (fast, needs no build, misses calls through interfaces and methods) and type-checking it (complete, needs a module that builds). The user chose both: the cheap one by default between changes, the type-checked one about once a month and on request.

## User request

{: id="user-request"}
docs-gen-callgraph: architecture flows from static call-graph analysis, so a flow shows real calls instead of an import chain.

`docs-gen-callgraph`: architecture flows from static call-graph analysis, so a flow shows real calls instead of an import chain.

Decided with the user: use a syntactic call finder by default on every `docs gen`, and a type-checked one about once a month or when the user asks for it.

Tracker: `file:sdd-4vpozo`

## Acceptance

- `qrtx docs gen` draws each flow of the architecture view from the calls found in source, with a step label naming the called function, and falls back to the import chain for a flow in which no call is found.
- The default mode reads source only and works on a module with type errors; a file with a syntax error is skipped with a warning.
- `qrtx docs gen --callgraph types` runs the type-checked finder, and `docs gen` runs it by itself when the last type-checked run (a failed one counts) is older than the window, 30 days by default; otherwise it runs the default one.
- If the type-checked finder fails, `docs gen` still succeeds with the default one and says so.
- The page names which finder produced its calls, and `qrtx docs status` shows when the type-checked one last ran, whether it succeeded or failed, and when it is next due.
- The output stays byte-identical between runs of the same mode and carries no date. The first automatic type-checked run is the one run whose page differs from the next, because the finder named on it changes.

## Requirements

- Q1 The architecture view SHALL build each flow from calls between packages, labelling a step with the called function, and SHALL use the import chain for a flow in which no call is found.
- Q2 The default finder SHALL read source files only, SHALL give the same result on every run, SHALL work when the module has type errors, and SHALL skip a file with a syntax error with a warning naming it.
- Q3 The type-checked finder SHALL run when `--callgraph types` is given, which restarts the window, or when the last type-checked run (a failed one included) is older than the window or never happened; the automatic run SHALL NOT repeat inside the window.
- Q4 A failure of the type-checked finder SHALL NOT fail `docs gen`: it SHALL fall back to the default finder, print why, and count as a run for the window.
- Q5 The generated page SHALL state the finder used and SHALL carry no date or time.
- Q6 `docs status` SHALL show the last type-checked run, its result and the due date.
- Q7 The diagrams SHALL keep the 12-node and 6-flow limits, and a flow SHALL end at a package it has already visited instead of looping.
- Q8 The window and the automatic run SHALL be settable in `.sdd.yaml` as `docs.callgraph.window_days` (a positive integer, default 30) and `docs.callgraph.auto` (`on`, the default, or `off`); an invalid value SHALL be an error naming the key, and `off` SHALL stop the automatic run while `--callgraph types` still works.

## Scenarios

- S1 (Q1) WHEN a `cmd/app` package calls `svc.Run()` and `svc` calls `store.Save()` THEN the flow from `cmd/app` has the steps app to svc labelled `calls Run` and svc to store labelled `calls Save`.
- S2 (Q1) WHEN a `cmd/app` package imports `svc` but never calls anything in it THEN its flow is the import chain with the label `imports`.
- S3 (Q2) WHEN a package in the module has a syntax-valid file with a type error THEN `docs gen` still writes the architecture view from the default finder.
- S4 (Q2) WHEN `docs gen` runs twice in the same mode with no source change THEN the architecture page bytes are identical.
- S5 (Q3) WHEN no type-checked run is recorded THEN `docs gen` runs the type-checked finder once, and the next `docs gen` inside the window uses the default finder.
- S6 (Q3) WHEN `docs gen --callgraph types` is given inside the window THEN the type-checked finder runs and the window restarts.
- S7 (Q4) WHEN the type-checked finder cannot load the module THEN `docs gen` exits 0, prints the reason, writes the view from the default finder, and the next `docs gen` inside the window does not retry.
- S8 (Q5) WHEN the page is generated THEN it names the finder and contains no date.
- S9 (Q6) WHEN `docs status` runs after a type-checked run THEN it prints that run's date and result and the date the next one is due.
- S10 (Q7) WHEN two packages call each other THEN the flow ends when it reaches a package it has visited and the diagram still lints.
- S11 (Q8) WHEN `.sdd.yaml` sets `docs.callgraph.auto: off` THEN `docs gen` never runs the type-checked finder by itself and `--callgraph types` still runs it.
- S12 (Q2) WHEN a file of a package has a syntax error THEN `docs gen` skips that file, prints a warning naming it, and builds the view from the other files.
- S13 (Q8) WHEN `docs.callgraph.window_days` is `0` or not a number THEN `docs gen` exits 1 with a message naming `docs.callgraph.window_days`.

## Decisions

- D1 Two finders behind one function that returns the calls between packages, so the diagram code does not know which one ran. Rejected: separate diagram builders, because the flows and limits would drift apart.
- D2 The default finder resolves `pkg.Func(...)` calls through each file's import names with `go/parser`. Rejected: also guessing receivers by name, because a wrong edge is worse than a missing one.
- D3 The type-checked finder uses `golang.org/x/tools/go/packages`. Rejected: `go/types` with the standard library source importer, because it is slow and fragile with cgo, which this repository uses through tree-sitter.
- D4 The monthly run is a staleness check made when `docs gen` runs, with the dates kept in the docs state file in the untracked state directory. Rejected: a scheduler or daemon, because `docs` has none and the sync daemon is for sessions.
- D5 A repository with no recorded type-checked run counts as due once. Rejected: never running it until asked, because the user asked for the monthly run.
- D6 A failed type-checked run counts as a run for the window. Rejected: retrying on every `docs gen`, because a module that does not build would pay the load cost each time.
- D7 The page names the finder and carries no date; the date lives in `docs status`. Rejected: dating the page, because generated output must stay byte-identical between runs.
- D8 Flows from the two finders are never merged. Rejected: adding cached type-checked edges to syntactic ones, because a deleted call would linger in the picture.
- D9 The state file gains the last type-checked run date and its result (`ok` or `failed`); the next due date is that date plus the window, and a failed run sets the date. The flow follows the first unvisited callee in sorted order, as `importChain` does for imports, and a step is labelled with the first function called in sorted order. Rejected: storing the due date, because changing the window would then not apply to a recorded run.

## Risks

- The default finder misses calls through interfaces, so a flow can look shorter than the run-time path → the page names the finder, and the monthly run and `--callgraph types` give the complete view.
- The type-checked finder loads slowly or fails on a large or broken module → a failure falls back (S7) and the window limits the cost.
- A new dependency, `golang.org/x/tools`, enlarges the binary → it is used only by the type-checked finder, which is its own file.
- The diagram changes shape for the repository's own architecture page → the golden files are updated in the same change.

Deploy: n/a (a new flag and a new field in the untracked docs state file; an older qrtx ignores both).

Rollback: n/a (`git revert` removes the finders; the extra field in the docs state file is ignored by older versions; an older qrtx that rewrites the file drops it, which only causes one extra type-checked run).

## Observed

`docs_arch.go` builds each flow with `importChain`, which follows the first unvisited import in sorted order from each `cmd/*` package, and labels every step `imports`. `ScanGoPackages` in `docs_arch.go` reads imports through `goImportsInPackage` in `graph.go` and keeps nothing at function level. `docs_state.go` stores `DocsState` in the untracked state directory, and its comment says no generated file carries a time. `repoconfig.go` holds `DocsConfig`, which `docs_config.go` reads and `docs/config.md` documents. `cli/docs.go` takes `docs gen [--change <slug>]` and prints `docs status`. `go.mod` has `go-tree-sitter` and no `golang.org/x/tools`. `review_touch.go` and `ast_exports.go` already parse Go with `go/parser` and `go/ast`. `testdata/docs/arch-small.md` is the golden file of the small architecture view.

## Assumptions

- The diagram keeps one node per package and the 12-node, 6-flow limits; only the flow steps change.
- A call from one package into another, as seen by either finder, is one edge, labelled with the first function called in sorted order.

## Non-goals

- A call graph at function level, or a diagram with function nodes.
- Merging the two finders' results (D8).
- A scheduler for docs generation.

## Deferred

- None.

## Tasks

### Phase 1 Default finder and the mode switch accepted

- [x] 1.1 Add `docs_callgraph.go` with the default finder: parse each package's non-test files with `go/parser`, map import names to package directories, and return for each package the packages it calls with the first function name; verify: `go test . -run Callgraph`; covers S1,S2,S3,S4,S10,S12
- [x] 1.2 In `docs_arch.go` build flows from those calls, with the import chain as the fallback, and name the finder on the page; verify: `go test . -run Callgraph`; covers S1,S2,S8,S10
- [x] 1.3 Refresh `testdata/docs/arch-small.md` for the finder line and add the test cases in a new test file for the finder; verify: `go test . -run Callgraph`; covers S1,S2,S3,S4,S10,S12

### Phase 2 Type-checked finder and the monthly run accepted

- [x] 2.1 Add `docs_callgraph_types.go` with the type-checked finder through `golang.org/x/tools/go/packages` and add the module to `go.mod`; verify: `go test . -run Callgraph`; covers S5,S6,S7
- [x] 2.2 In `docs_state.go` record the last type-checked run and its result, and add the due check, and let `docs_gen.go` take the finder; verify: `go test . -run Callgraph`; covers S5,S6,S7,S9
- [x] 2.3 Add the config in `repoconfig.go` and `docs_config.go`, the `--callgraph` flag and the status lines in `cli/docs.go`, the usage text, and the rows in `docs/config.md`; verify: `go test ./cli -run Docs`; covers S6,S9,S11,S13
- [x] 2.4 Add the Unreleased entry to `CHANGELOG.md`; verify: manual: the entry names `--callgraph types` and the 30-day window; covers S5

## Validate

- [x] V1.1 `go test . -run Callgraph` covers S1,S2,S3,S4,S8,S10,S12
- [x] V1.2 `go test . -run Callgraph` covers S5,S6,S7
- [x] V1.3 `go test ./cli -run Docs` covers S6,S9,S11,S13

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is the change `docs-gen-callgraph`, planned before any code.
- C2 Rule 2: archive in the implementing PR → the archive move lands in the same PR as the code, after task 2.4 and V1.3.

## Review

- R1 Q3,S6,A3 Q3 said the type-checked finder never runs inside the window while S6 runs it there on request → Q3 now says the automatic run does not repeat and `--callgraph types` restarts the window; A3 says failed runs count.
- R2 S4,A6,Q2,S5,D5 two runs with no change were promised identical bytes while the first run uses another finder → S4 now says in the same mode; A6 names the first automatic run as the exception.
- R3 Q4,D6,S7,Q6,S9,A5 a failed run counts as a run but no result field was named → D9 names the date and result in the state file and the derived due date; A5 says succeeded or failed.
- R4 Q8,S11,A3 the config keys were unnamed and the window was hard-coded → Q8 names `docs.callgraph.window_days` and `docs.callgraph.auto`, S11 and S13 cover them, and the scenarios say the window.
- R5 A2,Q2,S3 a syntax error in a file is also not building and `go/parser` fails on it → Q2 and A2 say type errors only and skip a file with a syntax error; S12 added.
- R6 Q7,D1 the next step among several callees was not defined and `docsUsage` and the comment in `docs_arch.go` go stale → D9 fixes the rule; tasks 1.2 and 2.3 update the comment and usage text.
- R7 C1,C2 no constitution rule covers a dependency or config → not a conflict because the constitution lists only Rules 1 and 2.
- R8 DP,RB an older qrtx that rewrites the state file drops the new fields → not a conflict because the only effect is one extra type-checked run, now stated in Rollback.
