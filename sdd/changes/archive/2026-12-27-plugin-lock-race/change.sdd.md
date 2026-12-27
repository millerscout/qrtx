```change
name: plugin-lock-race
status: complete
packages: []
issues: ["kaneo:n4cq7r01blofu4hrlda6q47t"]
```

## Why

Two runs that find the same stale plugin lock can both take it, and one plugin entry is then lost from `plugins.json`. It also makes `TestPluginInstallConcurrentAndStale` fail at random, which can turn CI red on any pull request. Every removal of the lock file now happens under a second lock that the operating system releases when a process dies.

## User request

{: id="user-request"}
Fix the race in `takePluginLock` (`src/core/plugin_install.go`): `TestPluginInstallConcurrentAndStale` fails at random with "manifest lost wiki-s3". A process may only remove the stale lock file it looked at, on macOS, Linux and Windows. Add a test that forces the interleaving and fails without the fix, and a changelog fragment. Check whether other locks in `src/core` take over stale files the same way.

## Acceptance

- `go test ./src/core -run '^TestPluginInstallConcurrentAndStale$' -count=300 -short` passes.
- A test forces two processes' steps into the losing order and fails without the fix.
- The user is told which other locks in `src/core` have the same takeover.

## Requirements

- Q1 A stale lock takeover SHALL remove only a lock file that is still stale at the moment of removal, so at most one run holds the lock.
- Q2 Releasing a lock SHALL remove only the releaser's own lock file.
- Q3 A lock left by a dead run SHALL still be taken over, including when an earlier takeover left its guard file behind.
- Q4 A takeover that cannot proceed SHALL respect the caller's wait instead of retrying without end.

## Scenarios

- S1 (Q1) WHEN a second run takes over a stale lock between the first run's staleness check and its removal THEN exactly one of the two holds the lock, the other returns "held by another qrtx run", and the holder's lock file is unchanged.
- S2 (Q2) WHEN a second run takes over between an old holder's ownership check and its removal THEN the new holder's lock file is still there afterwards.
- S3 (Q3) WHEN the lock is stale and a guard file that nobody has locked exists THEN the lock is taken.
- S4 (Q4) WHEN the lock is stale and another run has the guard locked THEN the call returns "held by another qrtx run" after its wait and the lock file stays.
- S6 (Q1) WHEN a run whose update lock was taken over refreshes its lock THEN the new holder's lock file keeps its modification time.
- S7 (Q2) WHEN a holder releases while the guard is locked and the guard is freed shortly after THEN the lock file is removed.
- S5 (Q1,Q3) WHEN two `InstallPlugin` calls start with a stale lock THEN `plugins.json` records both plugins.

## Decisions

- D1 Every removal or refresh of a plugin lock file (takeover, release and the update lock's refresh) takes an OS lock on `<lock path>.guard`, checks again, then removes. Creation stays `O_EXCL` with no guard: while all removers hold the guard, the file cannot be swapped between the check and the removal. Rejected: renaming the lock aside and then checking it, because it can move a fresh lock and putting it back leaves a window for a second holder; checking the token or file identity again with no guard, because it only narrows the window.
- D2 The guard is `flock` on Unix (the existing `tryLockFile`) and `CreateFile` with share mode 0 on Windows, both released by the OS when a process dies, and both tried without blocking so the caller's wait still bounds the call. A busy guard (`EWOULDBLOCK`, or a sharing violation on Windows) means "held"; any other error is returned. Release and refresh have no caller wait, so they retry a busy guard for up to one second. A refresh changes the time only when the lock names this process. Rejected: the existing Windows `tryLockFile`, because it takes over stale files with the same check-then-remove; `LockFileEx` through `golang.org/x/sys`, because it adds a direct dependency for one call.
- D3 The guard file is never deleted. Rejected: deleting it on unlock, because a waiter could then lock a file that no longer has that name.
- D4 The lock file, its token and its age rule are unchanged, so `lockHeld` and older binaries read it as before. Rejected: moving these locks to `flock` alone, because older binaries and `lockHeld` would no longer see a held lock.
- D5 Only the locks taken with `takePluginLock` are changed. The other takeovers found are reported for their own change. Rejected: fixing them here, because the request asks to check them.

## Risks

- An older qrtx running at the same time removes without the guard, so the race stays possible until both are the new version → accepted and named in Non-goals.
- A guard that cannot be opened (permissions) would leave a stale lock in place → the call returns the open error, and `SelfUpdate` includes that cause after "another update is running".
- Windows behaviour is compiled and vetted here but not run: the Windows test matrix is off → the helper is one system call, and the pull request says so.

PRs: one for the change.

Deploy: n/a (one binary; the lock file format does not change and the guard file is created on demand).

Rollback: n/a (reverting the commit is enough; a leftover `.guard` file is ignored).

## Observed

- `takePluginLock` in `src/core/plugin_install.go` stats the lock, then calls `os.Remove` by name with nothing tying the two together. Its release reads the token, then removes by name, the same gap.
- `go test ./src/core -run '^TestPluginInstallConcurrentAndStale$' -count=300 -short` on `origin/main` (9b30310) exited 1: "manifest lost wiki-gcs" once and "manifest lost wiki-s3" once.
- Callers: `InstallPlugin`, `UpdatePlugins` and `SetPluginAutoUpdate` in `src/core/plugin_install.go`, and `SelfUpdate` and `SetAutoMode` in `src/core/self_update.go`. No other code removes these lock files.
- `UpdatePlugins` refreshes its update lock with `os.Chtimes` by path between builds, with no check that the lock is still its own.
- `SelfUpdate` replaces every `takePluginLock` error with "another update is running"; `src/core/self_update_test.go` matches that text as a substring.
- The `continue` after `os.Remove` ignores the deadline, so a removal that keeps failing spins.
- `src/core/lock_windows.go` `tryCreateLock` removes a dead or old owner's file by name after checking it: the same gap.
- `src/core/wiki/fs/fs.go` `Store.lock` stats then removes, and its release removes whatever is there.
- `src/core/lock_unix.go` uses `flock` on a file it never removes, so it has no takeover.
- Outside `src/core`, `src/qrtx-wiki-github/main.go` `withLock` checks then calls `os.RemoveAll`.
- Tests read the plugin directory only for `staging-` names (`src/core/plugin_install_test.go`, `stagingLeft`), so a new guard file does not disturb them.

## Assumptions

- The plugin directory is on a local filesystem, where `flock` excludes other processes.

## Non-goals

- Mixed versions: a run of an older qrtx does not use the guard.
- The age rule itself: a holder older than the stale time is still taken over.

## Deferred

- The same takeover in `src/core/lock_windows.go`, `src/core/wiki/fs/fs.go` and `src/qrtx-wiki-github/main.go`.

## Tasks

- [x] 1.1 Add `tryLockGuard` for Unix and Windows in `src/core/plugin_lock_unix.go` and `src/core/plugin_lock_windows.go` (verify: `go vet ./src/core` and `GOOS=windows go vet ./src/core` exit 0) covers S3,S4
- [x] 1.2 Add tests for S1 to S4, S6 and S7 in `src/core/plugin_lock_test.go` with a test hook before the removal, make `takePluginLock`, its release and the refresh in `UpdatePlugins` act only under the guard (`src/core/plugin_install.go`), and add the cause to the `SelfUpdate` message (`src/core/self_update.go`) (verify: `go test ./src/core -run '^TestPluginLock' -short`, and the S1 and S2 tests fail with the check under the guard taken out) covers S1,S2,S3,S4,S6,S7
- [x] 1.3 Add `changelog.d/plugin-lock-race.md` (verify: `scripts/changelog-collect.sh --check` exits 0)

## Validate

- [x] V1.1 `go test ./src/core -run '^TestPluginInstallConcurrentAndStale$' -count=300 -short` covers S5
- [x] V1.2 `go test ./src/core -run '^TestPluginLock' -count=50 -short` covers S1,S2,S3,S4,S6,S7
- [x] V1.3 `go test ./src/core/cli -short`

## Constitution

- C1 Rule 1 → this plan passes `finish-propose` before any code edit.
- C2 Rule 2 → plan, code and archive are committed on `plugin-lock-race`; nothing is pushed until all three are there.
- C3 Rule 3 → each Validate line names one package or a `-run` filter.
- C4 Rule 4 → edits use the Edit and Write tools, and no edit is chained with a test or commit.
- C5 Rule 5 → the 300-run and package suites run in the background.
- C6 Rule 6 → the worktree is left for the session that started this one, since it holds the unpushed branch; it is named in the report.
- C7 Rule 7 → the request asks to be asked before push and PR; that is the one go-ahead.
- C9 Rule 9 → `.sdd.yaml` sets no `pr_sync`, so the rule does not apply; the branch starts from a fresh `origin/main`.

## Review

- R1 Q1 D1 the update lock's refresh ran by path with no guard → applied: D1, S6, task 1.2.
- R2 Q2 D1 D2 release had no rule for a busy guard → applied: D2 and S7.
- R3 K2 `SelfUpdate` hides the cause of a lock error → applied: K2 and task 1.2.
- R4 D2 K2 S4 the mapping of guard errors was not stated → applied: D2.
- R5 Observed named a remove path that does not exist → applied: Observed lists the five callers.
- R6 D2 `tryLockFile` has other callers → not a conflict because each locks its own path and `tryLockFile` is unchanged.

## Gaps

- G1 Tasks the S1 and S2 tests must be shown to fail on the old behaviour → applied: task 1.2 verify takes the check out.
- G2 Deferred the other takeovers have no backlog card → deferred: offered to the user after the build.
