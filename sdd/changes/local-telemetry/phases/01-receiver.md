# Phase local receiver and store

- [x] 1.1 Capture one metrics and one logs export from the installed Claude Code into a scratch receiver, with a temporary `CLAUDE_CONFIG_DIR`, and save a fixture with personal values replaced under testdata/telemetry/. verify: manual: the fixture holds the metric names, event names and attribute keys that task 1.2 allowlists, and no real email, id or prompt
{: id="phase-01-task-1"}
- [x] 1.2 Add the store: directory per D10, daily JSONL files with mode 0600, an attribute allowlist (D6), appends that start a new line after a broken one, and a reader that counts broken lines. verify: `go test ./... -run TestTelemetryStore` covers S7, and the append and broken-line count of S8
{: id="phase-01-task-2"}
- [x] 1.3 Add `qrtx telemetry serve`: loopback listener, `/v1/metrics` and `/v1/logs`, `http/json` with optional gzip, host, content-type and size limits applied before and after decompression, no cross-origin headers. verify: `go test ./... -run TestTelemetryReceiver` covers S6,S7
{: id="phase-01-task-3"}
