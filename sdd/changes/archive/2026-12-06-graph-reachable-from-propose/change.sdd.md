```change
name: graph-reachable-from-propose
status: complete
packages: []
```

## Why

Change `file-symbol-graph` (PR 138) built a file reference graph in the stored index, and its pre-registered bench rule gave `stop` (edited files in the top 3: 13 with the graph off, 13 on, 13 two-hop, of 61), so `Related` stays off. The cause was reach, not quality: `collectCodeHits` asks `Related` only for non-`simple` bands and only with identifier tokens, and none of the 10 `rank_bench` rows gets there, so the graph was never asked. `Ranked` is the lookup every row does reach. This change lets the graph start from the files `Ranked` returned, and measures, with a fixed rule, whether their callers and callees find edited files that ranked text alone misses.

## User request

{: id="user-request"}
Follow-up to `file-symbol-graph`: "Propose follow-up so `Related` becomes reachable", with the slot policy chosen by the requester: "Measure both, rule picks": bench two variants against ranked-only, (a) neighbours fill only empty slots, (b) the best neighbour of the top 2 ranked files replaces the third ranked hit, and ship the better one by a fixed rule, or neither.

## Acceptance

- `collectCodeHits` can add graph neighbours of the files `Ranked` returned, through an optional index interface that `StoredIndex` implements and `TextIndex` and Aurora's `sddadapters.CodeIndex` do not, so neither changes.
- A `rank_bench` column measures ranked-only, fill and replace on the same 10 rows, and a rule fixed here, before the first run, picks the variant to switch on or none.
- With the switch off, which is the default until the verdict, `collectCodeHits` returns exactly what it returns today and the `propose-context --json` golden is unchanged.

## Requirements

- Q1 `StoredIndex` SHALL answer `Neighbours(project, seeds, exclude, limit)`: the callers and callees of the seed files by the edge rules of `file-symbol-graph` (hub limit, weights, no test or generated file, no seed and no excluded file in the result), ordered best first and cut at `limit`, reading no file content; a `StoredIndex` that has fallen back returns nothing.
- Q2 `collectCodeHits` SHALL, after the ranked step and only when the installed index offers `Neighbours` and `graphSlots` is not `off`, work on the list as it stands when the ranked step ends: in `fill`, when the list has fewer than 3 entries, add neighbours of all its entries into the empty slots; in `replace`, only when the list has exactly 3 entries, put the best neighbour of its first 2 entries in place of the third.
- Q3 A neighbour SHALL never displace the first two ranked hits, and a hit already listed SHALL never be listed twice.
- Q4 With `graphSlots` set to `off`, with an index that lacks `Neighbours`, and with a `StoredIndex` that has fallen back, `collectCodeHits` SHALL return what it returns today.
- Q5 `graphSlots` SHALL be set by the bench verdict of D3, which is fixed before the first run, and the first verdict stands.

## Scenarios

- S1 (Q2) WHEN ranked returns 2 hits and the first calls a function defined in a third file THEN `fill` returns the 2 ranked hits then that file with source `graph`.
- S2 (Q2,Q3) WHEN ranked returns 3 hits THEN `fill` returns the same 3.
- S3 (Q2,Q3) WHEN the list has 3 hits and a file outside them is called by the second hit THEN `replace` returns hits 1 and 2 then that file with source `graph`, in place of hit 3.
- S4 (Q2) WHEN `replace` finds no neighbour that is not already listed, or the list has fewer than 3 entries, THEN the list is unchanged.
- S5 (Q1) WHEN a seed is not in the index, or `limit` is 0, THEN `Neighbours` returns nothing; a neighbour is never a seed, an excluded file, a test file, a generated file or a deleted file; and results come best first.
- S6 (Q4) WHEN `graphSlots` is `off` THEN `collectCodeHits` is unchanged and the `propose-context --json` golden is byte-identical.
- S7 (Q4) WHEN the index is a `TextIndex`, or a `StoredIndex` that fell back to it, THEN no graph hit is added and the ranked hits are unchanged.
- S8 (Q5) WHEN `QRTX_RANK_BENCH=1` runs the column THEN it prints, per row, the edited files in the top 3 for off, fill and replace and the verdict by the rule of D3, and `graphSlots` in the code equals the verdict.

## Decisions

- D1 The seeded lookup is an optional interface `NeighbourIndex{ Neighbours(project string, seeds, exclude []string, limit int) []CodeHit }` in `src/core/providers.go`, like `RankedIndex`. Rejected: widening `CodeIndex.Related`, because Aurora's `sddadapters.CodeIndex` must keep compiling; and calling `Related` with the seed paths joined as a query, because `Related` takes query words and resolves them to definitions.
- D2 `graphSlots` is a package variable with the values `off`, `fill` and `replace`, default `off`, set by the verdict. Rejected: a runtime flag, because a verdict that has to be remembered per user is not a shipped behaviour.
- D3 The rule, fixed before the first run: a variant is `go` when the edited files in the top 3 of `collectCodeHits` exceed those of ranked-only by at least 2 over the 10 rows and no row finds fewer; if both are `go` the larger total wins and a tie goes to `fill`; if neither is `go`, `graphSlots` stays `off`. Rejected: shipping `replace` without the gate, because it can lose a ranked hit.
- D4 `Neighbours` reuses `graphQuery.neighbours` of `file-symbol-graph` with the given seeds, and excludes the seeds plus the `exclude` files the caller passes (the current list, so a listed file is never returned). Like `queryGraph`, it builds `eligible` (`rank_ok=1 AND gen=0`), orders with `sortNeighbours`, drops files that no longer exist (`os.Lstat`) and applies `limit`; no new edge rule. Rejected: a second implementation, because two edge rules would drift.
- D5 `replace` seeds with the first 2 entries of the list and excludes all 3, with `limit` 1; `fill` seeds with every entry, excludes all of them, with `limit` equal to the empty slots. Rejected: seeding with all 3 in `replace`, because the third is the slot being replaced and its own neighbours would justify its replacement.
- D8 "The list" is every hit collected when the ranked step ends, whatever its source (symbols, `Related`, `Semantic` or `Ranked`). `Ranked` asks for 3 files, so `fill` can add something only when fewer than 3 files match or an earlier step took a slot; on the bench rows `fill` is expected to equal `off`, and the bench records that instead of hiding it. If the list is empty there are no seeds and nothing is added. Rejected: seeding from the ranked hits only, because an earlier step's hit is as good a seed.
- D9 The bench harness gains a slots mode: `graphHits` sets `graphSlots` for the call and restores it, with `Related` stubbed to nil as before, so "ranked-only" means `graphSlots=off` under that stub. A new `slotsVerdict(off, fill, replace []int)` applies D3 (go per variant, then larger total, tie to `fill`) beside `graphVerdict`. Rejected: reusing `graphVerdict`, because it compares two variants only.
- D10 The plan stays uncommitted until its code is ready and the first push carries plan, code and archive; this is a choice of this change, on top of Rule 2. Rejected: committing the plan alone for review, because the requester asked that a plan not travel without its code.
- D6 The graph step runs after the ranked step inside `collectCodeHits`, with no new parameter. Rejected: moving `Related` ahead of `Ranked`, which the first bench already measured as unreachable.
- D7 This change builds on `file-symbol-graph` (PR 138) and starts after it merges. Rejected: re-implementing the graph here, because it exists on that branch.

## Risks

- A neighbour displaces a better ranked third hit under `replace` → D3 counts any row that finds fewer edited files as a failure, and `fill` cannot displace anything.
- The sample is the same 10 rows as before and is weak → the verdict is recorded as such; `off` stays the default and a `stop` costs nothing.
- Seeds that are ranked guesses lead to neighbours of the wrong files → the bench counts edited files in the final top 3 only, so a wrong neighbour is a loss, not a hidden cost.

Deploy: ship after PR 138 merges (this change reads its `refs` table and edge rules); the default `graphSlots` is `off`, so nothing changes for a user until the verdict switches a variant on.

Rollback: `git revert`; the index and its schema are those of `file-symbol-graph`, and `graphSlots` is read only in `collectCodeHits`.

## Observed

- `src/core/propose_score.go:466` (`collectCodeHits`): tokens only when the band is not `simple`; exact symbols, `Related`, `Semantic`, then `Ranked` asked for 3 files; the bench's five `simple` rows skip the token path and its five `context` rows have no identifier tokens, so only `Ranked` runs.
- `src/core/providers.go:15` (`RankedIndex`) is the optional-interface pattern this change follows.
- `src/core/storedgraph.go` (on PR 138's branch): `graphQuery.neighbours(seeds, exclude)` returns weighted callers and callees; `relatedGraph` seeds it from query words; `graphRelated` is false.
- `src/core/textrank_bench_test.go` (PR 138): `graphHits` swaps the lookup globals for a stored index and `graphVerdict` applies a margin of 2; this change extends the same harness.
- Result of `file-symbol-graph`, 2026-12-06: off 13, on 13, two-hop 13 of 61; `Related` was called on none of the 10 rows.

- Result of this change, 2026-12-06, `QRTX_RANK_BENCH=1 go test ./src/core -run TestGraphSlotsBench -v`, run once on commit 7d0ee33: edited files in the top 3: off 13, fill 13, replace 12, of 61. `fill` equals `off` on all 10 rows (D8: `Ranked` returns 3), and `replace` loses one on `tracker-precedence` (2 to 1) and gains none, so by D3 the verdict is `off`. `graphSlots` stays `off`; the first verdict stands.

## Assumptions

- The ranked top 2 are usually near the edited files even when the third is not, which is what `replace` bets on and the bench tests.

## Non-goals

- Import edges, embeddings and snippet compression.
- Changing Aurora's `sddadapters.CodeIndex` or running its tests.
- Changing the ranker.

## Deferred

- `local-embeddings`
- `code-hit-compression`

## Tasks

### Phase reach the graph from ranked hits
{: id="phase-01" status="accepted" file="phases/01-reach.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestStoredNeighbours' -v` covers S5
- [x] V1.2 `go test ./src/core -run 'TestCollectCodeHitsGraphSlots' -v` covers S1,S2,S3,S4,S6,S7
- [x] V1.3 `QRTX_RANK_BENCH=1 go test ./src/core -run 'TestRankBench|TestGraphSlotsBench' -v` prints the verdict of D3 covers S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/graph-reachable-from-propose/` and passes `finish-propose` before any code changes.
- C2 Rule 2: archive in the implementing PR → task 1.5 archives on the same branch as the code before the PR opens; D10 adds that the plan is not pushed alone.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use `-run` filters.
- C4 Rule 4: edits use the Edit tool and never chain with a test, commit or push → every task edits with the Edit tool and runs tests as separate commands.
- C5 Rule 5: long runs go in the background → the whole-suite run in task 1.5 runs in the background.
- C6 Rule 6: leave no useless folders → this worktree and the one of PR 138 are removed once their branches land.

## Review

- R1 Q1,D4 `graphQuery.neighbours` returns an unordered map and does not order, cut, or check files; `eligible` is built in `queryGraph` → D4 now names `eligible`, `sortNeighbours`, the `Lstat` drop and `limit`; Q1 says "no file content".
- R2 Q2,D5,S1 `fill` adds nothing when `Ranked` returns 3, so it is near `off` on the bench → D8 states this and the bench records it; the mixed-source list case is settled by D8.
- R3 Q2,D5,S3,S4,Q3 "top 2", "top 2 ranked" and "hits 1 and 2" named different sets, `replace` had no rule for fewer than 3, and `Neighbours` could return a listed file → Q2 and D5 say "first 2 entries of the list", `replace` acts only on exactly 3, and `exclude` carries the list.
- R4 D3,S8 `graphVerdict` is two-way and `graphHits` cannot select slot variants → D9 adds the slots mode and `slotsVerdict`, and defines the baseline.
- R5 C2 C2 described a rule the tree lacks → C2 now quotes the actual Rule 2 and D10 holds the plan-uncommitted choice.
- R6 Q3,S3,S4,D5 Q3 against S3 and S4 → not a conflict because `replace` overwrites only slot 3 and seeds from slots 1 and 2.
- R7 A1,S7 optional-interface wiring → not a conflict because `RankedIndex` is already an optional interface asserted on the index, and `NeighbourIndex` does the same; a fallen-back `StoredIndex` returns nothing (Q1).
- R8 Q1 no seed in the result → not a conflict because `neighbours` already skips excluded and non-eligible files, so a neighbour is never a file `Ranked` could not return.
