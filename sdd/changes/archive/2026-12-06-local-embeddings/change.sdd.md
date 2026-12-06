```change
name: local-embeddings
status: complete
packages: []
```

## Why

`CodeIndex.Semantic` is the one lookup of a propose request that no index of qrtx fills: `TextIndex` and `StoredIndex` return nothing (`src/core/storedindex.go`, `src/core/textindex.go`). Ranked BM25 text (`Ranked`) finds a file only when it shares at least two words with the request, so a request that says "sync marks" and a file that says `notice`/`tick` miss each other. Local embeddings are the standard remedy, and this change builds them natively and measures them against `Ranked` on the `rank_bench` rows, switched on only on a `go` by a rule fixed here, before any run.

The two earlier retrieval changes (`file-symbol-graph`, `graph-reachable-from-propose`) were `off`/`stop` on those rows, and the first of them failed on reach: its lookup was never asked. `Semantic` has the same flaw today, since `collectCodeHits` asks it only for a non-`simple` request with identifier tokens, after `Symbols` and `Related`, and none of the 10 rows gets there. So this change gives the embedding lookup a reach of its own, in the ranked step, and measures from there.

How vectors are produced was researched and decided in D1 and D2: two producers behind one `Embedder` interface, a built-in hashed one that needs nothing, and a client for a local OpenAI-compatible embedding server (`llama-server`, Ollama) that is used only when the user points qrtx at one.

## User request

From the session that started this one: build native retrieval into qrtx as separate changes; after `stored index`, `file-symbol-graph` and `graph-reachable-from-propose`, build `local-embeddings`: optional local embeddings that fill the empty `Semantic` lookup, kept off unless a rule written before the measurement says go, measured honestly against `Ranked` on the `rank_bench` rows. "Build all, measure later", with `rank_bench` as the regression check. Native Go, a zero-dependency path (`src/core` must not link `modernc.org/sqlite`), Aurora's `sddadapters.CodeIndex` must keep compiling, and its tests are not run.

## Acceptance

- `StoredIndex.Semantic` returns the files whose embedding is nearest to a query, from vectors kept in `.qrtx/index.db`, when an embedder is installed; with none installed it returns nothing, as today.
- `collectCodeHits` can use that lookup in the ranked step, in two ways measured against ranked-only on the same 10 rows (`replace` and `fuse`), and a rule fixed here picks one or none.
- With `embedMode` `off`, which stays the value until the verdict, and with no embedder installed, `collectCodeHits` returns exactly what it returns today, shown by a list comparison on stub indexes (S9).
- `go list -deps ./src/core | grep -c modernc.org/sqlite` prints 0 and `sddadapters.CodeIndex` keeps compiling (it implements the unchanged `CodeIndex`).

## Requirements

- Q1 An `Embedder` SHALL turn texts into unit-length float32 vectors of one fixed length and name itself with an id that changes whenever its vectors would change: for `hashEmbedder`, a version string with the length, the text cut and `rankerSignature()`; for `httpEmbedder`, the model name, the length and a checksum of the vector it returns for a fixed probe text, so another model file under the same name gets another id. The built-in `hashEmbedder` SHALL be deterministic, offline and free of dependencies.
- Q2 An `httpEmbedder` SHALL call the OpenAI-compatible `/v1/embeddings` endpoint of a loopback address only (a literal 127.0.0.0/8 or `::1` address, or exactly `localhost`; redirects are not followed), read from `QRTX_EMBED_URL` (model name from `QRTX_EMBED_MODEL`), and SHALL report an error, never panic or block longer than its timeout, when the server is down, slow, answers with an error status or returns vectors of the wrong number or length.
- Q3 `StoredIndex` SHALL keep one vector per rank-eligible, non-generated file for the installed embedder, deleting rows of other embedders in the write transaction that stores new ones, in a table `vecs(path, hash, model, vec)` of `.qrtx/index.db`, build missing or stale vectors on the first `Semantic` call and no more after that, and treat a vector as stale when the file's stored content hash or the embedder id differs. A vector of a deleted or changed file SHALL never be returned.
- Q4 `StoredIndex.Semantic(project, query, limit)` SHALL return up to `limit` files best first by cosine similarity between the query vector and file vectors, each with its most relevant line, and nothing when no embedder is installed, when the repository is over the ranked-search limits, when the index has fallen back, or when the embedder fails.
- Q5 `collectCodeHits` SHALL, when `embedMode` is `replace`, after the ranked step, on the list as it stands however its entries were found, and asking `Semantic` for 6 files, fill the empty slots with embedding hits when the list has fewer than 3 entries, and when it has exactly 3 put the best embedding hit that is not listed in place of the third; when `embedMode` is `fuse`, replace the ranked step with a reciprocal-rank fusion of the ranked list (10 asked) and the embedding list (10 asked) taken for the slots the earlier steps left empty; when `embedMode` is `off`, change nothing.
- Q6 A hit already listed SHALL never be listed twice, and the first two entries of a list that the ranked step produced SHALL not be displaced by `replace`.
- Q7 `embedMode` SHALL be set by the bench verdict of D3, which is fixed before the first run, and the first verdict stands. The `qrtx` binary SHALL install an embedder only when `embedMode` is not `off`.
- Q8 When `embedMode` is not `off`, the existing embedding call in the token branch of `collectCodeHits` SHALL be skipped, so the lookup runs once, from the new step; when it is `off`, that call SHALL stay as it is today.

## Scenarios

- S1 (Q1) WHEN `hashEmbedder` embeds the same text twice THEN the vectors are equal, have length 256 and unit norm; and a text that shares identifier parts with another (`SyncMarks` and `sync_marks`) is nearer to it than to an unrelated text.
- S2 (Q2) WHEN the endpoint is not loopback THEN `httpEmbedder` is refused at construction; WHEN a loopback server answers 302 to a non-loopback URL THEN `Embed` returns an error and the redirect is not followed; WHEN a loopback server answers 500, returns 1 vector for 2 inputs, or does not answer within the timeout THEN `Embed` returns an error.
- S3 (Q3) WHEN `Semantic` runs twice on an unchanged repository THEN the second call embeds only the query; WHEN a file is edited THEN only its vector is rebuilt; WHEN a file is deleted or becomes generated THEN it is never returned; WHEN the embedder id changes THEN all vectors are rebuilt and the rows of the old id are deleted.
- S4 (Q3) WHEN an older qrtx opens an index that has a `vecs` table, or a newer one opens an index without it, THEN both work, because the schema version is unchanged and the table is created on first use.
- S5 (Q4) WHEN no embedder is installed, the repository has more than `rankMaxFiles` candidates, or the stored index fell back THEN `Semantic` returns nothing; WHEN the embedder errors THEN `Semantic` returns nothing, the index is not marked broken, and one line is printed on stderr, once.
- S6 (Q4) WHEN `Semantic` has a hit THEN its line is the first line of the file holding the most distinct request terms, as `Ranked` gives it, or 1 when none matches.
- S7 (Q5,Q6) WHEN `embedMode` is `replace` and the list has 3 entries and an embedding hit not listed THEN the result is entries 1 and 2 then that hit with source `embedding`; WHEN every embedding hit is listed, or the list has no third entry, THEN the list is unchanged apart from empty slots being filled.
- S8 (Q5,Q6) WHEN `embedMode` is `fuse` THEN a file in both lists outranks a file in one, a listed file is not repeated, and with an empty embedding list the order is exactly that of the ranked list.
- S9 (Q5,Q7) WHEN `embedMode` is `off` THEN `collectCodeHits` returns the same list as the function before this change, on a fixture of stub indexes covering the token and no-token paths, with an embedder installed too (Q8); and the same list comes back for `replace` and `fuse` with `TextIndex` and with a fake index whose `Semantic` returns nothing (the `propose-context --json` golden test builds its hits by hand and shows nothing here, so it is a smoke check only).
- S11 (Q8) WHEN `embedMode` is `replace` or `fuse` and the request has identifier tokens THEN the embedding lookup runs once, from the new step; WHEN `embedMode` is `off` and an embedder is installed THEN the token-branch call runs as today and no new step runs.
- S10 (Q7) WHEN `QRTX_RANK_BENCH=1` runs the column THEN it prints, per row and per arm, the edited files in the top 3, the verdict by D3, the vector build time and the size of `vecs`; and a test `TestEmbedModeIsVerdict` asserts that `embedMode` equals the constant `embedVerdictRecorded` of the bench file, which task 2.4 sets once from the first run (it skips while the constant is empty).

## Decisions

- D1 Vectors come from an `Embedder` interface with two implementations. Rejected: one implementation, because a hashed embedding is only a fuzzy lexical match (no model of meaning) and a model needs a server qrtx cannot ship, so each alone is either weak or optional; the bench decides which, if either, is worth shipping.
- D2 `hashEmbedder` is signed feature hashing into 256 dimensions: each term of `rankTerms(path + text[:MaxBytes])` adds its sublinear count (1 + ln n) at the hashed slot of the term and 0.5 at the slots of its character trigrams (`<ab`, `abc`, …), the sign taken from a second hash bit, then the vector is length-normalised. It is fixed here and not tuned after a run. Rejected: a pure-Go port of a transformer (MiniLM, bge-small), because it brings a weights file of tens of MB and a tensor runtime into a zero-dependency module and the bench has not shown that any embedding helps; rejected: cgo bindings to ONNX or llama.cpp, because they break `CGO_ENABLED=0` builds and the cross-compiled release; rejected: random indexing over co-occurrence, because it needs a training pass over the repository.
- D3 The rule, fixed before the first run: the arms are `hash-replace`, `hash-fuse`, `model-replace` and `model-fuse`, each compared with `off` on the 10 rows. `off` is `collectCodeHits` with `embedMode` `off`, no embedder installed, `graphSlots` pinned to `off` and `Related` stubbed to nil as in the earlier benches (the stub is not what the binary runs; the mismatch is recorded with the verdict and no non-stub run is added). The metric of a row is the number of its edited files among the 3 hits. An arm is `go` when its metric exceeds that of `off` by at least 3 over the 10 rows, gained on at least 3 distinct rows, no row has a lower metric than `off`, and its first full vector build takes at most 30 s of wall time on the largest row's tree. If several arms are `go`, the largest gain wins, a tie goes to `hash` over `model`, then to `replace` over `fuse`; if none is `go`, `embedMode` stays `off`. All four arms must run or no verdict exists: the model arms use exactly the model `ggml-org/bge-small-en-v1.5-Q8_0-GGUF`, file `bge-small-en-v1.5-q8_0.gguf` (36,685,152 bytes, sha256 `f046db1dc724cf4f6f0a0c5917e922823b73eb1d27b8f9a9c2797f7866974804`), served by `llama-server -m <file> --embeddings --pooling cls --host 127.0.0.1 --port 18080 -c 4096 -np 1 -b 2048 -ub 2048` (one slot, so the whole context serves each request), with no query instruction added to any text and vectors normalised to unit length by `httpEmbedder` itself, after a smoke check (not a measurement) that one real 1,500-byte source chunk returns 384 dimensions, and any embedder or server error during a run invalidates the run (no verdict, repair and rerun; a result of "no gain" is a verdict and is not rerun). A model verdict therefore holds for that model only: the docs say so and the binary uses whatever `QRTX_EMBED_MODEL` names only when the user sets `QRTX_EMBED_URL`. The margin is 3, not the 2 of the graph benches, because four arms are compared, not two. The first verdict stands. Rejected: a margin of 2, because with four arms a lucky pair is likelier; rejected: a rule on the sum over arms, because it would let `replace` lose a ranked hit.
- D4 `Semantic` is made reachable by a step of its own inside `collectCodeHits` after the ranked step (`replace`) or merged with it (`fuse`), calling the existing `queryEmbeddingHits` with the whole request and no new parameter or interface; `CodeIndex` is unchanged so Aurora's `sddadapters.CodeIndex` compiles as it does. Rejected: a new `EmbeddingIndex` optional interface, because `CodeIndex.Semantic` is the documented place for it, and an index that implements it differently only runs this path when `embedMode` is not `off`; rejected: leaving it in the token branch, because it is not reached on any of the 10 rows (five are `simple`, five have no identifier token; the bench prints the band per row so the claim is checked). With `embedMode` not `off` the token-branch call is skipped (Q8), so an installed embedder is not asked twice; with `off` it is untouched, and the bench's `off` arm installs no embedder.
- D5 Vectors live in a new table `vecs(path TEXT, hash TEXT, model TEXT, vec BLOB, PRIMARY KEY (path, model)) WITHOUT ROWID` (so two embedders in two processes do not overwrite each other; `vec` is little-endian float32 and a blob whose length is not 4 times the embedder's length is stale), created with `CREATE TABLE IF NOT EXISTS` by the embedding path on first use, and the schema version stays 2. A row is valid only while `files.hash` equals its `hash` and `model` equals the embedder id, so `refresh` needs no change and a stale or orphaned row is never returned; the table name is added to the drop list of `ensureSchema` so a later version bump leaves none behind. Rejected: bumping `storedSchemaVersion`, because it would drop and rebuild the index of every user for a feature that is off; rejected: a second file `.qrtx/vectors.db`, because it needs a second connection and a second lock for rows that join `files`; rejected: deleting rows in `dropFile`, because it ties `refresh` to a table that may not exist.
- D6 Candidate files are `rank_ok=1 AND ranked=1 AND gen=0` (`ranked` is 0 when the repository is over `rankMaxFiles` or `rankMaxBytes`, so over the limits `Semantic` returns nothing; the generated-file exclusion is the embedding's own, as `Ranked` does not filter `gen`). Locking: `Semantic` takes `ix.mu` to read the candidate list and stale rows, releases it, embeds with no lock and no transaction open (the write lock of `_txlock=immediate` must not wait on a 30 s HTTP call, or another process's `refresh` would time out and mark itself broken), then retakes `ix.mu` for one short write transaction of inserts followed by `trimWAL`; rows are closed before any `Exec` because the pool holds one connection; a `created` flag is kept per `*sql.DB`, so a `rebuild()` that deletes the file creates the table again. Any SQLite error in the vector path returns nil without calling `fail`, so `Ranked` and `Symbols` keep working. After `Semantic` takes its best files it drops any that `readRankDoc` can no longer read and asks for `limit+rankSlack`. The line comes from `rankRequestTerms(query)` without `Ranked`'s two-term guard. The text embedded is the path and the first N bytes of the file, N being the embedder's own `MaxBytes()`: 16 KiB for `hashEmbedder`, 1000 for `httpEmbedder` (first pinned at 1500, which ran to 544 tokens on dense source and made the server answer 400; the first bench run was invalid for that reason and 1000 is set from that tokens-per-byte ratio alone, see Observed; a small model reads at most 512 tokens and the server rejects longer input; `QRTX_EMBED_MAX` may change it). Query and files are embedded with the same embedder; batches of 16. Similarity is a dot product over unit vectors computed in Go on the decoded `vec` blobs, no SQL extension. Rejected: chunking files, because the ranked unit is the file and a chunk's hit would need a mapping the earlier benches did not have.
- D7 `fuse` uses reciprocal-rank fusion with k = 60 over the ranked list (10 asked) and the embedding list (10 asked): score = Σ 1/(60 + rank). Rejected: weighted score mixing, because BM25 and cosine scores are not on one scale. With no embedding hits the fused order is the ranked order, so `fuse` without an embedder is `off`.
- D8 `embedMode` is a package variable with the values `off`, `replace` and `fuse`, default `off`, set by the verdict, like `graphSlots`. The `qrtx` binary calls `SetEmbedder` on its stored index only when `embedMode` is not `off`, from `QRTX_EMBED_URL` for a model verdict and with `hashEmbedder` for a hash verdict. Rejected: a runtime flag, because a verdict that has to be remembered per user is not a shipped behaviour. On a `stop` the code, tests and bench stay and the binary is not wired.
- D9 A `fill` mode (only empty slots) is not measured: `Ranked` is asked for 3, so it fills every slot it can, and `fill` equalled `off` on all 10 rows in `graph-reachable-from-propose`; `replace` keeps that fill for fewer than 3 entries. Rejected: re-measuring it, because it would spend an arm on a known zero.
- D10 The embedder error path leaves the index alone: `Semantic` returns nothing, prints one line on stderr and does not set `broken`, because the SQLite file is healthy and `Ranked` keeps working. The `httpEmbedder` timeout is 30 s per request, and a failure marks the embedder unusable for the process so a down server costs one timeout, not one per request. Rejected: marking the index `broken`, because that would also stop `Ranked` and `Symbols` for a fault in a server that is not the index.
- D11 The bench harness gains an embed mode in the same shape as `slotsHits`: `embedHits` sets `embedMode`, the embedder and `graphSlots` (pinned `off`) for the call and restores all three; `TestEmbedBench` wraps each embedder in a recorder that counts calls and errors and calls `t.Fatal` before printing any verdict if one error occurred (`Semantic` hides errors from the caller by D10), runs the arms grouped by embedder (off, hash twice, model twice) so Q3's deletion of other embedders' rows forces no rebuild mid-group, and times each embedder's first build with an explicit warm-up call per row so the second arm does not report 0 s, and `embedVerdict(off, hashReplace, hashFuse, modelReplace, modelFuse []int, builds []time.Duration)` applies D3 beside `slotsVerdict`. The embedder for the model arms is a local `llama-server` with a small GGUF embedding model, named in Observed once measured; the plan fixes no model name because the bench records what was used. Rejected: running the model arms in CI, because they need a server and a model file.
- D12 The plan stays uncommitted until its code is ready and the first push carries plan, code and archive, per the constitution (Rule 2) and the requester. Rejected: pushing the plan alone for review.

## Risks

- A hashed embedding is lexical and adds nothing over BM25 → the bench says so with `off` as the control, and `stop` costs nothing.
- The 10-row sample is weak, and four arms compare against it → margin 3, no-row-loses and a fixed rule; the weakness is recorded with the verdict.
- A model embedder is slow on first build (one request per 16 files) → the build is lazy and bounded by D3's 30 s and D6's candidate limit; the time is recorded.
- A `vecs` table grows the index file, and rows orphaned by `resetAll` or an over-limit refresh stay until the file is rebuilt → size per arm printed by the bench; the table is cache, `.qrtx/` is safe to delete.
- `files.hash` is as current as `refresh`'s size and mtime check, so an in-place edit that keeps both leaves a stale vector, as it leaves stale terms today → the same documented limit of the stored index.
- The `propose-context --json` golden test builds its hits by hand and never calls `collectCodeHits`, so it cannot show S9 → V2.1 adds a test that runs `collectCodeHits` with `embedMode` `off` and with `replace`/`fuse` on an index without the step and compares the lists.
- `Semantic` called with a whole request on a host index with another meaning of `Semantic` → only when `embedMode` is not `off`, which no shipped value is unless the verdict is `go`.

Deploy: the schema version is unchanged (D5), so an older qrtx opens a newer index, ignoring `vecs`, and a newer qrtx opens an older one and creates the table when it first needs it; nothing moves in an order.

Rollback: `git revert`; or delete `.qrtx/` or `DROP TABLE vecs`; no other table changes.

## Observed

- `src/core/providers.go:5` (`CodeIndex`) has `Semantic(project, query, limit)`; `src/core/storedindex.go:69` and `src/core/textindex.go:79` return nil; `src/core/propose_score.go:150` (`indexEmbeddingHits`) is the only caller path.
- `src/core/propose_score.go:466` (`collectCodeHits`): `queryEmbeddingHits` is reached only inside `if len(tokens) > 0`, after `querySymbolHits` and `queryRelatedHits`; tokens exist only for a band other than `simple`. Of the 10 rows, per `graph-reachable-from-propose`, five are `simple` and the other five have no identifier tokens, so it is reached on none.
- `src/core/storedindex.go:393` (`ensureSchema`) drops and recreates the tables on a version change; `src/core/storedindex.go:551` (`refresh`) keeps `files.hash` current.
- `src/core/textrank.go:66` (`rankTerms`) and `readRankDoc` give the terms and best line the embedder and `Semantic` reuse.
- `src/core/textrank_bench_test.go:495` (`slotsHits`) is the shape `embedHits` follows; `src/core/testdata/fixtures/rank_bench/rows.jsonl` are the 10 rows.
- `src/qrtx/main.go:15` installs `NewIndex(root, os.Stderr)`; `src/core` imports `database/sql` only and `go list -deps ./src/core | grep -c modernc.org/sqlite` prints 0 on `origin/main`.
- First bench run, 2026-12-06, commit `b4bfcfa`: invalid by D3. The server answered 400 for some files (`input (544 tokens) is larger than the max context size (512 tokens)` in its log), which `TestEmbedBench` caught and refused to turn into a verdict. The per-arm counts printed before that check were seen, hash arms included; no hash setting changes in the rerun, only the model arms' byte cut (1500 to 1000, from the 544-token-per-1500-byte ratio in the log). The rerun is the first verdict.
- Result of this change, 2026-12-06, `QRTX_RANK_BENCH=1 QRTX_EMBED_URL=http://127.0.0.1:18080 go test ./src/core -run 'TestRankBench|TestEmbedBench' -v`, first valid run, on commit `cc3ba9a` (bge-small-en-v1.5 Q8 with the pinned flags and a 1000-byte cut): edited files in the top 3, off 13, hash-replace 11, hash-fuse 13, model-replace 14, model-fuse 11, of 61; first build on the slowest row: hash 60 ms, model 1.27 s. No arm gained 3, so by D3 the verdict is `off`: `embedMode` stays `off`, `embedVerdictRecorded` is `off`, and the binary installs no embedder. The first verdict stands. The ranked-only baseline here has `Related` stubbed to nil, which the binary does not do (D3).
- `llama-server` build 11669 is installed (`/opt/homebrew/bin/llama-server`); no embedding GGUF is on this machine, and `ollama` is not installed.

## Assumptions

- A small embedding model answers `/v1/embeddings` of `llama-server` started with `--embeddings`; it is checked at run time, not assumed to give a gain.
- Files are rarely larger than 16 KiB of relevant text; the cut is part of the fixed rule.

## Non-goals

- Chunk-level vectors, an ANN index, quantisation, and a GPU path.
- Changing the ranker, `Related`, `Neighbours` or `graphSlots`.
- Changing Aurora's `sddadapters.CodeIndex` or running its tests.
- Snippet compression, owned by `code-hit-compression`.
- Downloading or bundling a model with qrtx.

## Deferred

- `code-hit-compression`

## Tasks

### Phase embedders and stored vectors
{: id="phase-01" status="accepted" file="phases/01-vectors.md"}

### Phase reach and bench
{: id="phase-02" status="accepted" file="phases/02-reach-bench.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestHashEmbedder|TestHTTPEmbedder' -v` covers S1,S2
- [x] V1.2 `go test ./src/core -run 'TestStoredSemantic' -v` covers S3,S4,S5,S6
- [x] V2.1 `go test ./src/core -run 'TestCollectCodeHitsEmbedMode|TestFuse' -v` (includes the `collectCodeHits` list comparison of S9) covers S7,S8,S9,S11
- [x] V2.2 `go test ./src/core -run 'Golden' -v` covers S9
- [x] V2.3 `QRTX_RANK_BENCH=1 go test ./src/core -run 'TestRankBench|TestEmbedBench' -v` covers S10
- [x] V2.4 `go list -deps ./src/core | grep -c modernc.org/sqlite` prints 0

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/local-embeddings/` and passes `finish-propose` before any code changes.
- C2 Rule 2: plan, code and archive in one PR → D12; the archive is made on the same branch before the PR opens.
- C3 Rule 3: Validate lines are targeted → V1.1 to V2.3 use `-run` filters.
- C4 Rule 4: edits use the Edit tool and never chain with a test, commit or push → every task edits with the Edit tool and runs tests as separate commands.
- C5 Rule 5: long test runs go in the background → the whole-suite run and the bench run in task 2.4 run in the background.
- C6 Rule 6: leave no useless folders → the worktree `qrtx-local-embeddings` is removed after the PR lands; the bench writes only under `t.TempDir()`.

## Review

- R1 Q8,D4 the token-branch embedding call would run `Semantic` a second time and could reach the `off` arm → Q8 gates it on `embedMode`, D4 says the `off` arm installs no embedder, a test covers it.
- R2 D3,D8 the model was a free parameter and a model verdict could ship an unmeasured model → D3 fixes repo, file, size and sha256, and says a model verdict holds for that model only.
- R3 D3,Q7 a skipped model arm would exclude it for good → all four arms must run or no verdict exists.
- R4 D3,D11 baseline could differ by `graphSlots`, and the stubbed `Related` is not production → `embedHits` pins `graphSlots` to `off`; D3 records the stub mismatch with the verdict.
- R5 D3 per-row metric undefined, a lucky pair → D3 defines the metric and requires gain on at least 3 distinct rows.
- R6 D3,D10 an embedder failure would read as "no gain" → D3 says an error invalidates the run and "no gain" is a verdict; 30 s is the first full build wall time.
- R7 Q1,D5 the embedder id missed the ranker, cut and model file → Q1 defines both ids, the model one with a probe vector checksum.
- R8 Q2,S2 "loopback" was untestable and redirects were open → Q2 accepts literal loopback addresses or `localhost` and follows no redirects; S2 has the 302 case.
- R9 Q5,Q6 `replace` precondition and limit were ambiguous → Q5 says the list however found, and asks for 6; Q6 protects its first two entries.
- R10 A3,S9 the golden was cited as evidence it cannot give → S9 is a list comparison on fixtures and the acceptance line says so.
- R11 S10,Q7 asserting `embedMode` equals the verdict conflicted with the first verdict standing → `TestEmbedModeIsVerdict` compares with a constant set once from the first run.
- R12 Q3,S3,D5 rows of old embedders could grow without bound → Q3 deletes rows of other embedders in the write transaction; S3 says so.
- R13 D5,D6,Risks (gap review: two read-only readers against the code) the write lock must not be held across embedding calls, the candidate filter is `ranked=1`, `ix.mu` and WAL trim, `PRIMARY KEY (path, model)`, the stale-hash limit, the golden test not calling `collectCodeHits`, and the `docs/embedding.md` sentences → D5, D6, Risks and task 2.4 carry each.
