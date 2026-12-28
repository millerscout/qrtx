```change
name: finish-apply-review-hint-cache
status: complete
packages: []
issues: ["kaneo:d4rsctk0ymfxagmkin5d2x4f"]
```

## Why

`qrtx change finish-apply` and `verify` spend most of their time in the review hints, which `reviewTouches` computes by running each plan symbol's regular expressions over every line of every source file. The issue proposed a stored per-file index. Profiling the current code shows the cost is elsewhere: the regular expressions, not parsing and reading. A literal check before each regular expression removes most of that cost with nothing stored, so nothing can go stale.

## User request

{: id="user-request"}
finish-apply takes 380 ms: the review hints read and parse every Go source each run

Measured by change profile-skipped-paths, qrtx v0.11.100 on a clone of this repo, file backend, 9 alternated runs: change finish-apply median 383 ms (min 316, max 540). In-process CPU profile of 12 runs: 97% of FinishApply is ValidateChangeManifest -> manifestFaults -> specSectionFaults -> reviewSectionFaults -> allReviewHints -> reviewTouches (src/core/review.go:501). Inside it goDefs parses all Go files (33%, src/core/review_share.go goDefs) and sources loads them (22%). The hints are computed once here, so the cost is the work itself, repeated in every process: nothing is kept between runs. Fix idea, not verified: a stored index keyed by file mtimes like the code index, or skip the hints on finish-apply when the plan text and the sources are unchanged since the last finish-propose.

Tracker: `kaneo:d4rsctk0ymfxagmkin5d2x4f`

## Acceptance

- `qrtx change verify` and `finish-apply` print the same hints, faults and output as before on every plan.
- On the measured plan (`handoff-closes-old-chat`, eight R lines) the median of `ValidateChangeManifest` over 12 in-process runs drops from about 400 ms to under 250 ms, measured with the command in Observed.
- Nothing new is stored: no file, table or cache outside the process.

## Requirements

- Q1 `symbolUse.match` SHALL return exactly what its regular expressions return, for every path and line.
- Q2 `symbolUse.match` SHALL run a regular expression only on a line that contains the literal name the pattern is built from.
- Q3 The review packet, the hints, `finish-propose`, `finish-apply` and `verify` output SHALL NOT change.
- Q4 The change SHALL add no stored state, so a deleted, locked or stale file cannot change a hint.

## Scenarios

- S1 (Q1) WHEN every source line of this repository is matched against each use built for the symbols of the measured plan, with and without the literal check, THEN the two answers are equal for every line.
- S2 (Q1) WHEN a name is part of a longer identifier (`Save` in `SaveAll(`, `Open` in `Reopen(`) THEN the regular expression still decides, so `match` is false exactly where it is false today.
- S3 (Q1) WHEN the use is a Go function, a Go method, a Go type literal or constructor, or a non-Go function, method or constructor THEN each line its regular expression matches contains that use's literal.
- S4 (Q2) WHEN a line does not contain the literal THEN the regular expression is not run on it, and a counter of regular-expression runs over this repository's sources is below a tenth of the lines checked.
- S5 (Q3) WHEN the review tests and snapshot tests run THEN their expected hints and packets are unchanged.
- S6 (Q4) WHEN `git status` is read after `verify` THEN it lists no new file, and `.qrtx` holds nothing the change wrote.

## Decisions

- D1 Add a literal prefilter to `symbolUse`: a `need` string set where each use is built, checked with `strings.Contains` before the regular expression. Rejected: a stored per-file index of definitions and sources because Observed shows `goDefs` and source loading are about a quarter of the run on the measured plan, so the cache could never save more than that, and it adds stale-data cases and a second reader of the store.
- D2 Set `need` explicitly at each place a use is built. Rejected: deriving it from the regular expression text because a required literal cannot be read reliably out of alternations such as `New<T>\(|<T>\{`.
- D3 Keep `finish-apply` computing the hints. Rejected: skipping them when the plan text and sources match those of `finish-propose` because both change between the two commands (ticks edit the plan, apply edits the code), so the skip would never fire on a real run, and keyed on the claims alone it would stop apply and archive catching hints raised by code written during apply.
- D4 Leave `buildRefIndex` (about 18% of the run) and `goDefs` for a later change if the re-measure still shows them. Rejected: doing them now because the prefilter alone may reach the target and each has its own equivalence risk.

## Risks

- A use built with a wrong `need` hides a real hint → S1 and S3 compare the filtered answer with the regular expression over this repository's sources, and a use with no `need` skips the filter.
- A plan with few symbols gains little → the gain is bounded by the regular expressions' share of the run, and Acceptance names the plan measured.

PRs: one for the change

Deploy: n/a (no stored state; the binary alone changes).

Rollback: n/a (revert the PR; nothing persists).

## Observed

- Command, run from the repository root on `main` at `7b0e953` with a binary built from it: `qrtx change verify --change handoff-closes-old-chat`, 9 runs, wall time 0.27 s each (includes process start). The older v0.11.95 on PATH is not a valid baseline: it predates the single-scan change.
- In-process: a scratch program calling `ValidateChangeManifest` 12 times on `handoff-closes-old-chat` took 278 to 603 ms per run, median about 400 ms (CPU profiling on).
- That profile (3.08 s in `ValidateChangeManifest`): `reviewTouches` 64%; `symbolUse.match` 36% (`src/core/review_touch.go:319`); `buildRefIndex` 18% (`src/core/review_refs.go:57`); `goDefs` 14% (`src/core/review_touch.go:196`); `loadSources` 10%; regular expressions in total 55%. The issue's 33% and 22% for `goDefs` and sources do not hold for this plan.
- `orca-parallel-fanout` verifies in 0.10 s: `reviewTouches` returns early when a plan names no storage key or symbol (`src/core/review_touch.go:489`), so the cost scales with the symbols a plan names.
- `symbolUse.match` is called from `src/core/review_touch.go:565` and `callSites` at `src/core/review_wiring.go:325`. Every use is built in `symbolUses` and `foreignUses` (`src/core/review_touch.go:350`, `:398`), and each of its patterns contains the symbol or type name as a literal.
- `allReviewHints` already keeps its answer within one run (`src/core/review.go:510`, `reviewHintsComputed` counts computations); the existing tests live in `src/core/review_test.go`, `review_wiring_test.go` and `review_share_test.go`.

## Assumptions

- The measured plan is typical of plans that name symbols; plans that name none already return early.
- A line that matches a pattern always contains the pattern's name, because every pattern is built from `QuoteMeta` of it.

## Non-goals

- A stored index, `.qrtx/index.db` rows or any file the change writes.
- Changing which hints exist, their wording or the packet.
- Speeding up `finish-propose`, which `finish-propose-single-scan` already covered.

## Deferred

- `buildRefIndex` and `goDefs` cost (D4): re-profile after this change and plan a second slug only if they still dominate.

## Tasks

### Phase literal prefilter for symbol uses
{: id="phase-01" status="accepted" file="phases/01-literal-prefilter.md"}

## Validate

- [x] V1.1 `go test ./src/core/ -run 'TestSymbolUseNeedle|TestSymbolUsePrefilterEquivalence' -count=1` covers S1,S2,S3,S4
- [x] V1.2 `go test ./src/core/ -run 'TestReview|TestAllReviewHints' -count=1 -short` covers S5
- [x] V1.3 manual: `git status --short` after `qrtx change verify --change handoff-closes-old-chat` lists no file the change wrote, and the 12-run median is under 250 ms covers S6

## Constitution

- C1 Rule 1: sdd plans with sdd → planned in `sdd/changes/finish-apply-review-hint-cache/`, built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name test patterns in one package; the full suite is left to CI.
- C4 Rule 4: Agents edit with the Edit tool → every task is an edit, never chained with a test, commit or push.
- C5 Rule 5: Long test runs go in the background → the equivalence test walks the repository once and is run with `-run`; anything over a minute goes to the background.

## Review

- R1 Q1 the hint lists 11 call sites of `match` in 8 files → not a conflict because only `src/core/review_touch.go:565` and `src/core/review_wiring.go:325` call `symbolUse.match`; the rest are `excl.match` in `docs_arch.go` and `docs_lang.go`, `b.match` in `scripts/telemetrybench`, and JavaScript `String.match` inside the docs HTML strings, all other types. Both real callers filter with the same `isDefLine` first and are covered by S1.

## Gaps

- None: each Acceptance bullet has a task and a scenario, and the one risk (a wrong `need`) is answered by S1 and S3.
