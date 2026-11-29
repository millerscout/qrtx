# Phase keep, none and bare refs

- [x] 2.1 Add `Previous` (backend, config, status_map, timeout, mode) to `TrackerConfig`, and make `SetTrackerConfig` keep it and unknown keys, excluding them from the unchanged check (Q7). `Tracker.build`/`For` use a `keep` entry's config, and refuse a `none` entry with a message. `keep` and `none` qualify this worktree's bare refs, append to `previous`, then write the block; `none` warns with the left-behind list. verify: `go test . -run 'TestMigrateKeep|TestMigrateNone' -count=1`. covers S7,S8
{: id="phase-02-task-1"}
- [x] 2.2 Make `ValidateChangeManifest` reject a bare ref in `issues:`, naming the qualified form with the configured backend. verify: `go test . -run TestMigrateBareRef -count=1`, and `go run ./cmd/qrtx change verify --change tic-tac-toe` with `QRTX_REPO=examples/tic-tac-toe` still passes. covers S8
{: id="phase-02-task-2"}
