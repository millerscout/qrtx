```change
name: perf-second-round
status: complete
packages: []
issues: ["kaneo:td6kqsnrvnupy7rwzbrqfbxh", "kaneo:c32aywxdilx1d9dxwfyia9bk", "kaneo:ofcnv2wbi54vtqssyn8wvrsm", "kaneo:z00q2i11vljtakhxz1w0z0tr", "kaneo:e3h5had4y9rkuo2oygz4vg18", "kaneo:thmeqlmr29rjg7qhblun29c4", "kaneo:ejd6tlphcxy14v790l4uu84y", "kaneo:qpf4c52o3wd9tdiwdf17bt8i"]
```

## Why

A profiling pass after PR 287 found eight speed-ups with measured costs: the review hints are computed twice and scan with ungated regexps, sync hooks start a second git process, the Kaneo plugin reads one request at a time, a docs run scans the Go packages twice and a cold index build prepares two inserts again for every row. This change does them, keeping every output as it is.

## User request

{: id="user-request"}
"ok do apply the improvements and add to kaneo the rest to be checked later", said about the performance findings filed in Kaneo after a measuring pass over qrtx.

## Acceptance

- `change score`, `change verify`, `change lint-active` and `change review-packet` print the same results as before and take clearly less time on this repository.
- Sync hooks report the same session branch as before without a second git process.
- Kaneo `tracker get` and `tracker list` return the same issues and errors as before, with the independent reads sent together where that is not slower against the real server.
- `docs gen` writes the same pages with one Go package scan when the call finder is the syntactic one.
- The findings not applied are in Kaneo for later.

## Requirements

- Q1 The review hints SHALL be the same as before for any plan and repository.
- Q2 Shared sources and hints SHALL live only for one command's read, so a later call sees files changed since.
- Q3 The branch of a session SHALL be the one `git rev-parse --abbrev-ref HEAD` gives, and empty when HEAD is detached or unborn.
- Q4 The Kaneo plugin SHALL return the same issues, and on failure the same error, as with sequential reads.
- Q5 A docs run SHALL write the same output as before.
- Q6 The stored index SHALL hold the same rows as before.

## Scenarios

- S1 (Q1) WHEN source lines hold a storage key, a dotted identifier or a quoted literal THEN the hints name the same files and values as before.
- S2 (Q2) WHEN a source file changes between two score calls THEN the second call's hints show the change.
- S3 (Q3) WHEN HEAD is on a branch, a linked worktree, a packed ref, detached, unborn, or a name that a tag also has THEN the session branch equals what git prints, or is empty where it was empty before.
- S4 (Q4) WHEN one of the concurrent reads fails THEN the error returned is the one the sequential order would have met first, and a missing task is still reported as not found.
- S5 (Q4) WHEN one concurrent read gets 403 while a sibling succeeds after it THEN the message still names that read's missing permission and the race detector reports nothing.
- S6 (Q5) WHEN `docs gen` runs with the syntactic finder and an active change with scenarios THEN the pages are unchanged.
- S7 (Q6) WHEN the index is built cold THEN `Symbols` and `Ranked` return the same hits as before.

## Decisions

- D1 Share sources, Go definitions, the reference index and the hints inside an explicit run scope, as `shareGoScan` does. The scope opens wherever hints are computed (`allReviewHints`, score, lint-active, the packet), and scopes nest, so `change verify` shares too. Rejected: threading a cache parameter through `ValidateChangeManifest`, because it changes a public signature and every caller; a time- or mtime-keyed memo, because it can serve stale hints.
- D2 Gate each regexp with a substring every match must hold. Rejected: a hand-written scanner, because it could differ from the regexp.
- D3 Read the branch from the git dir's `HEAD` and ask git whenever the answer is not certain (discovery env set, git names no work tree for the root, no `.git` found, `HEAD` is a symlink, no `refs/heads/<name>`, a reftable stub, or another ref of the same short name). Rejected: adding `--abbrev-ref HEAD` to the remembered git lookup, because it is remembered for 30 s and a branch switch would be missed, and it fails on an unborn HEAD.
- D4 Read the task first, then its labels, fields, columns and relations together; for a list page, read values, relations and tasks together. Keep this only if the timing against the real server is not worse. A 403's missing permissions are kept per method and path, so one read never reads or clears another's. Rejected: caching columns and relations on disk, because they would go stale.
- D5 Leave the gateway token helper as it is, tracked in `kaneo:hgoqp9cev0ph4y41m93z8hdu`. Rejected: caching the token in the keychain here, because keeping it in memory was a deliberate security choice the user has not reopened.

## Risks

- A cache outliving its command would show old hints → the scope drops it on close, S2 covers it.
- A wrong branch would attribute a claim or handoff to another change → D3 falls back to git when unsure, S3 compares with git.
- Concurrent reads could raise rate limiting or open extra connections → `do` already waits out a rate limit; D4 measures before keeping it.

PRs: one for the change

Deploy: n/a (no persisted format changes; the plugin and the core can be updated in any order)

Rollback: n/a (a plain revert)

## Observed

- `src/core/manifest_quality.go:67,69` compute the hints twice; `review.go:498-502` and `review.go:97` load the sources a second time; 579 ms per score, 291 ms per hint computation.
- `src/core/review_touch.go:521` runs each storage-key regexp on every line: 87.7 ms, 3.9 ms gated. `review_refs.go:64,67`: 108 ms, 59 ms gated.
- `src/core/sync.go` `ResolveSession` calls `gitToplevel` then `gitBranch` (`tracker_lifecycle.go:55`): 13.7 ms per extra process.
- `src/qrtx-tracker-kaneo/provider/model.go` `load` sends 5 requests in turn (636 ms), `ListIssuesPage` 3 (500-625 ms); `kaneo.go` `permissionTransport.RoundTrip` writes a shared `missing` slice.
- `src/core/docs_arch.go` `BuildArchViewWith` calls `scanGoPackages` directly, so `ScanGoPackages` scans again (98 ms each).
- After 3.1, real server, plugins built from a760242 and from this branch under the same `qrtx`, 10 alternated runs, two passes: `tracker get` median 1788 and 1838 ms before, 1618 and 1575 ms after; `tracker list` 1726 and 1691 ms before, 1734 and 1633 ms after; same output. The server rate-limits (429, about 60 s wait): 3 of 38 `get` runs before and 3 of 41 after waited, so D4 is kept.
- After phase 1, qrtx built from a760242 and from this branch, 9 alternated runs: `change score` 1250 ms before, 509 ms after; `change lint-active` 2115 ms before, 565 ms after; `change verify` 618 ms before, 503 ms after. `change review-packet` printed the same text for 20 archived plans and for this one.
- `src/core/storedindex.go:711,716` use `tx.Exec` per row: cold build 750-810 ms, 640 ms prepared.
- The names the tasks use: `storageKey` and `buildRefIndex` (scans above), `allReviewHints` (`review.go:499`), `sharedGoScan` (`docs_arch.go`), `ScoreChangeManifest` (`manifest_quality.go`), `strings.Contains` (the gate `review_refs.go` already uses), and the `### Changed` heading of `changelog.d/README.md`. Also `k.re.MatchString` (`review_touch.go`), `LintActiveChanges`, `buildReviewPacket`, `permissionTransport`, `ListIssuesPage`, `BuildArchViewWith`.

## Names the plan adds

`headBranch` is new, and `changelog.d/perf-second-round.md` is the changelog fragment this change adds.

## Assumptions

- The work uses `storageKey`, `buildRefIndex`, `allReviewHints`, `headBranch`, `sharedGoScan`, `strings.Contains`, `ScoreChangeManifest`, `LintActiveChanges`, `buildReviewPacket`, `permissionTransport`, `ListIssuesPage`, `BuildArchViewWith` and a `### Changed` entry in `changelog.d/perf-second-round.md`.
- "The improvements" are the filed speed-ups; the gateway one needs a security decision, so it stays in the backlog.
- The user's "do apply" accepts the phases; push and PR are asked for after apply.

## Non-goals

- No change to any hint, output format or tracker request content.

## Tasks

### Phase review hints
{: id="phase-01" status="accepted" file="phases/01-review-hints.md"}

### Phase sync branch
{: id="phase-02" status="accepted" file="phases/02-sync-branch.md"}

### Phase Kaneo reads
{: id="phase-03" status="accepted" file="phases/03-kaneo-reads.md"}

### Phase docs scan and index inserts
{: id="phase-04" status="accepted" file="phases/04-docs-index.md"}

## Validate

- [ ] V1.1 `go test ./src/core/ -run 'TestRefHints|TestUncitedCallers|TestReview|TestScore|TestTreeSitterDefs' -count=1` covers S1,S2
- [ ] V1.2 `go test ./src/core/ -run 'TestHeadBranch|TestGitPlaces|TestResolveSession' -count=1` covers S3
- [ ] V1.3 `go test -race ./src/qrtx-tracker-kaneo/... -count=1` covers S4,S5
- [ ] V1.4 `go test ./src/core/ -run 'TestDocsGen|TestScanGoPackages|TestStoredIndex' -count=1` covers S6,S7
- [x] V1.5 `manual:` `change review-packet` for an archived plan prints byte-identical text from the old and new binary, covers S1
- [x] V1.6 `manual:` `change score` and `change lint-active` timed with the old and new binary, figures under Observed

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is written and finished before any code.
- C2 Rule 2: plan, code and archive in one PR → one branch, `perf-second-round`; nothing is pushed before the archive.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.4 use `-run` filters or one package.
- C4 Rule 4: Agents edit with the Edit tool → edits use Edit or Write, and tests run as their own commands.
- C5 Rule 5: Long test runs go in the background → any run past a minute goes in the background.
- C6 Rule 6: Leave no empty or useless folders → measurement files stay in the scratchpad.
- C7 Rule 7: One go-ahead per change between plan and PR → push and PR are asked for once, after apply.
- C9 Rule 9: Sync the base before the PR → `qrtx change sync-base` runs after the archive commit.

## Review

- R1 D4 S5 a mutex alone lets a sibling read clear or replace the failing read's permissions → D4 keeps them per method and path; S5 and task 3.1 changed.
- R2 A1 D1 `change verify` would not open a scope → D1 and task 1.3 open it in `allReviewHints` too.
- R3 D3 a symlinked `HEAD` reads as detached → D3 asks git for it.
- R4 D3 git can refuse a repository whose `HEAD` reads fine → D3 reads `HEAD` only when git named a work tree for the root.
- R5 A3 D4 the acceptance required concurrency that D4 may drop → A3 and task 3.2 changed.
- R6 D1 `shareGoScan()` callers → not a conflict because D1 only copies its pattern.
- R7 D1 every caller of `ValidateChangeManifest()` → not a conflict because the words are in the rejected alternative and no signature changes.
- R8 D1 uncited callers of `ValidateChangeManifest()` → not a conflict because each call reads fresh state.

## Gaps

- G1 Tasks Q1 needs a proof that hints are unchanged, beyond the existing fixtures → applied: V1.5 compares `change review-packet` output before and after on this repository.
- G2 Tasks no task proves the speed-up → applied: V1.6 times score and lint-active before and after.
