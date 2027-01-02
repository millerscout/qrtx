```change
name: sync-daemon-idle-cpu
status: complete
packages: []
issues: ["kaneo:tlxd4wrk1y9jmfvwimmt1v3p"]
```

## Why

Each `qrtx sync serve` uses a steady share of a CPU core while nothing changes. Every tick it parses the whole sync state several times, parses the whole event log to learn its last number, rewrites nothing under the lock, and walks the same worktrees once per live session. The cost grows with the number of task files, events and sessions, so the busiest projects pay most. The daemon will remember what it parsed until the file changes, open a transaction only when there is something to write, and walk a project once per tick.

## User request

{: id="user-request"}
Fix `qrtx sync`: two `qrtx sync serve` processes each use a steady 9% or so of a CPU core on the user's Mac while idle. Cut that idle cost in `src/core/sync.go`, `src/core/sync_watch.go` and `src/core/sync_daemon.go` without changing which events other sessions receive, or when.

## Acceptance

- While no task file, lease or state changes, a daemon tick between two tracker polls parses `state.json` and `events.jsonl` zero times and walks each project's worktrees once, however many sessions are live.
- A ticked task checkbox, an ended lease and a changed tracker card still reach other sessions within the same tick or poll interval as before.
- A tracker that cannot be reached is asked again once per `sync.interval`, not on every tick.

## Requirements

- Q1 An idle daemon tick between two tracker polls SHALL parse neither the sync state nor the event log, and SHALL open no sync transaction.
- Q2 The daemon SHALL scan the task files of one project once per pass, however many of its worktrees have live sessions.
- Q3 The daemon SHALL emit the same task, lease and claim events as before, once each, on the tick that first sees the cause.
- Q4 The next event number SHALL be the one a full read of `events.jsonl` gives, whatever the end of the log looks like.
- Q5 A failed tracker poll SHALL be tried again after `sync.interval`, and SHALL not count as a first poll.

## Scenarios

- S1 (Q1) WHEN two watch passes and ticks run with nothing changed THEN the second parses no state, reads no events and opens no transaction.
- S2 (Q2) WHEN four worktrees of one repository have live sessions THEN one pass scans the project once, and a subproject with its own scope is scanned as well.
- S3 (Q3) WHEN a checkbox is ticked in one worktree while several have live sessions THEN exactly one `task_progress` event names that worktree.
- S4 (Q3) WHEN another process writes `state.json` between two ticks THEN the next tick uses the new content.
- S5 (Q3) WHEN a lease ends while `state.json` is unchanged THEN the next tick removes the session and emits `claim_expired` for its claims.
- S6 (Q3) WHEN a task file or its worktree is removed THEN its stored entry goes on the next pass, and entries of another subproject stay.
- S7 (Q4) WHEN the log ends in a blank line, a torn line, an invalid line, or a line longer than one read block THEN the last number equals that of a full read, and an empty or missing log gives 0.
- S8 (Q5) WHEN a poll fails and passes run again within the interval THEN the tracker is not asked; after the interval, or once the root's `.sdd.yaml` changed, it is asked once more.
- S9 (Q5) WHEN the first poll of a project fails and a later one succeeds THEN no `remote_change` is emitted and `last_poll` holds only the successful one.
- S10 (Q5) WHEN one worktree's tracker settings are broken and another worktree's are good THEN the good one is still polled.
- S11 (Q3) WHEN `state.json` cannot be parsed THEN the daemon reports it on each tick as before and keeps running.

## Decisions

- D1 The daemon keeps the last parsed state in memory, per state directory, and reuses it while the file is the same one (`os.SameFile`, modification time and size, taken before the read). Every writer replaces the file by rename, so a write always gives another file. A mutex guards the memory, and what it hands out is never changed: a new parse replaces it. Only the daemon loop, `watchRoot` and `pollRoot` use it, and they only read it. Rejected: caching inside `readSyncStateRO`, because its other callers may change what they get.
- D2 The tick's transaction runs only when the state file is another one than at the last tick's transaction, a lease in it has ended, no session is live, or it is missing or unreadable. So claims an older qrtx wrote are still migrated on the next tick. Rejected: always opening it, because it parses both files to change nothing. The locked check before the daemon exits stays as it is.
- D3 `watchRoot` compares its scan with the remembered state and opens a transaction only for a new file, a changed modification time, a changed root or an entry to drop; the transaction repeats the comparison under the lock. Rejected: trusting the unlocked comparison, because another process may have written in between.
- D4 The scan runs once per pass for each state directory and `syncScope`, as a separate list of per-scope work in `runRoots`. Rejected: once per state directory, because subprojects of one repository share it.
- D5 `lastEventSeq` reads blocks from the end of the log until it finds the last line that parses, and calls `readEvents` when it finds none within that function's 16 MiB line limit, so an oversized line fails as before. Rejected: storing the number in `state.json`, because an older qrtx that appends events would not update it.
- D6 The time of a failed poll is kept in the daemon's memory, per state directory, scope and content of the root's `.sdd.yaml`: worktrees with the same settings share one wait, and an edit of the file ends it. Rejected: stamping `last_poll`, because it marks the first poll, so the next success would announce every card; per scope alone, because one worktree's broken settings would stop another's poll; per root, because every worktree would ask the same unreachable tracker.
- D7 The tick stays at 5 seconds. Rejected: a longer default, because every session would hear about progress later.

## Risks

- A remembered state is changed by mistake and hides a later write → only three callers get it, none assigns to it, and the race detector runs the new tests.
- Existing tests count passes through `daemonRootWork` → that list stays and still runs for every root; only the scan moves to the per-scope list.
- Time-based checks are noisy on a loaded machine → the tests count parses, transactions and scans, not time.

PRs: one for the change

Deploy: n/a (no file format changes; old and new daemons read and write the same files)

Rollback: n/a (nothing persists; installing the former version restores the former behaviour)

## Observed

- `ps` on one Mac, two busy projects: the daemon of project A used 1.2 s of CPU in about 14 s, and had used 6:43 in 71 minutes; that of project B 4:45 in 63 minutes.
- Their state: 642 KB and 5088 events with 4 live roots; 2172 KB and 38 KB of events with 1 live root. Timed on copies, on a busy machine: parsing the state 5 ms and 27 ms, `lastEventSeq` 16 ms and 4 ms, an empty transaction 37 ms and 48 ms, the worktree scan 39 ms and 101 ms.
- `src/core/sync_daemon.go` `runDaemon` reads the state on each wake and opens a transaction on each tick; `runRoots` then runs `watchRoot` and `pollRoot` for every live root.
- `src/core/sync_watch.go` `watchRoot` reads the state, scans every worktree of the repository and always calls `withSync`; `pollRoot` reads the state to learn `LastPoll`, and returns on a failed list without recording it. The sync logs hold 757 failed polls of one root.
- `src/core/sync.go` `syncTxLocked` parses `state.json`, calls `lastEventSeq` (which parses all of `events.jsonl`), and encodes the state again; it replaces the file by rename only when the bytes differ. `trimEventsLocked` also replaces by rename.
- `src/core/tracker_autoland.go` `autoLand` keeps its own stamp in `autoland.json`, so it already waits between runs, and it stamps a failed run too.
- `src/core/sync_watch_test.go`, `src/core/sync_scope_test.go` and `src/core/sync_test.go` cover the events of the watch and poll that must not change.

## Assumptions

- The remaining cost is the scan itself: about 40 ms and 100 ms per tick on these two projects.

## Non-goals

- No change to the tick, the interval, the events or any file format.
- No change to what a working tracker poll costs: it still opens one transaction per `sync.interval` to record `last_poll`.
- No promise of a CPU figure: the check is the work done per tick.

## Deferred

- Scanning quiet worktrees less often. It needs care: an entry that a pass does not see is dropped, so a partial scan would lose events.

## Tasks

- [x] 1.1 `src/core/sync.go`: `lastEventSeq` reads from the end of the log (D5); the tests of every task are in `src/core/sync_idle_test.go`. covers S7. verify: `go test ./src/core -run '^TestLastEventSeq' -count=1`
- [x] 1.2 `src/core/sync_watch.go`: a remembered state for the daemon, used by `watchRoot` and `pollRoot` (D1). covers S4. verify: `go test ./src/core -run '^TestDaemonState' -count=1`
- [x] 1.3 `src/core/sync_watch.go`: `watchRoot` opens a transaction only when the scan differs (D3). covers S1,S3,S6. verify: `go test ./src/core -run '^TestWatch' -count=1`
- [x] 1.4 `src/core/sync_daemon.go`: the tick's transaction only when due, and per-scope work once per pass (D2, D4). covers S1,S2,S5,S11. verify: `go test ./src/core -run '^TestDaemonIdle' -count=1`
- [x] 1.5 `src/core/sync_watch.go`: a failed poll waits for the interval (D6). covers S8,S9,S10. verify: `go test ./src/core -run '^TestPoll' -count=1`
- [x] 1.6 `changelog.d/sync-daemon-idle-cpu.md` and the daemon section of `docs/sync.md` (retry after a failed poll). verify: `scripts/changelog-collect.sh --check`

## Validate

- [x] V1.1 `go test ./src/core -run '^(TestLastEventSeq|TestDaemonState|TestDaemonIdle|TestWatch|TestPoll)' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11
- [x] V1.2 `go test ./src/core/cli/ -run '^TestGitCalls' -count=1` covers S2
- [x] V1.3 `go test -race ./src/core -run '^(TestDaemonState|TestDaemonIdle)' -count=1` covers S1,S4

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is finished before the code is edited.
- C2 Rule 2: plan, code and archive in one PR → one branch, `sync-daemon-idle-cpu`, from `origin/main`.
- C3 Rule 3: Validate lines are targeted → both use a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool → edits use Edit or Write, and tests run on their own.
- C5 Rule 5: Long test runs go in the background → `go run ./scripts/shorttest` runs in the background.
- C6 Rule 6: Leave no empty or useless folders → the worktree is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → asked once, naming push, PR and the account.
- C9 Rule 9: Sync the base before the PR → `qrtx change sync-base` runs after the archive commit when `pr_sync` is set.

## Review

- R1 Q1 S1 a successful poll still opens a transaction every interval → Acceptance and Q1 now say "between two tracker polls", and Non-goals names the poll.
- R2 D1 the loop and the pass goroutine share the remembered state, which is a data race → D1 adds a mutex and hands out only states that never change.
- R3 D2 Q3 claims rewritten by an older qrtx would wait for a heartbeat → D2 also opens the transaction when the state file is another one.
- R4 D5 Q4 a line over 16 MiB makes `readEvents` fail while a tail read would not → D5 falls back to `readEvents`.
- R5 S2 D4 tests count passes through `daemonRootWork` → the list keeps running for every root; named in Risks.
- R6 S3 the `worktree` field at `src/core/sync_daemon.go:653` is omitempty → not a conflict because a scanned worktree always has a path.
- R7 S3 the `worktree` field at `src/core/sync.go:55` is omitempty → not a conflict because a scanned worktree always has a path.
- R8 S3 the `worktree` field at `src/core/sync.go:62` is omitempty → not a conflict because it is the session record, which this change does not write.
- R9 S3 the `worktree` field at `src/core/sync.go:75` is omitempty → not a conflict because it is the claim record, which this change does not write.
- R10 S8 D6 found in apply: `TestDaemonTickOtherSettings` failed, because waiting out the interval broke the promise that edited tracker settings are used while the daemon runs → D6 and S8 end the wait when `.sdd.yaml` changes.
- R11 S2 D4 found by the critic: a worktree that lost its `.git` has the project's scope and could take its scan → D4 adds the state directory to the key.
- R12 S8 D6 found by the critic: each worktree asked the same unreachable tracker once per interval → D6 shares the wait between worktrees with the same settings.

## Gaps

- G1 Tasks no changelog fragment or docs line was planned → applied: task 1.6.
- G2 Tasks nothing exercised the shared memory under the race detector → applied: V1.3.
- G3 Scope the scan still walks every worktree on each tick → deferred: Deferred section.
