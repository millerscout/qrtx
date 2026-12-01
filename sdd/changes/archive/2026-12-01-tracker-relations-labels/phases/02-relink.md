# Phase relink command

- [x] 2.1 Add `qrtx tracker relink [--dry-run]` in the library and `cli/tracker.go`, skipping refused links in relink and in `copyIssues`, with usage text and `docs/tracker-protocol.md`. verify: `go test ./cli/ -run 'TestTrackerRelink|TestTrackerKaneoMigrate' -count=1`. covers S6,S11
{: id="phase-02-task-1"}
