# Phase command records and report

- [x] 3.1 Record commands per Q7 and D12: project id (D13), time, subcommand, change slug, success, duration, session id, qrtx version. Errors writing it are silent. verify: `go test ./cli/ -run TestTelemetryRecord` covers S11,S12,S13
{: id="phase-03-task-1"}
- [x] 3.2 Add `telemetry report [--change slug] [--json]`: per change, commands and failures, and grouped by project, usage from Claude Code events in the D14 windows, with unattributed, missing and broken lines shown. verify: `go test ./... -run TestTelemetryReport` covers S15,S16,S20, and the report half of S8
{: id="phase-03-task-2"}
