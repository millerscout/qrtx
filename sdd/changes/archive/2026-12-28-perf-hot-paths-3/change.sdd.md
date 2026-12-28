```change
name: perf-hot-paths-3
status: complete
packages: []
issues: ["kaneo:gqu3gb66was5f9gvvkmm6i12"]
```

## Why

`perf-hot-paths-2` left the git-call lead alone because a plain cache of `git worktree list` would serve stale worktree fields. The user said even a small gain is worth having, so this change caches the list safely: it asks git again whenever a file git builds the list from has changed.

## User request

{: id="user-request"}
"even a small fraction of gain, is a good thing. btw", after the git-call lead (`kaneo:gqu3gb66was5f9gvvkmm6i12`) was closed with no code change. Same branch and PR (287).

## Acceptance

- The sync daemon's per-tick worktree scan runs `git worktree list` only when the worktree layout, a worktree's branch, its location or its lock changed, and otherwise reuses the last list.
- The paths and branches the scan reports are the same as with a git call every tick.

## Requirements

- Q1 `worktreesOfCached` SHALL ask git for the list only when its fingerprint (main HEAD, the worktrees folder, and each linked worktree's HEAD, gitdir and lock) changed.
- Q2 `worktreesOfCached` SHALL fall back to asking git every time when the fingerprint cannot be read.
- Q3 Other callers of the worktree list SHALL keep asking git, since `Head` can lag in the cached list.

## Scenarios

- S1 (Q1) WHEN `worktreesOfCached` runs three times with nothing changed THEN git is asked once.
- S2 (Q1) WHEN a linked worktree is added, its branch is switched, or it is removed THEN the next call asks git and returns the new list (path set and branch).
- S3 (Q2) WHEN the git common dir cannot be found or its `HEAD` is unreadable THEN the call returns what `worktreesOf` returns, asking git.
- S4 (Q3) WHEN `change_cleanup`, `orca_start`, `orca_advance`, `tracker_autoland` or `tracker_migrate` list worktrees THEN they call `listWorktrees` or `worktreesOf` as before.

## Decisions

- D1 Fingerprint the files git builds the list from (main `HEAD`, `worktrees/` mtime, each `worktrees/<n>/{HEAD,gitdir,locked}`). Rejected: a fixed time to live, because a worktree added inside the window would be missed by the daemon; and `git worktree list` every tick, which costs about 15 ms per 5 s tick here.
- D2 Use the cache only in `watchRoot`, which reads `Path` and `Branch`. Rejected: replacing `worktreesOf` everywhere, because `Head` can lag a commit made after the last change to those files.

## Risks

- A change that rewrites a fingerprinted file within one mtime tick and keeps its size would be missed → the fingerprint holds mtime in nanoseconds and size, and the daemon asks again at the next real change; the effect is one tick of lag at worst.
- A bare repository or a repository with an unusual layout → `lookupGitPlaces` returns what git printed, and an unreadable `HEAD` makes the call fall back to git.

PRs: one for the change

Deploy: n/a (in-memory only)

Rollback: n/a (a plain revert)

## Observed

- `src/core/sync_watch.go:138,147` calls `worktreesOf(root)` at each daemon tick (`defaultSyncTick` 5 s in `sync.go:376`); `watchRoot` reads `wt.Path` and, through the emitted event, `wt.Branch` (`sync_watch.go:160,203`).
- `git worktree list` took about 15 ms a call in this repo (ten calls in 0.155 s).
- `src/core/git_places.go` `lookupGitPlaces` already finds the common dir and remembers it for 30 s.

## Assumptions

- The first change's go-ahead and the "small gain is good" message cover this follow-up on PR 287.

## Non-goals

- Caching the other `git` calls (they run once per command).

## Deferred

(none)

## Tasks

### Phase worktree cache
{: id="phase-01" status="accepted" file="phases/01-worktree-cache.md"}

## Validate

- [ ] V1.1 `go test ./src/core/ -run 'TestWorktreesOfCached' -count=1` covers S1,S2,S3
- [ ] V1.2 `go test ./src/core/ -run 'TestWatch|TestSyncScope' -count=1 -short` covers S4

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/perf-hot-paths-3/`.
- C2 Rule 2: plan, code and archive in one PR → archived on the branch of PR 287.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 use `-run` filters.
- C4 Rule 4: edit with the Edit tool → every task edits with the Edit tool and runs its check separately.
- C5 Rule 7: One go-ahead per change between plan and PR → the user's earlier go-ahead covers this follow-up on PR 287.

## Review

- R1 D2 vs `sync_watch.go:203` emits `wt.Branch` from the cached list → a branch switch rewrites the worktree's `HEAD`, which is in the fingerprint, so S2 covers it; not a conflict.
- R2 Q3 vs `sync_watch.go:36` `listWorktrees` is also read by `worktreesOf` in `tracker_lifecycle.go:165` and `tracker_migrate.go:607` → those keep `worktreesOf` and ask git, as S4 says.

- R3 D1 vs `sdd/changes`, named in the plan only as this change's own folder and read by `scripts/rotationbench`, `scripts/telemetrybench`, `src/core/change.go` and `src/core/cli/*` → not a conflict because the change reads and writes no `sdd/changes` data; `watchRoot` still reads task files the same way and only its worktree list is cached.

## Gaps

- G1 Tasks changelog fragment → applied: task 1.3 adds a line.
- G2 Scenarios a repo with no linked worktrees (no `worktrees/` folder) → none: the fingerprint records the folder as absent, and S1 runs with exactly that layout.
