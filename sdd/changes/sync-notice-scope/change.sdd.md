```change
name: sync-notice-scope
status: planning
packages: []
```

## Why

`qrtx sync` notices reach sessions in the same git repository and no other. A user saw task ticks arrive from another worktree and asked how to keep that scope from regressing. Existing tests cover it only partly: nothing checks that a second qrtx repository stays silent, or what a notice may contain. This change adds tests that pin today's behaviour.

## User request

"How may we validate, write tests to prevent regression in that case?" The case: notices are shared across the worktrees of one repository, not across repositories.

## Acceptance

- Tests fail if notices stop reaching other worktrees or qrtx subproject folders of the same repository.
- Tests fail if, with `QRTX_REPO` unset, a session in an unrelated repository receives a notice.
- Tests fail if task lines, other plan sections or issue bodies appear in a notice, apart from what an issue title carries (D1).
- Tests fail if moving the hook cwd, `QRTX_REPO` routing or hiding of own events changes.
- No product code changes.

## Requirements

- Q1 Every notice kind SHALL reach other sessions in any worktree or qrtx project folder of the same git repository, except a task tick in a worktree where the receiver is the only live session.
- Q2 With `QRTX_REPO` unset, a session in an unrelated repository SHALL receive none of those notices.
- Q3 Notices SHALL NOT carry task lines, plan sections or issue bodies, apart from what an issue title carries; titles with status stay.
- Q4 The inbox cursor SHALL be kept per repository and session when the hook cwd moves.
- Q5 With `QRTX_REPO` naming a project and a hook cwd in another project, sync SHALL use the `QRTX_REPO` project.
- Q6 A session SHALL NOT receive its own claim, release, expiry or end events.

## Scenarios

- S1 (Q1) WHEN a claim, release, expiry, session end, task tick and remote change happen in one repository THEN live receivers in main, a worktree, a subproject and the worktree's subproject, none in the ticked worktree, list the same six kinds in order.
- S2 (Q1) WHEN a real daemon and hooks run and a task is ticked and claimed in a worktree with no receiver THEN receivers in main and the subproject see both.
- S3 (Q2) WHEN those events happen THEN receivers in a second repository, a separate clone and a nested repository get only their own peer's events.
- S4 (Q2) WHEN two repositories run their own daemons THEN the second one's receiver sees its peer's tick and nothing from the first.
- S5 (Q3) WHEN a task line, `## Why` and an issue body carry marker words, none of them in an issue title or Deferred bullet, THEN no marker appears in summaries, event JSON, `events.jsonl` or `state.json`, and a remote change reads `title [status]`.
- S6 (Q4) WHEN a session's hook cwd moves between worktrees of one repository THEN each claim and release is shown once (ticks excluded, see Findings).
- S7 (Q4) WHEN a session first visits another repository with no lapsed lease THEN it gets no history; returning to the first one gives only that repository's backlog.
- S8 (Q5) WHEN `QRTX_REPO` is B and the hook cwd is project A THEN the session joins B, hears B only, and A gets no state.
- S9 (Q6) WHEN a session claims, releases, lets a claim expire and ends through the exported `QRTX_SESSION` THEN its inbox never lists those events and another session's does.

## Decisions

- D1 Issue titles stay in `remote_change` notices, including titles `tracker from-deferred` built from a Deferred bullet. Rejected: dropping titles because the user chose to keep them.
- D2 Subproject folders of one repository share notices. Rejected: isolating them because `docs/sync.md` promises sharing.
- D3 `QRTX_REPO` keeps winning over the hook cwd (`global-session-hooks` D3). Rejected: isolating by cwd because it is a behaviour change.
- D4 Unit tests carry the full event matrix; e2e stays at two thin scenarios. Rejected: all kinds end to end because lease expiry there adds flakiness and repeats unit coverage.
- D5 New test files only. Rejected: editing existing harness files because new helpers can live beside the tests.

## Risks

- Daemon timing flakes → wait on state files and logged events, no negative sleeps; run e2e 20 times.
- A busy lock looks like "no notices" → every negative assertion has a positive control and checks empty stderr.
- A test that cannot fail → break the code once per test in a throwaway worktree and record the failure.

Deploy: n/a (tests only).

Rollback: n/a (nothing persists).

## Observed

- `tracker_state.go:15` puts sync state in `<git common dir>/sdd`, or `<root>/.sdd` outside git.
- `sync.go:607` `InboxLimit` filters only the caller's own session and own-worktree ticks; `sync.go:458` starts a new cursor at the log's end.
- `sync.go:692` `Summary` prints `Detail` for remote changes; `sync_watch.go:231` sets it to title plus status category.
- `cli/sync.go` keeps `$QRTX_REPO` as root and re-resolves from the hook cwd only when it is empty; `hookSilent` needs both to be projects.
- `cli/hooks_global_test.go` `TestSyncHookOutsideProject` already covers non-project folders; not repeated.
- `sync_test.go:398` `TestSyncClaimAcrossWorktrees` checks only the claim conflict; `e2e/scenarios_test.go` covers task ticks across worktrees.
- `sync_test.go:271` `TestSyncInboxOwnTicks` covers hiding own ticks; `docs/sync.md` documents the sole-worktree rule.
- A folder under a bare `go.mod` is not a project, so its hooks stay silent (`verify.go:164`).
- `sync_test.go:356` `TestPoll` expects the title in `Detail`.
- Apply, 2026-11-29, on `af9c0ee`: the new tests passed 20 runs each; `go test ./...`, `go test -race ./...`, the e2e suite, gofmt and vet (including `GOOS=windows go vet`) passed on macOS. Windows runs only in CI.
- Mutation checks in a throwaway worktree, each making its test fail: `--git-dir` (S1, S2); state dir per root (S1, S2); one shared state dir (S3, S4); outermost `.git` (S3 nested); issue body in `Detail` and task text as id (S5); cursor per worktree, hook cwd ignored (S6); cursor starting at 0 from inbox or heartbeat (S7); hook cwd beating `QRTX_REPO` (S8); own events shown, one each for release, end and expiry (S9). The e2e failures for the first three stopped at a wait or pid check, so S2 and S4 assertions were also broken directly: dropping other worktrees (S2) and leaking a sibling repository's log (S4).
- V1.4 partly done: hook commands fed by hand to the installed `qrtx` (build `fb1cb6a`) in scratch repositories showed each worktree the other's tick and the second repository nothing. Not run with two real Claude Code sessions.

## Assumptions

- Plan approval covers both phases.

## Non-goals

- Fixing anything under Findings.
- Claim keys are free text and are printed as typed; not restricted here.

## Findings

Found by reading code, not reproduced, not pinned:

- After a session moves worktrees, its unread ticks from the old one may be shown to it, and others' in the new one hidden.
- `remote_change` has no session, so a session hears about its own tracker writes.
- Moving to another repository sends no `session_end` to the old one.
- `inbox --json` also carries absolute paths, branches and session ids.

## Tasks

### Phase 1: repository boundary and content — accepted

Tasks: `phases/01-boundary.md`.

### Phase 2: edge cases — accepted

Tasks: `phases/02-edges.md`.

## Validate

- [x] V1.1 `go test . ./cli -run Scope -count=20` covers S1,S3,S5,S6,S7,S8,S9
- [x] V1.2 `go test -tags e2e ./e2e/ -run '^TestScope' -count=20` covers S2,S4
- [x] V1.3 `go test ./... -count=1`, `go test -race ./...`, `go test -tags e2e ./e2e/ -count=1`, gofmt and vet (incl. `GOOS=windows`) pass
- [ ] V1.4 manual: two hooked sessions in different worktrees see each other's tick; a session in a second repository sees nothing covers S2,S4

## Constitution

- C1 Rule 1 → this plan passes `finish-propose` before any test code.

## Review

- R1 Q1,S1 sole-worktree ticks are hidden → exception in Q1; S1 and S2 keep receivers live and out of the ticked worktree
- R2 Q1,A1 a bare `go.mod` folder is silent → Q1 and A1 narrowed to qrtx project folders; recorded in Observed
- R3 S6 ticks can be hidden or shown after a move → S6 limited to claims and releases
- R4 A3,Q3,D1 titles may carry Deferred text → exception written into A3, Q3, S5
- R5 Q2,A2,Q5 `QRTX_REPO` routes across repositories → Q2 and A2 apply when it is unset
- R6 S7 a lapsed lease adds an expiry on first visit → S7 requires none
- R7 Q6,S9 only claims exercised → S9 covers all four own kinds; tick hiding stays in the existing test
- R8 K4 no CHANGELOG edit in this change → risk removed
