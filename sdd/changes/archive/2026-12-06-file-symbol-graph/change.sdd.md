```change
name: file-symbol-graph
status: complete
packages: []
```

## Why

`qrtx change propose-context` asks the code index for graph neighbours of the request (`Related`), but the standalone `qrtx` binary answers nothing: `StoredIndex.Related` and `TextIndex.Related` both return `nil`. Only Aurora's own index fills that lookup. A request that names one function never surfaces the files that call it or that it calls. This change gives qrtx its own file-level reference graph, kept in the same SQLite database as the stored index, with no Aurora, Python or cgo dependency, and decides by a pre-registered `rank_bench` rule whether the lookup is switched on.

## User request

{: id="user-request"}
Add native code retrieval to qrtx, shipped in dependency order, each as its own change. This is change 2: "file/symbol import and call graph with `Related` and 2-hop expansion, filling the empty `Related` lookup." Native Go, no Aurora dependency; Aurora's `sddadapters.CodeIndex` must keep working; keep the `rank_bench` rows as the regression check; build first and measure after. Change 1, `persistent-code-index`, is merged (PR 85). The requester then asked for published benchmarks and better solutions, and asked for the findings to be written down: reference edges rather than import-only, one hop by default, seeds from the existing symbol and ranked lookups, and a `rank_bench` gate.

## Acceptance

- `StoredIndex.Related(project, query, limit)` returns up to `limit` files that call, or are called by, the files the query's words resolve to, each with a line, ordered by weight then path, and never a test file, a generated file or a seed file.
- The graph is kept in `.qrtx/index.db` beside the stored index, is refreshed with it, and an edit to one file never forces a re-read of another file.
- `Symbols`, `Ranked` and every existing stored-index test give the same results as before; Aurora's `sddadapters.CodeIndex` is untouched and package `qrtx` still links no SQLite driver.
- A `rank_bench` column measures the lookup in the order `collectCodeHits` uses it, and the lookup is switched on only if the pre-registered rule says `go`; a `stop` leaves it off and recorded.

## Requirements

- Q1 `StoredIndex.Related` SHALL return the callers and callees of the seed files, where the seeds are the files that define a word of the query, or, only when no file defines one, the 3 files whose stored terms score highest for the query's words, with one hop by default; it SHALL take only the query words `collectCodeHits` passes, never the request text.
- Q2 The graph SHALL be stored as per-file unresolved references joined with the stored definitions at query time, so refreshing one file replaces only that file's rows.
- Q3 An identifier defined in more than 3 files SHALL make no edge, an edge SHALL weigh less the more files define its identifier, and 2-hop expansion SHALL exist only as an opt-in used by tests and the bench.
- Q4 Every lookup other than `Related` SHALL return what it returned before this change, and package `qrtx` SHALL import no SQLite driver.
- Q5 An index at schema version 1 SHALL be rebuilt by dropping its rows and re-reading the files (D8), not migrated, an index at a newer version SHALL fall back to `TextIndex` with the existing one warning, and every failure of the existing fallback rules SHALL leave `Related` returning nothing.
- Q6 `Related` SHALL return hits only when the `rank_bench` verdict for the graph column is `go`, while the bench itself SHALL measure the graph through an internal lookup that ignores that switch; the rule is fixed here, before the first run, and the first verdict stands.

## Scenarios

- S1 (Q1) WHEN `a.go` calls `Parse` and only `b.go` defines `Parse` AND the query is `Parse` THEN `Related` returns `a.go` at the line of the call and does not return `b.go`.
- S2 (Q1) WHEN the query names `Handle`, defined in `a.go`, and `a.go` calls `Load`, defined only in `c.go` THEN `Related` returns `c.go` at the line that defines `Load`.
- S3 (Q1) WHEN there are more neighbours than `limit` THEN `Related` returns the `limit` heaviest, ties by path, and a `limit` of 0, or a query with no seed (no file defines a word and no file has a stored term of the query), returns nil.
- S4 (Q1) WHEN a neighbour is a `_test.go` file or its first lines say `Code generated` and `DO NOT EDIT` THEN it is not returned.
- S5 (Q2) WHEN `go.mod` names the module `mod` AND `a.go` imports `mod/x` and calls `x.Parse` AND both `x/p.go` and `y/p.go` define `Parse` THEN the Go edge goes to `x/p.go` only.
- S6 (Q2) WHEN `b.go` is edited so it no longer defines `Parse` and `Related` runs again THEN `a.go` is no longer a neighbour and `refresh` neither re-read nor rewrote `a.go`'s rows (the seed lookup reads no file).
- S7 (Q2) WHEN a file is deleted THEN its references and definitions are gone from the next lookup.
- S8 (Q3) WHEN an identifier is defined in four files THEN no file is a neighbour through it.
- S9 (Q3) WHEN the 2-hop option is used in a test THEN it adds the neighbours of the neighbours with a lower weight than any 1-hop hit, and `Related` itself never uses it.
- S10 (Q4) WHEN the stored-index parity tests and `go list -deps ./src/core` run THEN `Symbols` and `Ranked` match the in-memory ranker and `modernc.org/sqlite` is absent from the list.
- S11 (Q5) WHEN a database at version 1 is opened THEN it is rebuilt at version 2 with the same `Symbols` and `Ranked` results; WHEN one at version 3 is opened THEN `Related` returns nil and one warning is written.
- S12 (Q5) WHEN the database is locked, read-only or corrupt THEN `Related` returns nil, with no more than the one warning the existing rules allow.
- S13 (Q6) WHEN `QRTX_RANK_BENCH=1` runs the graph column THEN it prints, per row, the edited files in the top 3 of `collectCodeHits` with and without `Related`, the 2-hop variant, and a verdict by the rule of D7.

## Decisions

- D1 References are stored per file, unresolved, and joined with `defs` at query time. Rejected: storing resolved file-to-file edges, because editing `b.go` would change the edges of every file that names its symbols and force them to be re-resolved, which breaks the one-file refresh of Q2.
- D2 Go references come from `go/parser` (the file's import table and selector expressions, no type-check); other languages use identifier references restricted to the same `langFamily`. Rejected: `go/packages` with `go/types` (needs a Go toolchain and a buildable module, and does not help TypeScript or Python), `x/tools` call graphs (need SSA), tree-sitter tags (cgo), SCIP (heavy) and stack-graphs (archived by GitHub in September 2025).
- D3 The edge is a reference, and import edges are left to a later change. Rejected: import-only edges, because the research found no benchmark for them and a Go import is a package, not a file.
- D4 One hop by default; 2-hop is internal and measured. Rejected: 2-hop by default, because RepoGraph's own data has the 2-hop graph at about 54.5 nodes against 11.6 for 1-hop, and `collectCodeHits` takes three hits.
- D5 An identifier defined in more than 3 files makes no edge, and the weight of an edge is 1 divided by the number of files that define the identifier. Rejected: PageRank personalised on the seeds, because it needs a graph walk per lookup and no benchmark here shows it beats the simple damping; a later change can add it.
- D6 Seeds are the files that define a word of the query; only when no file defines one, they are the 3 files with the highest stored term score for the query's words, computed from stored counts without reading any file (the seed needs no line). Changed during apply, with the requester's choice: the first wording took both kinds together, and a caller that mentions the word then scored into the top 3, became a seed and was excluded from the results as a seed. Rejected: both seed kinds together, for that reason; defining files only, because a query with no defining word would then never reach the graph; the top 3 of `Ranked` on the request, because `Related` receives only the joined query words (`propose_score.go:493`) and its ranked line would re-read files on every lookup; widening the `CodeIndex.Related` signature, because Aurora's `sddadapters.CodeIndex` must keep compiling; and embedding seeds, which belong to change 3.
- D7 The graph column's rule, fixed before the first run: `go` when the files edited in the top 3 of `collectCodeHits` with `Related` on exceed those with it off by at least 2 over the 10 rows and no row finds fewer edited files than without; otherwise `stop`. A `stop` sets the constant `graphRelated` to false, so `Related` returns nil, while the bench calls the internal `relatedGraph`, which ignores the constant; the verdict is recorded in Observed. Rows where symbol hits already fill the three slots show no difference, which is a weakness of the sample, not of the rule. Rejected: shipping `Related` on without a gate, because the Aurora-side routing change cost 46.6% more and was removed.
- D8 The graph rides on the existing rebuild: the schema version becomes 2 and `rankerSignature` already includes it, so version-1 rows are dropped and re-read once. Rejected: an in-place migration, because the index is a cache that rebuilds in about 220 ms on 136 files.
- D9 `collectCodeHits` keeps its order (symbols, related, embedding, ranked) and the bench measures that order. Rejected: moving `Related` after `Ranked`, because a graph that cannot win a slot over ranked text would then never show in the bench, and the order is what Aurora's index already sees.

## Risks

- A graph hit displaces a better ranked hit, because `Related` runs before `Ranked` → D7 counts a row that loses an edited file as a failure of the rule, and a `stop` switches the lookup off.
- A common name (`New`, `Run`) makes false edges → D5 drops an identifier defined in more than 3 files and weighs the rest by 1 over the number of definitions.
- Method and interface calls are missed or over-matched by name → accepted; D2 names the limit, the bench measures the net effect, and `docs_callgraph.go` already lives with the same limit.
- Schema version 2 meets an older `qrtx` on the same checkout → the older binary reads version 2 as newer, falls back to `TextIndex` and warns once; deleting `.qrtx/` fixes it.

Deploy: ship the binary; the first lookup in each checkout rebuilds the version-1 index at version 2 (one re-read of the repository's files, about 220 ms on 136 files). An older `qrtx` that shares a checkout falls back to `TextIndex` until it is upgraded. `Related` stays off until the D7 verdict is `go`.

Rollback: revert the change; `.qrtx/` is a cache, so deleting it rebuilds a version-1 index with the older binary. Nothing outside `.qrtx/` is written.

## Observed

- The source now lives under `src/core` (change `repo-layout-src`, merged); every file below is under `src/core/`.
- `src/core/providers.go:7` declares `CodeIndex.Related(project, query string, limit int) []CodeHit` as "graph neighbours of the query text".
- `src/core/storedindex.go:69` (`StoredIndex.Related`) and `src/core/textindex.go:76` (`TextIndex.Related`) return `nil`.
- `src/core/propose_score.go:493` is the only place that fills code hits from it: exact-name `Symbols` first, then `Related(project, <query tokens joined>, 3-len(hits))`, then `Semantic`, then `Ranked`, each only while fewer than three hits are found.
- `src/core/propose_score.go:103` (`GraphHitCount`) calls `Related` only when the request names a path or an identifier.
- `src/core/storedindex.go:385` (`ensureSchema`) creates `meta`, `files`, `terms` and `defs`, sets `PRAGMA user_version = 1`, and refuses a newer version; `rankerSignature` includes `storedSchemaVersion`, so changing the version drops stored rows and re-reads them.
- `src/core/storedindex.go:744` (`storedDefs`) keeps the first defining line of each identifier; `src/core/codeindex_lang.go` already has `langFamily`, `importsModule` and the JavaScript, Python and Rust import patterns, used per call by the review packet.
- `src/core/docs_callgraph.go:34` builds a Go call graph with `go/parser`, with no build, and says it misses calls through methods; `moduleDirOf(module, imp)` at `src/core/docs_callgraph.go:40` maps an in-module import path to a directory, so the refresh needs the module path from `go.mod`, which the stored index does not read today.
- `GraphHitCount` (`src/core/propose_score.go:98`) has no caller outside tests, so enabling `Related` changes no production count.
- `src/core/testdata/fixtures/rank_bench/rows.jsonl` has the 10 rows; `src/core/textrank_bench_test.go` runs them behind `QRTX_RANK_BENCH=1` and `todayHits` swaps the lookup globals for a stored index.
- Graph bench, run once on 2026-12-06 after tests 1.1 to 1.3 were green and the design was committed (`src/core/textrank_bench_test.go`, `TestStoredGraphBench`): edited files in the top 3 of `collectCodeHits`, off 13, on 13, two-hop 13, of 61 edited; no row differed. Verdict by D7: `stop`, so `graphRelated` stays false and `Related` returns nothing. The first verdict stands.
- Why the bench saw nothing, found by a throwaway diagnostic after the verdict (not a re-run, and not committed): `collectCodeHits` (`src/core/propose_score.go:466`) takes query tokens only when the band is not `simple`, and the bench's `context` rows have no identifier tokens (`queryTokens` returned 0 for all five), so `Related` is never called on any of the 10 rows. Called directly with the tokens, `relatedGraph` returned 3 hits on 3 of the 5 `simple` rows and nothing on the rest. So `stop` says the lookup is unreachable from this pipeline for these rows, not that its hits are bad; the pipeline would have to call it differently (a separate change).
- Cost, from the bench trees (about 130 files each): the first lookup built the index in 83 to 171 ms and the database was 1.1 to 1.3 MB after the build, with the version-2 `refs` table. The change-1 figure was 218 ms and 1.5 MB on this repository's 136 files, a different tree and machine load, so the two are not a like-for-like comparison.
- Critic (a haiku reviewer given only the critic packet) found three things after the bench; two were bugs and are fixed with tests that failed first, and the bench was not re-run: F1, a generated file's definitions counted as definers, so they halved an edge's weight or made a name a hub (`definers` now joins `files` with `gen = 0`); F2, a version-0 file with leftover older tables kept a `files` table without the `gen` column (`ensureSchema` now drops the five tables whenever the version is not the current one). F3, for languages other than Go the references are every word of three or more characters, comments and strings included: kept, because stripping them needs a parser per language, and stated in `docs/embedding.md`.
- Research, 2026-12-05, from search-result extracts, not full papers: RepoGraph (arXiv 2410.14684) raised file-level accuracy from 62.3 to 69.0 (AutoCodeRover) and from 61.7 to 67.3 (SWE-agent) with line-level reference edges and stops at 2 hops; LocAgent (2503.09089) and CoSIL (2503.22424) use import, call and inheritance edges with LLM-chosen traversal; no source compares import-only edges with BM25; `go/types` needs a buildable module; stack-graphs was archived in September 2025.

## Assumptions

- The pre-registered rule of D7 is a first gate, not a quality claim; the 10 rows are the same weak sample as the ranked-search gate.
- Callers of a seed file's symbols and callees of the seed file are what a change request usually needs next; the bench is where that is tested.

## Non-goals

- Import edges, PageRank and an LLM-chosen traversal.
- Embeddings (`Semantic`) and snippet compression: changes 3 and 4.
- Changing Aurora's `sddadapters.CodeIndex` or running Aurora's tests.

## Deferred

- `local-embeddings`
- `code-hit-compression`
- Import edges, if the D7 verdict is `go` and a later bench row shows a miss they would fix.
- `graph-reachable-from-propose`: let `collectCodeHits` reach `Related` on `simple` and `context` rows (for example query the graph with the ranked files as seeds after `Ranked`), then re-run this graph column. The D7 verdict above does not cover that.

## Tasks

### Phase build the graph
{: id="phase-01" status="accepted" file="phases/01-graph.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestStoredGraph' -v` covers S1,S2,S3,S4,S5,S6,S7,S8,S9
- [x] V1.2 `go test ./src/core -run 'TestStoredIndex' -v` covers S10,S11,S12
- [x] V1.3 `go list -deps ./src/core | grep -c modernc.org/sqlite` prints 0 covers S10
- [x] V1.4 `QRTX_RANK_BENCH=1 go test ./src/core -run 'TestRankBench|TestStoredGraphBench' -v` prints the verdict of D7 covers S13

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/file-symbol-graph/` and passes `finish-propose` before any code changes.
- C2 Rule 2: archive in the implementing PR → task 1.5 runs `finish-apply` and `/sdd-archive` on the implementing branch before the PR opens.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.4 use `-run` filters or one command; the whole suite is task 1.5.
- C4 Rule 4: edits use the Edit tool and never chain with a test, commit or push → every task edits files with the Edit tool and runs tests as separate commands.
- C5 Rule 5: long runs go in the background → task 1.5 runs `go test ./...` in the background.

## Review

- R1 Q5,D8 "rebuilt in place" clashed with D8's rejected in-place migration → Q5 now says rows are dropped and files re-read.
- R2 D8,S11,rankerSignature `rankerSignature` hashes `storedSchemaVersion`, so the bump drops rows on the first lookup → not a conflict because `refresh`'s reset path does exactly that.
- R3 `resetAll` comparison → not a conflict because the version-1 signature differs, so the reset runs.
- R4 meta signature write inside the reset → not a conflict because it is written in the same transaction as the clearing, so a failed rebuild retries.
- R5 meta signature write on first build → not a conflict because a version-1 database never has a matching signature.
- R6 D7,Q6,S13 the bench needs `Related` on while a `stop` switches it off → Q6 and D7 add the internal `relatedGraph` that the bench calls and the constant does not gate.
- R7 D7,collectCodeHits order and 3-hit cap → not a conflict because the count is computable; rows where symbols fill all slots show no difference, noted in D7.
- R8 D7 margin 2 against the ranked gate's 3 → not a conflict because they are separate rules.
- R9 D6,Q1 `Related` gets only the joined query words, not the request → D6 and Q1 take seeds from query words and stored term scores; widening the signature is rejected for Aurora's sake.
- R10 D6 the ranked seeds would re-read files for a line they do not need → D6 scores stored terms without reading any file.
- R11 S3,D6 a query with no defining word can still have ranked seeds → S3 returns nil only when there is no seed at all.
- R12 S5,D2 `docs_callgraph.go` already maps imports to directories → not a conflict; Observed and S5 now note the `go.mod` module path as a new input.
- R13 S6,D1 "a.go was not re-read" → S6 says `refresh` neither re-read nor rewrote `a.go`'s rows.
- R14 A2,DP the version bump re-reads every file → not a conflict because the bump, not an edit, causes it and Deploy says so.
- R15 Q4,S10 package `qrtx` imports no driver → not a conflict because only `cmd/qrtx/main.go` and a test file import it.
- R16 Q4 existing lookups keep their calls → not a conflict because only `StoredIndex.Related` changes.
- R17 D9 order kept → not a conflict because `collectCodeHits` already uses that order.
- R18 D5,Q3,S8 threshold wording → not a conflict because all three say more than 3 files.
- R19 method and interface calls missed → not a conflict because `docs_callgraph.go` lives with the same limit and the bench measures the net effect.
- R20 older binary on a version-2 file → not a conflict because `ensureSchema` returns a non-corrupt error and the binary falls back with one warning.
- R21 Rollback by deleting `.qrtx/` → not a conflict because the older binary builds a version-1 index.
- R22 D4 external figures → not a conflict because they are cited research from extracts and not a code claim; Observed says so.
- R23 C1 plan state → not a conflict because `finish-propose` gates it.
- R24 C2 → not a conflict because it maps to Rule 2.
- R25 C3 Validate lines → not a conflict because V1.1 to V1.4 carry `-run` filters or one command.
- R26 C4 → not a conflict because every edit uses the Edit tool.
- R27 C5 → not a conflict because task 1.5 runs the suite in the background.
- R28 `TextIndex.Related` → not a conflict because it stays nil.
- R29 `GraphHitCount` → not a conflict because it has no production caller; Observed records it.
