```change
name: band-reads-prose
status: planning
packages: []
```

## Why

`propose-context` is meant to score a request `simple` when it names a file. It also does so for plain sentences: any later capitalised word counts as a code identifier, and any word pair joined by `/` counts as a path. The agent then plans one task with no question for work that needs one, and a pair such as `and/or` becomes the domain and the validate directory. The chosen approach is one rule for "this word names code", used by the band, the domain, the first path and the code lookups. Alternatives are in Decisions.

## User request

Plan a qrtx change so that ordinary prose stops scoring `simple`. In `propose_score.go`, `identToken` counts any capitalised word after the first as a code identifier and `isPathToken` counts any token with `/` as a path, so the `simple` guidance (one task, no phases, no question) is applied to requests that are not simple. Check how `proposeBand`, `hasIdentifier`, `finish-propose` and the tests use this, and measure the effect on archived request texts.

## Acceptance

- A request written in plain sentences scores `context` when nothing else adds a point, including one with capitalised words, all-caps words and their plurals, `e.g.`, a spaced `/`, and pairs such as `and/or` or `GitHub/Jira`.
- Such a request gets no domain, first path, symbol, related or embedding lookup or graph query from those words, and `finish-propose` asks it for phases as it does for any `context` request. Ranked text search still reads the whole request.
- A request keeps scoring `simple` when it names a path under Q2 (a file written with `.go`, `.py` or `.md`, a slash path with a file extension, a directory Q2 lists) or a snake_case, dotted or mixed-case name.
- Of the 26 request texts archived at `10bc4dc`, 11 score `simple` and 15 `context` (today 25 and 1).
- The existing tests pass; the only edits to what they read are the three in D6.

## Requirements

- Q1 A request word SHALL be read without trailing dots, and count as code only when it is a path under Q2 or, holding no `/`, once leading and trailing dots and hyphens are off, holds `_`, is a dotted name other than single letters joined by dots, or has a part between hyphens with a lower-case letter and a capital after the first letter that is not the plural of an all-caps word.
- Q2 A word with `/` SHALL count as a path only when it holds a letter or digit and: starts with `./` or `../`; ends with `/`; starts with `/` and holds a second `/`; has a first segment equal to `cmd`, `internal`, `pkg`, `src`, `lib`, `sdd`, `scripts`, `skills` or `testdata`; has a last segment with an extension that starts with a letter (`web/404.html`); has a segment holding `_` or a dotted name other than single letters; or starts with a hidden directory. A word without `/` that ends `.go`, `.py` or `.md` stays a path.
- Q3 `proposeBand`, `proposeDomain` (request and Observed), `FirstRequestPath`, `RegressionValidateCommand`, `PlanRoadmap`, `GraphHitCount` and the code lookups SHALL use Q1 and Q2, so a request gets the no-code point exactly when it has no code lookup token. A code hit path SHALL set the domain as it does today.
- Q4 Task grounding in `propose_phases.go`, URL removal, the acceptance bullet count, overlap points and ranked text search SHALL not change.

## Scenarios

- S1 (Q1,Q3) WHEN the request is `Score the request. Run a Goldfish check on SDD.`, `Merge the PRs and keep the URLs, i.e. both GitHub/Jira links.`, `A First-party list of API-only tools.`, `Build it as pure-Go.`, `Wait for e.g.`, `Give a yes / no mark.` or `Mark it -/ later.`, with no overlap and no acceptance THEN the band is `context`, the first path and domain are empty, there is no query token and the roadmap asks a `needs user:` question.
- S2 (Q1,Q2) WHEN a request names `BoardState`, `bufferPoolForBytes`, `code_hits`, `go.mod`, `.sdd.yaml` or `CHANGELOG.md.` THEN the band is `simple`.
- S3 (Q2) WHEN a request names `internal/sdd`, `sdd/changes`, `cmd/qrtx.`, `./docs`, `../other`, `examples/`, `.github/workflows`, `github.com/millerscout/qrtx/cli`, `/.config/sdd/credentials.yaml`, `/v1/chat`, `docs/sync.md`, `web/404.html` or `web/.eslintrc.json` THEN the band is `simple`.
- S4 (Q2) WHEN a request holds only `/healthz`, `/sdd-propose`, `1.2/1.3`, `docs/notes` or `providers/planka` THEN the band is `context`.
- S5 (Q3) WHEN `propose-context` runs on `Show Claude and/or Codex users a pass/fail mark.` THEN it prints `score: context` and `domain: (none)`, no symbol, related or embedding lookup runs and `GraphHitCount` makes no query, the regression validate command is `go test ./... -count=1`, and the `finish-propose` phase check on a plan with no `### Phase` fails with `context plan is not ready`.
- S6 (Q4) WHEN `go test ./...` runs THEN it passes with these edits to existing test data only: the `propose-code-context` row and its baseline expect `goldfish`, and the `intent-good` fixture and the tic-tac-toe example each gain one `### Phase` heading with no attribute line.
- S7 (Q1,Q3) WHEN a request says `Edit CHANGELOG.md.` THEN the lookup token is `CHANGELOG.md`; WHEN it says `Edit docs/sync.md.` THEN the first path is `docs/sync.md`; WHEN only a code hit `docker/Dockerfile` or `web/404.html` names a path THEN the domain is `docker` or `web`.

## Decisions

- D1 `queryCodeToken` becomes the single rule: `hasIdentifier` calls it, `identToken` is deleted, and `codeTokens` drops trailing dots, so the band, the first path and the symbol lookup see the same word. This gives Q3's match between the band and the lookups. Rejected: a stop list inside `identToken` because every sentence starter and acronym would need an entry, and two rules for "names code" would remain.
- D2 A code name without a file still scores `simple`. Rejected: counting only files and paths, as the skill's `simple` line reads, because `docs/embedding.md` calls such a name naming code, `TestPlanBench` expects `bufferPoolForBytes` with two checks to score `context`, and it is a different change from prose being misread (`identifier-band`).
- D3 New predicate `namesPath` (Q2) for request and Observed text. Rejected: any `/` because prose is full of it; requiring a file extension because it drops `internal/sdd` and `examples/`; asking the file system because `ProposeBand` takes no project root and hosts call it.
- D4 `isPathToken` stays as it is, and `namesPath` narrows its result for request and Observed text. Code hit paths keep `isPathToken` (`hitPath`), since a hit is already a file path. Rejected: changing `isPathToken` because `propose_phases.go` uses it to decide which tasks `finish-propose` accepts; reading hits through `namesPath` because `docker/Dockerfile` would lose its domain.
- D5 Mixed-case product names (`GitHub`, `macOS`) still count. Rejected: a product list because it is never complete and `BoardState` has the same shape.
- D6 Edit the three pieces of test data that rely on capitalised prose scoring `simple` (S6). The bench row has four checks and no code name, so `goldfish` is its correct band; the two plans gain the heading a `context` plan needs. The heading stays bare: a `status` attribute turns Tasks into a roadmap read from phase files, and the phase check then finds no task in the example. Rejected: keeping capitals counting for them, and rewording their requests to name a file, because the example shows a plain request.
- D7 Plans already written get the new band when `finish-propose` runs again on them. Rejected: grandfathering because a plan file stores no band.

## Risks

- A plan written under the old rule is rejected if `finish-propose` runs again (6 of the 11 distinct active manifests seen would be) → `finish-apply` does not run the phase check, and the error names the heading or task to fix; intended by D7.
- More requests reach the `context` phase check, which also rejects a task whose backticked path or identifier is not grounded → the check, its rules in `propose_phases.go` and its message are unchanged; the skill already asks for cited paths.
- A real directory outside Q2 (`providers/planka`, `docs/notes`), or a file without an extension (`docker/Dockerfile`, `Makefile`, `.gitignore`), does not count → the request scores `context` and asks one question; writing `./providers/planka` or a trailing `/` counts.
- A host that calls `ProposeBand`, `FirstRequestPath`, `GraphHitCount`, `RegressionValidateCommand` or `WriteRoadmap` sees new results for prose → signatures stay; it changes only when the host bumps its qrtx version.
- The "today" column of `TestRankBench` calls `proposeBand` → a rerun may differ; the recorded `ranked-code-hits` verdict stands and the bench is not rerun.

Deploy: merge, then ship in the next qrtx release; CLI users reinstall and hosts run `go get`. Old binaries keep the old scoring and read the same files.

Rollback: n/a (nothing persists; revert the commit).

## Observed

Read and run at `10bc4dc`, 2026-12-01.

- `propose_score.go`: `identToken` returns true for one capital on any token but the first. `isPathToken` returns true for any token with `/`. `hasPath` and `hasIdentifier` give `proposeBand` its no-code point and gate `GraphHitCount`.
- `queryCodeToken` already keeps `Score`, `Goldfish` and `SDD` as sentence words (`TestProposeHits`), but keeps `PRs`, `URLs`, `API-only`, `i.e.` and any `/` token.
- `collectCodeHits` runs the exact lookups only outside `simple` and only with a query token. Today's identifier rule is wider than the query rule for nearly every word, so prose scored `simple` had nothing to look up; ranked search runs in every band. This change stops the lookups made from `/` prose. The one new token is a hidden file name such as `.sdd.yaml`, which today's rules miss.
- `proposeBand` callers: `propose_context.go` (`score:`), `finish.go` `proposePhasesReady` (phases only for `context` and `goldfish`), `ProposeBand` for hosts, `textrank_bench_test.go`, `propose_bench_test.go`.
- Other readers: `FirstRequestPath` feeds `RegressionValidateCommand` (`propose_failure.go`), `firstPath` feeds `proposeDomain`, `PlanRoadmap` (`roadmap.go`) asks a question when `hasPath` is false. `propose_phases.go` calls `isPathToken` and `backtickIdent` on task spans only.
- `skills/sdd-propose/SKILL.md` says `simple` is a request that names one file and `context` one that names none. `docs/embedding.md` says lookups are for a path, or a dotted, snake_case or mixed-case name.
- Measurement, a throwaway test over `sdd/changes/archive/*/change.sdd.md` on a scratch copy (`go test . -run ZZ4 -v -count=1`, exit 0), band with no overlap: today 25 `simple`, 1 `context`. Words that counted: a plain capitalised or all-caps word in nearly every request.
- The same run with the draft: 11 `simple`, 15 `context`. Eight of the 11 name a file, path or test (`fixtures-survive-module-download`, `propose-grounded-any-layout`, `global-session-hooks`, `go-minimum`, `no-legacy-sdd`, `planka-fake-race`, `tracker-planka`, `url-not-a-path`). Three are `simple` only through product names (`tracker-providers`, `tracker-standard`, `tracker-migrate`).
- Domain from request and Observed changes for one of the 26: `tracker-precedence`, from `GitHub` (taken from `GitHub/Jira`) to `tracker`.
- Rules compared on the same 26 before the final draft, `simple` counts: names kept and any `/` 12; names kept and a stricter path 11; paths only 7; files only 5.
- Active manifests in the local qrtx worktrees, this one left out, 11 distinct, some of them older copies, and changing while other sessions work (`go test . -run ZZ3 -v -count=1`, exit 0): today all `simple`; with the draft 8 move to `context`, and `proposePhasesReady` rejects 6 of those (a missing task under a phase, or an ungrounded task token).
- Draft in a scratch copy: `TestProseIsNotCode`, `TestCodeNamesStillCount`, `TestProseRequestPlan` and `TestDottedNamesAndHits` fail on the old `propose_score.go`. With only the rule change, `TestPlanBench`, `TestFinishProposeConstitutionGate` and `cli` `TestChangeScoreKeys` failed (`context plan is not ready`, and the bench row `want context`). With D6's edits and the new tests, `go test ./... -count=1`, its `CGO_ENABLED=0` run and `go vet ./...` exited 0.
- `.github/workflows/ci.yml` verifies the tic-tac-toe example, and `example_test.go` does too.
- Not already done: no rule at `10bc4dc` treats a capitalised word or a prose `/` as a sentence word for the band.

## Assumptions

- "Ordinary prose" means words with no code shape; a mixed-case product name has a code shape (D5).
- The request asks about the band; the domain, first path and lookups follow the same rule so they cannot disagree with it.
- Archived request texts were written by agents that had read the code, so they name more code than a first request does.

## Non-goals

- Telling a product name from a type name, or `Node.js` and a bare `github.com` from a file.
- Prose written like code: `internal/external` or `lib/binary` reads as a directory, and `Claude/ Codex` as a directory `Claude/`. A1 and A2 do not cover them.
- Files without an extension (`Makefile`, `docker/Dockerfile`, `.gitignore`).
- Directories without an extension outside Q2's list.
- Changing which band a code name without a file gets, or the skill's wording.
- URL rules, sentence splitting, `fileTokenRE`, task grounding and the ranked search.

## Deferred

- `identifier-band`: the skill calls a request `simple` when it names a file, but a code name alone also scores `simple`, and the exact lookups then do not run for it unless another point applies.

## Tasks

- [ ] 1.1 Add `prose_band_test.go` with `TestProseIsNotCode` (S1), `TestCodeNamesStillCount` (S2, S3, S4), `TestProseRequestPlan` (S5) and `TestDottedNamesAndHits` (S7), see all four fail, then apply D1, D3 and D4 in `propose_score.go`, make D6's edits under `testdata/fixtures/` and `examples/tic-tac-toe/`, and add a `### Fixed` line under Unreleased in `CHANGELOG.md`. verify: `go test . -run 'TestProseIsNotCode|TestCodeNamesStillCount|TestProseRequestPlan|TestDottedNamesAndHits' -count=1` fails before the `propose_score.go` edit and passes after. covers S1,S2,S3,S4,S5,S7

## Validate

- [ ] V1.1 `go test ./... -count=1 && CGO_ENABLED=0 go test ./... -count=1 && go vet ./...` covers S6

## Constitution

- C1 Rule 1 → this change is planned here with `qrtx change new`, `propose-context` and `finish-propose` before any code (this pass writes only under `sdd/changes/band-reads-prose/`), then applied by task 1.1 and V1.1 and archived separately.

## Review

- R1 Q1,S1,S5,A1,A4,D5 Read literally, `GitHub/Jira` and `e.g.` with its dot counted as code → Q1: a word with `/` counts only through Q2, and trailing dots are trimmed first.
- R2 S2,Q1,D1,A3 `.sdd.yaml` met no rule as written → Q1 takes off leading dots; Observed names it as the one new lookup token.
- R3 A3,Q2,K3 Some named files stopped counting → Q2 counts a slash path with an extension; A3 lists the shapes; files without one are in Non-goals and K3.
- R4 D4,Q3 A code hit such as `docker/Dockerfile` would lose its domain → D4 keeps today's rule for hits, S7.
- R5 Q2,A1,S1 A lone `/` counted as a directory → Q2 needs a letter or digit, S1 adds the spaced slash; `word/ word` is in Non-goals.
- R6 Q2,A1 The source-directory list read as a string prefix → Q2 says first segment equal to; `internal/external` is in Non-goals.
- R7 S4,S2 `TestCodeNamesStillCount` also fails before the edit → task 1.1 and Observed name all four tests.
- R8 D4,Q2,Q3 A trailing dot reached the symbol lookup → D1 trims it in `codeTokens`, S7.
- R9 A2,Q4,S5 Ranked search still reads the whole request → A2 names the lookups it covers.
- R10 K2 The grounding rule was overstated → K2 refers to the existing rules.
- R11 change.go:18 → not a conflict because it is the folder-name constant and no path or format changes.
- R12 cli/cli.go:213 → not a conflict because it only prints the created folder.
- R13 cli/tracker.go:278 → not a conflict because it only prints the created folder.
- R14 cmd/qrtx/main.go:1 → not a conflict because it is a package comment.
- R15 doc.go:2 → not a conflict because it documents the unchanged layout.
- R16 living.go:13 → not a conflict because it is a comment on archive behaviour.
- R17 scripts/telemetrybench/smoke.go:188 → not a conflict because it creates the folder and runs only `change status`.
- R18 sync_watch.go:121 → not a conflict because it watches change files by path.
