```change
name: review-source-load-cost
status: complete
packages: []
issues: ["kaneo:v1ch6e5h0td3svglpzmlgjm9"]
```

## Why

After `finish-apply-review-hint-cache` (#298) and `review-ref-index-cost` (#300) the review hints still take about 160 ms on a plan that names symbols, and half of it is two loops that do one file at a time: `loadSources` reads every source file in the repository, and `goDefs` parses every Go file, reading each one from disk a second time. Both can run on all cores and give the same lists in the same order, and `goDefs` can parse the text `loadSources` already holds.

## User request

{: id="user-request"}
Speed up `goDefs` and `loadSources`, the follow-up named in the PR of review-ref-index-cost: after that change `goDefs` is 26% and `loadSources` 21% of the review-hint run, and `os.ReadFile` is 35%.

Tracker: `kaneo:v1ch6e5h0td3svglpzmlgjm9`

## Acceptance

- `loadSources` returns the same files in the same order with the same lines and test flags, and `goDefs` returns the same map with the same order of definitions per name; `review-packet`, `verify`, `finish-propose` and `finish-apply` print the same output.
- `goDefs` reads no file from disk: it parses the lines `loadSources` loaded.
- On the archived `handoff-closes-old-chat` plan the median of 12 in-process runs of `ValidateChangeManifest` falls by at least 20% against a baseline run alternately in the same session, measured with the command in Observed.
- Nothing is stored and no setting is added.

## Requirements

- Q1 `loadSources` SHALL return exactly what the sequential walk returns: the same entries in walk order, skipping an entry that cannot be read, and flagging test files as today.
- Q2 `goDefs` SHALL return exactly what the sequential parse of each file from disk returns, including the order of the definitions of one name.
- Q3 `goDefs` SHALL parse from the loaded lines and SHALL NOT open a file.
- Q4 A file that fails to parse, or to read, SHALL NOT change the result for any other file.
- Q5 The parallel loops SHALL start no more than `GOMAXPROCS` workers, SHALL return only when every worker has finished, and SHALL work for zero or one file.
- Q6 The change SHALL store nothing between runs, and the hints and packets that read these lists SHALL NOT change.

## Scenarios

- S1 (Q1) WHEN `loadSources` runs on this repository and on a reference that walks and reads one file at a time THEN both lists are equal: paths, order, lines and test flags.
- S2 (Q1,Q4) WHEN a source tree holds a dangling symlink named `x.go` between two readable files THEN `loadSources` skips it and returns the two files in walk order.
- S3 (Q2) WHEN `goDefs` runs on this repository's loaded sources and on the reference that parses each file from disk THEN the maps are equal, per name and in order.
- S4 (Q2,Q4) WHEN one Go file has a syntax error THEN its definitions are absent and every other file's definitions are as in the reference.
- S5 (Q3) WHEN the Go files are deleted after `loadSources` ran THEN `goDefs` still returns the definitions of the loaded text.
- S6 (Q5) WHEN `parallelEach` runs for 0, 1 and 1000 items THEN it calls the function exactly once per index, never more than `GOMAXPROCS` at a time, and returns after the last call.
- S7 (Q6) WHEN the review tests and the snapshot tests run THEN their expected hints and packets are unchanged.
- S8 (Q6) WHEN `git status` is read after `verify` THEN it lists no file the change wrote.

## Decisions

- D1 Add `parallelEach` and use it in `loadSources` (read) and `goDefs` (parse), each worker writing only its own slot of a result slice, merged afterwards in file order. Rejected: a lock around a shared map because the order of definitions per name must match the sequential order, and a merge in file order gives it with no lock.
- D2 Parse from `strings.Join(lines, "\n")`. Rejected: keeping the raw bytes in `sourceFile` because it holds every source twice in memory for the run; the join gives back the bytes exactly, since `loadSources` split them on `"\n"`.
- D3 Cap workers at `GOMAXPROCS`. Rejected: a worker per file, which would open as many files at once as the repository has.
- D4 Leave the wall-clock gain to depend on the machine: with one core the loops run as before, minus the second read. Rejected: a setting for the worker count, because nothing needs one.
- D5 Parse every non-test Go file, as today. Rejected: parsing only the files that name a plan symbol, because the per-run defs cache is keyed on the repository, not the plan text, so a filter would change the cache key, and every reader of `defs` would need its own proof.

## Risks

- A data race on a shared slot or map corrupts the lists silently → each worker writes only index `i` of a pre-sized slice, the maps are built after `wg.Wait`, and S1 to S4 compare against the sequential reference; the targeted tests also run once with `-race` where the toolchain has it.
- More files open at once than a low `ulimit -n` allows → the cap is `GOMAXPROCS`, a read that fails is skipped like an unreadable file today.
- The gain is smaller on a busy or single-core machine → the target is relative to a baseline run alternately in the same session, and the PR reports the numbers either way.

PRs: one for the change

Deploy: n/a (no stored state; the binary alone changes).

Rollback: n/a (revert the PR; nothing persists).

## Observed

- Baseline, on `origin/main` at `9d6e81b` (includes #298 and #300): a scratch program calls `ValidateChangeManifest` 12 times on a copy of the archived `handoff-closes-old-chat` plan, with a CPU profile, in a scratch repository root that holds a fixed copy of `src` and `docs`. Runs vary with machine load, 127 to 218 ms; alternated with the prototype below the baseline median was 157 to 177 ms.
- Profile (1.13 s in `ValidateChangeManifest`): `reviewTouches` 55%; `goDefs` 26% (`go/parser.ParseFile` 27% of the run); `loadSources` 21% (`filepath.WalkDir`, `os.ReadFile`); `os.ReadFile` 35% in total, the part not under `loadSources` being the second read in `goDefs`; `buildRefIndex` 4%.
- `loadSources` is at `src/core/review_touch.go:61`: a walk that reads each file in the loop and splits it on `"\n"`. `goDefs` is at `src/core/review_touch.go:196`: it calls `parser.ParseFile` on `filepath.Join(repoRoot, s.path)` with no source text, so it reads the file again. Both callers are in `src/core/review_share.go` (`reviewShare.sources` at line 44, `reviewShare.goDefs` at line 73), which keep the answer for one run.
- Prototype, in a scratch worktree only (not in the project): `parallelEach` with `GOMAXPROCS` workers (10 on this machine) in both functions, `goDefs` parsing the joined lines. Alternated with the baseline over 4 rounds the median per run was 95 to 127 ms against 157 to 177 ms, about 35% lower.
- Existing tests that read these lists: `src/core/review_test.go`, `review_wiring_test.go`, `review_refs_test.go` and the snapshot tests in `src/core/review_snapshot_test.go`.

## Assumptions

- The machine has several cores; the plan's gain is a wall-clock gain and the CPU time stays about the same.
- `strings.Join` of the lines `loadSources` produced is byte-identical to the file it read, because `strings.Split(s, "\n")` and `strings.Join(parts, "\n")` are inverses.

## Non-goals

- Parsing only the files a plan names (D5), or any stored index.
- Changing which files `loadSources` reads or which definitions `goDefs` keeps.
- `treeSitterDefs` and `storageKeys`, which read few files.

## Deferred

- None: the remaining time is in `reviewTouches` itself; re-profile after this change before planning more.

## Tasks

### Phase parallel source load and Go definitions
{: id="phase-01" status="accepted" file="phases/01-parallel-load.md"}

## Validate

- [x] V1.1 `go test ./src/core/ -run 'TestParallelEach|TestLoadSourcesEquivalence|TestGoDefsEquivalence' -count=1` covers S1,S2,S3,S4,S5,S6
- [x] V1.2 `go test ./src/core/ -run 'TestReview|TestRefHints|TestAllCallers|TestSettingUnwired' -count=1 -short` covers S7
- [x] V1.3 manual: `git status --short` after `qrtx change verify --change review-source-load-cost` lists no file the change wrote, and the median of 12 runs on the scratch plan is at least 20% below the baseline run alternately covers S8

## Constitution

- C1 Rule 1: sdd plans with sdd → planned in `sdd/changes/review-source-load-cost/`, built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name test patterns in one package; CI runs the full suite.
- C4 Rule 4: Agents edit with the Edit tool → every task is an edit, never chained with a test, commit or push.
- C5 Rule 5: Long test runs go in the background → the equivalence tests read the repository once and run with `-run`.

## Review

- None: read `loadSources`, `goDefs`, `reviewShare.sources` and `reviewShare.goDefs`; both results are built once per run and only read afterwards, and the two functions are called from `src/core/review_share.go` and `codeDefs` only.

## Gaps

- None: each Acceptance bullet has a task and a scenario, and the one correctness risk (a race that reorders or drops definitions) is answered by S1 to S4 and the `-race` run.
