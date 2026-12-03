```change
name: persistent-code-index
status: complete
packages: []
```

## Why

qrtx finds code for a propose request with `TextIndex`, which walks and reads every source file on each lookup (`textindex.go`, `textrank.go`). Aurora gets a stored graph and embeddings only because its own adapter replaces the index; a plain `qrtx` has none. The user wants those retrieval features inside qrtx, native Go, with no Aurora or Python dependency. This change is the base of that work: a stored, incrementally refreshed index behind the existing `CodeIndex` and `RankedIndex` interfaces, giving the same hits as today. The import graph, embeddings and snippet compression build on it and are Deferred.

## User request

Add native code retrieval to qrtx: a persistent code index first, then an import and call graph with two-hop expansion, optional local embeddings, and snippet compression. The user chose SQLite via `modernc.org/sqlite`, and chose to build all of it and measure later, keeping the `rank_bench` rows as the regression check. Aurora's `sddadapters.CodeIndex` must keep working.

## Acceptance

- A plain `qrtx change propose-context` returns the same code hits as today on the `rank_bench` rows: same top 3 files per row, so the verdict stays `go` at 7 of 10.
- The second and later lookups in the same repository read changed files and the at most `limit` returned hits only. An unchanged repository costs a file-stat pass plus those few reads, not a read of every file.
- A missing index is built by the first lookup. A locked, unreadable or unbuildable index never fails a propose: the lookup falls back to today's walk and says so once per process on stderr.
- `qrtx` still builds and tests without Aurora, Python or network.

## Requirements

- Q1 The stored index SHALL return, for `Ranked` and `Symbols`, the same hits in the same order as the in-memory walk over the same tree, except for a file edited without changing its size or modification time (K3).
- Q2 The index SHALL refresh incrementally: a file is re-read only when its size or modification time differs from the stored row, and its row is rewritten only when its content hash also differs; deleted files SHALL be dropped.
- Q3 The index SHALL live in `.qrtx/index.db` under the repository root, SHALL never be tracked by git (the code creates `.qrtx/.gitignore` containing `*`), and SHALL be safe to delete at any time, with its `-wal` and `-shm` files.
- Q4 Two qrtx processes using one repository SHALL NOT corrupt the index or fail a propose; the loser of a write race reads or falls back.
- Q5 A lookup SHALL succeed with today's results when the index cannot be opened, is locked past a timeout, or has an unknown schema version; a file that is not a database, or that reports a malformed image while opening, refreshing or answering a lookup, SHALL be deleted and rebuilt once. `PRAGMA integrity_check` is not run on lookups.
- Q6 Two eligibility rules SHALL hold, each as today: rank-eligible files follow `rankCandidates` (`touchSkip` directories, generated bundles, non-regular files, `isTestSource`, `rankMaxFiles`, `rankMaxBytes` from stat sizes); symbol-eligible files follow `Symbols` (dot-directories, `vendor`, `node_modules`, names containing `_test.`, `textIndexMaxFileBytes`).
- Q7 The `CodeIndex` and `RankedIndex` interfaces and the `propose-context --json` output SHALL NOT change, and an index installed with `SetCodeIndex`, such as Aurora's, SHALL replace the stored one unchanged.

## Scenarios

- S1 (Q1) WHEN the `rank_bench` rows run against the stored index and against the in-memory ranker THEN each row's top 3 files and lines are identical and the verdict is `go`.
- S2 (Q1,Q6) WHEN `Symbols` is asked for a name defined in a file, a `_test.go` file, a `test_x.py` file and a vendored file THEN it returns exactly what today's walk returns (the `_test.` and vendored files are excluded; `test_x.py` is not, because today's `Symbols` does not use `isTestSource`), in walk order.
- S3 (Q2) WHEN one of 50 indexed files is edited and a second lookup runs THEN exactly that file is re-read for the index, only the returned hits are re-read for their lines, and its hits change.
- S4 (Q1,Q2) WHEN a file's content changes but its size and mtime do not THEN the lookup returns the old hits; this is the documented exception to Q1.
- S12 (Q2) WHEN a file is touched with identical content THEN it is re-read, its hash matches, and its row is not rewritten.
- S5 (Q2,Q6) WHEN a file is deleted, becomes a rank-ineligible test file, or exceeds a size limit THEN its rows for that rule set are gone after the next lookup.
- S6 (Q3) WHEN `index.db` and its `-wal` and `-shm` files are deleted between two lookups THEN the second lookup rebuilds and returns the same hits; when only `index.db` is deleted THEN the leftover sidecars do not corrupt the rebuild; `git status` lists no `.qrtx` path.
- S7 (Q4) WHEN four lookups, each with its own index object, run at once on a repository with no index and share one database file THEN all return today's hits and `PRAGMA integrity_check` on the file is `ok`.
- S8 (Q5) WHEN the file is truncated garbage THEN it is deleted, rebuilt and today's hits are returned; WHEN it has a newer schema version or its directory is read-only THEN today's hits are returned from the walk, nothing is deleted, one stderr line is printed per process, and the exit code is 0.
- S9 (Q5) WHEN another process holds the write lock past the timeout THEN the lookup returns today's hits without waiting longer than the timeout.
- S10 (Q6) WHEN the tree has more files than `rankMaxFiles` THEN `Ranked` returns nothing, as today, and writes no rank rows; `Symbols` still answers from the stored symbol rows.
- S11 (Q7) WHEN a test installs a stub `CodeIndex` THEN `propose-context --json` keys and values are byte-identical to the golden file.

## Decisions

- D1 The store is `modernc.org/sqlite` (pure Go, FTS5 compiled in). Rejected: a hand-written gob file because the graph and embedding changes need tables and transactions; `mattn/go-sqlite3` because every build would need a tag and a C toolchain for one more package.
- D2 Ranking keeps `rankText`'s scoring. The index stores, per rank-eligible file, counts of every term of its path and text (path terms included, length counting all terms) and no line; document count, document frequency and average length are computed over the rank-eligible set only; the `rankMaxFiles` and `rankMaxBytes` check uses stat sizes of all candidates. The line of each returned hit depends on the request, so it is computed at query time by reading only the at most `limit` returned files with `readRankDoc`'s own line rule (first line with the strictly highest count of distinct request terms, default 1). Measured on 135 files and 30 hits (2026-12-03): this adds about 1.3 ms per hit; a first-occurrence line matched today's line on only 5 of 30 hits, and per-line term rows need about 0.10 rows per source byte (about 5 million rows at `rankMaxBytes`). Rejected: storing the line (it cannot be request-independent); first-occurrence lines (they change 25 of 30 cited lines); per-line term rows (a large database to save about 1 ms per hit). A `ranker_version` key in the database bumps with `rankTerms`, `rankStopWords` and `rankCommonMinFiles`, and a mismatch rebuilds the rank rows. Rejected: FTS5 `bm25()` for scoring because its document model differs and would move the `rank_bench` rows; an FTS5 table is left to the graph change.
- D3 Freshness is size plus mtime captured before the file is read; a file whose stat differs is re-read and its row is rewritten only when the hash differs. Rejected: hashing every file per lookup because that reads the tree again; a file watcher because qrtx is a short-lived CLI. A same-size, same-mtime edit stays stale (S4, K3); the user accepted this exception to Q1.
- D4 `Symbols` reads stored rows `(path, line, identifier)`, one per keyword occurrence found by a name-agnostic extractor, because `defRE` is built per name and cannot run at index time. A row keeps `MIN(line)` per `(path, identifier)`, matching today's first-match-then-break, and a walk sequence number that follows per-directory name order (not path-string order) fixes the order when `limit` binds. Symbol-eligibility is its own flag (Q6). Rejected: tree-sitter definitions here because they are the graph change's input; making `Symbols` adopt `isTestSource` because it would change today's output, which Q1 forbids.
- D5 `NewIndex(root, stderr io.Writer)` returns a stored index that wraps `TextIndex` as its fallback and prints its one warning per process to `stderr`; `cmd/qrtx/main.go` installs it in place of `TextIndex{Root: root}`. `TextIndex` stays exported and unchanged. Rejected: changing `TextIndex` in place because Aurora and tests construct it directly; a warning per call because `Symbols` runs once per token in `propose_score.go`.
- D6 SQLite runs in WAL mode with a busy timeout of 2 seconds and `user_version` 1. A file that is not a database or fails `integrity_check` is deleted and rebuilt; every other open or query error takes the fallback without deleting. Rejected: failing the propose because the index is an optimisation, not input; deleting on any error because a lock or a read-only directory would destroy a good index.
- D8 A process refreshes the index at most once every 2 seconds, so an edit made within 2 seconds of the previous lookup in the same process is not seen by scoring; a file deleted in that window is dropped from the hits (Ranked reads a few extra candidates for this, Symbols checks the path exists). Rejected: refreshing on every lookup because `Symbols` runs once per token and each refresh walks the tree; never refreshing within a process because an embedding host is long-lived.
- D9 The index lives in `<repoRoot>/.qrtx/` with its own `.gitignore`, one per worktree. Rejected: `<git common dir>/sdd`, where `trackerStateDir` keeps tracker state, because every worktree would share one database of file stats for different trees; `.sdd/`, which is the name of that same tracker state outside git and of the methodology.
- D10 The `modernc.org/sqlite` driver is imported only by `cmd/qrtx`; `NewIndex` called without a driver falls back with its one warning. Rejected: importing it in package `qrtx`, which would link about 6 MB and register a `sqlite` driver in every importer, Aurora's adapter included, although none calls `NewIndex`.
- D11 The dependency is pinned to `modernc.org/sqlite` v1.46.0 and the versions of its own `go.mod`, which keep qrtx at `go 1.24.0`; v1.64.0 raised the directive to `go 1.26.0`. Rejected: v1.64.0 because every embedder would need Go 1.26.
- D7 No graph database serves the index in this change. Rejected: Kùzu or go-kuzu because both were archived upstream on 2025-10-10; LadybugDB because it is a cgo fork whose multi-process behaviour is untested; goraphdb because it has no licence and one contributor; each also fails Q4, which needs several processes on one repository.

## Risks

- Ranking drifts from the in-memory ranker → a parity test runs both over the same trees and the `rank_bench` rows, and D2 reuses the scoring code unchanged.
- `modernc.org/sqlite` grows the binary and the dependency tree → record binary size before and after in the change; it is a build-time cost only.
- A stale row hides an edit with unchanged size and mtime → accepted, as `git` accepts it; deleting `.qrtx/` is the documented reset.
- A tool in the repository (an editor, a formatter) writes while the index rebuilds → rebuild reads each file once and stores its hash, so the next lookup corrects it.
- Aurora requires qrtx v0.5.0 in its `go.mod` with no `replace`, so this change does not reach it until it bumps; a later bump links no SQLite unless Aurora imports the driver (D10) → checked with `go list -deps .`.

Deploy: ship in one release; the first lookup after upgrade builds the index, and the older qrtx ignores `.qrtx/`, so old and new can share a checkout.

Rollback: revert the release; delete `.qrtx/` in any repository, which is safe because nothing else reads it.

## Observed

- `textindex.go:22-80`: `TextIndex.Symbols` walks `Root` with `filepath.WalkDir` on every call, skipping dot-directories, `vendor`, `node_modules`, test files and files over `textIndexMaxFileBytes` (1 MiB); `Ranked` calls `rankText`; `Related` and `Semantic` return nil.
- `textrank.go:13-60`: ranked search is BM25 over one document per file (path plus text), computed in memory on each call, "stores nothing"; limits `rankMaxFiles` 5000, `rankMaxBytes` 50 MiB.
- `providers.go:5-22`: `CodeIndex` has `Related`, `Symbols`, `Semantic`; `RankedIndex` adds `Ranked`; `SetCodeIndex` is called once before serving.
- `cmd/qrtx/main.go:14`: `qrtx.SetCodeIndex(qrtx.TextIndex{Root: root})` is the only install in the qrtx CLI.
- `propose_score.go:117-126,467-501`: ranked hits come from `queryRankedHits`, fill only slots the exact lookups leave empty, source `text`.
- `tracker_state.go:10-28`: tracker state lives in `<git common dir>/sdd`, or `<repoRoot>/.sdd` outside git with its own `.gitignore`; the index follows the second pattern per worktree (D9).
- `go.mod`: requires only `github.com/smacker/go-tree-sitter` and `gopkg.in/yaml.v3`; there is no SQLite today.
- `sdd/changes/archive/2026-12-01-ranked-code-hits/measure/results.md`: verdict `go` at 7 of 10 rows, 21 to 43 ms per row on about 80 files; scored files only, not cited lines; the walk ran per row.
- The same archived change's Observed records token-reducer (read, not run, 2026-11-29): its 90-98% saving compares against every file in its repository, its import graph has no caller, and compression drops function bodies. This change copies its idea of a stored index only.
- `/Users/aurora/projects/mimile/Aurora/internal/sddadapters/providers.go`: Aurora installs `sdd.SetCodeIndex(CodeIndex{})` backed by Kùzu and Lance, so it never reaches `TextIndex` or the stored index.
- `.gitignore` ignores `/sdd` binary, `.sdd-graph.json`, `*.test`; it has no `.qrtx/` entry.

## Assumptions

- A repository root is writable in normal use; a read-only root takes the fallback (S8).
- `modernc.org/sqlite` builds with the repository's existing cgo setting for tree-sitter without conflict; Task 1.1 checks it before any index code.
- Ten `rank_bench` rows are a weak gate (results.md says so); here they only guard against regression, they claim no gain.
- Index size for a repository near `rankMaxFiles` is acceptable on disk; measured in task 1.4, not promised.

## Non-goals

- No import or call graph, two-hop expansion, embeddings or snippet compression (see Deferred).
- No change to `CodeIndex`, `RankedIndex`, `propose-context --json`, or Aurora's adapter.
- No speed claim: the fixture repository has about 80 files and the walk takes 21 to 43 ms; this change measures the cost and records it.
- No use of FTS5 for scoring.

## Deferred

- `file-symbol-graph`: file and symbol import and call graph, `Related` and two-hop expansion, stored in the same database. Needs this change's tables.
- `local-embeddings`: optional local embeddings filling `Semantic`, with the no-embedding path kept.
- `code-hit-compression`: compress `code_hits` snippets to a word budget; the riskiest for quality, measured against cited lines, not file recall.

## Tasks

### Phase build the stored index
{: id="phase-01" status="accepted" file="phases/01-index.md"}

## Validate

- [x] V1.1 `go test . -run 'TestStoredIndex' -v` covers S2,S3,S4,S5,S12,S6,S10
- [x] V1.2 `go test . -run 'TestStoredIndexParity' -v` and `QRTX_RANK_BENCH=1 go test . -run TestRankBench -v` verdict `go` covers S1
- [x] V1.3 `go test . -run 'TestStoredIndexFallback|TestStoredIndexConcurrent' -v` covers S7,S8,S9
- [x] V1.4 `go test ./...` passes and the `propose-context --json` golden is unchanged covers S11

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/persistent-code-index/` and passes `finish-propose` before any code changes.
- C2 Rule 2: archive in the implementing PR → task 1.5 runs `finish-apply` and `/sdd-archive` on the implementing branch before the PR opens.

## Review

- R1 S4,Q1,K3,A2 same-size same-mtime edit contradicts Q1 → S4 now states the documented stale exception (Q1 and D3 say so) and S12 covers a touched file with identical content; user to confirm the exception.
- R2 Q2,D3,K4 hash gate circular, stat order → Q2 reworded (re-read on stat change, rewrite on hash change); D3 captures stat before the read.
- R3 S2,S5,Q6,Q1 Ranked and Symbols use different eligibility rules → Q6 lists both rule sets, D4 gives Symbols its own flag, S2 and S5 restated; Symbols does not adopt `isTestSource` (would change output).
- R4 D2,Q1,S1 stored data must reproduce the ranker → D2 now lists term counts, line choice, eligible-set statistics, stat-size limits, and a `ranker_version` key.
- R5 D4 `defRE` is per name → D4 stores one row per keyword occurrence from a name-agnostic extractor.
- R6 D4,Q1 walk order → D4 stores a walk sequence number in per-directory name order.
- R7 A3,DP,S6 missing index → A3 says a missing index is built.
- R8 D6,Q5,S8 corrupt vs fallback → D6 and S8 split delete-and-rebuild from fallback-without-delete.
- R9 Q5,A2 integrity check per lookup → Q5 limits it to new files and after corruption errors.
- R10 A3,S8,D5,Q7 one stderr line per call → D5 passes a writer and warns once per process.
- R11 Q3,S6 `.gitignore` has no `.qrtx` entry → Q3 creates `.qrtx/.gitignore` with `*`; S6 covers sidecars.
- R12 S10,D4,D5 Symbols on a large tree → S10 says Symbols still answers from stored rows.
- R13 S7 empty repository has no write → S7 uses four processes on an unindexed repository.
- R14 Q3,RB no conflict → not a conflict because no code, `.gitignore` or settings file uses `.qrtx/`.
- R15 A4,M2 no conflict → not a conflict because go.mod already needs module fetch and the pure-Go driver fits the cgo 0 and 1 CI matrix.
- R16 C1,C2 no conflict → not a conflict because both constitution rules are covered.
- R18 D2,Q1,A2 a request-dependent line cannot be stored → D2 computes the line at query time for returned hits only, A2 and S3 say so; options measured, see D2.
- R19 F1 symlinked source file → storedindex.go takes freshness from the link's target, a test compares with TextIndex.
- R20 F2 deleted file inside the 2 s window → D8; Ranked reads a few extra candidates, Symbols checks the path; tests added.
- R21 F3 integrity_check never ran → Q5 reworded to what the code does (rebuild on a malformed or not-a-database error in open, refresh and lookups); a test damages the pages.
- R22 F4 go directive 1.26 → D11 pins v1.46.0, `go 1.24.0` kept.
- R23 driver linked into every importer → D10, checked with `go list -deps`.
- R17 A1,S1 no conflict → not a conflict because A1 checks only the top 3 files, weaker than S1.
