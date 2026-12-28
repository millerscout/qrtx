```change
name: fix-daemon-state-dir-test-flake
status: complete
packages: []
issues: ["kaneo:r4m4o1pn3uxpz3pacfu4fw0p"]
```

## Why

`TestDaemonExitsWhenStateDirGone` removes the whole project folder while the daemon it started is still ticking every 100 ms and writing under `.sdd`. `os.RemoveAll` walks the folder, so a file the daemon writes between its directory read and its `rmdir` leaves `.sdd` not empty and the test fails on its own setup line, not on the behaviour it checks. It failed once on macOS CI (PR #275) and fails locally about 4 times in 100 runs. The fix is in the test, which should treat that race as a retry.

## User request

{: id="user-request"}
Flaky test: TestDaemonExitsWhenStateDirGone fails on macOS CI with .sdd not empty

Failed once on PR #275 (test macos-latest, cgo 1; run 52150649560): src/core/sync_nostray_test.go:238: unlinkat .../001/.sdd: directory not empty. A 'go: go.mod file not found' line was printed just before it in the log; its link to the failure is not established. The rerun passed, and 10 local runs passed. The PR does not touch the sync code. Likely cause, not verified: something still writes under .sdd while the test removes the folder.

Tracker: `kaneo:r4m4o1pn3uxpz3pacfu4fw0p` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/r4m4o1pn3uxpz3pacfu4fw0p)

## Acceptance

- `go test ./src/core/ -run '^TestDaemonExitsWhenStateDirGone$' -count=300` passes with no `directory not empty` failure.
- The test still fails when the daemon does not exit after its folder is removed, when it brings the folder back, or when it loops hot.

## Requirements

- Q1 The test SHALL remove the project folder while the daemon runs, and SHALL retry the removal for a bounded time when a write by the daemon makes it fail.
- Q2 The test SHALL keep failing when the daemon does not exit, recreates the folder or loops on its log.
- Q3 The test SHALL fail with the removal's own error when the folder still cannot be removed at the end of the bound.

## Scenarios

- S1 (Q1) WHEN the test runs 300 times in one process THEN none of the runs fails with `directory not empty`.
- S2 (Q2) WHEN the removal has succeeded THEN the test still waits at most 2 seconds for the daemon to exit, and still checks that the folder did not come back and that the log has at most 5 lines.
- S3 (Q3) WHEN the removal keeps failing until the bound THEN the helper returns that last error and the test fails with it.

## Decisions

- D1 A helper `removeAllRetry(path string, limit time.Duration) error` in `src/core/sync_nostray_test.go` repeats `os.RemoveAll` every 10 ms until it returns nil or `limit` (2 seconds) has passed, and returns the last error. Rejected: stopping the daemon before the removal, because the test is about a daemon that outlives its folder.
- D2 Only the test changes. The daemon's writes while it runs are normal, and the test already checks that it leaves nothing behind (`root came back`). Rejected: making the daemon stop writing once it sees the folder go, because a write racing a removal cannot be told from one before it.
- D3 The `go: go.mod file not found` line in the CI log is not chased: no code in the test or the daemon runs `go`, and the rerun passed. Rejected: guessing a link, because the issue itself says it is not established.

## Risks

- The retry hides a daemon that keeps writing for good → the test then fails on `root came back` or on the bound, and S2 keeps both checks.
- The bound is too short on a slow runner → 2 seconds is 20 ticks of the daemon, and the removal itself takes milliseconds.

PRs: one for the change

Deploy: n/a (a test change; nothing persists and no other process is involved)

Rollback: n/a (revert the commit; nothing persists)

## Observed

- `src/core/sync_nostray_test.go:230-255` `TestDaemonExitsWhenStateDirGone` writes `sync: tick: 100ms`, starts the daemon with `startTestDaemon`, calls `os.RemoveAll(root)` and stops the test at line 238 when it returns an error, then waits 2 s for `d.done`, checks the folder did not come back and that the log has at most 5 lines.
- `go test ./src/core/ -run '^TestDaemonExitsWhenStateDirGone$' -count=300` on this machine before any change: 13 of 300 runs fail with `sync_nostray_test.go:238: unlinkat .../001/.sdd: directory not empty` (exit 1). It reproduces the CI failure.
- `src/core/sync_daemon.go:235` `RunDaemon` ticks, and writes events, the lock and the log under the state folder `.sdd` while it runs.
- No `removeAllRetry` or similar helper exists in `src/core/*_test.go` (searched `RemoveAll` and `retry`).

## Assumptions

- The writer that races the removal is the daemon itself (its tick), as the issue guessed; the 13/300 local rate fits that, and no other process runs in the test.

## Non-goals

- Changing the daemon.
- Explaining the `go: go.mod file not found` line.

## Deferred

- None.

## Tasks

- [x] 1.1 `src/core/sync_nostray_test.go`: add `removeAllRetry` (D1) and use it in `TestDaemonExitsWhenStateDirGone` in place of `os.RemoveAll(root)`; add `TestRemoveAllRetry` for S3 (a folder whose removal keeps failing: on Unix a child folder made unwritable, restored in `t.Cleanup`; skipped on Windows). covers S1,S2,S3. verify: `go test ./src/core/ -run '^TestDaemonExitsWhenStateDirGone$|^TestRemoveAllRetry$' -count=100 -short`

## Validate

- [x] V1.1 `go test ./src/core/ -run '^TestDaemonExitsWhenStateDirGone$|^TestRemoveAllRetry$' -count=100` covers S1,S3
- [x] V1.2 `grep -c "root came back" src/core/sync_nostray_test.go` covers S2

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before the test changes.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`; archived on the same branch.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 use a `-run` filter and one package.
- C4 Rule 4: Edit tool, no chained edit and test → apply edits with the Edit tool and runs the tests on their own.
- C5 Rule 5: long test runs in the background → V1.1 runs 100 times (about 10 s); the 300-run check of Acceptance goes in the background.
- C6 Rule 7: one go-ahead per change → a single go-ahead covers push and PR.
- C7 Rule 9: sync the base before the PR → `qrtx change sync-base` before the PR.

## Review

- None: read the packet and the cited test and daemon code here; this session is non-interactive and cannot start a separate reader.

## Gaps

- None: every Acceptance bullet maps to a task and a scenario; the one open point, the `go.mod` line, is named in D3 and Non-goals.
