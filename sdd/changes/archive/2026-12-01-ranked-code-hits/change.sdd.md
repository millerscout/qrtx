```change
name: ranked-code-hits
status: complete
packages: []
```

## Why

token-reducer picks relevant code for an agent by ranking it against the request. qrtx's nearest thing is `code_hits` in `propose-context`, which finds nothing for a request written in plain language, so the agent starts discovery with no pointer. This change takes one idea, local text ranking, rewrites it in Go with no new dependency, and measures it on archived changes before wiring it in.

## User request

"plan this on qrtx https://github.com/Madhan230205/token-reducer". The evaluation found that only the ranked search fits qrtx. Asked "Should qrtx plan ranked code search, measured before it is built?", the user answered "Yes, measure first". Asked "Should ranked search also run for `simple` requests, as all 15 past ones are?", the user answered "Yes, run it".

## Acceptance

- **Measured first:** `measure/results.md` shows, per archived change, which changed files ranked search, today's lookup and a "largest files" control put in their top 3, and ends in `go` or `stop` by the rule in this plan.
- **Stop means nothing ships:** on `stop`, no ranking code, fixture or test of it stays in the tree; only the plan and the results do.
- **Requests get pointers:** after `go`, `qrtx change propose-context` fills the code-hit slots that exact lookups leave empty, up to 3 in all, with `path:line text` hits, in every band including `simple`.
- **Guesses are marked:** every ranked hit has source `text`, and it changes neither `domain:` nor `existing_behaviour`.
- **Nothing else moves:** exact-identifier hits keep their place and still skip the `simple` band, a host's own code index behaves as before, and no file is written.

## Requirements

- Q1 The ranker SHALL rank only the source files of the repository: regular files (no symlinks) with an extension in `touchExts`, at most `touchMaxFileSize`, outside directories in `touchSkip` or starting with a dot, and not generated bundles or test files as `loadSources` classifies them.
- Q2 Ranking SHALL be BM25 (k1 1.2, b 0.75, IDF `ln(1 + (N - df + 0.5) / (df + 0.5))`) over one document per file, made of its path and text. Terms SHALL be made the same way for both: remove `http` and `https` URLs (request only), take runs of ASCII letters and digits, split at lower-to-upper case changes, lowercase, drop the stop words `a all also an and any are as asked at be been before but by can did do does each for from had has have how if in into is it its more most new no not of on only or other our own per should so some such than that the their them then there these they this those to too use user was we were what when where which while who why will with would you your after`, remove a trailing `s` from terms longer than three characters, then drop terms shorter than three. A file SHALL be returned only when it holds at least two distinct request terms that count; a term counts unless there are 10 or more candidates and more than half of them hold it (every term still scores); ties SHALL order by path; the line SHALL be the first line holding the most distinct request terms.
- Q3 The ranker SHALL return nothing when the request has fewer than two terms or when the candidates exceed 5,000 files or 50 MB, and SHALL skip a file it cannot read.
- Q4 The measurement SHALL run each row of a fixture (change name, base commit, request text, edited files) against the tree at the base commit, for three rankings: ranked search with Q1 to Q3; today's lookup, meaning `collectCodeHits` with ranked search off, the band `proposeBand(request, 0, false)` (overlap is ignored) and a `TextIndex` on that tree; and the 3 candidate files of Q1 with the most bytes, ties by path. It SHALL run only when `QRTX_RANK_BENCH=1`, fail (not skip) then when a commit or a listed file is missing, and write nothing in the repository.
- Q5 The verdict SHALL be `go` only when ranked search puts an edited file in its top 3 on at least 7 of the 10 rows AND finds at least 3 more edited files in total across the top 3s than the largest-files control; otherwise `stop`. The rows, rule, terms and parameters SHALL NOT change after the first run on the fixture rows, and the first run's verdict SHALL stand even if a bug is fixed later.
- Q6 After `go`, `collectCodeHits` SHALL ask ranked search for 3 hits with the raw request text and add them, source `text`, only into slots left free after the symbol, related and semantic lookups, skipping paths already listed. Those three lookups SHALL run exactly when they do today (a code token and a band other than `simple`). Ranked search SHALL run in every band, including `simple`.
- Q7 Ranked search SHALL be an optional interface beside `CodeIndex`, implemented by `TextIndex`; an installed index without it SHALL behave as before.
- Q8 Hits with source `text` SHALL NOT feed `proposeDomain` or the `existing_behaviour` package list, and `GraphHitCount` SHALL be unchanged.
- Q9 The JSON shape of `code_hits` (`path`, `line`, `source`) and the human line `path:line source` SHALL be unchanged, `propose-context` without `--refresh-graph` SHALL write no file, and the skill and embedding docs SHALL say that `text` hits are ranked guesses to open before citing.

## Scenarios

- S1 (Q1) WHEN a repository holds a matching term in a test file, a `.env`, a `.json`, a file under `node_modules`, `sdd` and a hidden directory, a symlink to a file outside the root, a file over the size limit, and one ordinary source file THEN only the ordinary source file is returned.
- S2 (Q2) WHEN the request says "stale sync claims" and one file defines `StaleClaim` in `sync_claims.go` while others hold one of those words once THEN that file ranks first, the line is the one with the most terms, and the same call returns the same order every time.
- S3 (Q2) WHEN a request is only a URL, a file holds just one distinct request term, or among 10 or more files it holds one rare term plus a term that more than half hold THEN no hit is returned for it.
- S4 (Q3) WHEN the request is empty or one term, or the file or byte limit is exceeded (limits lowered by the test) THEN nothing is returned without an error; WHEN one file is unreadable THEN the others are still ranked.
- S5 (Q4) WHEN `QRTX_RANK_BENCH=1 go test . -run TestRankBench -v` runs in a full clone THEN it logs the three rankings per row, the totals and the verdict, and `git status` is unchanged; WITHOUT the variable it skips; WHEN the row runner is given a row with an unknown commit or a missing file in a temporary git repository THEN it returns an error naming the row.
- S6 (Q5) WHEN totals are 7 rows and control plus 3 THEN the verdict is `go`; WHEN rows are 6, or the margin is 2, THEN it is `stop`.
- S7 (Q5) WHEN the verdict is `stop` THEN `results.md` records it, the ranker, fixture, their tests and any helper change are reverted, `go test ./...` passes, and the change can be finished and archived with only phase 1.
- S8 (Q6) WHEN a request in any band, including `simple` and one with no code token, gets ranked files THEN `propose-context` lists up to 3 `text` hits; WHEN symbol hits fill 3 slots THEN no `text` hit appears; WHEN one slot is free and the top ranked file is already listed THEN the next ranked file fills it; WHEN the band is `simple` THEN the symbol, related and semantic lookups are not called.
- S9 (Q7) WHEN a host installs a `CodeIndex` without the optional interface THEN its hits and call counts equal today's, including for a request with no code token.
- S10 (Q8) WHEN the only hits are `text` and the request and Observed name no path THEN `domain:` is `(none)` and a contract beside a hit file adds no `existing_behaviour`; `GraphHitCount` returns what it did before.
- S11 (Q9) WHEN `propose-context --json` returns a `text` hit THEN its keys are `path`, `line`, `source`; `go test ./...` passes, the only golden change being one added `text` row; no file in the repository changes.

## Decisions

- D1 Take only local text ranking from token-reducer, rewritten. Rejected: its compression because it drops function bodies and the review packet is already capped; its prompt hook because it rewrites or rejects prompts; installing the plugin because it adds a Python and Rust toolchain and stores raw file text.
- D2 Rank in memory on each call. Rejected: SQLite FTS5 or a cached index because it adds a dependency or on-disk state, and token-reducer's database keeps copies of indexed files.
- D3 No embeddings. Rejected: hash vectors or a model because token-reducer's own benchmark ran text search only, and a model needs a download.
- D4 A new optional interface with source `text`. Rejected: filling `Related` or `Semantic` because their hits are labelled `graph` and `embedding`, and `graph` hits count in `GraphHitCount`.
- D5 Ranked hits only fill free slots. Rejected: merging by score because exact definitions are stronger evidence and there is no common score.
- D6 `text` hits do not set the domain. Rejected: treating them like other hits because a wrong guess would move `domain:` and pull in other packages' promises.
- D7 The unwired ranker is built in phase 1 and measured as it would ship. Rejected: a throwaway script because it could differ from the product code.
- D8 Rows, parameters and the rule are fixed here, before any ranking run, and the first verdict stands. Rejected: tuning or rerunning on the rows because 10 rows would overfit.
- D9 The control is the 3 largest files. Rejected: beating only today's lookup because from the code it finds nothing without an identifier, and random picks because a size rule is a harder control that needs no seed.
- D10 The measurement is an opt-in test that reads git history. Rejected: copying trees into fixtures because it would add repository snapshots to the module download.
- D11 Filters reuse `touchExts`, `touchSkip`, `touchMaxFileSize` and the test-file check, moved from `loadSources` into a shared helper, with a walker that rejects symlinks. Rejected: calling `loadSources` because it follows symlinked files, and copying the check because the two would drift.
- D12 Phase 2 needs the user's acceptance given after `results.md` exists, even if its roadmap line was accepted earlier; apply stops after phase 1. Rejected: carrying on automatically because the user asked to measure first.
- D13 Over the size limits ranked search returns nothing. Rejected: ranking a partial walk because which files it saw would depend on walk order.
- D14 Every archived change that meets the row rule in Observed is a row. Rejected: only the 6 first mapped because leaving out 4 eligible rows could change the verdict.
- D16 Ranked search runs in every band (the user's choice). Rejected: keeping `simple` without hits because every archived request is `simple`, so it would never run on requests like them.
- D15 On `stop`, `phases/02-wire.md` and its roadmap entry are deleted, and phase 2, Q6 to Q9, S8 to S11 and V1.4 are summarised under Deferred, before finish-apply and archive. Rejected: leaving the change open because archive refuses unchecked tasks.

## Risks

- Ten rows from one repository of about 80 Go files is a weak gate → the result claims only that gate, no saving and nothing about other repositories or languages.
- Request texts in archived plans were written by an agent that knew some files → today's lookup and the control see the same text; `results.md` says so.
- The plan's author saw which files each change edited → parameters are standard defaults fixed here and may not change after the first run.
- Walking and ranking adds time to `propose-context` on large repositories → size limits of Q3; `results.md` records the time per row.
- Wrong pointers can mislead an agent → source `text`, a two-term floor, and the skill says to open them first.
- `url-not-a-path` edits `propose_score.go` in another session → rebase before applying phase 2.

Deploy: n/a (nothing persists; a library and CLI release, and hosts opt in by implementing the interface).

Rollback: n/a (revert the commit; nothing persists).

## Observed

token-reducer, read on 2026-11-29 from its repository (from reading, nothing was run):

- v1.4.0, MIT. A Claude Code plugin that indexes files into SQLite, ranks chunks with FTS5 BM25 (hash vectors and ANN on larger corpora), compresses them to a word budget and prints them with citations.
- Its headline 90-98% saving compares the output with every file in its own repository. The per-query figure in its `BENCHMARK.md`, selected chunks against compressed text, is 3.74x to 8.78x. No answer quality is measured.
- The import graph, two-hop symbol expansion and clustering it advertises have no caller in the modules read. Compression drops function bodies.
- Its `UserPromptSubmit` hook rewrites prompts over 800 words and rejects prompts over 3000. Indexing `.` also takes json, yaml and `*.env` files and stores their raw text.

qrtx at `6ef8a8a`:

- `textindex.go`: `TextIndex.Symbols` finds definitions of an exact identifier, one per file, in walk order. `Related` and `Semantic` return nil.
- `propose_score.go`: `queryCodeToken` keeps only paths, dotted, snake_case and mixed-case names, and `collectCodeHits` returns nothing when no such token exists, when the band is `simple`, and stops at 3 hits. So a plain-language request reaches no lookup at all.
- `propose_score.go`: `GraphHitCount` and `proposeDomain` also read hits, so new hits can change the `domain:` line.
- Of the `testdata` fixtures and the `cli` and `e2e` tests searched, only `testdata/fixtures/sdd_propose_context_json.golden.json` mentions `code_hits`. Of the root tests, `textindex_test.go` installs a `CodeIndex`; `finish_test.go` and `propose_score_test.go` replace lookup functions.
- Benchmark rows, by the rule "every archived change whose implementation commits on `origin/main` edit a non-test `.go` file that existed at the commit before, except the 80-file `qrtx-rename`": 10 rows, listed from `git show` and `git cat-file`. The other 4 archived changes were seen to edit no such file.
  - `propose-grounded-any-layout`: base `09c0aef`, from `78419ed`: `cli/cli.go`, `finish.go`, `manifest_quality.go`
  - `tracker-standard`: base `6f0edfb`, from `5affbe1`: `change.go`, `cli/cli.go`, `doc.go`, `propose_context.go`, `repoconfig.go`
  - `tracker-providers`: base `ad8b065`, from `94d961f`: `adapter.go`, `cli/cli.go`, `cli/tracker.go`, `doc.go`, `skills/skills.go`, `tracker.go`, `tracker_exec.go`, `tracker_file.go`, `tracker_lifecycle.go`, `tracker_open.go`, `tracker_outbox.go`
  - `tracker-sync`: base `ae86c67`, from `2e514ca`: `cli/cli.go`, `cli/tracker.go`, `lock_unix.go`, `lock_windows.go`, `repoconfig.go`, `tracker_outbox.go`
  - `global-session-hooks`: base `9fe402f`, from `dcb300c`: `cli/cli.go`, `cli/sync.go`, `skills/hooks.go`, `verify.go`
  - `no-legacy-sdd`: base `2c50967`, from `f2d6559`: `finish.go`, `providers/kit/credentials.go`, `skills/hooks.go`, `sync_daemon.go`
  - `sync-hardening`: base `fb1cb6a`, from `af9c0ee`, `87f43f8`: `change.go`, `cli/setup.go`, `cli/sync.go`, `lock_windows.go`, `sync.go`, `sync_daemon.go`, `sync_watch.go`, `tracker_exec.go`, `tracker_lifecycle.go`
  - `sync-marks`: base `0b4b178`, from `fb1cb6a`: `change.go`, `cli/sync.go`, `sync.go`, `sync_watch.go`
  - `tracker-precedence`: base `5f12f9b`, from `eabb28e`: `cli/tracker.go`, `propose_context.go`, `providers/github/github.go`, `providers/jira/jira.go`, `providers/kit/provider.go`, `tracker.go`, `tracker/issue.go`, `tracker/marker.go`, `tracker_exec.go`, `tracker_file.go`, `tracker_lifecycle.go`, `tracker_open.go`
  - `tracker-review-fixes`: base `d48d725`, from `9020fc2`: `cli/setup.go`, `cli/tracker.go`, `tracker_lifecycle.go`
- A search of the non-test root files and `cli/cli.go` finds the `simple` band compared only in `collectCodeHits`, so nothing seen makes `finish-propose` enforce that band's plan shape.
- `review_touch.go`: `loadSources` walks with `touchSkip`, `touchExts` and `touchMaxFileSize` and reads symlinked files too.
- `living.go` `behaviourPackages` keeps only directories with a contract file; `propose_context.go` adds the directory of every hit path to it.
- `propose_context_json_golden_test.go` builds its report by hand, so new lookup behaviour does not change it unless a row is added.
- `textindex_test.go` expects exactly 1 hit on a one-file fixture; `propose_score_test.go` expects none for a plain request with stubbed lookups.
- Running only the band classifier over all 15 archived requests (no lookup or ranking): every one scores `simple`, because a capitalised word after the first or any token with `/` counts as an identifier or path. So today `collectCodeHits` is skipped for all of them.
- `finish.go`: run-validate allows only listed command prefixes (`go build` is not one, and no `.sdd.yaml` exists) and skips a line containing `manual:`. `change.go` refuses to archive with unchecked phase tasks.
- CI uses `actions/checkout@v4` with no `fetch-depth` seen, so old commits may be absent there.
- `review.go` and `review_touch.go` already cap the review packet (8 files, 40-line snippets); the packets of two active changes are about 3,100 and 3,300 words.
- `providers.go` and `docs/embedding.md`: a host can install its own `CodeIndex`; the CLI installs `TextIndex` (`cmd/qrtx/main.go`).
- `qrtx change propose-context --change ranked-code-hits` printed `score: simple`, `domain: /github.com/Madhan230205` and `code_hits: (none)`: the URL in the request is read as a file path. So the first pass asked its question as the `context` band does.
- `task-route-hints` (another worktree) also aims at lower usage, by model tier. It does not touch code lookup.
- At apply of phase 2 (2026-11-30, rebased on `6fa9ef7`): `url-not-a-path` and `task-route-hints` are on `origin/main`. The lines above describe `6ef8a8a`; since then `propose_score.go` ignores `scheme://` URLs in the band, domain and exact lookups. `finish.go` also calls `ProposeContext` in `finish-propose`, so ranked search runs there too.

## Assumptions

- "Yes, run it" means ranked search runs for `simple` requests in free slots; the exact lookups keep skipping that band.
- "Yes, measure first" accepts planning both the measurement and, behind its gate, the wiring.
- The rows use the repository's history in a full clone; CI does not run the measurement.
- ASCII terms are enough: the rows and the code are English.

## Non-goals

- No prompt compression, no context packet, no prompt-rewriting hook.
- No index or file text stored on disk, no new module dependency, no embeddings.
- No code copied from token-reducer.
- No claim of token or usage savings.
- No ranked search in the review packet or in a host's own index.

## Deferred

- `band-reads-prose`: a capitalised word after the first also counts as an identifier, so ordinary prose scores `simple`.

## Tasks

### Phase measure ranked search
{: id="phase-01" status="accepted" file="phases/01-measure.md"}

### Phase wire ranked hits
{: id="phase-02" status="accepted" file="phases/02-wire.md"}

## Validate

- [x] V1.1 `go test . -run 'TestTextRank' -v` covers S1,S2,S3,S4
- [x] V1.2 `go test . -run 'TestRankVerdict|TestRankRow' -v` covers S5,S6
- [x] V1.3 manual: run `QRTX_RANK_BENCH=1 go test . -run TestRankBench -v` once as in task 1.3, then read `sdd/changes/ranked-code-hits/measure/results.md`. covers S5,S7
- [x] V1.4 `go test . -run 'TestCollectCodeHits|TestTextIndex|TestProposeContext|TestGraphHitCount' -v` covers S8,S9,S10
- [x] V1.5 `go test ./...` covers S11
- [x] V1.6 `CGO_ENABLED=0 go test ./...` covers S11

## Constitution

- C1 Rule 1 → the plan lives in this repository under `sdd/changes/ranked-code-hits/` and passes `finish-propose` before any code changes; task 2.5, or task 1.4 on `stop`, finishes and archives it.

## Review

- R1 Q4,Q6,D7 every archived request scores `simple`, so the first wiring design would not run on any row → the user chose to run ranked search in every band: Q6, S8, D16, Acceptance.
- R2 S7,C1 `stop` could not be closed → D15, task 1.4, S7, C1.
- R3 Q2,Q4,Q5,D8 parameters and rows were not fixed → Q2, Q4 and Observed list them.
- R4 Q5 four eligible changes were left out → D14, 10 rows, Q5 and S6 restated before any run.
- R5 Q4 today's lookup could not use the ranker's terms and tests stub it → Q4 and task 1.2.
- R6 Q6,Q7,S9 removing the early return would add a `Semantic` call → Q6, S9, task 2.2.
- R7 Q6,S8 one free slot could stay empty → Q6 asks for 3 hits; S8.
- R8 V1.5 `go build` is not allowed by run-validate → V1.5 and V1.6 use `go test`; build and vet stay in task 2.4.
- R9 V1.2 a `manual:` line is skipped whole → split into V1.2 and V1.3.
- R10 Q5,D8 a later fix could flip the verdict → the first run's verdict stands.
- R11 S5 the failure case could not be tested → row runner tested on a temporary repository.
- R12 Q1,D11 the test-file check would be copied → D11, task 1.1.
- R13 D12 an early acceptance would skip the gate → D12, task 2.1.
- R14 [.claude/skills] cli/setup.go copies skills → not a conflict because it copies the embedded source and keeps local edits, and task 2.4 edits that source.
- R15 A3 hint: `change` is tagged `omitempty` in `sync.go` → not a conflict because the `change` there is the CLI subcommand in the check, and the plan marshals no sync struct.
- R16 A3 hint: `task` in `sync.go` → not a conflict because no sync struct is marshalled; `task` in A3 names no output field.
- R17 A3 hint: `change` in `tracker/issue.go` line 50 → not a conflict because no tracker struct is marshalled.
- R18 A3 hint: `text` in `tracker/issue.go` line 236 → not a conflict because `text` in A3 is a `CodeHit.Source` value; `source` has the shape Q9 keeps.
- R19 A3 hint: `change` in `tracker/issue.go` line 237 → not a conflict because no tracker struct is marshalled.
- R21 D15,S7 a leftover phase 2 file would block archive → D15 and task 1.4 delete it.
- R22 Q4,D7,task 2.2 wiring would change the benchmark's today column → Q4 says ranked search off; task 2.2 turns it off in the benchmark.
- R23 Q4 the real band needs more than a row holds → Q4 names `proposeBand(request, 0, false)`.
- R20 D2 hint: `roadmap.go` also uses `sdd/changes` → not a conflict because D2 is about ranking in memory, ranking skips `sdd` (Q1) and this change adds files only under its own folder.
