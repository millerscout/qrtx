# Phase setup, status and session start

- [x] 2.1 Add `telemetry enable [--port n]`: check conflicts and the port first (D16), record state per D15, write the keys and the `SessionStart` hook to the user settings keeping the file mode, remember what was added, and print each change, the machine-wide scope and the need to restart sessions. verify: `go test ./cli/ -run TestTelemetryEnable` covers S1,S2,S3,S19
{: id="phase-02-task-1"}
- [x] 2.2 Add `telemetry disable [--purge]` and `telemetry stop`, deleting only files qrtx created. verify: `go test ./cli/ -run TestTelemetryDisable` covers S4,S5
{: id="phase-02-task-2"}
- [x] 2.3 Add `telemetry start [--hook]` with a single-instance lock and a detached `serve`; every telemetry command but `enable` creates nothing while not enabled; in hook mode export `QRTX_SESSION` (D11), always exit 0 and record why a start failed. verify: `go test ./... -run TestTelemetryStart` covers S9,S17,S18, and the hook half of S10
{: id="phase-02-task-3"}
- [x] 2.4 Add `telemetry status [--json]`, usage text, `docs/telemetry.md`, the new variable in `docs/config.md` and the loopback receiver in `SECURITY.md`. verify: `go test ./cli/ -run 'TestTelemetryStatus|TestHelp'` covers S14, and the status half of S10
{: id="phase-02-task-4"}
