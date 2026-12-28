```change
name: perf-hot-paths
status: complete
packages: []
issues: ["kaneo:nzqnqx3g10qcym574b1ixtiy", "kaneo:c7g4rs8n9ee6dfqppovf51lz", "kaneo:hq8nbrjcfi8njhyrp7931sip", "kaneo:hpueo82zx78vcyswhgmp89fu", "kaneo:hvlvlk4zrvn97iozio6k8x9k", "kaneo:gqu3gb66was5f9gvvkmm6i12"]
```

## Why

A code read of `src/core` turned up six possible speed-ups, now tracked in Kaneo. The code read found each of them, but no profile has confirmed any. This change does the ones the code supports and closes the rest with the evidence, so the backlog carries no guess.

## User request

{: id="user-request"}
"Any optimizations on qrtx?" was answered with six leads, and the user then said: "do track all those opportunities" and "do all the opportunities one after another, you may add to the same PR, and apply, no need to ask me."

The six issues, in order: `kaneo:nzqnqx3g10qcym574b1ixtiy` (review_refs per-symbol regexp and scan), `kaneo:c7g4rs8n9ee6dfqppovf51lz` (constant regexps built inside functions), `kaneo:hq8nbrjcfi8njhyrp7931sip` (TextIndex.Symbols rewalk), `kaneo:hpueo82zx78vcyswhgmp89fu` (one repo walk shared by graph, docs_arch, docs_modules), `kaneo:hvlvlk4zrvn97iozio6k8x9k` (graph.go Walk to WalkDir), `kaneo:gqu3gb66was5f9gvvkmm6i12` (git subprocess audit).

## Acceptance

- `review_refs` produces the same hints as before on the existing fixtures, with the per-symbol regexp running only on lines that contain the symbol.
- The constant regexps in `roadmap.go` are built once at package level, and roadmap parsing gives the same results.
- `FindContractPackages` uses `filepath.WalkDir` and returns the same packages and errors as before.
- Each of the three investigation issues (TextIndex, shared walk, git calls) ends with either a code change that has a before and after measurement, or a Kaneo issue closed as `no change` with the evidence recorded under Observed.
- The summary tells the user plainly which issues produced code and which were closed as not worth doing.

## Requirements

- Q1 `review_refs` SHALL report the same hints as before for any plan and repo, while running its per-symbol regexp only on lines that contain the symbol.
- Q2 The constant regexps in `roadmap.go` SHALL be compiled once per process and parse as before.
- Q3 `FindContractPackages` SHALL list the same directories as before, skipping dot directories, `vendor` and `node_modules`, and SHALL return the same error for an unreadable root.
- Q4 Each investigation issue SHALL end with a measured change or a recorded `no change` decision, never a refactor made only to close the issue.

## Scenarios

- S1 (Q1) WHEN a plan replaces a symbol that source files use and the plan names only some of them THEN the `uncovered-sites` hint names the same files as before the change.
- S2 (Q1) WHEN the symbol or a plan path holds regexp metacharacters (`.`, `[id]`, `*`) THEN the hint output is the same as before, because the substring check runs on the raw text and only gates the regexp.
- S3 (Q1) WHEN the symbol appears nowhere in the sources THEN no hint is made and no source line is run through the regexp.
- S4 (Q2) WHEN a paragraph holds `later`, or `.` and `;` separators THEN `laterParagraph`, `clauseSteps` and `extraSentences` return what they returned before.
- S5 (Q3) WHEN a repo holds `contract.sdd.md` in nested directories, in a dot directory, in `vendor` and in `node_modules` THEN `FindContractPackages` lists only the nested ones outside the skipped directories, in the same order as before.
- S6 (Q3) WHEN the root does not exist THEN `FindContractPackages` returns an error, as before.
- S7 (Q4) WHEN the TextIndex, shared-walk or git audit finds no cost above the noise of a run THEN the Kaneo issue is closed with `qrtx tracker close` and the evidence is written under Observed in the archived change; no source file changes for that issue.
- S8 (Q4) WHEN the audit finds a call or walk that runs per tick or per file and can be batched THEN the change batches it and the validate line shows the same result and fewer calls.

## Decisions

- D1 Gate the per-symbol regexp with `strings.Contains(line, sym)` and keep the regexp. Rejected: a token-to-files map built once, because the symbol may sit inside a longer token and the regexp's word boundaries decide the match; the substring gate cannot change the output, since a regexp match implies the substring.
- D2 Add the same substring gate to `pathNamed`, which has none today; `definedInRepo` already gates on the bare name and stays as it is. Rejected: caching compiled regexps per symbol in a map, because each symbol is looked up once per packet.
- D3 Hoist only the three constant patterns in `roadmap.go`. Rejected: hoisting the regexps at `review_refs.go` lines 101, 488 and 528, because each quotes a symbol or path and cannot be built once.
- D4 Phases 3, 4 and 6 start by reading and timing, and change code only if the number supports it. Rejected: building a shared walk helper up front, because the callers of `FindContractPackages` are separate commands, `findGoModules` returns at once when the repo has a root `go.mod`, and the walkers use different skip rules (`docsExcludeFor`, `docsSkipNames`).
- D5 One PR, one phase per issue, in the order above. Rejected: one PR per issue, because the user asked to add them to the same PR and `pr_mode` is `change`.

## Risks

- A substring gate placed wrongly could drop a match the regexp would find → the gate sits on the raw line and the symbol text, S2 covers metacharacters, and the existing hint tests must pass unchanged.
- A measurement that is too small to show a gain could tempt a refactor anyway → D4 and S7 make `no change` an accepted outcome.
- `WalkDir` and `Walk` report a missing root differently in some Go versions → S6 pins the behaviour before the swap.

PRs: one for the change

Deploy: n/a (no data format or process boundary changes; the binary is the only thing that ships)

Rollback: n/a (a plain revert of the commit; nothing persists)

## Observed

- `src/core/review_refs.go:331-350` builds `word := regexp.MustCompile(...QuoteMeta(sym)...)` per target symbol, then runs `word.MatchString` over every line of every non-test source; `definedInRepo` (line 487) already gates its regexp with `strings.Contains(l, name)`.
- `targets` comes only from claims and phase lines that hold a replace word (`replaceWordRE`), so the loop runs for the symbols a plan replaces, not for all symbols.
- `src/core/review_refs.go:101,488,528` compile regexps that embed `tok`, `name` and `c`: not constant.
- `src/core/roadmap.go:88,468,546` compile constant patterns (`(?i)\blater\b`, `[.;]` twice) inside functions.
- `src/core/textindex.go:22` `TextIndex.Symbols` is reached only through `StoredIndex.fallback` (`src/core/storedindex.go:65,80,93`), which `StoredIndex` calls when the SQLite index is unavailable (`ix.broken`, a failed open or refresh).
- `src/core/graph.go:30` uses `filepath.Walk`; `textindex.go:29`, `docs_arch.go:101` and `docs_modules.go:32` use `WalkDir`.
- `src/core/docs_modules.go:30` `findGoModules` returns before walking when the repo root has a `go.mod`, as this repo does.
- `src/core/git_places.go:27,68` already remembers git answers for 30 seconds (`gitPlacesAge`), and `src/core/tracker_autoland.go:406` already batches with `git hash-object --stdin-paths`.
- Timing on this repo at the start: `qrtx change review-packet` on an empty plan 0.064s, `qrtx verify-ast` 0.051s, `qrtx docs status` 0.080s, `qrtx change propose-context` 1.86s wall for 0.25s CPU (the rest is the tracker round trip). The review-packet figure does not reach the uncovered-sites loop; phase 1 measures it with a plan that does.
- Phase 1 result: `BenchmarkRefHints` (400 synthetic source files, one replaced symbol) ran 101-103 ms/op before and 66-95 ms/op after the substring gates, a modest and noisy gain; the rest of `BuildReviewPacket` dominates. Hint output is unchanged (`TestRefHintsRouteGatesFixture`, `TestRefHintsMetachars`, `TestRefHintsAbsentSymbol`).
- Phase 2 result: `roadmap.go` now builds `laterWordRE` and `clauseSplitRE` once; the three `roadmap` tests pass unchanged.
- Phase 3 result (no change): `TextIndex` is only `StoredIndex.fallback`, used when the SQLite index fails to open, refresh or query (`storedindex.go:80,93,111,167,279,292`); `src/qrtx/main.go:15` installs `NewIndex`, and `.qrtx/index.db` exists here. Issue `kaneo:hq8nbrjcfi8njhyrp7931sip` closed as canceled, no code changed.
- Phase 4 result (no change): `qrtx graph` 0.035 s, `qrtx verify-ast` 0.031 s and `qrtx docs gen --local-only --no-llm` 0.46 s in all; `docs gen` reaches `ScanGoPackages` from `docs_bdd.go:147`, `docs_components.go:28` and `docs_arch.go:91,232`, each walk a few tens of milliseconds, so a shared walk would save a small fraction of 0.46 s while the callers use different skip rules (`docsExcludeFor`, `docsSkipNames`). `findGoModules` returns before walking because this repo has a root `go.mod`. Issue `kaneo:hpueo82zx78vcyswhgmp89fu` closed as canceled.
- Phase 5 result: `FindContractPackages` now uses `filepath.WalkDir`; `TestFindContractPackagesWalk` passed before and after the swap.
- Phase 6 result (no change): the one git call that runs on a timer is `git worktree list --porcelain -z` in `watchRoot` (`sync_watch.go:138,147`, every 5 s tick per live root, `defaultSyncTick`), about 15 ms a call here, already one call and not batchable further; `pollRoot` is rate-limited by `sync.interval` (2 min). `git_places.go` remembers `rev-parse` answers for 30 s, `tracker_autoland.go:406` already batches with `--stdin-paths`, and the remaining sites (`prsync.go`, `diffcheck.go` `gitOut`, `change_cleanup.go`, `handoff.go`, `cli/*`) run once per command. Issue `kaneo:gqu3gb66was5f9gvvkmm6i12` closed as canceled.

## Assumptions

- The existing hint tests (`TestRefHintsRouteGatesFixture` in `src/core/review_refs_test.go`) cover `uncovered-sites` well enough to catch a changed hint; phase 1 adds the metacharacter and absent-symbol cases.
- The user's go-ahead ("add to the same PR, apply, no need to ask me") covers push, PR, and every phase, per Rule 7; the PR uses the `pr_account` set in `.sdd.yaml`, `millerscout`.

## Non-goals

- Changing hint wording, the hint kinds or the review packet format.
- Large-file splitting (`sync.go`, `change_cleanup.go`, `cli.go`).
- Running the full test suite locally; targeted tests only, CI runs the rest.

## Deferred

(none)

## Tasks

### Phase review-refs gate
{: id="phase-01" status="accepted" file="phases/01-review-refs-gate.md"}

### Phase roadmap regexps
{: id="phase-02" status="accepted" file="phases/02-roadmap-regexps.md"}

### Phase TextIndex fallback
{: id="phase-03" status="accepted" file="phases/03-textindex-fallback.md"}

### Phase shared repo walk
{: id="phase-04" status="accepted" file="phases/04-shared-walk.md"}

### Phase graph WalkDir
{: id="phase-05" status="accepted" file="phases/05-graph-walkdir.md"}

### Phase git call audit
{: id="phase-06" status="accepted" file="phases/06-git-audit.md"}

## Validate

- [ ] V1.1 `go test ./src/core/ -run 'TestRefHints|TestUncitedCallers|TestTreeSitterDefs' -count=1` covers S1,S2,S3
- [ ] V1.2 `go test ./src/core/ -run 'TestRoadmap|TestGoldfish|TestOutcomePhase' -count=1` covers S4
- [ ] V1.3 `go test ./src/core/ -run 'TestFindContractPackages' -count=1` covers S5,S6
- [ ] V1.4 `qrtx tracker list --all --json` shows each investigation issue closed or its change landed, covers S7,S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/perf-hot-paths/`, written before any code.
- C2 Rule 2: plan, code and archive in one PR → the plan, the code and the archive land on one branch; nothing is pushed before apply ends.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use `-run` filters; no `go test ./...`.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its `verify:` as its own command.
- C5 Rule 7: One go-ahead per change between plan and PR → the user's message "add to the same PR, apply, no need to ask me" is the go-ahead and covers push and PR.
- C8 Rule 5: Long test runs go in the background → the timing runs in phases 3, 4 and 6 take seconds on this repo; any run that passes a minute is started with `run_in_background`.
- C6 Rule 9: Sync the base before the PR → `.sdd.yaml` sets `pr_sync: rebase`, so `qrtx change sync-base` runs after the archive commit.
- C7 Rule 6: Leave no empty or useless folders → the benchmark files made while measuring go in the scratchpad or are removed before the PR.

## Review

- R1 D2 `src/core/review_refs.go:494` `definedInRepo` already gates on the bare name, `pathNamed` (line 511) has no gate → D2 changed: gate only `pathNamed`, leave `definedInRepo`.
- R2 C-claims Rule 5 has no C claim, and the timing runs of phases 3, 4 and 6 might pass a minute → added C8: the runs take seconds here, and any run past a minute goes in the background; no user question needed because no scenario, decision or task changes.

## Gaps

- G1 Tasks the repo asks for a changelog fragment per change (`changelog.d/README.md`) and no task writes one → applied: task 6.3 added.
- G2 Tasks `BenchmarkRefHints` is left in the test file, so Rule 6 leaves nothing to clean up → none: a benchmark in `review_refs_test.go` is a kept test, not scratch.
- G3 Scenarios S7 depends on closing issues the user asked to "do"; the summary must say which were closed unchanged → none: Acceptance bullet 5 already requires it.
