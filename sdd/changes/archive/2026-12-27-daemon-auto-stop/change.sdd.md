```change
name: daemon-auto-stop
status: complete
packages: []
issues: ["kaneo:smiluj54qvzdwav45syo2mq6"]
```

## Why

The sync daemon is a long-lived process, so it keeps running the code it was started with. On 2026-12-26 a hook restarted the daemon on v0.11.69 just before `qrtx update` replaced the binary, and the old code kept running until a second `qrtx sync stop`. Several releases have had to tell users to run `qrtx sync stop` by hand, and nothing shows that a daemon is old.

The daemon now watches the program it was started from. When that file is replaced by one that works, the daemon hands over to a fresh process by itself. A daemon from before this change cannot do that, so the first heartbeat or claim of the new qrtx replaces it. Settings need no restart: the daemon reads them again while it runs, and the one it did not read again (`sync.tick`) now is. `qrtx sync status` says which version the daemon runs.

## User request

{: id="user-request"}
"would be nice to auto-stop the old daemon when update/install or a new settin is updated for the daemon."

Started from qrtx change `daemon-auto-stop`.

Tracker: `kaneo:smiluj54qvzdwav45syo2mq6` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/smiluj54qvzdwav45syo2mq6)

## Acceptance

- After `qrtx update`, `qrtx update --auto` or a plain `go install` replaces the qrtx that a daemon was started from, that daemon is replaced by one running the new file, with nobody running `qrtx sync stop`: within about 15 seconds with the default settings, plus the time of a background step that is already running.
- The first update from a release without this feature works too: the first heartbeat (outside its debounce, at most a minute) or claim of the new qrtx in a repository replaces that repository's old daemon.
- A changed `sync.tick`, `sync.interval` or `tracker:` block in `.sdd.yaml` takes effect in the running daemon with no stop and no restart.
- A missing, half-written or broken qrtx file never ends the daemon; it keeps serving on the code it has. The one exception is a file that runs `help` but whose daemon then fails: the next heartbeat or claim tries again, as after a manual stop today.
- Two different qrtx binaries used on one repository do not keep stopping each other's daemon.
- No tracker write waiting in the outbox is lost by a replacement, also while the tracker is down.
- `qrtx sync status` shows the version and the path of the running daemon, and `unknown` for a daemon from before this change.

## Requirements

- Q1 A running daemon SHALL replace itself with a process started from its own launch program once that file has been replaced, keeping sessions, claims and the state folder as they are.
- Q2 A daemon SHALL keep serving while its launch program is missing, still changing or does not start (a program that passes the trial and then fails as a daemon is left to the next heartbeat), and SHALL not restart when the file has not changed.
- Q3 A replacement SHALL wait for the background step that is running, SHALL start no further step meanwhile, and SHALL not hold up lease expiry or `qrtx sync stop`.
- Q4 A stop request that a running daemon or a waiting successor can see SHALL win over a replacement.
- Q5 A heartbeat or claim of a qrtx with this feature SHALL replace a running daemon without it, without waiting for it under the sync lock.
- Q6 Different qrtx binaries on one repository SHALL not stop each other's daemon in a loop.
- Q7 A running daemon SHALL apply changed settings of every live root without a restart, whichever root it was started from.
- Q8 A replacement SHALL lose no outbox entry.
- Q9 `qrtx sync status` SHALL show which version and program the daemon runs, adding to the present output only.
- Q10 Where no successor could be started or identified (`CI`, `QRTX_NO_DAEMON=1`, a host with its own `DaemonCommand`, no live root left on disk), a daemon SHALL behave as before this change.

## Scenarios

- S1 (Q1) WHEN the file a daemon was started from is replaced by another working qrtx while a session is live THEN with no further qrtx command `daemon.json` names a new pid, that process holds `daemon.lock`, the old process has exited, the session and its claims are still listed, and `sync.log` says the program was replaced.
- S2 (Q1) WHEN the file is replaced after the daemon process started and before it recorded the file, and both versions can be read and differ THEN the daemon replaces itself as in S1.
- S3 (Q2) WHEN the file does not change THEN the daemon keeps its pid over many checks and never starts the program for a trial run.
- S4 (Q2) WHEN the file is replaced by an incomplete one that does not run THEN the daemon keeps its pid and its leases and polling go on, the log holds one line for that file, and the trial is repeated at most once a minute; WHEN the complete file arrives THEN the daemon replaces itself.
- S5 (Q2) WHEN the file is gone, as between the two renames of an update on Windows, THEN the daemon keeps serving; WHEN a working file is there again THEN it replaces itself.
- S6 (Q3) WHEN the replacement is noticed while a background step runs THEN that step finishes, the later steps of the pass and new passes do not start, an expired lease still has its claims released, and the replacement follows the step.
- S7 (Q4) WHEN `qrtx sync stop` is requested before the handover, also during the trial run, THEN no successor starts and the daemon exits, within the 5 seconds that command waits unless a background step or the final drain takes longer, as today; WHEN the request is written after the handover while the successor starts THEN the successor obeys it and exits; WHEN `qrtx sync stop` runs while a successor waits for an old daemon to leave THEN the successor leaves without ever taking the lock.
- S8 (Q1) WHEN the successor cannot be started THEN the log says so, the old daemon takes its lock again, writes `daemon.json` and serves on, and does not try the same file again for a minute; WHEN it cannot take the lock back THEN it leaves and the next heartbeat or claim starts a daemon.
- S9 (Q5) WHEN a heartbeat or a claim finds a running daemon whose `daemon.json` lacks the new fields THEN the command returns without waiting for it, the old daemon exits, and, when it leaves within two minutes, the new daemon holds the lock with no second heartbeat; WHEN it takes longer THEN the next heartbeat or claim starts the new daemon or, if the old one still runs, asks again.
- S10 (Q5) WHEN two repositories each run an old daemon THEN the first heartbeat in one replaces only that one's daemon, and the other's is replaced by the first heartbeat there.
- S11 (Q6) WHEN an old daemon was asked to leave once, no new daemon has started since, and an old binary has started another old daemon THEN heartbeats of the same new binary leave that one running; WHEN the new binary's file has been replaced meanwhile THEN its heartbeat asks again.
- S12 (Q5) WHEN a daemon holds the lock and `daemon.json` is missing or cannot be read THEN a heartbeat stops nothing.
- S13 (Q6) WHEN two binaries with this feature at two paths send heartbeats to one repository THEN the first daemon keeps its pid, and replacing the other binary's file does not change that.
- S14 (Q7) WHEN two live worktrees set `sync.tick` to different values THEN the daemon uses the smaller, whichever it was started from; WHEN one is edited, also down from ten minutes, THEN the new value applies within about 5 seconds, the log names it and the pid stays.
- S15 (Q7) WHEN a root's `.sdd.yaml` becomes invalid, or its `sync.tick` cannot be read as a duration, THEN the last good tick of that root stays in use until the file is valid again.
- S16 (Q7) WHEN `sync.interval` or the `tracker:` block of a live root is edited THEN the next pass uses the new value and the pid stays.
- S17 (Q8) WHEN an entry is in the outbox and the tracker is down during a replacement THEN the entry is still in the outbox afterwards, the replacement did not wait for the tracker, and the successor sends it once the tracker answers.
- S18 (Q9) WHEN `qrtx sync status` runs with a new daemon THEN the text line holds its pid, start time, version and program, and `--json` always holds `proto`, `version` and `exe` beside the present keys; WHEN the daemon is an old one THEN both show the version as `unknown`, with `proto` 0 and an empty `exe`; WHEN none runs THEN `daemon` is `null` as before.
- S19 (Q10) WHEN a daemon runs with `CI` or `QRTX_NO_DAEMON=1` set, or `DaemonCommand` names another program or other arguments than `sync serve`, and its program file is replaced THEN it keeps serving; WHEN a heartbeat runs with one of those variables set THEN it stops no old daemon.
- S20 (Q10) WHEN the program was replaced and no live root is left on disk THEN the daemon starts nothing and keeps to `sync-no-stray-state`/S5: it exits with `exiting: no live sessions` once the leases end.

## Decisions

- D1 Settings are read again, not answered with a restart. The user asked for an automatic stop on a new setting; what they get is the same outcome (the new setting applies with nobody stopping anything) without the stop. Rejected: a restart when `.sdd.yaml` changes, because one daemon serves worktrees with different files, so it would restart for keys it does not use and could loop between two files, and because only `sync.tick` is fixed at start today (Observed).
- D2 The tick is the smallest `sync.tick` of the live roots that exist on disk. Each root keeps its last good value while its file is invalid; a missing file or key means the default 5s; with no usable root the present tick stays. This needs a reader that reports the error, because `loadSyncSettings` hides it. Rejected: the tick of the starting root as today, because the worktree whose hook came first decides for all; and the last file read, because the result would depend on map order.
- D3 The daemon wakes at least every 5 seconds to read the ticks, look at its program and refresh its lock, however long the tick is. Each wake also reads the live roots from `state.json` without the lock (`readSyncStateRO`), so a worktree that joins during a long tick is heard. Leases still expire and passes still start once per tick. Rejected: looking once per tick, because a tick of ten minutes would delay both by that long, and on Windows a lock not refreshed for 60 seconds can be taken over.
- D4 Each new daemon watches the one program it was started from. The path comes from `DaemonCommand` once, at the top of `RunDaemon`, and is used for the checks, the trial and the start of the successor. Rejected: calling `os.Executable()` again after a replacement, because its answer for a replaced or renamed file differs per system; and a stop sent by `qrtx update`, because it misses `go install`, `update --auto` and the daemons of other projects.
- D5 A replacement is seen by size and modification time. When either differs from the recorded value, and the new pair is the same in two checks in a row, the file must pass the trial. For the moment between process start and recording, the version in the file (`readBinVersion`) is compared with the running one (`currentVersion`) when both can be read. Rejected: `os.SameFile`, because on Windows Go reads the file id from the path when it compares, so an old record would describe the new file; and a hash of the file every 5 seconds, because it reads tens of megabytes to learn the same. A build without a version (`(devel)`) replaced within that first moment is not noticed until its next replacement.
- D6 The trial runs `<program> help` in its own goroutine, from the state folder, with the 30 second limit of `smokeBinary` and a context that a stop request cancels. It takes the place of a pass, and the file is checked again after it. A failed file is logged once and tried again at most once a minute. Rejected: `smokeBinary` in the main loop, because up to 30 seconds without lease expiry would also make `sync stop` time out; and no trial, because `go install` copies over the target where it cannot rename, so a partial file is real.
- D7 Once a replacement is waiting, a pass stops between steps as it does for a stop request, and no new pass starts until the trial or the handover is done. Rejected: waiting for a moment with no pass, because with a short tick there may be none.
- D8 The handover happens under the sync lock: check again for a stop request, pick a live root that exists and has the same state folder, remove `daemon.json`, release `daemon.lock`, start the successor, leave. Roots are tried in sorted order. If the state cannot be read, the daemon serves on and tries at the next check. If the start fails, it takes `daemon.lock` again under `daemon.guard`, writes `daemon.json`, treats the file as refused (D6) and serves on; it leaves only when the lock cannot be taken back. Rejected: starting the successor before releasing the lock, because the new file may be any version, also an older one that leaves at once when the lock is held.
- D9 The handover sends nothing to the tracker. Entries leave the outbox only after the backend confirms them, no step is running at that point, and the successor's first pass drains. Rejected: a drain under the sync lock, because heartbeats wait one second for that lock and a tracker call may take its whole timeout; and a drain before it, because a tracker that is down would hold up the replacement for nothing. A normal exit and `sync stop` keep their final drain.
- D10 The daemon starts its replacement itself instead of leaving that to the next heartbeat. Expiry, drains and polling pause only for the start of a process (well under a second, plus the first tick). Leaving it to the heartbeat would pause them until the next prompt or tool call, up to the rest of the lease (one hour) in an idle session. The price is that the successor inherits the old daemon's environment (Non-goals). When the start fails, the old daemon serves on (D8). Rejected: exit and wait for a heartbeat.
- D11 A successor is started with `QRTX_DAEMON_SUCCESSOR=1` in its environment, which it reads and clears at start. It means two things: keep a stop file that is already there (a normal start removes it), and, while a daemon from before this change holds the lock, try again for up to two minutes. It leaves at once when a daemon with the new fields holds the lock. Rejected: a new flag for `sync serve`, because hosts supply the arguments through `DaemonCommand`; and removing the stop file as today, because a stop written during the handover would be erased.
- D12 A new daemon is recognised by a `proto` number that is always written to `daemon.json`, next to `version` and `exe`. Rejected: an empty `version` as the sign of an old daemon, because a new development build can have none and would be stopped.
- D13 `daemon.json` is written with a rename, and it is written and the stale stop file is removed while `daemon.guard` is still held. The stale `daemon.json` is deleted first, also under the guard, and a failed write is logged. `daemonRunning` takes the same guard, so whoever sees a new daemon running sees its own `daemon.json` or none. A missing or unreadable file means "not known", and nothing is stopped. Rejected: treating a missing file as an old daemon, because a new one that could not write it would be stopped.
- D14 The heartbeat or claim that finds an old daemon starts a waiting successor (D11), writes the stop file and returns. The successor tries the lock only once `daemon.json` no longer names the replaced daemon (an old daemon removes it as it leaves), because on Windows a lock not refreshed for 60 seconds is taken over while its owner lives, and an old daemon does not refresh it while it ends a step or drains. It leaves without taking the lock once `daemon.replaced` is gone, which `StopDaemon` removes along with writing `stop`. It takes the lock as soon as the old daemon leaves, so polling pauses only while the old daemon ends its running step (at most 30 seconds) and its final drain, and for one retry of the lock. A drain against a tracker that hangs can outlast the successor's two minutes; then the next heartbeat or claim takes over (S9, D15). Rejected: waiting in the command, because it holds the sync lock that the old daemon needs to leave, which is a deadlock; and writing only the stop file and letting the next heartbeat start the new daemon, because polling would pause until then (up to the rest of the lease), every command would need to skip its debounce meanwhile, and an old binary's heartbeat could start another old daemon first.
- D15 The request is recorded in `daemon.replaced` (pid and start time of the old daemon, and the path, size and modification time of the asking program). It is a note about a past request and nobody holds it: `daemon.lock` is held by the running daemon, `daemon.guard` for the moment of a start or a probe, `daemon.json` describes the running daemon and goes with it, and `stop` is the request itself, which the old daemon deletes. None of them keeps the old daemon's pid after it has left, so none can be reused. A heartbeat or claim reads and writes it under the sync lock, by temporary file and rename. Outside that lock, a waiting successor reads it, and a starting daemon and `StopDaemon` remove it; a waiting successor takes only a missing record as cancelled and keeps waiting on one it cannot read. Two rules follow from an existing record. The same old daemon (pid and start time) is asked again only once the record is over two minutes old, whoever asks. A different old daemon is left alone by the same asking program, and another asking program (another path, or a file replaced since) may ask, so a later, fixed release is not held back by the record of a broken one. `StopDaemon` removes the record first, before it looks for a running daemon and before it writes `stop`. Rejected: a permanent record, because going back to an old release and forward again would leave the old code running; and no record, because a new daemon that cannot start would let an old and a new binary alternate for ever.
- D16 No heartbeat ever stops a daemon that has the new fields, whatever its version. With two new binaries the first daemon serves until its sessions end or its own file is replaced. Rejected: "the newer version wins", because development builds have no order and a tool that pins an older qrtx would fight with it.
- D17 A daemon replaces itself only when `DaemonCommand` names the running executable with exactly `sync serve`, and neither `CI` nor `QRTX_NO_DAEMON=1` is set. Rejected: watching any program, because `help` and the version comparison mean nothing for a host's own launcher and could restart it for ever.
- D18 With live leases but no live root on disk the daemon serves on instead of exiting. Rejected: exiting, because `sync-no-stray-state`/S5 promises that such a daemon leaves when the leases end, and no successor can be started without a folder.

## Risks

- A fault in the check restarts the daemon in a loop → a restart needs a changed file (D5) and a passed trial, the successor records the file it was started from, and S3 counts restarts.
- An old and a new binary take turns → D15 and D16, tested by S11 and S13.
- A new qrtx passes `help` but its daemon fails → same as today after a manual stop: the next heartbeat tries again, and `sync.log` has the error.
- The daemon's timing makes tests flaky → every wait polls for a condition with a long limit, the daemon tests use a 100ms tick, and no test asserts an upper time other than the 5 seconds of `sync stop`.
- Windows behaviour is not proven on Windows, because CI runs no Windows suite → the missing-file step runs as a unit test on every system and the package is built with `GOOS=windows`; the plan promises no more than that.
- The branch `daemon-auto-stop` tracks `origin/main`, so a plain `git push` could aim at main → push with `git push origin daemon-auto-stop`.

PRs: one for the change

Deploy: one binary; no data moves. Old daemons and new binaries share a state folder until each repository's first heartbeat or claim, and old daemons in idle repositories leave when their leases end. Old binaries ignore the new keys of `daemon.json` and the `daemon.replaced` file, and keep using a running new daemon as they do now.

Rollback: install the older release. A running new daemon sees that its file was replaced and starts the older version's daemon, which ignores `QRTX_DAEMON_SUCCESSOR`. A new daemon started from another path needs `qrtx sync stop` once. The leftover `daemon.replaced` is harmless.

## Observed

- Reproduced on 2026-12-26 with a copy of the v0.11.72 binary in a temporary repository: after `mv` put another file over the copy, `qrtx sync heartbeat` and `qrtx sync status` still showed the daemon with its first pid. A stop file written by hand made it exit within half a second (`exiting: stop requested` in `sync.log`). `qrtx help` took 11 ms.
- `src/core/sync_daemon.go` `RunDaemon` loads the settings once, from its starting root, and uses only `set.Tick` after that; the interval appears only in the log line. `src/core/sync_watch.go` `pollRoot` calls `loadSyncSettings` and `OpenTracker` on every pass. `src/core/sync.go` `Heartbeat` and `Claim` read the lease in the client. So of the `sync:` keys only the tick is fixed.
- `src/core/tracker_open.go` `OpenTracker` reads the tracker settings from disk each time, and plugins are separate processes. What a daemon does keep: its environment; `tokenCache` in `src/core/tracker_exec.go` until a token's expiry; `kcTimedOut` in `src/core/login_store.go` until it exits; git lookups for up to 30 seconds (`docs/sync.md`).
- `loadSyncSettings` in `src/core/sync.go` returns the defaults both for a file it cannot parse and for a duration it cannot parse.
- `readSyncStateRO` in `src/core/sync_watch.go` reads `state.json` without the sync lock. `StopDaemon` in `src/core/sync_daemon.go` returns at once when no process holds `daemon.lock`, else writes the stop file and waits; `src/core/cli/sync.go` `stop` is its only non-test caller.
- `src/core/lock_windows.go` `tryCreateLock` takes over at once a lock whose owner has exited, and after 60 seconds without a refresh also a lock whose owner lives.
- `ensureDaemonLocked` returns `false, nil` with `CI`, `QRTX_NO_DAEMON=1` or `--no-daemon`, and calls `DaemonCommand` itself; its caller holds the sync lock.
- Every normal exit of `RunDaemon` takes the sync lock with no time limit, so a command that waited for the exit while holding that lock would never return. `syncLockWait` gives heartbeats one second for it.
- `RunDaemon` removes the stop file and writes `daemon.json` after it has released `daemon.guard`, with `os.WriteFile`. `daemonRunning` takes the guard to probe the lock.
- `drainRoot` calls the tracker. The final drain runs before the sync lock is taken. `src/core/tracker_outbox.go` `DrainOutbox` removes an entry from `outbox.jsonl` only after the backend confirmed it or it was dropped on purpose.
- `runRoots` already stops between steps on a stop request (`daemon-stop-latency`/S1), tested in `src/core/sync_daemon_stop_test.go`.
- `src/core/self_update.go` `SelfUpdate` renames the new file over the old one, and on Windows renames `qrtx.exe` to `qrtx.exe.old` first, so the path is empty for a moment. It removes a leftover `.old` at the start of each later run and again before the rename; while an old daemon still runs from that file on Windows the removal fails, so a daemon that leaves also frees it. `smokeBinary` runs `<file> help`.
- `src/core/cli/update.go` hands over to the new binary only for a plain `qrtx update`; `update --auto` and `--check` do not. `qrtx install` (`src/core/install/install.go`) writes skills and hooks and does not replace the binary.
- Go 1.27's `go install` copies onto the target instead of renaming when the source is in the build cache, on Windows, or when the folder has the setgid bit (`moveOrCopyFile` in the Go source), so a partly written file can be seen.
- `help` has no side effects that matter here: `Maintain` in `src/core/cli/plugin.go` and `maintainHeal` in `src/core/cli/install.go` skip it, `src/qrtx/main.go` only builds an index object, and `src/core/cli/telemetry.go` records only the commands on its list.
- `readBinVersion` in `src/core/plugin_install.go` returns an error for a build without a version; `currentVersion` may be empty or `(devel)`.
- `src/core/sync_daemon.go` `ReadSyncStatus` returns `DaemonInfo` with `pid`, `started` and `root`; `src/core/cli/sync.go` prints `daemon: running (pid … since …)`. The golden `src/core/testdata/golden/sync_status.json` has `"daemon": null`, so it does not change. `src/core/e2e/harness_test.go` reads `pid` from `daemon.json`.
- `src/core/lock_windows.go` lets a lock file older than 60 seconds be taken over; the daemon refreshes it once per tick only.
- `src/core/propose_score_test.go` and `src/core/cli/main_test.go` set `QRTX_NO_DAEMON=1` for in-process tests, whose `os.Executable` is the test binary. `src/core/cli/daemon_test.go` runs the built binary with that variable removed. Several tests count or look for `started (` in `sync.log`.
- `.github/workflows/ci.yml` runs only tests with names such as `TestDaemon…` and `TestSync…` under `-race` in these two packages.
- `docs/sync.md` tells users to run `qrtx sync stop` once after upgrading (section "The daemon"); its status row and the Files table do not mention a version. `docs/config.md` describes the binary step of `qrtx update`.
- `refreshLock` and `tryLockFile` live in `src/core/lock_unix.go` and `src/core/lock_windows.go`; `scripts/changelog-collect.sh` checks the fragments and `scripts/shorttest` runs the short suite. `GOOS=windows go vet ./src/core` is clean today.
- The change adds the files `src/core/sync_daemon_program.go`, `src/core/sync_daemon_program_test.go`, `src/core/sync_daemon_info_test.go`, `src/core/sync_daemon_tick_test.go`, `src/core/sync_daemon_legacy.go`, `src/core/sync_daemon_legacy_test.go` and `changelog.d/daemon-auto-stop.md`; the state file `daemon.replaced`; the variables `QRTX_DAEMON_SUCCESSOR` and `QRTX_DAEMON_REPLACES`; the keys `proto`, `version` and `exe` in `daemon.json`; and among its tests `TestDaemonInfoWrittenUnderGuard`, `TestDaemonTickOtherSettings`, `TestDaemonProgramOutbox`, `TestDaemonReplacedBinary`, `TestDaemonTwoBinaries`, `TestDaemonLegacyTwoRepos` and `TestDaemonInfoWriteFails`, and the test cases `SpawnFails`, `AskedAgain` and `StopDuringWait`.

## Assumptions

- "Update/install" means that the qrtx binary was replaced: `qrtx update`, its background form or `go install`. `qrtx install` alone leaves the binary as it is, so it has nothing to stop.
- "A new setting for the daemon" means the `sync:` and `tracker:` keys of `.sdd.yaml`. Applying them without a stop meets the wish (D1).
- About 15 seconds is quick enough: two checks 5 seconds apart, the trial and a start.
- A restart after the same file was written again (a new modification time) is acceptable; it happens once per write.
- The caller settled the scope and asked for no question; the plan still needs the user's go-ahead for its phases.

## Non-goals

- Applying a changed environment (`PATH`, `QRTX_*`, token variables). A daemon keeps the environment of the command that started it, and a successor inherits it. `qrtx sync stop` and the next heartbeat pick up the new one.
- Making the daemon forget a cached token before it expires, or a keychain that timed out, when a login changes.
- Following an install path that goes away for good, such as a versioned folder of a package manager on Linux: that daemon serves until its leases end or it is stopped.
- A guarantee for a `qrtx sync stop` typed in the moment of a handover when no daemon holds the lock (under a second): it can answer `not running`. Running it again stops the new one. A `sync stop` of an old binary does not remove `daemon.replaced`, so it can leave a waiting successor to start.
- An empty outbox or exactly one send per entry. The promise is that no entry is lost (S17).
- Replacing old daemons in repositories where no new qrtx command runs; they leave when their leases end.
- Telling a host program that embeds an older qrtx library from an old qrtx: its `daemon.json` looks the same, so the new qrtx replaces that daemon once with a plain `sync serve`, which lacks what the host adds. A host on the new library is left alone (D16).
- Choosing the newer of two daemons (D16).
- Restarting the telemetry daemon or other background helpers.

## Deferred

(None.)

## Tasks

### Phase Daemon identity and status
{: id="phase-01" status="accepted" file="phases/01-identity-and-status.md"}

### Phase Settings without a restart
{: id="phase-02" status="accepted" file="phases/02-live-settings.md"}

### Phase Replace itself after an update
{: id="phase-03" status="accepted" file="phases/03-self-replacement.md"}

### Phase Old daemons and docs
{: id="phase-04" status="accepted" file="phases/04-old-daemons-and-docs.md"}

## Validate

- [ ] V1.1 `go test ./src/core -run '^TestDaemon(Info|Status)' -count=1` passes; covers S12,S18
- [ ] V1.2 `go test ./src/core -run '^TestDaemonTick' -count=1` passes; covers S14,S15,S16
- [ ] V1.3 `go test ./src/core -run '^TestDaemonProgram' -count=1` passes; covers S2,S3,S4,S5,S6,S7,S8,S17,S19,S20
- [ ] V1.4 `go test ./src/core -run '^TestDaemonLegacy' -count=1` passes; covers S7,S9,S10,S11,S12,S19
- [ ] V1.5 `go test ./src/core/cli -run '^(TestDaemonReplacedBinary|TestDaemonTwoBinaries|TestDaemonStatus|TestDaemonTwoRoots|TestJSONGolden.*)$' -count=1` passes; covers S1,S13,S18
- [ ] V1.6 `go test -race ./src/core -run '^(TestDaemon|TestRunDaemon)' -count=1` passes; covers S6,S7
- [x] V1.7 manual: in a temporary repository with its own copy of the v0.11.72 binary, start its daemon, put the new build over that copy and send one heartbeat; `sync status` shows a new pid and the new version with no `sync stop`, and `sync.log` shows the old daemon's exit before the new one's start; covers S9

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → the PRs line in Risks; the archive goes on the same branch.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.6 name one package with a `-run` filter; V1.7 is manual.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → the build uses Edit and Write, and tests run as their own calls.
- C5 Rule 5: Long test runs go in the background → V1.6 and the short suite of task 4.6 run in the background.
- C6 Rule 6: Leave no empty or useless folders → V1.7 removes its repository, binaries and daemon; tests use `t.TempDir()`.
- C7 Rule 7: One go-ahead per change between plan and PR → the phases stay `review` until the user's one go-ahead, which names push and PR.

## Review

- R1 Q2,A4,S8,D8,D10 a failed start after the lock was released left no daemon, against "keeps serving" → D8 takes the lock back and serves on; S8, D10 and task 3.4 changed; A4 and Q2 name the case of a program whose daemon fails.
- R2 D14,S9,task 4.1 on Windows the waiting successor would take over the 60-second-old lock of a living old daemon that is draining → D14: it tries only once `daemon.json` no longer names that daemon; task 4.1 tests an aged lock.
- R3 D15,RB,A2 the record of a failed replacement never expired, so a fixed release left the old daemon running → D15 records the asking program and a different one asks again; S11 and task 4.2 changed.
- R4 Q4,D11 `sync stop` could lose to a waiting successor → `StopDaemon` removes `daemon.replaced` and the successor leaves (D14, S7, tasks 4.1, 4.2); Q4 and Non-goals narrowed to what is left.
- R5 D13 a failed write of `daemon.json` left the stale old file readable, so a new daemon would be stopped → D13 deletes it first under the guard; task 1.2 changed.
- R6 D2,D3,S14 a worktree joining during a long tick stayed unknown until the tick ended → D3 and task 2.3 read the live roots at each wake.
- R7 V1.3 claimed S13, which only the `cli` tests prove → S13 removed from V1.3; V1.5 keeps it.
- R8 S18 omitempty-vs-presence on `version` → not a conflict: the tagged field is in `PluginInfo`, and `DaemonInfo` gets no `omitempty` (task 1.1).
- R9 D15 existing-siblings, `daemon.replaced` beside `daemon.guard` → not a conflict: neither guard, lock, info nor stop file can remember which daemon was asked (D15).

## Gaps

- G1 D5 the text asked for both size and time to differ, so a new file of the same size would be missed → applied: either one differing is enough.
- G2 S7 promised an exit within 5 seconds also while a background step runs, which `sync stop` does not reach today → applied: S7 names that case.
- G3 D14 did not say how long polling pauses while an old daemon is replaced → applied: its running step, its final drain and one lock retry.
- G4 D3 on Windows a tick over 60 seconds already lets another process take the daemon's lock → applied: the wake every 5 seconds refreshes it (task 2.3).
- G5 S9 an old daemon killed after the request leaves `daemon.json`, so the waiting successor never tries the lock → none: it gives up after two minutes, and the next heartbeat starts a daemon, which removes the leftovers.
- G6 S1 a heartbeat in the moment of the handover can start a second daemon → none: both try the lock, one leaves, as with two first heartbeats today (`TestDaemonAutostart`).
- G7 D10 a successor keeps the old environment → none: the old daemon had it too; named in Non-goals and in the docs (task 4.4).
- G8 Scope the telemetry daemon has the same weakness after an update → none: outside the request, named in Non-goals.
