```change
name: fix-git-calls-daemon-test
status: complete
packages: []
issues: ["kaneo:qw5z5h50v2smxfw0n64e9u37"]
```

## Why

`TestGitCallsDaemon` fails on every run, so CI is red for every pull request. It counts daemon ticks by the `git worktree list` calls they make, and since PR 287 an idle repository makes only one. The fix is in the test: it changes a file the daemon's list is built from, so the ticks show up again.

## User request

{: id="user-request"}
Fix `TestGitCallsDaemon` in `src/core/cli/git_calls_test.go`, which fails with `timed out waiting for five ticks`; the check is `go test ./src/core/cli/ -run '^TestGitCalls' -count=1`.

## Acceptance

- `go test ./src/core/cli/ -run '^TestGitCalls' -count=1` passes.
- The test still fails when the daemon asks where its repository is on every tick.

## Requirements

- Q1 The test SHALL observe five daemon ticks in a repository where nothing else changes, and keep its limits on repository lookups.

## Scenarios

- S1 (Q1) WHEN `TestGitCallsDaemon` runs THEN it sees five `worktree list` calls, at most two combined lookups and no single lookup, and passes.

## Decisions

- D1 While waiting, the test sets the modification time of `.git/HEAD` to now, so `worktreeFingerprint` changes and the next tick lists again. Rejected: waiting for one `worktree list` and then sleeping, because it cannot tell how many ticks ran; a tick counter in the daemon, because it adds production code for a test.

## Risks

- A change to `.git/HEAD` could also make the daemon ask where its repository is again, hiding what the test guards → `gitEntries` reads only the `.git` and `HEAD` entries of the root and its parents, not `.git/HEAD`, so the limit of two still holds.

PRs: one for the change

Deploy: n/a (test code only)

Rollback: n/a (test code only)

## Observed

- `go test ./src/core/cli/ -run '^TestGitCalls' -count=1 -v`: `TestGitCallsCommands` passes, `TestGitCallsDaemon` fails at `src/core/cli/git_calls_test.go:134` with `timed out waiting for five ticks`, exit 1. The same test fails on a copy of `a760242`.
- The CI runs of PR 287 (52309454937, 52308809803) and of PR 288 (52321872432) fail on this test only.
- `src/core/worktree_cache.go` `worktreesOfCached` runs `git worktree list` only when `worktreeFingerprint` changes; the fingerprint holds the modification time and size of `HEAD` in the common dir. `src/core/sync_watch.go:148` calls it on every tick.
- `src/core/git_places.go` `gitEntries` stats `.git` and `HEAD` in the root and each parent, so `.git/HEAD` is not among them.

## Assumptions

- None beyond Observed.

## Non-goals

- No change to the daemon or its worktree cache.

## Deferred

- None. The `ci` run for a push to `main` skips the test jobs on purpose (`.github/workflows/ci.yml`), because the pull request already ran them.

## Tasks

- [x] 1.1 `src/core/cli/git_calls_test.go`: in the wait for five ticks, set the modification time of `.git/HEAD` to now before counting. covers S1. verify: `go test ./src/core/cli/ -run '^TestGitCalls' -count=1`

## Validate

- [x] V1.1 `go test ./src/core/cli/ -run '^TestGitCalls' -count=1` covers S1

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is finished before the test is edited.
- C2 Rule 2: plan, code and archive in one PR → one branch from `main`.
- C3 Rule 3: Validate lines are targeted → V1.1 uses a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool → the edit uses Edit, and the test runs on its own.
- C7 Rule 7: One go-ahead per change between plan and PR → asked once, naming push and PR.
- C9 Rule 9: Sync the base before the PR → `qrtx change sync-base` runs after the archive commit.

## Review

- R1 D1 Q1 touching `.git/HEAD` is a change on disk → not a conflict because it changes no content, ref or branch.
- R2 K1 S1 `watchRoot` calls `gitToplevel` on each tick → not a conflict because `gitToplevel` (`src/core/sync.go:463`) answers from `lookupGitPlaces`, which is memoised.
- R3 Rule 5 has no C line → not a conflict because the targeted run takes under a minute when it passes.
