# Phase setup learns backends and detects switches

- [x] 1.1 Add `DetectSwitch(repoRoot, next TrackerConfig)` in `tracker_migrate.go` (Q2, Q4). It finds a backend change, including no block plus a non-empty `sdd/issues.jsonl`. It counts the old backend's open and total issues with its config, and reads queued writes for it in every worktree (`worktreesOf`). It classifies failures as unreachable or auth, notices a host tracker, and writes nothing. verify: `go test . -run TestMigrateDetect -count=1` covers no block, a same-backend config change (no switch), a backend change with counts and no writes, an unavailable old backend with and without a plan ref, an auth refusal, and a host tracker; the CLI covers a missing old plugin (`TestTrackerSetupUnreachableWarns`). covers S1,S10
{: id="phase-01-task-1"}
- [x] 1.2 Wire the CLI:
  - `tracker setup file` and `--config key=value` for any plugin (Q1);
  - `runInit` runs detection and the `--migrate` check before its other steps;
  - the prompts and flags (Q3);
  - the new step order, with today's print order (Q12);
  - `trackerUsage`, `initUsage` and the value-flag set updated.

  verify: `go test ./cli/ -run 'TestTrackerSetup|TestInit|TestHelp' -count=1` covers the terminal prompt (scripted `promptIn`), the no-terminal refusals for setup and init (files, `.claude/` and git config byte-identical), `setup file` and `--config` scalars, and today's output for non-switches. covers S1,S2,S3,S9
{: id="phase-01-task-2"}
