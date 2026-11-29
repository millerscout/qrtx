```change
name: url-not-a-path
status: complete
packages: []
```

## Why

A request that links to a web page is read as if it named a file. `propose-context` then scores it `simple` although it names no file, prints a `domain:` made from the host and owner, and skips the code lookup; a failing-check plan gets a validate command for a directory that does not exist. The chosen approach is to remove URLs from the text before it is split into code tokens, so every rule that asks "does this name code?" sees the request without them. Alternatives are in Decisions.

## User request

While planning another change, a request holding `https://github.com/Madhan230205/token-reducer` made `qrtx change propose-context` print `score: simple`, `domain: /github.com/Madhan230205` and `code_hits: (none)`: the URL was read as a file path. The user wants a URL to stop counting as a path for the band, the domain, the first request path and the code lookup, while real repository paths keep counting, as they do today in `propose_score.go`. The tests must fail before the fix and pass after it.

## Acceptance

- A link adds nothing to the score: a request holding one scores as the same request without it does, with no domain and no code hit made from the link. For `plan this on qrtx <link>` that is `score: context`.
- A link never becomes the first request path, the directory of the regression validate command, the domain, or text sent to a code lookup, whether it sits in the request or in Observed.
- A real repository path next to a link gives the same band, domain, first path and code lookup tokens as the same request with the link removed. A request with no link behaves as before.
- The new tests fail on `6ef8a8a` and pass with the fix, and the existing tests pass unedited.

## Requirements

- Q1 `proposeBand`, `proposeDomain`, `FirstRequestPath` and `RegressionValidateCommand` SHALL take no path and no identifier from a URL, in the request or in Observed.
- Q2 `collectCodeHits` and `GraphHitCount` SHALL send no URL, and no piece of one, to a code lookup.
- Q3 A repository path outside a URL SHALL keep counting as it does today, including a scheme-less module path and a path separated from a URL by one of D2's boundaries.
- Q4 A request that names only a URL SHALL follow the existing rules for a request that names no file: band, open question and the `finish-propose` phase check.
- Q5 Task grounding in `propose_phases.go` and the acceptance bullet count SHALL not change.

## Scenarios

- S1 (Q1,Q4) WHEN `propose-context` runs on a change whose request is `plan this on qrtx https://github.com/Madhan230205/token-reducer`, with no overlap and no acceptance written THEN it prints `score: context`, `domain: (none)` and `code_hits: (none)`.
- S2 (Q1) WHEN the request, or Observed, holds only an `https://`, `HTTP://` or `file://` URL THEN `FirstRequestPath` of that request is empty and the regression validate command is `go test ./... -count=1`.
- S3 (Q1) WHEN Observed holds a URL followed by `internal/sdd/x.go` THEN the domain is `internal/sdd`; WHEN Observed holds only a URL and a code hit is `internal/codegraph/db.go` THEN the domain is `internal/codegraph`.
- S4 (Q2) WHEN a request names only a URL THEN the symbol, related and embedding lookups and `GraphHitCount` make no call; WHEN it also names a real path THEN `collectCodeHits` with band `context` sends the related lookup exactly that path, and the `GraphHitCount` query holds that path and neither the URL's host nor its path.
- S5 (Q3) WHEN a real path sits beside a URL (plain prose, a markdown link `[url](path)`, `[[url]](path)`, `[see url/[id]](path)`, two backtick spans, or after `http://[::1]:8080/a_b`) THEN the band is `simple` and the first path, domain and query tokens are the real path only.
- S6 (Q3) WHEN a request holds no URL, including `see github.com/millerscout/qrtx/cli` THEN results are as before: that request's domain is `github.com/millerscout/qrtx`, and `TestProposeScore`, `TestProposeDomain`, `TestProposeHits`, `TestPlanBench`, `TestRegressionValidateCommand` and `TestGraphHitCount` pass unedited.
- S7 (Q4) WHEN a change whose request names only a URL, with no `### Phase` in Tasks, reaches the phase check of `finish-propose` THEN it fails with `context plan is not ready`, and the roadmap for that request carries a `needs user:` question.
- S8 (Q5) WHEN a task cites the backticked URL `https://a.dev/x/y` THEN grounding rejects it if the plan text holds only `https://b.dev/z`, and accepts it if the plan text holds that URL, as before.

## Decisions

- D1 Add `withoutURLs` and `codeTokens` (`requestTokens` of the text without URLs) in `propose_score.go`; `hasPath`, `hasIdentifier`, `FirstRequestPath`, `firstPath` and `queryTokens` read `codeTokens`, and `GraphHitCount` queries with `withoutURLs(request)`. Rejected: making `isPathToken` return false for a URL because `tokenRE` drops the scheme at the colon, and the remaining `//github.com/Madhan230205/token-reducer` then passes `identToken` on its capital `M` (the band stays `simple`) and still reaches the symbol lookup.
- D2 A URL is `scheme://` and what follows up to whitespace, `<`, `>`, a double quote, a backtick or a markdown `](`: `` [A-Za-z][A-Za-z0-9+.-]*://(?:[^\s\p{Z}<>"`\]]|\]+[^\s\p{Z}<>"`(\]])* ``. Rejected: `scheme://\S+` because it swallows the path of `[url](path)`; stopping at any `]` because an IPv6 host then leaves `8080/a_b` behind as a path; ending only at a single `](` because `[[url]](path)` then loses the path.
- D3 `requestTokens` stays as it is. Rejected: stripping URLs there because `contentWords` also reads it, which would move the grounded acceptance count and the roadmap word matching.
- D4 `isPathToken` and the grounding in `propose_phases.go` stay as they are: they read whole words of a task's backtick span, with their own rule for whether the plan's text supports a URL. That rule is loose for a one-segment URL (see Observed) and is left to `url-grounding`. Rejected: changing it here because it decides which tasks `finish-propose` accepts, which this request does not ask to change.
- D5 A URL-only request gets no special band. Rejected: keeping it `simple` because a URL is neither a file nor an identifier.
- D6 A `file://` URL is a URL like any other. Rejected: reading a path out of it because it is usually an absolute local path, which gives a wrong domain and validate command.

## Risks

- A path joined to a URL without one of D2's boundaries (`https://a.dev,internal/x.go`) is removed with it → the request scores as if both were absent (it may still be `simple` through an identifier), and with no other path the roadmap asks a question; named in Non-goals.
- A change already planned with a URL and no other file or identifier moves from `simple` to `context` or `goldfish`, so its `finish-propose` starts requiring phases → intended (Q4). The uncommitted `ranked-code-hits` plan (another worktree) is not one: it stays `simple` through capitalised words, and only its domain changes.
- `ranked-code-hits` (another worktree) plans to rank code in `propose_score.go`, for `simple` requests too → its plan already says to rebase on `url-not-a-path` before its phase 2; any new lookup there must read `withoutURLs(request)` or `queryTokens` to keep Q2. This change does not edit that plan.
- Aurora (`github.com/millerscout/qrtx v0.5.0`) calls `ProposeBand`, `FirstRequestPath`, `GraphHitCount`, `RegressionValidateCommand` and `WriteRoadmap` → signatures stay; only URL inputs change result, and Aurora sees it when it bumps its qrtx version.

Deploy: merge, then ship in the next qrtx release; CLI users reinstall and Aurora runs `go get` when it wants the fix. Old binaries keep the old scoring and read the same files.

Rollback: n/a (nothing persists; revert the commit).

## Observed

- Reproduced 2026-11-29 with a clean build of `6ef8a8a` (`go build ./cmd/qrtx`, `vcs.modified=false`) in an empty scratch project whose User request is `Read https://github.com/Madhan230205/token-reducer and say what we can borrow`: `qrtx change propose-context --change url-repro` exit 0, `score: simple`, `domain: /github.com/Madhan230205`, `code_hits: (none)`. The installed `qrtx` (same revision, `vcs.modified=true`) printed the same.
- In this worktree, `qrtx change propose-context --change url-not-a-path` (installed binary, request written, nothing else) also printed `domain: /github.com/Madhan230205` and `code_hits: (none)`; its `score: simple` is right here, since the request also names `propose_score.go`.
- A throwaway test on a scratch copy of `6ef8a8a`, request `plan this on qrtx <that URL>`: tokens end `"https"`, `"//github.com/Madhan230205/token-reducer"`; band `simple`; `FirstRequestPath` `//github.com/Madhan230205/token-reducer`; `RegressionValidateCommand` `go test ./github.com/Madhan230205/ -count=1`; the related lookup received the whole request and then the URL token; `PlanRoadmap` asked no question. With only a URL in Observed the domain was `/github.com/a`.
- `propose_score.go`: `tokenRE` is `[A-Za-z0-9_./-]+`; `isPathToken` (l.240) takes any token with `/`. Its callers there: `FirstRequestPath` (l.146), `identToken` (l.260), `hasPath` (l.281), `queryCodeToken` (l.307), `firstPath` (l.335), `collectCodeHits` (l.396, skips the symbol lookup for paths).
- `hasPath` callers: `proposeBand`, `GraphHitCount` (which passes the raw request to `queryRelatedHits`) and `PlanRoadmap` (`roadmap.go:68`, no path means an open question).
- `firstPath` caller: `proposeDomain`, on the request, then Observed, then hit paths. `collectCodeHits` returns nil for `simple` and otherwise queries `queryTokens(request)`.
- `FirstRequestPath` callers: `RegressionValidateCommand` (`propose_failure.go:40`, request then Observed), used by `WriteRoadmap` (`roadmap.go:225`). Outside this repository, Aurora `internal/ide` calls `FirstRequestPath` (`propose_short.go`, `propose_floor.go`, `propose_scaffold.go`), `RegressionValidateCommand` (`propose_short.go:30`) and `WriteRoadmap` (`sdd_tool.go:407`).
- `ProposeBand`/`proposeBand` also decides `finish.go:61` `proposePhasesReady`: only `context` and `goldfish` need phases.
- `propose_phases.go` l.167, l.187 and l.362 call `isPathToken` on words from `spanWords` (`strings.Fields`), not on `tokenRE` tokens; `pathGrounded` requires the word in the corpus or a mentioned directory.
- `propose_score_test.go`: `TestMain` stubs `querySymbolHits` and `queryEmbeddingHits` to return nothing, so the S4 tests replace all three lookups. `CHANGELOG.md` already has `### Fixed` under `## Unreleased`.
- `contentWords` calls `requestTokens` and feeds `groundedAcceptanceBullets` and the roadmap word matching.
- Not already done: nothing in `propose_score.go` looks for a scheme. `tracker_lifecycle.go:33` splits on `://` for tracker URLs only.
- Seen outside this change: `fileTokenRE` (`roadmap.go:576`) reads `github.com` in the URL as a file; `firstSentence` cuts at the dot in `github.com`, and `SiblingRequestSlug` then matched `plan this https://github.com/a/one` with `plan this https://github.com/z/two`; `identToken` counts a capitalised word after the first as an identifier.
- With the draft binary this plan's own request prints `domain: /github.com`, not a URL leak: it quotes the old output `/github.com/Madhan230205`, which has no scheme and so still counts as a path (M1).
- Grounding today (`propose_phases.go` `dirMentioned`): the parent of a one-segment URL is `https:/`, so a plan text holding any `https://` URL grounds `https://evil.example`, while `https://evil.example/x/y` is rejected.
- A copy of the uncommitted `ranked-code-hits` plan, run with the draft binary on 2026-11-29: `score: simple` before and after; `domain:` goes from `/github.com/Madhan230205` to `(none)`.
- Draft check in a scratch copy (not in this worktree): with D1 and D2 applied, `TestURLIsNotAPath` and `TestPathBesideURL` failed on the old `propose_score.go`; with the new one `go test ./... -count=1`, its `CGO_ENABLED=0` run and `go vet ./...` passed. The six tests named in S6 passed on the old one.

## Assumptions

- "A URL" means text with a `scheme://`. A scheme-less `github.com/owner/repo` is also a Go import path and stays a path.

## Non-goals

- Scheme-less web addresses and scp-style remotes (`git@host:owner/repo.git`) stay as today.
- A path joined to a URL without one of D2's boundaries is not recovered.
- Fetching or reading what a URL points to.
- URL handling in `fileTokenRE`, sentence splitting, the failure-word match, and task grounding.
- Which plain words count as identifiers: a request can still score `simple` through a capitalised word.
- New `testdata` bench rows: `TestPlanBench` pins its row counts, and unit tests cover this.

## Deferred

- `url-sentence-split`: `firstSentence` (`roadmap.go`) cuts a URL at its first dot. The open question and acceptance bullet are truncated, and two requests with the same words before different URLs on one host count as overlapping, which adds a band point (a URL-only request can read `goldfish`).
- `band-reads-prose` (already deferred by `ranked-code-hits`): a capitalised word after the first counts as an identifier, so ordinary prose scores `simple`.
- `url-grounding`: task grounding accepts an invented one-segment URL when the plan text holds any URL with the same scheme.
- `url-not-a-file-token`: `fileTokenRE` takes `github.com` as a named file, so `WritePhaseTasks` can add a `drawn in github.com` task from an answer that holds a URL.

## Tasks

- [x] 1.1 In `propose_score_test.go` add `TestURLIsNotAPath` (URL-only cases: S1 through `ProposeContext` on a temp repo, S2, S3 hit case, S4, S7) and `TestPathBesideURL` (S3 Observed case, S4 mixed, S5, the S6 import path, S8), see both fail, then apply D1 and D2 in `propose_score.go` and add a `### Fixed` line under Unreleased in `CHANGELOG.md`. verify: `go test . -run 'TestURLIsNotAPath|TestPathBesideURL' -count=1` fails before the `propose_score.go` edit and passes after. covers S1,S2,S3,S4,S5,S7,S8

## Validate

- [x] V1.1 `go build ./... && go vet ./... && go test ./... -count=1 && CGO_ENABLED=0 go test ./... -count=1` covers S6

## Constitution

- C1 Rule 1 → this change is planned here with `qrtx change new`, `propose-context` and `finish-propose` before any code (this pass edits only `sdd/changes/url-not-a-path/`), then applied by task 1.1 and V1.1 and archived separately.

## Review

- R1 A3,A2,S5 "Same as before" cannot hold beside a link, because the old result there came from the link → A3 now compares with the request without the link.
- R2 S4,Q2,S5 The old mixed-case check passed on a URL piece without `://`, and a `simple` request makes no related query through `propose-context` → S4 and the test now require the exact path from `collectCodeHits` with band `context`, and no host or URL path in the `GraphHitCount` query.
- R3 D2,Q3,A3 The first regex lost the path in `[[url]](path)` and `[see url/[id]](path)` → D2's second branch takes `\]+`, S5 holds both shapes, and the draft tests passed with it.
- R4 A1,K1,K2,D5 A capitalised word after the first still counts as an identifier, so a URL request can stay `simple`, as `ranked-code-hits` does → A1, K1, K2 and D5 rewritten; S1 keeps the exact `context` case; `band-reads-prose` is in Non-goals and Deferred.
- R5 K1,D2,Q3 A path is also recovered after `"`, a backtick, `<` or `>`, not only whitespace or `](` → K1, Q3 and Non-goals refer to D2's boundaries.
- R6 S8,D4 Grounding already accepts an invented one-segment URL beside any same-scheme URL → S8 tests a two-segment URL on another host, D4 and Observed state the looseness, Non-goals keeps grounding out and `url-grounding` is in Deferred.
- R7 K4 Aurora also calls `RegressionValidateCommand` and `WriteRoadmap` → K4 and Observed name them.
- R8 change.go:18,C1 → not a conflict because the constant is the folder C1 plans in and nothing changes it; the CHANGELOG line is part of task 1.1.
- R9 cli/cli.go:197 → not a conflict because it only prints a new change's path.
- R10 cli/tracker.go:222 → not a conflict because it only prints the created change's path.
- R11 cmd/qrtx/main.go:1 → not a conflict because it is a package comment.
- R12 doc.go:2 → not a conflict because it documents the manifest location, which is unchanged.
- R13 living.go:13 → not a conflict because it is a comment on archive behaviour, which is not edited.
- R14 propose_context.go:99 → not a conflict because it is the "change not found" error, which URL handling does not reach.
- R15 sync_watch.go:121 → not a conflict because the daemon watches this folder as any change's, and no path or format changes.
- R16 verify.go:113 → not a conflict because it is the comment on `RepoRoot`, which finds the project folder and reads no request text.
