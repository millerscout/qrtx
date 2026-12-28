```change
name: finish-propose-single-scan
status: complete
packages: []
issues: ["kaneo:c7448aq8uuvim34xqvsr3a67"]
```

## Why

`qrtx change finish-propose` takes about 1.1 s on this repository, and `/sdd-propose` runs it at least twice per plan. A profile (change `profile-skipped-paths`) found two repeated costs: the review hints are computed twice per run, and the Go packages are scanned for a report that `finish-propose` never prints. Both are removed here without changing what the command prints.

## User request

{: id="user-request"}
finish-propose takes 1.1 s: review hints computed twice, plus a package scan

Measured by change profile-skipped-paths, qrtx v0.11.100 on a clone of this repo (207 archived plans), file backend, 9 alternated runs: change finish-propose median 1086 ms (min 851, max 1539). In-process CPU profile of 12 runs: allReviewHints is 2170 ms of 5980 ms total (36%) and both its callers pay it: ScoreChangeManifest -> computeSpecDepth (1170 ms) and proposeFaults -> manifestFaults -> specSectionFaults (1020 ms). The reviewShare cache (src/core/review_share.go:107 cachedHints) only keeps hints while a shareReviewScan is open (depth > 0), and the two callers each open their own, so the hints are computed twice per finish-propose (src/core/finish.go:23, :48 and :191). Also ProposeContext -> componentsFor -> ScanGoPackages is 1110 ms (19%) even for a change with packages: [] (src/core/docs_components.go:27). Fix idea, not verified: open one shareReviewScan around FinishPropose, and skip the package scan when the change names no package.

Tracker: `kaneo:c7448aq8uuvim34xqvsr3a67`

## Acceptance

- One `finish-propose` run computes the review hints once, and reads no Go package for the components report.
- Its stdout, its stderr and its exit code are the same as before for the same plan, except that a `components:` warning, which only said the package scan failed, is no longer printed.
- `qrtx change propose-context` (text and `--json`) prints the same as before, components included.
- The median time of `finish-propose` on the clone used in `profile-skipped-paths` is measured before and after and both numbers are recorded; it is lower.

## Requirements

- Q1 `FinishPropose` SHALL compute the review hints of one plan once, however many of its steps ask for them.
- Q2 `ProposeContext` in warnings-only mode SHALL NOT scan the Go packages, and SHALL leave its warnings and overlaps as they were.
- Q3 `ProposeContext` outside warnings-only mode SHALL keep returning the components.
- Q4 The hints SHALL NOT outlive the run: a plan or a source edited between two runs shows in the second.
- Q5 `finish-propose` SHALL print the same stdout, stderr and exit code as before, apart from the `components:` warning.

## Scenarios

- S1 (Q1) WHEN `FinishPropose` runs on a plan THEN the review hints are computed once for the plan's text.
- S2 (Q2) WHEN `ProposeContext` runs with `WarningsOnly` on a change that names a Go package THEN `Components` is empty and `Warnings` and `Overlaps` equal those of a full run.
- S3 (Q3) WHEN `ProposeContext` runs without `WarningsOnly` on the same change THEN `Components` lists the package as before.
- S4 (Q4) WHEN a source file gets a new use of a symbol the plan names between two `FinishPropose` runs THEN the second run's review hints show it.
- S5 (Q5) WHEN the old and the new binary run `finish-propose` on 20 archived plans copied as active changes THEN stdout, stderr and exit code are identical for each.

## Decisions

- D1 `FinishPropose` opens one `shareReviewScan` at its top and closes it on return, so `proposeFaults` and `ScoreChangeManifest` share the cache already built for that. Rejected: a cache on disk between processes, because a plan or source edit would need an invalidation rule and the run-scoped cache already has one; rejected: reusing the first check's result inside `ScoreChangeManifest`, because the score returns `verify_err` and `spec_depth` from its own check and reshaping it changes more than needed.
- D2 `ProposeContext` skips `componentsFor` when `opts.WarningsOnly` is set, since `FinishPropose` reads only `Warnings` and `Overlaps`. Rejected: skipping the scan when `packages:` is empty, because `componentsFor` also takes the packages named in the tasks, so an empty list does not mean no components; rejected: caching `ScanGoPackages` for this run, because nothing here needs the result.
- D3 A test hook `reviewHintsComputed` (a function variable called when the hints are computed, nil in production) counts computations for S1. Rejected: asserting on time, because a timing test is the kind of flake this repository just fixed.
- D4 The `components:` warning is dropped from warnings-only runs. It reported only that the scan failed, `finish-propose` printed it among the other warnings, and a failing scan still shows in `qrtx change propose-context`. Rejected: running the scan only to keep that line, because the scan is the cost.

## Risks

- A result kept for the whole run goes stale if something edits a source or the plan mid-run → `FinishPropose` edits neither before `ScoreChangeManifest`; its later steps (`EnsureCardAfter`, `MirrorAfterChange`) write the manifest's links, and the cache is keyed by the plan's text, so a changed text is recomputed (S4 covers the next run).
- Output drifts in a case no test names → S5 compares the old and the new binary on 20 plans.
- `WarningsOnly` gets another caller that wants components → its doc comment now lists them as skipped.

PRs: one for the change

Deploy: n/a (nothing persists and no other process is involved)

Rollback: n/a (nothing persists; revert the commit)

## Observed

- `src/core/finish.go:23` calls `ProposeContext(..., WarningsOnly: true)`, `proposeFaults` (line 35, which reaches `ValidateChangeManifest` at line 191 through `manifestFaults`) and `ScoreChangeManifest` (line 48); it reads only `rep.Warnings` and `rep.Overlaps` (lines 27, 30, 35, 42).
- `src/core/manifest_quality.go:60` and `:267`, `src/core/review.go:90` and `:502` each open `defer shareReviewScan()()`; `src/core/review_share.go:107` `cachedHints` keeps hints only when `depth > 0`, and `shareReviewScan` (line 30) drops everything when the outermost run closes. `FinishPropose` opens none, so `proposeFaults` and `ScoreChangeManifest` each compute the hints.
- `src/core/propose_context.go:166` calls `componentsFor` on every run; `WarningsOnly` (line 22) skips only the backlog, issue summary and known fixes. `componentsFor` (`src/core/docs_components.go:27`) starts with `ScanGoPackages`, and its `declared` list is the manifest's packages and the packages named in its tasks.
- Before, from `profile-skipped-paths` (clone of this repo, file backend, `qrtx v0.11.100`, 9 alternated runs): `finish-propose` median 1086 ms; `change propose-context` 620 ms; `change score` 231 ms; `change verify` 181 ms.
- `TestReviewHintsSeeChangesBetweenRuns` (`src/core/review_share_test.go:38`) already covers a source edited between two runs of `allReviewHints`.

### After

- Old binary (`main` at `587340a`) and new binary (this branch), both `qrtx v0.11.101`, on the clone of `profile-skipped-paths`, `finish-propose --change wb`, 9 alternated runs, twice: old median 506 and 460 ms (min 444), new median 213 and 209 ms (max 224). The machine was quieter than in the 1086 ms measurement, so compare old with new, not with that number: about 55% lower.
- 19 distinct archived plans (two of the 20 picked shared a slug) copied as active changes with `issues: []`, run by the old binary in one copy of the clone and by the new binary in an identical copy: stdout, stderr and exit code identical for 19 of 19 (14 exit 0, 5 exit 1 on faults of the old plans).
- `go test ./src/core/ -run '^TestProposeContext|^TestFinishPropose|^TestReviewShare|^TestReviewHints' -count=1 -short` passes; `TestFinishProposeHintsOnce` counts one computation of the hints for a plan that reaches the score.

## Assumptions

- Nothing between `proposeFaults` and `ScoreChangeManifest` changes the plan text or a source; `finish.go` lines 35 to 48 read the manifest and print.
- The two hint computations are the 1170 ms and 1020 ms rows of the profile, which add up to its 2170 ms total.

## Non-goals

- Speeding up `finish-apply`, which is its own card (`kaneo:d4rsctk0ymfxagmkin5d2x4f`).
- Caching anything between processes.
- Skipping other parts of `ProposeContext` (code hits, the graph, existing behaviour) in warnings-only mode.

## Deferred

- None.

## Tasks

- [x] 1.1 `src/core/review.go`: call `reviewHintsComputed` when `allReviewHints` computes (D3). `src/core/finish.go`: `defer shareReviewScan()()` at the top of `FinishPropose` (D1). `src/core/finish_share_test.go` (new): `TestFinishProposeHintsOnce` counts the computations of one run (S1) and `TestFinishProposeSeesEdits` runs it twice around a source edit (S4). covers S1,S4. verify: `go test ./src/core/ -run '^TestFinishProposeHintsOnce$|^TestFinishProposeSeesEdits$' -count=1 -short`
- [x] 1.2 `src/core/propose_context.go`: skip `componentsFor` when `opts.WarningsOnly` (D2, D4) and say so in the `WarningsOnly` comment; `src/core/propose_context_components_test.go` (new): `TestProposeContextWarningsOnlyComponents` for S2 and S3. covers S2,S3. verify: `go test ./src/core/ -run '^TestProposeContextWarningsOnlyComponents$' -count=1 -short`
- [x] 1.3 Compare the old binary (built from `main`) with the new one in the scratchpad on a clone: 20 archived plans copied as active changes, `finish-propose` stdout, stderr and exit code identical for each; then 9 alternated runs of each binary on the `profile-skipped-paths` clone; write both medians and the comparison under Observed. covers S5. verify: the medians and `identical for 20 of 20` are under Observed; no repository file changes.
- [x] 1.4 `changelog.d/finish-propose-single-scan.md`: a `### Changed` entry. verify: `scripts/changelog-collect.sh --check`

## Validate

- [x] V1.1 `go test ./src/core/ -run '^TestFinishProposeHintsOnce$|^TestFinishProposeSeesEdits$' -count=1 -short` covers S1,S4
- [x] V1.2 `go test ./src/core/ -run '^TestProposeContextWarningsOnlyComponents$' -count=1 -short` covers S2,S3
- [x] V1.3 `manual:` old and new binary print identical stdout, stderr and exit code on 20 plans, covers S5

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`; archived on the same branch after `finish-apply`.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 use `-run` filters and one package.
- C4 Rule 4: Edit tool, no chained edit and test → every edit uses the Edit tool and each test run is its own command.
- C5 Rule 5: long test runs in the background → the 9-run timings and the 20-plan comparison go in the background; the tests are `-short`.
- C6 Rule 6: no empty or useless folders → the new files are two tests and a changelog fragment; the comparison files stay in the scratchpad.
- C7 Rule 7: one go-ahead per change → one go-ahead covers push and PR.
- C8 Rule 9: sync the base before the PR → `qrtx change sync-base` before the PR.

## Review

- None: read the packet and the cited code (`finish.go`, `review_share.go`, `propose_context.go`, `docs_components.go`) here; this session is non-interactive and cannot start a separate reader.

## Gaps

- None: each Acceptance bullet has a task and a scenario; the one warning that goes away is named in Acceptance, D4 and Risks.
