# Phase sync state fixes

- [x] 2.1 Make `watchRoot` (`sync_watch.go`) compute each scanned file's root as `canonicalRoot(filepath.Join(wt.Path, rel))`, and use it for the event's `root` and the `watch` entry's `Root`. Remove the guard from `TestWatchAttribution`. verify: `go test -tags e2e ./e2e/ -run TestWatchAttribution` passes, and a unit test with two scanning roots gives B's root. covers S2
{: id="phase-02-task-1"}
- [x] 2.2 Migrate legacy claim keys in `syncTxLocked`. A key matching `^[0-9a-f]{12}\|` becomes `syncScope(claim.Root)|key`, with `syncScope` cached per root. A claim whose root is gone expires with an event. Collisions are resolved per Q3, with events for dropped claims. `ReadSyncStatus` only dedupes in memory, and `readSyncStateRO` is unchanged. Remove the guard from `TestLegacyClaimMigration`. verify: `go test . -run TestSyncMigrateLegacyClaims` (the S3 cases) and that e2e test pass. covers S3
{: id="phase-02-task-2"}
- [x] 2.3 Make `ResolveSession` return `Unattributed: true` on the fallback. `heartbeat`, `begin`, `end`, `claim` and `inbox` without `--hook` print the warning. `touchSession` stores the flag, and `SyncSessionStatus` gains `unattributed,omitempty` (the text status shows `(unattributed)`). The goldens stay unchanged. Remove the guard from `TestUnattributedSessionWarns`. verify: that e2e test and `go test ./cli/ -run 'TestSync|Golden'` pass, and `--session`, `QRTX_SESSION`, `--hook`, `status` and `watch` print no warning. covers S4
{: id="phase-02-task-3"}
- [x] 2.4 Make `ReadSyncStatus` count the outbox and the daemon before returning when `state.json` is missing. In e2e `TestOutboxDrain`, check the outbox before any session starts. verify: `go test -tags e2e ./e2e/ -run TestOutboxDrain`, plus a unit test where status shows `enabled:false, outbox:1`. covers S6
{: id="phase-02-task-4"}
- [x] 2.5 Make `Claim` with `release` skip `touchSession`, so it neither extends nor re-creates the session. In the soak, add a per-sample check that each live session has a running daemon within 1s. verify: `go test . -run TestSyncReleaseKeepsLease` (a release after expiry leaves the session expired), plus `QRTX_SOAK=30s go test -tags e2e ./e2e/ -run 'TestSoak$'` with 0 violations. covers S8
{: id="phase-02-task-5"}
