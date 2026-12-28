```change
name: perf-hot-paths-2
status: complete
packages: []
issues: ["kaneo:hq8nbrjcfi8njhyrp7931sip", "kaneo:hpueo82zx78vcyswhgmp89fu", "kaneo:gqu3gb66was5f9gvvkmm6i12"]
```

## Why

`perf-hot-paths` (PR 287) measured three leads and closed them with no change. The user then asked for them to be done anyway ("also do the 3 canceled ones", then "complete all of them"). This follow-up does the part of each that is safe and says plainly where it stopped.

## User request

{: id="user-request"}
"you may complete all them no need to stop", answered "Also do the 3 canceled ones" to which of the three canceled issues to do: `kaneo:hq8nbrjcfi8njhyrp7931sip` (TextIndex.Symbols), `kaneo:hpueo82zx78vcyswhgmp89fu` (one repo scan shared), `kaneo:gqu3gb66was5f9gvvkmm6i12` (git calls). Same branch and PR as `perf-hot-paths`.

## Acceptance

- `TextIndex.Symbols` returns the same hits as before and runs its regexp only on lines that contain the symbol.
- One docs run (`GenerateDocsWith`) scans the repository's Go packages once, however many changes it draws a view for; a scan outside a run is never reused.
- The git-call issue ends with a recorded decision and its reason.

## Requirements

- Q1 `TextIndex.Symbols` SHALL return the same hits as before.
- Q2 `ScanGoPackages` SHALL reuse one result only while a docs run is open, and SHALL scan afresh outside it.
- Q3 The git-call audit SHALL change no git call unless the result stays as fresh as before.

## Scenarios

- S1 (Q1) WHEN a source file defines the symbol and others do not THEN `TextIndex.Symbols` returns the same path and line as before.
- S2 (Q2) WHEN `ScanGoPackages` runs twice inside a docs run and a package appears between the calls THEN the second call returns the first result.
- S3 (Q2) WHEN `ScanGoPackages` runs outside a docs run, or after the run ends, and a package appeared THEN it returns the package.
- S4 (Q3) WHEN the only timer-driven git call (`git worktree list` in `watchRoot`) could be cached THEN it is left alone, because the list carries each worktree's HEAD, branch and lock, which a cache would serve stale; the decision is recorded and the issue closed.

## Decisions

- D1 Gate `TextIndex.Symbols`'s regexp with `strings.Contains(line, name)`. Rejected: building a token index, because the SQLite index already is one and this path is its fallback.
- D2 Share the scan by an explicit run scope (`shareGoScan`, opened in `GenerateDocsWith`) that drops the result when the run ends. Rejected: a time-based or mtime-keyed memo, because a stale scan would reach `qrtx docs status` and tests, and a key needs the very walk it is meant to save.
- D3 Leave the git calls alone. Rejected: caching `git worktree list` for the daemon tick, because it costs about 15 ms per 5 s tick and the cached list would serve stale HEAD, branch and lock fields.

## Risks

- A caller mutating a shared `GoPackage` would change the next caller's view → `get` and `put` copy the slice, and the callers (`docs_bdd.go`, `docs_components.go`, `docs_llm.go`, `cli/docs.go`) only read it.
- A run that ends on a panic leaves the scope open → `defer shareGoScan()()` closes it.

PRs: one for the change

Deploy: n/a (no data or process boundary changes)

Rollback: n/a (a plain revert)

## Observed

- `src/core/textindex.go:56-63` ran `defRE.MatchString` on every line of every source file; `StoredIndex` reaches it only as its fallback (`storedindex.go:80,93`).
- `src/core/docs_gen.go:139` calls `BuildBDDView` once per change, and `docs_bdd.go:147` and `docs_components.go:28` each call `ScanGoPackages`, which walks and parses the repository's Go files (`docs_arch.go` `scanGoPackages`).
- `src/core/sync_watch.go:138,147` calls `worktreesOf` every daemon tick (`defaultSyncTick`, 5 s); the list holds `Head`, `Branch` and `Locked` (`parseWorktrees`).

## Assumptions

- The user's go-ahead from the first change covers this follow-up (same branch and PR), and the answer "Also do the 3 canceled ones" is the scope.

## Non-goals

- Caching in a long-lived process outside a docs run.

## Deferred

(none)

## Tasks

### Phase follow-ups
{: id="phase-01" status="accepted" file="phases/01-follow-ups.md"}

## Validate

- [ ] V1.1 `go test ./src/core/ -run 'TestTextIndexSymbols|TestTextIndexRanked' -count=1` covers S1
- [ ] V1.2 `go test ./src/core/ -run 'TestScanGoPackagesSharedInRun' -count=1` covers S2,S3
- [ ] V1.3 `go test ./src/core/ -run 'TestDocsGen' -count=1 -short` covers S2

## Constitution

- C1 Rule 1: sdd plans with sdd → this follow-up is `sdd/changes/perf-hot-paths-2/`, planned before its code.
- C2 Rule 2: plan, code and archive in one PR → it is archived on the branch of PR 287.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use `-run` filters.
- C4 Rule 4: edit with the Edit tool, no chained commands → each task edits with the Edit tool and runs its check separately.
- C5 Rule 7: One go-ahead per change between plan and PR → the user's "no need to stop" and the scope answer are the go-ahead; push and PR are the open PR 287.

## Review

- R1 D2 vs `docs_llm.go:271` and `cli/docs.go:597` call `ScanGoPackages` outside `GenerateDocsWith` → not a conflict because the scope is closed there, so they scan afresh as before.
- R2 D3 vs the user's request to do the git issue → the issue is closed with the reason in S4; a cache would trade a measured 0.3% of one core for stale worktree fields, so it is not made.

## Gaps

- G1 Tasks changelog fragment → applied: task 1.4 adds a line to `changelog.d/perf-hot-paths.md`.
- G2 Scenarios S1 relies on the existing `TestTextIndexSymbols` → none: it covers a definition in one file among others.
