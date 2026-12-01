# Phase setup command

- [x] 2.1 Add the `kaneo` case to `cli/setup.go` (`--url`, `--project`, `--token-env|--token-command`, prompting on a terminal; binding scope = project id; `Timeout: 90` on `p.migrate.Next` unless the current Kaneo block sets one; keep `config.columns` for the same url and project) and name `kaneo` in the empty-backend error, `initUsage` (`cli/cli.go`) and `trackerUsage` (`cli/tracker.go`). Add `qrtx-tracker-kaneo` to `TestProviderBinaries`, plus `TestTrackerSetupKaneo`. verify: `go test ./cli/ -run 'TestTrackerSetup|TestInit|TestProviderBinaries' -count=1`. covers S14
{: id="phase-02-task-1"}
- [x] 2.2 Add `TestTrackerKaneoLifecycle` (add, start, close, close --canceled through plugin and outbox) and `TestTrackerKaneoMigrateFromPlanka` (30 issues, rate-limiting fake). verify: `go test ./cli/ -run TestTrackerKaneo -count=1`. covers S12
{: id="phase-02-task-2"}
