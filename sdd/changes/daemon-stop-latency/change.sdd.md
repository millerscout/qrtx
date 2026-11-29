```change
name: daemon-stop-latency
status: complete
packages: []
```

## Why

`TestDaemonTwoRoots` fails now and then on `windows-latest` with `daemon pid N still running after stop`, turning CI red on changes that do not touch sync. `qrtx sync stop` gives the daemon 5s. A daemon told to stop first waits for its whole in-flight background pass: every remaining outbox drain, watch and poll step of every live root, each of which starts several `git` processes. Nothing interrupts that pass, so its length grows with the number of roots and the cost of starting `git`. This change makes the daemon stop starting steps once a stop is requested.

## User request

Find and fix why `TestDaemonTwoRoots` intermittently fails on `windows-latest` CI with `daemon pid N still running after stop`, explain the cause with evidence, and do not just lengthen a timeout or skip the test without showing why that is correct.

## Acceptance

- `qrtx sync stop` no longer waits for the rest of the daemon's background pass: after the stop request the daemon waits only for the step already running (as before, for at most 30s), then drains and exits.
- A test fails on the old code and passes on the new one on every platform, without depending on timing.
- If the cleanup check fails again, the test output shows what `sync stop` said and the daemon's log, which says when the daemon saw the stop request.

## Requirements

- Q1 Once a stop request exists, the daemon SHALL start no further background step (an outbox drain, or one per-root work function) of the pass in flight. It waits for the step already running, for at most 30s as before, before it releases its lock.
- Q2 Stopping SHALL keep the final drain of every known root, and a change a skipped watch or poll step would have found SHALL be reported by a later run when it is still present then.
- Q3 When the daemon-cleanup check of a CLI test fails, the failure SHALL show the output and error of `sync stop` and the contents of `sync.log` from the root's state directory (the git common directory's `sdd`, else `.sdd`).
- Q4 A daemon that sees a stop request while a pass is running SHALL log that it is waiting for the running step before it waits.

## Scenarios

- S1 (Q1) WHEN a stop is requested while the first of two registered work functions is running for a live root THEN the second never starts, `StopDaemon` returns without error after the first returns, and the log holds `exiting: stop requested`.
- S2 (Q2) WHEN an outbox entry is queued while that first step is running and the stop skips the rest THEN the final drain still sends it before the daemon exits.
- S3 (Q3) WHEN the cleanup check finds a daemon after `sync stop` THEN the test message holds the pid, the stop command's output and error, and `sync.log`, for a root inside a git repository and for one outside.
- S4 (Q4) WHEN the daemon sees a stop request while a step is running THEN `sync.log` holds `stop requested: waiting for the running step` while the step is still running.

## Decisions

- D1 The daemon checks for the stop file before each root's drain and before each work function. Rejected: raising the 5s in `StopDaemon`'s caller, because a pass grows with roots and `git` cost, so any fixed bound can be passed again, and the daemon would keep working after being told to stop. Rejected: exiting without waiting for the running step, because the process could die holding the sync lock or between sending an outbox write and recording it.
- D2 A step already running is waited for as before (up to 30s). Rejected: cancelling it through a `context`, because the work functions and the tracker calls take none, and adding one is a larger change than this failure needs.
- D4 The daemon logs one line when it starts waiting for a running step; timestamps in `sync.log` then show whether the step or the exit work was slow. Rejected: timing and naming every step in the log, because the log would grow on every tick or need names the work functions do not have.
- D3 The number of `git` processes per step is left as it is. Rejected: caching `trackerStateDir` and the git top level in the daemon, because stale answers need their own rules; filed under Deferred.

## Risks

- The Windows cost of starting `git` from the detached daemon is not measured; the link to CI rests on the matching message and test duration → Q3 and Q4 show on a recurrence whether the daemon saw the request and was still waiting for a step.
- One slow step alone (a tracker poll or drain waiting on the network, or very slow `git`) can still outlast 5s → narrowed in Non-goals; `sync stop` reports `did not stop within 5s`, and the daemon exits when the step ends. The final drain and exit work, which visit every known root in turn and start `git` for each, add to the same wait and grow with the number of roots.
- A step longer than 30s is abandoned when the daemon exits, as before this change: the process can end while that step holds the sync lock or has sent an outbox write it has not recorded → unchanged here; filed under Deferred.
- Skipped watch or poll work is delayed → both compare against stored state (`state.json` `watch`, `remote`), so the next daemon reports a change that is still there; a checkbox flipped back, or a change file archived or removed before then, is not reported, which is accepted.

Deploy: n/a (no stored format or protocol changes; a running old daemon keeps the old stop behaviour until it is restarted).

Rollback: n/a (nothing new persists; revert the commit).

## Observed

- `gh run view <id> --log-failed`: runs 46141993852 (`fb1cb6a`), 46218074806 (`af9c0ee`) and 46276256983 (`bf08d2e`) fail `TestDaemonTwoRoots` at `cli/daemon_test.go:58` after 7.97s, 8.08s and 7.91s. The same test passes locally in 2.1s to 2.8s. `StopDaemon` is called with 5s (`cli/sync.go`, case `stop`).
- `sync_daemon.go` `RunDaemon`: on a stop request it waits while `busy` is set, up to 600 times 50ms, then drains `known` roots and exits. `runRoots` runs `drainRoot` and every `daemonRootWork` function for every root and never looks at the stop file. With `tick: 100ms` a new pass starts soon after the last one ends.
- `cli/daemon_test.go` `stopDaemonCleanup` discards the output and error of `sync stop` and does not show `sync.log`, which lives in the test's temporary directory, so the CI logs do not say which step was slow.
- Reproduced on macOS, 2026-11-29, at `08b6c01`, with a `git` wrapper first on `PATH` that sleeps before running the real `git`: `GIT_SLOW=0.5 go test ./cli -run 'TestDaemonTwoRoots$' -count=1 -v` failed with `daemon_test.go:58: daemon pid 18201 still running after stop` (27.49s).
- Same wrapper on a scratch copy with added log lines: at 0.3s per call, `sync stop` exited 1 with `sync daemon did not stop within 5s`. A pass over two roots took 4.8s; from the stop call, the daemon saw the request after 1.3s, waited 4.0s for the pass, and needed 1.0s more to exit. At 0.12s and 0.2s the stop succeeded in 3.2s and 4.5s. `sync.log` held one `started (` line each time, so no second daemon was involved.
- `detach_windows.go` starts the daemon with `DETACHED_PROCESS`, so it has no console for its `git` children to inherit. Whether this makes their start slow on the runner is not measured.
- `watchRoot` and `pollRoot` store what they saw in `state.json` (`watch`, `remote`) and report differences from it (`sync_watch.go`).
- Apply, 2026-11-29 (task 1.1): before the code change `go test . -run TestDaemonStopSkipsRestOfPass -count=3` failed three times (no waiting line, `1 steps started after the stop request`); after it `-count=20` passed.
- Apply, 2026-11-29: duration of the `sync stop` command in `TestDaemonTwoRoots`, three runs per delay of the `git` wrapper, scratch copy of `08b6c01` before and the same copy with the new `sync_daemon.go` after:
  - 0.2s: 4.4s before, 2.3s after;
  - 0.3s: 6.0s and `did not stop within 5s` before, 3.2s after;
  - 0.4s: 6.3s and a timeout before, 4.3s after;
  - 0.5s: 6.6s and a timeout before; 5.0s to 5.2s after, reported as stopped.

  The command's duration includes its own start and its `git` calls, outside the 5s wait.
- Apply, 2026-11-29: `go test ./...`, `go test -race ./...`, `go test -tags e2e ./e2e/`, `go vet ./...` and `GOOS=windows go vet ./...` passed on macOS. Nothing ran on Windows.

## Assumptions

- On the failing CI runs the daemon was slow to exit for the same reason as in the local reproduction. The test duration (about the normal time plus the 5s wait) fits; no CI log shows it directly.

## Non-goals

- Bounding the duration of a single running step or of the final drain and exit work, so `sync stop` can still report a timeout when they are slower than its wait.
- Changing the 5s wait of `qrtx sync stop`.

## Deferred

- `daemon-git-calls`: run fewer `git` processes per daemon pass, and check whether a Windows daemon should start with a hidden console instead of none.
- `daemon-exit-mid-step`: what the daemon does when a step outlasts its 30s wait.

## Tasks

- [x] 1.1 In `sync_daemon.go` `RunDaemon`, check for the stop file before each root's `drainRoot` and before each `daemonRootWork` function, and skip the rest of the pass when it exists. Log `stop requested: waiting for the running step` before waiting. First add `TestDaemonStopSkipsRestOfPass` (root package), which replaces `daemonRootWork` with a blocking and a recording function, queues an outbox entry while the first blocks, and checks the log line, the final send and the exit; see it fail. verify: `go test . -run TestDaemonStopSkipsRestOfPass -count=20` fails before the code change and passes after it. covers S1,S2,S4
- [x] 1.2 In `cli/daemon_test.go`, make `stopDaemonCleanup` fail with a message built by a helper from the pid, the output and error of `sync stop`, and `sync.log` of the root's state directory. verify: `go test ./cli -run TestDaemonLingerReport -count=1` passes for a git subdirectory root and a plain root. covers S3

## Validate

- [x] V1.1 `go test ./... -count=1` covers S1,S2,S3,S4

## Constitution

- C1 Rule 1 → planned here with `qrtx change new`, `propose-context` and `finish-propose` before any code change, then applied through `/sdd-apply` and filed with `/sdd-archive`. No package of this repository has a `contract.sdd.md`, so the promises stay in the archived plan.

## Review

- R1 D1,D2,Q1,Q2,K2: after its 30s wait the daemon exits while a step may still run → existing behaviour, kept; A, Q1 and Risks now state the 30s cap and its mid-step exit, filed as `daemon-exit-mid-step`.
- R2 Q3,S3, task 1.2: `sync.log` of a git-backed test is not under `root/.sdd` → Q3, S3 and task 1.2 resolve the git common directory.
- R3 K1,Q3: the log does not show what the daemon was doing → Q4, S4 and D4 add a line when it starts waiting; K1 narrowed to it.
- R4 K2: the final drain and exit work also grow with the number of roots → added to Risks and Non-goals.
- R5 Q2,K3: a change reverted or archived before the next daemon is never reported → Q2 and Risks narrowed to changes still present.
- R6 S2,S3, V1.1: the task's test did not queue an entry or exercise the cleanup message → task 1.1 queues one; task 1.2 adds a helper with its own test.
- R7 C1: archive step and contract not covered → C1 amended.
- R8 hint [sdd/changes] change.go:18 → not a conflict because the layout is unchanged.
- R9 hint [sdd/changes] cli/cli.go:142 → not a conflict because it only prints the new change's path.
- R10 hint [sdd/changes] cli/tracker.go:222 → not a conflict because it only prints a created change's path.
- R11 hint [sdd/changes] cmd/qrtx/main.go:1 → not a conflict because it is a package comment.
- R12 hint [sdd/changes] doc.go:2 → not a conflict because it documents the unchanged layout.
- R13 hint [sdd/changes] living.go:13 → not a conflict because archiving is unchanged (see R7).
- R14 hint [sdd/changes] propose_context.go:99 → not a conflict because it is a not-found message.
- R15 hint [sdd/changes] roadmap.go:180 → not a conflict because the plan has no phase files.
