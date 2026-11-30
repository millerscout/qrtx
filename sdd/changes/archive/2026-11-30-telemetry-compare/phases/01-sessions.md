# Phase per-session usage and reconciliation

- [x] 1.1 The task source is decided: qrtx ships one small task and an opt-in runner. verify: recorded in Assumptions
{: id="phase-01-task-1"}
- [x] 1.2 Add a session view in `telemetry`: usage by model, query source and agent name, API errors, tool calls, failures and result bytes, repeated exports once, nil usage when there is no request. verify: `go test ./telemetry/ -run TestTelemetrySession` covers S1,S2
{: id="phase-01-task-2"}
- [x] 1.3 Add `report --session <id>` with text and `--json`, refuse it with `--change`, update the usage string and `docs/telemetry.md`, and pin the old report output. verify: `go test ./cli/ -run TestTelemetrySession` covers S2,S3
{: id="phase-01-task-3"}
- [x] 1.4 Read runs files (`format` 1) and reconcile each run per model with its session, naming every run that is not usable. verify: `go test ./telemetry/ -run TestTelemetryCompareRuns` covers S4,S5
{: id="phase-01-task-4"}
