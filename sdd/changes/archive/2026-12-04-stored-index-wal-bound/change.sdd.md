```change
name: stored-index-wal-bound
status: complete
packages: []
```

## Why

The stored code index (`storedindex.go`, shipped in #85) keeps `.qrtx/index.db` in SQLite WAL mode. Under file churn the write-ahead log (`index.db-wal`) grows with every run and is never reclaimed: 37.8 MB after 40 runs on a database that stays 1.5 MB. Nothing closes the database on a normal exit, and the one large refresh transaction is not followed by a checkpoint that truncates the log. A developer who runs qrtx all day would carry a log many times the size of the index, in every checkout. The fix is to truncate the log after a refresh that grew it, and to cap what a reset leaves behind.

## User request

{: id="user-request"}
Check whether the stored index's WAL grows without bound, and if it does, plan a fix in `storedindex.go` as its own change in its own worktree.

## Acceptance

- After many refreshes with file churn, `.qrtx/index.db-wal` stays at or below `walLimit` plus one refresh's own writes when no other process holds a read, and the database file stops growing once it reaches its churn peak.
- Lookups return the same hits as before: `go test . -run TestStoredIndex` passes unchanged.
- A refresh that cannot checkpoint (another qrtx process holds a read) still succeeds, and the log is truncated by the next refresh that writes.

## Requirements

- Q1 The stored index SHALL keep the WAL file at or under a fixed size after each successful refresh whenever no other process holds a read on the database.
- Q2 A refresh SHALL NOT fail, change its hits or print a warning because a checkpoint could not complete.
- Q3 A refresh that wrote nothing, or left a small log, SHALL NOT pay for a checkpoint.
- Q4 The change SHALL NOT alter the database schema, its `user_version` or the files written next to it.

## Scenarios

- S1 (Q1) WHEN one index is refreshed 40 times, each after most of 30 files changed, THEN `index.db-wal` is with no reader held, never larger than `walLimit` plus the data that single refresh wrote, and the database file is no larger after refresh 40 than after refresh 10.
- S2 (Q2) WHEN a second connection holds a read open while the refresh finishes THEN the refresh returns no error, `ready()` returns the database, and the index prints nothing to stderr.
- S3 (Q2) WHEN the read in S2 is released and the next refresh runs THEN the log is truncated at the end of the next refresh that writes (a refresh that writes nothing does not checkpoint, S4).
- S4 (Q3) WHEN a refresh finds no changed file THEN no checkpoint runs, and the log file is untouched.
- S5 (Q4) WHEN a database written before this change is opened THEN it opens without a rebuild, the stored files table is unchanged and `PRAGMA user_version` still reads 1.

## Decisions

- D1 Inside `refresh`, right after `tx.Commit` (so the corruption-retry path in `ready` and `recover` run it too), stat `index.db-wal`; when it is larger than `walLimit` (1 MiB), run `PRAGMA wal_checkpoint(TRUNCATE)` and ignore its error. Rejected: checkpointing after every refresh, because a refresh that changed nothing writes nothing and would pay an fsync for no gain (S4). Rejected: closing the database on exit, because qrtx has no shutdown hook for the index and a killed process would still leave the log.
- D2 Add `journal_size_limit(4194304)` to the connection pragmas as a backstop. Rejected: relying on it alone, because SQLite trims the file only when the log is reset after a completed checkpoint, which a held reader or a killed process can postpone. Task 1.1 records frame count and file size separately; if frames are reused and only the file stays large, this pragma may do most of the work and D1 stays as the guarantee.
- D3 Ignore checkpoint errors, including `SQLITE_BUSY`. Rejected: warning or failing, because a held read from another qrtx process is normal and the next refresh retries (S2, S3).
- D5 Run the checkpoint with `PRAGMA busy_timeout(200)` set just before and the configured value restored after. Rejected: the full 2000 ms, because the checkpoint runs under `ix.mu`, so a slow reader in another process would stall every lookup in this one for 2 s on each refresh.
- D4 Keep `wal_autocheckpoint` at its default of 1000 pages. Rejected: lowering it, because the one large refresh transaction is the source of the growth and a lower trigger does not shrink a transaction that is already one commit.

## Risks

- `wal_checkpoint(TRUNCATE)` waits for readers up to `busy_timeout` (2000 ms), so a slow reader in another process could stall every lookup (the checkpoint runs under `ix.mu`) on each throttled refresh → D5 cuts the wait to 200 ms and D3 ignores the result; the existing write path waits on the write lock, not on readers, so this wait is new and is bounded by D5.
- The 1 MiB threshold is a guess → it is one constant, `walLimit`, and S1 asserts the bound, so a wrong value shows as a failing test, not as silent growth.

Deploy: n/a (an on-disk cache in a git-ignored directory; the new code opens existing databases unchanged and old code opens the new ones, since WAL mode and the schema are the same).

Rollback: n/a (revert the commit; the cache rebuilds or is deleted with `.qrtx/`).

## Observed

- `storedindex.go:363-381` `connect` sets `busy_timeout`, `journal_mode(WAL)` and `synchronous(NORMAL)` and no `journal_size_limit`; `db.Close()` is called only in `fail` (`:291-296`) and `rebuild` (`:338-342`), never on a normal exit. `refresh` ends with `tx.Commit()` and no checkpoint (`:509-668`). `ready` calls `refresh` and sets `lastRefresh` (`:262-288`).
- `cmd/qrtx/main.go:15` is the only production caller of `NewIndex`, and it never closes it.
- Measured earlier in this session on a scratch repository (deleted afterwards): the WAL grew about 0.9 MB per run, 37.8 MB after 40 runs, the database stayed 1.5 MB, and `PRAGMA wal_checkpoint(TRUNCATE)` reclaimed the whole log. `wal_autocheckpoint` read 1000. Task 1.1 reproduces this as a test before the fix.
- `storedindex_test.go` has `newTestIndex` (`refreshEvery = 0`) and `writeIdxTree` helpers, plus `TestStoredIndexConcurrent` (`:403`) and `TestStoredIndexLockedFallsBack` (`:365`) as examples of holding a second connection.

## Assumptions

- The growth comes from the refresh transaction and the missing close, not from query traffic. Task 1.1 shows whether the churn test reproduces it before the fix.
- A refresh after a few edited files writes less than `walLimit`, so the checkpoint runs only after large refreshes or accumulated growth. Task 1.1 records the bytes a one-file and a 30-file refresh write, and `walLimit` is set from them.

## Non-goals

- Closing the database on exit or adding a shutdown hook.
- Changing the schema, the ranker or the refresh throttle.
- Vacuuming the main database file.

## Deferred

(none)

## Tasks

- [x] 1.1 Add `TestStoredIndexWALBounded` in `storedindex_test.go`: 40 refreshes with churn over 30 files, assert the log size after each refresh and the database size at the end; record frame count (`wal_checkpoint` return values) apart from file size, and bytes written by a one-file and a 30-file refresh; run it on the unchanged code first and record the failure (`covers S1`; verify: `go test . -run TestStoredIndexWALBounded`)
- [x] 1.2 In `storedindex.go` add `walLimit`, the `journal_size_limit` pragma in `connect`, and a `trimWAL` call after the commit in `ready` that stats the log and runs `wal_checkpoint(TRUNCATE)` above `walLimit`, ignoring errors (`covers S1,S4`; verify: `go test . -run TestStoredIndexWALBounded`)
- [x] 1.3 Add tests for a held read (`covers S2,S3`), a no-change refresh leaving the log file untouched (`covers S4`) and an old-format database (`covers S5`) (verify: `go test . -run 'TestStoredIndexWAL'`)
- [x] 1.4 Add one line to `CHANGELOG.md` (verify: `go test . -run TestChangelog` or `git diff --stat CHANGELOG.md`)

## Validate

- [x] V1.1 `go test . -run TestStoredIndex` (`covers S1,S2,S3,S4,S5`)
- [x] V1.2 `go test ./...` waived for `TestDaemonLifecycle`, `TestDaemonDrains` and `TestDaemonExitRace` in `cli/daemon_test.go` by the user on 2026-12-04: they time out on unchanged main (`fea8916`) as well ("timed out waiting for daemon up again"), and the sync daemon never touches the stored index. The root package passed in full (`go test .`), which holds every stored-index test.

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan lives in `sdd/changes/stored-index-wal-bound/`.
- C2 Rule 2: archive in the implementing PR → archive runs after V1.1 and V1.2 and lands in the same PR.

## Review

- R1 A1,S1,D1,D2 acceptance bound took 4 MiB from the backstop while D1 triggers at 1 MiB → A1 and S1 now use `walLimit` plus one refresh's writes.
- R2 S3,A3,Q3,S4 a no-write refresh never checkpoints, so "next refresh" could not truncate → S3 and A3 say "the next refresh that writes".
- R3 K1 the checkpoint waits on reader locks, not the write lock → K1 rewritten.
- R4 D2 growth may be frames reused with a file that never shrinks, not missing resets → D2 rationale changed; task 1.1 measures frames apart from file size.
- R5 K1,D3 stall repeats per refresh under `ix.mu` → D5 adds a 200 ms busy timeout for the checkpoint.
- R6 S1,D1 the bound holds only if earlier checkpoints completed, and `ready` paths could skip it → S1 adds "with no reader held"; D1 puts the check inside `refresh` after commit.
- R7 M2,D1 if 1 MiB is below a normal refresh the checkpoint runs every time → M2 reworded; task 1.1 measures and sets `walLimit`.
- R8 A1,S1 SQLite does not shrink the main file without VACUUM → A1 and S1 now say the file stops growing past its churn peak.
- R9 C1,C2 none → not a conflict because the plan path and archive ordering match Rules 1 and 2.
- R10 Q2,D3,S2 none → not a conflict because the checkpoint error is ignored and the only stderr write is in `fail`.
- R11 Q4,S5,D2 none → not a conflict because the pragmas and the stat add no table, version or file.
- R12 A2 none → not a conflict because the existing tests do not reach the checkpoint path.
