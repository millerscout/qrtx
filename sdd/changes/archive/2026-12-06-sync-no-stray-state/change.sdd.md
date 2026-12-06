```change
name: sync-no-stray-state
status: complete
packages: []
```

## Why

After a worktree is removed, a folder with the old name keeps coming back beside the repository, holding only `.sdd/state.json`, `.sdd/sync.lock` and `.sdd/.gitignore`. The writer is the sync daemon (`qrtx sync serve`). One daemon serves a whole git repository, rooted at whichever worktree heartbeated first. When that worktree is removed, the daemon's next tick asks for the state directory of a root that no longer exists; `git rev-parse` fails there, so the code falls back to `<root>/.sdd`, and `os.MkdirAll` rebuilds the removed path with an empty state. The daemon reads that empty state, sees no live sessions and exits, leaving the folder behind. It also stops serving every other worktree that still has a live session. Approach: never create the state directory under a root that is not an existing directory, and keep a running daemon on the shared state directory it resolved at start.

## User request

Plan `sync-no-stray-state` (deferred from `constitution-no-stray-folders`): `qrtx sync` and the hooks must not create `.sdd` under a path that no longer exists as a repository, because the `qrtx-credentials-federated` folder came back three times after removal. The change is in `src/core/tracker_state.go` and `src/core/sync_daemon.go`.

## Acceptance

- After the worktree a sync daemon was started from is removed, nothing is created at that path or its parents, and the daemon keeps serving the other worktrees that have live sessions.
- A removed worktree that was only a secondary root of a running daemon is skipped: nothing is created for it.
- With the repository root set to a path that does not exist, `qrtx sync heartbeat` creates nothing and starts no daemon (hook mode stays quiet and exits 0); `qrtx sync status` says sync is not enabled and creates nothing.
- In an existing directory, with or without git, sync behaves as before: first use creates the state directory and, outside git, `.gitignore`.
- Every other command that keeps state in the state directory (docs, outbox, constitution queue, tracker) or appends tracker moves refuses to create anything for a missing root; the error names the path, and best-effort recorders (`RecordCreated`) drop it silently.

## Requirements

- Q1 The state directory helper SHALL NOT create any directory when the repository root does not exist as a directory, and SHALL return an error that names the root.
- Q2 A running daemon SHALL keep using the state directory it resolved at start, so removing its starting worktree neither moves its state nor ends service to other worktrees' live sessions.
- Q3 The daemon SHALL skip a live root that no longer exists as a directory (no drain, watch or poll) and SHALL create nothing for it.
- Q4 `qrtx sync` hook commands SHALL stay quiet and exit 0 for a missing root, and `qrtx sync status` SHALL report sync as not enabled for it.
- Q5 First use in an existing repository SHALL keep creating the state directory and, outside git, its `.gitignore`.
- Q6 A daemon tick that fails for another reason (a state read or parse error) SHALL be logged and retried after a tick's sleep, not end the daemon and not spin.
- Q7 A daemon whose pinned state directory no longer exists SHALL exit, creating nothing.

## Scenarios

- S1 (Q1) WHEN `ensureTrackerStateDir` is given `<tmp>/gone/wt` and `<tmp>/gone` does not exist THEN it returns an error containing `<tmp>/gone/wt` and `<tmp>/gone` still does not exist.
- S2 (Q1) WHEN the root exists but is a file, not a directory, THEN the helper returns an error and creates nothing.
- S3 (Q2) WHEN a git repository has worktrees A and B, the daemon was started from B, a session is live in A, and B is removed THEN after three ticks `<tmp>/B` and its `.sdd` do not exist, the daemon is still running, `qrtx sync status` in A still lists the session as live, and the state is under `A/.git/sdd`.
- S4 (Q3) WHEN the daemon was started from A, sessions are live in A and B, and B is removed THEN after three ticks `<tmp>/B` does not exist, the daemon is still running, and A's outbox is still drained.
- S5 (Q3) WHEN every live root of a daemon is removed THEN nothing is created for any of them and the daemon exits at the next tick with `exiting: no live sessions` once their leases end, as today.
- S6 (Q4) WHEN `qrtx sync heartbeat --hook` runs with `QRTX_REPO=<tmp>/gone/wt` THEN the exit code is 0, nothing is created and no daemon is started.
- S7 (Q4) WHEN `qrtx sync status` runs with `QRTX_REPO=<tmp>/gone/wt` THEN it exits 0, prints `sync not enabled here` and creates nothing.
- S8 (Q1) WHEN `qrtx sync heartbeat` (not hook) runs with `QRTX_REPO=<tmp>/gone/wt` THEN it exits 0 (sync commands never fail their caller), prints a warning naming the path on stderr, starts no daemon and creates nothing.
- S12 (Q7) WHEN a daemon was started from a non-git root R (state in `R/.sdd`) and R is removed THEN the daemon creates nothing, logs nothing in a hot loop, and exits within two ticks.
- S13 (Q1) WHEN a tracker move is appended for a missing root THEN `appendMove` returns an error naming the path and creates nothing.
- S9 (Q5) WHEN `qrtx sync heartbeat` runs in an existing directory outside git THEN `.sdd/state.json` and `.sdd/.gitignore` exist as before.
- S10 (Q5) WHEN it runs in an existing git repository THEN the state lives under `<git common dir>/sdd` and no `.sdd` folder appears in the work tree.
- S11 (Q6) WHEN a daemon tick fails because `state.json` cannot be read or parsed and the pinned state directory exists THEN the daemon logs it, sleeps one tick and keeps running; the tick's lock wait is unbounded, so a busy lock never fails a tick.

## Decisions

- D1 The creation guard lives in `ensureTrackerStateDir` (`src/core/tracker_state.go`), the one place every caller goes through, and checks that `repoRoot` is an existing directory before `MkdirAll`. It returns `errRepoRootMissing` wrapped with the path, then creates the state directory with `os.Mkdir` (not `MkdirAll`) so a root removed between the check and the call fails instead of being rebuilt. Rejected: a check in each caller because eleven call sites would each need it and a new one would forget.
- D2 `trackerStateDir` stays a pure path computation. Rejected: making it fail for a missing root because readers (`syncEnabled`, heartbeat's marker lookup) already find nothing there and erroring would change their behaviour for no benefit.
- D3 The daemon pins the state directory `dir` it resolves in `RunDaemon` and runs its own ticks through a new `withSyncDir(dir, ...)` instead of `withSync(repoRoot, ...)`, so the state it reads never depends on whether its starting worktree still exists. Rejected: exiting when the daemon's own root is gone, because other worktrees with live sessions would lose their daemon and a debounced heartbeat would not restart it for up to the debounce window.
- D4 `runRoots` and the exit branch's final drain of `known` roots skip a root that is not an existing directory before `drainRoot`, `watchRoot` and `pollRoot`. Rejected: dropping the missing root's sessions from state, because their leases expire by themselves and removing them would make other sessions' claim events disappear without a release record.
- D5 A tick that fails while the pinned directory exists is logged, the daemon sleeps one tick (`sleepUnlessStopped`) and skips the exit branch, instead of `continue` straight back into the loop (Q6). Rejected: treating any error as fatal because a transient read error should not end service.
- D8 When the pinned state directory itself no longer exists (a non-git daemon whose root was removed), the daemon returns nil at the top of the tick without calling `withSyncDir` (Q7). Rejected: letting the tick fail repeatedly, because the exit branch needs the same missing directory and the loop would never end.
- D9 `appendMove` (`src/core/tracker_migrate.go:89`) gets the same root-exists check as D1 before its `MkdirAll`, because it builds paths from `repoRoot` itself. Rejected: guarding `StoredIndex.open` (`MkdirAll(root/.qrtx)`) too, because it is the code index, not sync or tracker state, and the daemon never reaches it (named in Non-goals).
- D6 Hook commands are unchanged: `hookSilent` (`src/core/cli/sync.go:39`) already returns true for a root holding none of `sdd/changes`, the constitution or `.sdd.yaml` (a missing root holds none), and `soft` keeps non-fatal errors at exit 0. `sync status` already prints `sync not enabled here` through `ReadSyncStatus`. Rejected: a new hook-side root check because `hookSilent` already covers it.
- D7 No cleanup of stray folders left by older versions is attempted. Rejected: deleting `.sdd`-only folders automatically because qrtx cannot know it created them (Rule 6: a folder the agent did not create is left alone).

## Risks

- A root that is briefly missing (an unmounted drive) is skipped for that tick → the next tick serves it again; D1 prevents any write meanwhile and leases are 1 hour (`src/core/sync.go:365`).
- Running `withSyncDir` beside `withSync` could use two different directories for one daemon → the daemon passes the same `dir` it locks (`daemon.lock`) and the sync lock path comes from it, so both use one directory; S3 checks the state is under `A/.git/sdd`.
- Tests that pass a fresh, not yet created root to state helpers → run `go test ./src/core -run 'Sync|Daemon|State'` and create the roots first.

Deploy: ship the binary. Daemons already running keep the old behaviour until they exit or are stopped (`qrtx sync stop`), so stop installed daemons once after upgrading; the daemon exits on its own when its leases end.

Rollback: n/a (revert the commit; no state format changes)

## Observed

- `src/core/tracker_state.go:15-28` `trackerStateDir` runs `git rev-parse --git-common-dir` with `cmd.Dir = repoRoot`; for a missing root it fails and returns `<repoRoot>/.sdd`, `inGit=false`.
- `src/core/tracker_state.go:33-37` `ensureTrackerStateDir` then calls `os.MkdirAll(dir, 0o755)`, which also creates every missing parent of the root.
- `src/core/sync_daemon.go:171` and `:192` the daemon calls `withSync(repoRoot, ...)` every tick; `src/core/sync.go:216` `withSync` calls `ensureTrackerStateDir(repoRoot)` and writes `state.json` and `sync.lock`. `sync_watch.go:150` and `:225` do the same for each live root (`watchRoot`, `pollRoot`).
- Real daemon: `/Users/aurora/projects/mimile/sdd/.git/sdd/daemon.json` is `{"pid":7738,...,"root":"/Users/aurora/projects/mimile/sdd"}` and `sync.log` in that folder shows one daemon per repository over several days, each ending `exiting: no live sessions`. State holds sessions rooted in four different worktrees. The stray folder is a worktree path, not the daemon's root.
- Reproduced in a git repo with worktrees A and B (command and result): `QRTX_SESSION=sb qrtx sync heartbeat` in B then `QRTX_SESSION=sa qrtx sync heartbeat` in A, `git worktree remove --force ../B`, wait 25 seconds. `daemon.json` named B as the root. `B/.sdd/state.json`, `B/.sdd/sync.lock` and `B/.sdd/.gitignore` appeared and `sync.log` showed `exiting: no live sessions` five seconds after start, so the daemon had read the fresh empty state, exited, and left the folder. The session in A lost its daemon. I killed the test processes and removed the temp folder and test binary.
- Also reproduced: `QRTX_REPO=$T/gone/wt qrtx sync heartbeat` (no `--hook`) printed `started sync daemon` and created `.sdd/{state.json,sync.lock,daemon.lock,daemon.guard,hb-*,sync.log}` under the missing path.
- Hooks are not the writer: `src/core/cli/sync.go:39-54` `hookSilent` returns true when `IsProject(root)` is false, which a removed root is. `sync status` goes through `ReadSyncStatus`, prints `sync not enabled here` and returns nil when sync is not enabled (`src/core/cli/sync.go:213-224`).
- Eleven callers of `ensureTrackerStateDir`: `sync.go:216`, `sync_daemon.go:112`, `docs_queue.go:47`, `docs_llm.go:170`, `docs_state.go:33,70`, `constitution_queue.go:83`, `tracker_outbox.go:222`, `tracker_recent.go:46`, `tracker_retag.go:218`, `tracker_state.go:64`.
- Four `qrtx sync serve` daemons from `/Users/aurora/go/bin/qrtx` (pids 1275, 7738, 12161, 60813) were running; I did not stop them.

## Assumptions

- The real stray folder came from this path: the daemon started from the since-removed worktree. The reproduction matches the three files exactly; I did not trace which of the old daemons did it.
- `RunDaemon`'s `dir` is the shared state directory for a git repository, so pinning it is safe for the daemon's life.

## Non-goals

- Cleaning up folders already left behind.
- Stopping the daemons that are running today (the operator does it once; see Deploy).
- Changing how sessions record their root, lease length, or the daemon's one-per-repository model.
- The stored code index (`StoredIndex.open`, `<root>/.qrtx`): a different store, not reached by the daemon.

## Tasks

- [x] 1.1 In `src/core/tracker_state.go` make `ensureTrackerStateDir` return a wrapped `errRepoRootMissing` naming the path when `repoRoot` is not an existing directory, before any `MkdirAll` (tests in `src/core/sync_nostray_test.go`). verify: `go test ./src/core -run TestEnsureStateDirMissingRoot` covers S1,S2
- [x] 1.2 In `src/core/sync.go` add `withSyncDir(dir, now, wait, fn)` that `withSync` calls after resolving `dir`, and in `src/core/sync_daemon.go` make the daemon ticks (lines 143, 171, 192) use it with the `dir` resolved at start. verify: `go test ./src/core -run TestDaemonSurvivesStartRootRemoval` covers S3,S11
- [x] 1.3 In `runRoots` and the exit branch's drain of `known` skip a root that is not an existing directory; at the top of the tick return nil when the pinned `dir` is gone; on a tick error sleep one tick and skip the exit branch. verify: `go test ./src/core -run 'TestDaemonSkipsMissingRoot|TestDaemonExitsWhenStateDirGone'` covers S4,S5,S12
- [x] 1.3b Guard `appendMove` in `src/core/tracker_migrate.go` with the root-exists check. verify: `go test ./src/core -run TestAppendMoveMissingRoot` covers S13
- [x] 1.4 Check the CLI: hook heartbeat stays quiet, `status` reports not enabled, non-hook heartbeat fails with the path (test in `src/core/cli/sync_test.go`). verify: `go test ./src/core/cli -run TestSyncMissingRoot` covers S6,S7,S8
- [x] 1.5 Add first-use tests with and without git. verify: `go test ./src/core -run TestSyncStateFirstUse` covers S9,S10
- [x] 1.6 CHANGELOG entry under Unreleased, and a `docs/` note that old daemons need `qrtx sync stop` once in `CHANGELOG.md` and `docs/sync.md`. verify: `grep -n 'sync-no-stray-state' CHANGELOG.md`

## Validate

- [x] V1.1 go test ./src/core -run 'TestEnsureStateDirMissingRoot|TestDaemonSurvivesStartRootRemoval|TestDaemonSkipsMissingRoot|TestDaemonExitsWhenStateDirGone|TestAppendMoveMissingRoot|TestSyncStateFirstUse' covers S1,S2,S3,S4,S5,S9,S10,S11,S12,S13
- [x] V1.2 go test ./src/core/cli -run TestSyncMissingRoot covers S6,S7,S8

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/sync-no-stray-state/change.sdd.md`, passed through `finish-propose` before code.
- C2 Rule 2 → the change is archived in the implementing PR after `finish-apply` exits 0.
- C3 Rule 3 → V1.1 and V1.2 use `-run` filters, not `go test ./...`.
- C4 Rule 4 → edits use the Edit tool and no edit is chained with a test, commit or push.
- C5 Rule 5 → the daemon tests wait a few ticks, so they run in the background if they pass a minute.
- C6 Rule 6 → my repro folders, test daemons and test binary were removed; this worktree is removed after the plan merges; the change itself stops the recurring stray folder.

## Review

- R1 S8,D6 `soft` (`src/core/cli/sync.go:91-96`) always returns nil, so a non-hook heartbeat cannot exit non-zero → S8 now says exit 0 with a warning naming the path.
- R2 Q3,D4 the exit branch drained every `known` root without the skip → D4 and task 1.3 filter `known` too (harmless today because `drainRoot` stats the outbox first, but now explicit).
- R3 S5,Q6,D3,D5 a non-git daemon whose pinned dir is removed would fail every tick, skip the sleep through `continue`, and never exit → new D8, Q7, S12: exit when the pinned dir is gone; D5: sleep on a tick error and skip the exit branch.
- R4 S11,D5 the tick passes wait 0, which blocks instead of reporting busy, so a busy lock cannot fail a tick → S11 and Q6 now trigger on a `state.json` read or parse error.
- R5 K1,D1 a check then `MkdirAll` rebuilds a root removed in between → D1 uses `os.Mkdir` for the state directory after the root check.
- R6 A5,D1 `appendMove` (`tracker_migrate.go:89`) creates the root through `MkdirAll` on its own → new D9, S13, task 1.3b.
- R7 A5 `StoredIndex.open` creates `<root>/.qrtx` on its own → changed A5 to name only the state directory and tracker moves, and added the index to Non-goals and D9 (a different store the daemon does not touch).
- R8 A5,tracker_recent.go:46 `RecordCreated` swallows the error → acceptance now says best-effort recorders drop it silently.
- R9 D6 `hookSilent` uses `IsProject`, which also accepts the constitution or `.sdd.yaml` → D6 wording corrected; a missing root holds none.
- R10 hint all-callers (D1, 11 call sites) and `withSync` (9) → not a conflict because every call reaches the guard before any write; `withStateLock` goes through it too; the exceptions are R6 and R7.
- R11 hint uncited-callers (D1) → not a conflict because each caller is stateless per call; the swallowed error is R8.
- R13 D5 (apply) a tick error while a stop is requested would spin if it skipped the exit branch, because `sleepUnlessStopped` returns at once on a stop file → the tick error skips the exit branch only when no stop is requested; the exit branch's own failure is logged and followed by a plain one-tick sleep. When a stop is requested and that check fails, the daemon exits anyway (critic F1), so `qrtx sync stop` works on an unreadable state. Critic F2 (`WriteDocsHTML` creates generated docs under a missing root) is set aside: it writes generated pages, not state, and is outside the plan's files.
- R12 hint uncited-writer (`QRTX_SESSION`), D7, RB → not a conflict because the plan changes no session-variable behaviour and `BeginSession` writes no export line when the heartbeat fails.
