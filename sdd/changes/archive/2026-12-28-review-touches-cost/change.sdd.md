```change
name: review-touches-cost
status: complete
packages: []
issues: ["kaneo:vupkp4d8pxkl0ztpf168cu6m"]
```

## Why

`reviewTouches` runs on every `verify`, `finish-propose`, `finish-apply` and `review-packet`. Its largest single part is a regexp that asks "is this line a definition?" of every source line, before the cheap check of whether the line names the symbol at all. Asking in the other order gives the same answer for far less work.

## User request

{: id="user-request"}
Speed up `reviewTouches` (`src/core/review_touch.go`), the part of the review hints that is left after review-hint-cache (#298), review-ref-index-cost (#300) and review-source-load-cost (#302). On a plan with eight review lines, `ValidateChangeManifest` fell from about 400 ms to about 100 ms; what remains is `reviewTouches` itself, `allCallerHints` and the `symbolUse.match` calls over every source line. Profile first and plan only what the profile shows; the output of `review-packet`, `verify`, `finish-propose` and `finish-apply` must stay byte-identical.

Started from qrtx change `review-touches-cost`.

Tracker: `kaneo:vupkp4d8pxkl0ztpf168cu6m` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/vupkp4d8pxkl0ztpf168cu6m)

## Acceptance

- `review-packet`, `verify`, `finish-propose` and `finish-apply` print the same bytes as before.
- Validating a plan whose claims name symbols takes less time: the definition regexp runs only on lines that already match the symbol.

## Requirements

- Q1 The review hints SHALL report the same touches, call sites and hints as before.
- Q2 The definition check SHALL run only on lines that match a symbol's call pattern.

## Scenarios

- S1 (Q1) WHEN a source line defines a function whose name also matches the call pattern THEN it is listed neither as a caller touch nor as a call site.
- S2 (Q1) WHEN `review-packet` runs on the same plan and tree with the old and the new binary THEN the two outputs are byte-identical.
- S3 (Q2) WHEN a source line does not match the symbol's call pattern THEN the definition regexp is not run on it.

## Decisions

- D1 One method, `symbolUse.callsAt`, holds the order (`match` first, then `isDefLine`), and both line loops use it: `src/core/review_touch.go:628` and `src/core/review_wiring.go:325`. Rejected: swapping the two operands at each site, because the order would then be written twice with nothing to test.
- D2 `isDefLine` keeps its two regexps. Rejected: replacing them with prefix checks, because after D1 they run on few lines and a hand-written check could differ from the pattern.
- D3 `allCallerHints`, `storageKeys` and `symbolUse.match` are left as they are. Rejected: working on them now, because the profile shows no comparable waste in them.

## Risks

- The reorder changes an answer → both functions only read the line, so the two orders are equal; a test compares them on every line of this repository's sources.
- PRs: one for the change.

Deploy: n/a (one binary, nothing persisted, no other process involved).

Rollback: n/a (nothing persists).

## Observed

- `src/core/review_touch.go:628` and `src/core/review_wiring.go:325` both test `u.isDefLine(line) || !u.match(s.path, line)`, so `isDefLine` runs first on every line in scope.
- `src/core/review_touch.go:404` `isDefLine` runs `goFuncLineRE` or `defLineRE`; `src/core/review_touch.go:376` `match` returns early when the line lacks the symbol's name.
- Profile on `origin/main` (72738c4), `ValidateChangeManifest` 12 times per archived plan: `isDefLine` took 0.11 s of the 0.26 s, 0.39 s and 0.28 s spent in `reviewTouches` on three plans.
- A scratch copy with the operands swapped, minimum of 5 alternating runs, old to new: 67 to 62 ms, 81 to 72 ms, 101 to 87 ms, 75 to 63 ms.
- `allCallerHints` was 0.02 s of 0.19 s on the first plan profiled; the request's 55% share for `reviewTouches` predates #302, and it is now about 10 to 16% of samples.
- `src/core/review_wiring_test.go:190` `TestSymbolUsePrefilterEquivalence` counts pattern runs through `match` only, which the reorder leaves alone.

## Assumptions

- A saving of 5 to 15 ms a run (7 to 16%) is worth a change this small.

## Non-goals

- File reading, Go parsing, the reference index and garbage collection, which take most of the remaining time.
- Any stored cache between runs.

## Tasks

- [x] 1.1 Add `symbolUse.callsAt` in `src/core/review_touch.go` and use it in both line loops, the other in `src/core/review_wiring.go` (D1); add a `symbolDefChecks` test hook in `isDefLine`, `TestSymbolUseCallSite` in `src/core/review_wiring_test.go` (on this repository's sources `callsAt` equals `!isDefLine && match` on every line, and the definition check runs only on matching lines), and `changelog.d/review-touches-cost.md`; build `qrtx` before and after and compare `review-packet` output on four archived plans with `cmp`; covers S1,S2,S3 (verify: `go test ./src/core -run 'TestSymbolUse|TestAllCallersHint' -count=1 -v` shows `TestSymbolUseCallSite` passing, and the four `cmp` runs exit 0)

## Validate

- [x] V1.1 `go test ./src/core -run 'TestSymbolUse|TestAllCallersHint' -count=1` covers S1,S3

## Constitution

- C1 Rule 1 → this plan passes `finish-propose` before any code changes.
- C2 Rule 2 → plan, code and archive ship in one PR (task 1.1, then `/sdd-archive`).
- C3 Rule 3 → V1.1 is one package with a `-run` filter.
- C4 Rule 4 → source edits use the Edit tool; tests run as their own commands.
- C6 Rule 6 → the worktree `../sdd-review-touches-cost` and scratch files are removed after the PR.
- C7 Rule 7 → one go-ahead covers apply, push and the PR as `millerscout`.
- C9 Rule 9 → `.sdd.yaml` sets `pr_sync: rebase`, so `qrtx change sync-base` runs before the PR.

## Review

- None: a second reader with fresh context checked every claim against the others, the cited code and the constitution; no conflicts and the packet printed no hints.
