```change
name: rank-bench-wider
status: complete
packages: []
```

## Why

The retrieval track ended with three `off` verdicts (file graph `file-symbol-graph`, neighbour slots `graph-reachable-from-propose`, local embeddings `local-embeddings`) that all rest on the same 10 rows of `src/core/testdata/fixtures/rank_bench/rows.jsonl`. Margins of 1 to 3 files on 10 rows cannot separate ideas, and a `go` from 10 rows would be as weak as a `stop`. This change widens the sample to 52 rows and adds a cost column, then measures the seven off arms (graph, `fill`, `replace`, and hash and model embeddings each in `replace` and `fuse`) once under one rule fixed here before any run. It ships no behaviour: every switch stays as it is.

## User request

From the session that started this one: the user wanted native code retrieval in qrtx instead of adopting token-reducer. The stored index (`#85`) is on; the graph (`#138`), neighbours (`#141`) and embeddings (`#153`) are merged but off by verdicts on the same 10 `rank_bench` rows; snippet compression (`#151`) is closed. The user approved this change to widen the sample and add an end-to-end cost column before anything is revisited. A `go` leads to a separate change that switches an arm on; all `off` makes deleting the off code a candidate (ask the user then). The user chose archived-change requests (verbatim, long) as the row text, over short hand-written ones.

## Acceptance

- `rows.jsonl` holds the 10 old rows first, in their old order, then at least 30 more built from archived changes; every row's base unpacks and its edited files exist at that base.
- `QRTX_RANK_BENCH=1 go test ./src/core -run TestWiderBench -v` prints, per row and arm, the edited files in the top 3 and the words of the files those hits point at (what the agent reads next), then totals and one verdict per measured arm by the rule in D3; an arm that was not measured prints `not measured`.
- The verdicts are recorded in Observed, one line in `CHANGELOG.md` and one in `docs/embedding.md`.
- No shipped behaviour changes: `graphSlots`, `embedMode` and `relatedGraph` stay as they are, the `propose-context --json` golden is unchanged, `go list -deps ./src/core | grep -c modernc.org/sqlite` prints 0, and the old benches (`TestRankBench`, `TestStoredGraphBench`, `TestGraphSlotsBench`, `TestEmbedBench` and `TestStoredIndexParityRankBench` in `storedindex_test.go`) still read the first 10 rows only, so their verdicts stay reproducible.

## Requirements

- Q1 `rows.jsonl` SHALL keep its 10 rows first and unchanged, followed by rows built from archived changes, each with `name`, `base`, `request`, `edited`.
- Q2 Every old bench, the parity bench included, SHALL read exactly the first 10 rows through `oldRankRows`, and a count check SHALL fail when the file has fewer than 10 rows (old benches) or fewer than 40 (the wider bench: the 10 old rows plus at least 30) instead of comparing with a constant of 10.
- Q3 `TestWiderBench` SHALL, per row, run ranked-only, graph, `fill`, `replace` and the embedding arms on the tree at the row's base, and print per row and arm the hits, the edited files among the top 3 and the cost (D2).
- Q4 The verdict of each arm SHALL be computed by the rule of D3, which is written here before any run.
- Q5 Nothing the `qrtx` binary does SHALL change.

## Scenarios

- S1 (Q1) WHEN `readRankRows` reads the file THEN the first 10 names equal the old ones in order and the file has at least 40 rows.
- S2 (Q2) WHEN a file has 9 rows THEN the old count check fails; WHEN it has 52 rows THEN `oldRankRows` returns 10 and every old bench, the parity bench included, uses only those; WHEN it has 39 rows THEN the wider floor fails and at 40 it passes.
- S3 (Q4) WHEN an arm gains 3 or more edited files over ranked-only, loses on at most 1 row and its cost is at most 110% of ranked-only's THEN its verdict is `go`; WHEN any of the three fails THEN `off`. A unit test covers each boundary (gain 2 and 3, 1 and 2 rows lost, cost 110% and 111%, on integers), and a second test shows the cost differs between two hit lists.
- S4 (Q3) WHEN `QRTX_EMBED_URL` is unset, checked once before row 1, THEN the model arms print `not measured` and get no verdict (they stay off); the hash arms still run. WHEN it is set and the server errors THEN S5 applies, never `not measured`.
- S7 (Q1) WHEN each new row is read THEN its four fields are non-empty, `edited` has 2 to 20 entries and each edited file exists in the unpacked base; the check runs inside `TestWiderBench` (it needs the full clone and `QRTX_RANK_BENCH=1`).
- S8 (Q3) WHEN `TestWiderBench` runs THEN it prints one line per row and arm with the hits, found and cost, and totals per arm.
- S5 (Q3) WHEN an embedder reports an error during the run THEN the run is invalid (no verdict, repair and rerun); a result of "no gain" is a verdict and is not rerun.
- S6 (Q5) WHEN the full test suite runs THEN the golden of `propose-context --json` is unchanged and the sqlite dependency count of `src/core` is 0.

## Decisions

- D1 Rows come from the archived changes in `sdd/changes/archive/`, built once by a throwaway generator that is not committed. Request = the `## User request` section; base = the first parent of the commit on `main` that first added the change's directory (its PR squash or merge); edited = files that commit touched that are source (`.go .py .js .ts .sh .cs .html .css`), not tests, not under `sdd/`, `docs/`, `.github/` or `testdata/`, and that exist at base. Selection is mechanical and fixed before any measurement: 2 to 20 edited files, no bulk move (`qrtx-rename`, `repo-layout-src`), a request of at least 80 characters, base reachable. Rows whose changes were archived in a later commit than their code are dropped by that rule (no edited source at the archive commit). This gave 42 rows, 52 with the old ten. Rejected: short hand-written requests, because the user chose archived requests as the realistic prompt and my wording could bias a retrieval measure; rejected: choosing rows by how an arm does, because that is tuning on the test.
- D2 The cost of an arm on a row is the words (whitespace-separated fields) of the files its top 3 hits point at, read from the unpacked tree at base: what the agent reads next, so it is end-to-end and an arm that returns other or more files can move it. Bytes are printed only. Hits are cut to the first 3 before found and cost are computed. Rejected: the words of the printed `code_hits` block, because it is 1 + 2 x hits words whatever the arm and so could never fail the cost limit.
- D3 The rule, fixed before the first run. For each arm the metric of a row is the number of its edited files among the first 3 hits `collectCodeHits` returns (at most 3 per row). Baseline `ranked-only` is `graphHits(..., "off")`: stored index, `Related` stubbed to nil, `graphSlots` and `embedMode` at their shipped default `off`, no embedder. Arms: `graph` (`graphHits` mode `on`, `relatedGraph` one hop), `fill` and `replace` (`slotsHits`), `hash-replace` and `hash-fuse` (`embedHits` with `newHashEmbedder()`), and `model-replace` and `model-fuse` (`embedHits` with the HTTP embedder, only when `QRTX_EMBED_URL` is set, with the model of `local-embeddings` D3 and nothing else tuned). An arm is `go` only if all hold over all rows: (a) its total found exceeds ranked-only's by at least 3; (b) it has a lower metric than ranked-only on at most 1 row; (c) its total cost words satisfy `armWords*100 <= baseWords*110` on integers. Otherwise `off`. The old rule's condition that the gain come from at least 3 rows is dropped on purpose, as the user's rule has none; the per-row gain is printed. The 10 old rows are inside the 52, so the wider verdicts are not independent of the old ones. A `go` does not switch anything on here: it opens a separate change, and if several arms are `go` they are all listed with their gains and the choice belongs to that change. Each arm runs once; the first verdict stands and is not rerun, tuned or re-cut by subset. Rejected: ignoring row losses, because a ranked hit lost is what `replace` risks; rejected: scaling the +3 margin to the row count, because the user fixed it at +3 (note that with more rows +3 is easier to reach and a one-row loss limit harder).
- D4 The old benches, `TestStoredIndexParityRankBench` included, keep their rules and read the first 10 rows: the constant `rankBenchRowsLen = 10` becomes `oldRankRows` (first 10 rows, floor check), and `TestWiderBench` reads all rows with a floor of 40. Rejected: letting old benches read all rows, because their recorded verdicts (`embedVerdictRecorded`) are about the 10 rows and the parity bench would unpack 52 commits.
- D5 `not measured` for the model arms means exactly that `QRTX_EMBED_URL` is unset, checked once before row 1; the model file `bge-small-en-v1.5-q8_0.gguf` is not on this machine and fetching it is not part of this change. A set but dead server is an invalid run (S5), never `not measured`. Rejected: dropping the model arms silently, because the user asked for embeddings; the hash arms are the part that runs without a server.

## Risks

- A long archived request makes ranked search easier than a short prompt would → the verdict is stated as holding for archived-style requests only.
- Bases are reachable only in a full clone → the bench skips unless `QRTX_RANK_BENCH=1`, as the others do.
- Rows from changes that touched the retrieval code itself are in the set → they are kept (mechanical rule) and named in Observed.

Deploy: n/a (test data and a test file only).

Rollback: n/a (revert the PR; nothing persists).

## Observed

- `src/core/testdata/fixtures/rank_bench/rows.jsonl` held 10 rows; `rankBenchRowsLen = 10` and four benches check it (`src/core/textrank_bench_test.go`, `src/core/embed_bench_test.go`).
- Harness helpers exist: `graphHits`, `slotsHits` (`src/core/textrank_bench_test.go`), `embedHits`, `recordEmbedder` (`src/core/embed_bench_test.go`).
- Verdicts, from the one run of `TestWiderBench` (52 rows, 303 edited files, 36 s, `QRTX_EMBED_URL` unset), first verdict stands; ranked-only found 75 edited files in the top 3, 274,122 words read:
  - `graph` off: 75 (+0), 0 rows lost, 100% words.
  - `fill` off: 75 (+0), 0 rows lost, 100% words.
  - `replace` off: 69 (-6), 12 rows lost, 104% words.
  - `hash-replace` off: 64 (-11), 17 rows lost, 95% words.
  - `hash-fuse` off: 63 (-12), 19 rows lost, 102% words.
  - `model-replace`, `model-fuse` not measured (no server; they stay off).
  - No arm is `go`, so deleting the off code is a candidate, to be put to the user. The old and new rows overlap, so this is not independent of the 10-row verdicts, and `graph` and `fill` adding nothing at all means they never changed a top-3 list on these rows.
- The 42 new rows come from archived changes with at least 80 characters of request and 2 to 20 edited source files at base; changes archived in a later commit than their code were dropped by the generator. Five of them are the retrieval changes themselves (`ranked-code-hits`, `persistent-code-index`, `file-symbol-graph`, `graph-reachable-from-propose`, `local-embeddings`).

## Assumptions

- The first parent of the commit that added a change's directory is a fair base for its request, since the PR carries plan, code and archive together (constitution Rule 2).

## Non-goals

- Switching any arm on, deleting the off code, or tuning any arm.

## Tasks

- [x] 1.1 Make the old benches read the first 10 rows and add the count floors (`oldRankRows` in `src/core/textrank_bench_test.go`, used by `src/core/embed_bench_test.go` and `src/core/storedindex_test.go` too).
- [x] 1.2 Add `TestWiderBench` in `src/core/wider_bench_test.go`, `wideVerdict`, the words column and a unit test of the verdict boundaries.
- [x] 1.3 Run `TestWiderBench` once in the background; record the verdict per arm in Observed.
- [x] 1.4 Add one line to `CHANGELOG.md` and one to `docs/embedding.md`.

## Validate

- [x] V1.1 `go test ./src/core -run 'TestRankBench|TestStoredIndexParityRankBench|TestWideVerdict|TestRankRows'` passes, covers S1,S2,S3
- [x] V1.2 `QRTX_RANK_BENCH=1 go test ./src/core -run TestWiderBench -v` prints the verdicts, covers S4,S5,S7,S8
- [x] V1.3 `go test ./...` passes with the golden unchanged and `go list -deps ./src/core | grep -c modernc.org/sqlite` prints 0, covers S6

## Constitution

- C1 Rule 1 plan with sdd → this change. Rule 2 plan stays uncommitted until the code is ready; the first push carries plan, code and archive. Rule 6 remove the worktree after merge. Rule 7 one go-ahead between plan and PR. No other rule applies: no shipped behaviour changes.

## Review

- R1 Q2,D4,S2 the parity bench `storedindex_test.go` read every row with no check → it goes through `oldRankRows` too; S2 says so.
- R2 A1,S1,Q2 floor 30 against 40 → both 40, boundary 39/40 in S2.
- R3 Why,D2 "end-to-end cost" against a code_hits word count that is constant per hit count (also found by the advisor) → D2 now counts the words of the files the top 3 hits point at; the old build-time and index-size limits are dropped on purpose (only the user's three legs apply).
- R4 D5,S4,S5 "not measured" could be chosen after seeing results → defined as `QRTX_EMBED_URL` unset, checked before row 1; a set but dead server is an invalid run.
- R5 D3 metric over "top 3" against all hits, and baseline globals → hits cut to 3 before counting; baseline relies on shipped defaults `off`.
- R6 D3(c),S3 rounding and bytes unspecified → integer inequality, bytes printed only.
- R7 D3 spread condition and tie order → spread dropped on purpose, all `go` arms listed, choice left to the follow-up; the old rows overlap the new ones, said so.
- R8 Q1,Q3 had no scenario, "five" arms → S7, S8 added, "seven" arms.
- R9 critic: S2 boundaries and S7 field checks were not tested on their own → `TestTakeRankRows` (9, 10, 39, 40, 52) and name, base and request checks in `TestRankRowsFile`; the docs line now says graph and `fill` matched ranked-only. The critic's rerun of the bench printed the same numbers.
