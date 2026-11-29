```change
name: local-telemetry
status: complete
packages: []
```

## Why

qrtx cannot say what a change cost to plan and apply: tokens, time, retries and failures live in Claude Code, and qrtx keeps no record of its own commands. Claude Code can export OpenTelemetry metrics and events. An opt-in setup that points that export at a receiver inside qrtx, on this machine only, plus a local record of qrtx commands, lets a change be measured without depending on any other project or hosted service.

## User request

Add a setup option to qrtx that enables telemetry to be collected locally and not sent anywhere, so qrtx can measure better when it is enabled. qrtx must be prepared for this itself; another project's tracing setup must not be required.

## Acceptance

- One qrtx command enables local telemetry, one disables it, and one shows whether data is arriving.
- With telemetry enabled, Claude Code metrics and events are stored on this machine, and qrtx itself sends nothing to any other host.
- Prompts, replies, tool content, email address and account ids are never written to the store.
- A user who never enables it sees no new file, process or settings change.
- A report shows, for a qrtx change, the commands run and the tokens and cost that can be attributed to it, and says what could not be attributed.
- Nothing from Aurora or Laminar is needed.

## Requirements

- Q1 `qrtx telemetry enable` SHALL point Claude Code's metrics and logs export at a loopback address by editing the user settings, show every key it changed, and keep every other key.
- Q2 `enable` SHALL refuse to change anything when a key it would write already holds a different value, or another exporter, endpoint, protocol or header setting is present, or the port is in use.
- Q3 `qrtx telemetry disable` SHALL remove only what `enable` added and stop the receiver, keeping stored data unless `--purge` is given.
- Q4 The receiver SHALL accept OTLP over HTTP with JSON on loopback only and refuse other hosts, content types and oversized bodies.
- Q5 The receiver SHALL store only allowlisted fields.
- Q6 While enabled, the receiver SHALL be running after a new Claude Code session starts, with at most one instance, and a failure to start SHALL not block the session.
- Q7 While enabled, qrtx SHALL record its commands run in a qrtx project, except `telemetry` commands and the per-prompt sync hooks, without changing their output or exit code.
- Q8 While not enabled, qrtx SHALL create no telemetry file, process or settings key.
- Q9 `qrtx telemetry status` SHALL show the settings state, the receiver, the time data last arrived from each source, the store size, any conflict found in the user settings, its own environment and the port, and which layers it did not check.
- Q10 `qrtx telemetry report` SHALL join qrtx commands with Claude Code usage by session id and time, and show unattributed and missing data as such.

## Scenarios

- S1 (Q1) WHEN `enable` runs on user settings holding hooks and other `env` keys THEN those are unchanged in value, the output lists each added key, and a second run reports `unchanged`.
- S2 (Q1) WHEN the user settings file is not valid JSON THEN `enable` exits 1 and the file is byte-identical.
- S3 (Q2) WHEN the settings or the environment already name another OTLP endpoint or header THEN `enable` exits 1, names the key without printing its value, and changes nothing.
- S4 (Q3) WHEN the user edited a key that `enable` added and then runs `disable` THEN the edited key stays and is named, the other added keys and the hook are removed, and the data files remain.
- S5 (Q3) WHEN `disable --purge` runs THEN the files qrtx created in the store are gone, other files in that directory remain, and the user settings differ only by the removed keys and hook.
- S6 (Q4) WHEN a request has a foreign `Host` header, a non-JSON content type or a body over the limit THEN it is refused with a 4xx status and nothing is stored.
- S7 (Q4,Q5) WHEN a valid export holds `user.email`, account ids, a prompt attribute, a log body and an unknown attribute THEN the stored line holds none of their values.
- S8 (Q5) WHEN the receiver is killed during a write THEN later exports append on a new line and `report` skips the broken line and counts it.
- S9 (Q6) WHEN two sessions start together THEN one receiver runs, and both hook commands exit 0.
- S10 (Q6) WHEN the port is held by another program THEN the hook exits 0 with a warning, and `status` says the receiver is not running and why.
- S11 (Q7) WHEN the store cannot be written THEN a qrtx command gives the same stdout and exit code as with telemetry off.
- S12 (Q7) WHEN `qrtx change finish-propose --change x` fails while enabled THEN one record holds the command, slug `x`, the failure, its duration and session id, and no argument text or output.
- S13 (Q8) WHEN telemetry was never enabled and any other qrtx command runs THEN no telemetry directory exists afterwards.
- S14 (Q9) WHEN telemetry is enabled but no data has arrived THEN `status` says none has arrived and that sessions started before `enable` must be restarted.
- S15 (Q10) WHEN one session ran commands for two changes THEN usage is split by the command time windows and usage outside any window is listed as unattributed.
- S16 (Q10) WHEN a change has commands but no usage for their sessions THEN the report shows usage as missing, not zero.
- S17 (Q10) WHEN a project has no sync hooks and a session starts while enabled THEN commands run in that session are recorded with its session id.
- S18 (Q8) WHEN telemetry is not enabled and `telemetry serve`, `start`, `stop`, `status`, `report` or `disable` runs THEN no file or process is created.
- S19 (Q2) WHEN the port is held by another program, or a key `enable` writes holds another value such as `CLAUDE_CODE_ENABLE_TELEMETRY=0`, THEN `enable` exits 1 and changes nothing.
- S20 (Q10) WHEN two repositories each have a change with the same slug THEN the report lists them separately.

## Decisions

- D1 The receiver is built into qrtx. Rejected: requiring an OpenTelemetry Collector, Laminar or another backend because the request wants qrtx prepared by itself.
- D2 OTLP `http/json` read with the standard library. Rejected: gRPC or protobuf because they add dependencies, and Claude Code supports `http/json`.
- D3 The export keys go in the user settings (`$CLAUDE_CONFIG_DIR` or `~/.claude/settings.json`), so `enable` covers every project on the machine, and says so. Rejected: project or local settings because Claude Code ignores exporter keys there.
- D4 `enable` also sets the per-signal metrics and logs endpoints. Rejected: the general endpoint alone because a per-signal value elsewhere overrides it.
- D5 Metrics and logs only. Rejected: traces because they are beta and the report needs none.
- D6 An allowlist of stored fields. Rejected: a blocklist because a new personal attribute would be stored.
- D7 `enable` adds a user-wide `SessionStart` hook, `qrtx telemetry start --hook`. Rejected: a launchd or systemd service because it differs per system; rejected: starting from `sync begin` because sync hooks act only in qrtx projects.
- D8 qrtx writes its command records straight to the store. Rejected: posting them to the receiver because they would be lost while it is down.
- D9 Records stay until `disable --purge`, so changes compare over time. Rejected: automatic expiry.
- D10 The store is `$QRTX_TELEMETRY_DIR`, else `qrtx/telemetry` under `$XDG_CONFIG_HOME` or `~/.config` (`%AppData%` on Windows), with files readable by the owner only. Rejected: the repository because the data covers all projects.
- D11 `telemetry start --hook` appends `export QRTX_SESSION=<id>` to `$CLAUDE_ENV_FILE`. Rejected: relying on `sync begin` because its hooks may be absent and act only in qrtx projects.
- D12 `telemetry` commands and per-prompt sync hooks are never recorded, and only `enable` creates the store. Rejected: recording everything because a purge would recreate the store and hooks would drown the data.
- D13 A command record holds a project id (a hash of the git common directory, plus the directory name). Rejected: the slug alone because repositories reuse slugs.
- D14 A usage window opens at a command naming a change and closes at the same session's next command naming a different change, or at the session's last record. Commands without a change open or close nothing, a return opens a new window, and earlier usage is unattributed. Rejected: splitting by elapsed time because it invents attribution.
- D15 `enable` writes `QRTX_TELEMETRY_DIR` (absolute) into the settings `env`, and the store's `state.json` keeps the port and the added keys per settings file. `disable` removes its own entry, the receiver stops when none remain, and `--purge` is refused while another remains. Rejected: state in the repository or only in the environment because hooks and later commands must find it.
- D16 The default port is 14318. Rejected: 4318 because a collector that forwards data may already listen there.

## Risks

- Another settings layer or the shell sends the export elsewhere → `enable` refuses what it can see (S3, S19), and `status` names the layers it did not check, including managed settings and other sessions' environments.
- The receiver is down when Claude Code exports → that data is lost; `status` shows the last arrival and `report` shows missing usage (S16).
- A web page posts to the local port → host and content-type checks, no cross-origin headers (S6).
- Event attribute names differ from the documentation → task 1.1 captures them from the installed client before the allowlist is written.
- Another program takes the port while the receiver is down → `status` reports a foreign listener; see Non-goals.
- A terminal without `QRTX_TELEMETRY_DIR` looks in the default store → `status` prints the store path it read.
- The store grows without limit → `status` shows its size; `disable --purge` removes it.

Deploy: ship the qrtx binary first; nothing changes until `enable` runs. Older qrtx binaries ignore the store, and the new hook line fails harmlessly only if an older binary replaces the new one, so run `disable` before downgrading.

Rollback: `qrtx telemetry disable --purge` removes the added settings keys and hook, the receiver and the files qrtx created. A key the user edited stays and is named.

## Observed

- `grep -rniE 'telemetry|opentelemetry|otlp|OTEL_'` over `*.go`, `*.md` and `*.yaml` in this repository found nothing (2026-11-29).
- `cli/cli.go` `Run` dispatches subcommands and holds their usage in `subUsage`; there is no `telemetry` subcommand.
- `cli/cli.go` `installGlobalHooks` and `claudeConfigDir` already edit the user settings; `skills/hooks.go` `InstallHooks` merges hooks, keeps other keys, rewrites the file with mode 0644 through a temporary file, and fails on invalid JSON.
- `cli/cli.go` `claudeConfigDir` returns `$CLAUDE_CONFIG_DIR`, else `~/.claude`.
- `providers/kit/credentials.go` `CredentialsPath` resolves `qrtx` under `$XDG_CONFIG_HOME` or `~/.config`, and `%AppData%` on Windows.
- `SECURITY.md` says `qrtx` itself makes no network calls.
- `cli/sync.go` `hookSilent` makes sync hooks act only inside qrtx projects.
- `sync.go` `BeginSession` appends `export QRTX_SESSION=<id>` to `$CLAUDE_ENV_FILE`.
- `detach_unix.go` and `detach_windows.go` provide `detach` for background processes.
- Claude Code monitoring documentation (https://code.claude.com/docs/en/monitoring-usage, read 2026-11-29 through a fetch agent, middle of the page only as a summary): `CLAUDE_CODE_ENABLE_TELEMETRY=1` is required; `OTEL_EXPORTER_OTLP_PROTOCOL` accepts `http/json`; project and local settings ignore exporter variables; per-signal endpoint variables override the general one; prompt, reply and tool content are off unless `OTEL_LOG_*` variables enable them; `user.email` can be attached with no documented switch to remove it. Behaviour when the receiver is down and flushing at exit are not stated.
- Aurora exports traces to a local Laminar; that setup lives in another project and is not used here.
- New in this plan and not in the repository yet (2026-11-29): `testdata/telemetry/`, `docs/telemetry.md`, the variable `QRTX_TELEMETRY_DIR`, and the tests `TestTelemetryDisable`, `TestTelemetryEnable`, `TestTelemetryReceiver`, `TestTelemetryRecord`, `TestTelemetryReport`, `TestTelemetryStart`, `TestTelemetryStatus`, `TestTelemetryStore`. `cli/help_test.go` holds the existing `TestHelp` tests.
- Apply, 2026-11-29: a real Claude Code 2.1.332 export captured for `testdata/telemetry/` carried `user.email` and account ids, and `session.id` equal to the client session. A temporary `CLAUDE_CONFIG_DIR` was not logged in, so V1.5 was run with the temporary settings passed by `--settings` and user settings left out: events, metrics and command records shared one session id, no email or account text was stored, the receiver held only a loopback listener, and `~/.claude/settings.json` was unchanged. The desktop part and the use of real user settings were not run, so V1.5 stays open. `enable` also refuses a `qrtx` on `PATH` without `telemetry`, since the hook would call it (`TestTelemetryEnableOldBinary`).
- V1.5 desktop part, 2026-11-29, `qrtx` v0.7.0, real user settings with a temporary `QRTX_TELEMETRY_DIR` set only on the `enable`, `stop` and read commands, never in the shell of the desktop sessions; each desktop session was started from another Claude Code session. Deviation: the user settings kept the `qrtx sync` hooks, which also export `QRTX_SESSION`, so a matching id does not show which hook wrote it; `TestTelemetryStart` asserts that `telemetry start --hook` writes that line without sync hooks.
  - Run 1: events, metrics and the `change status` record carried the session id equal to `QRTX_SESSION`; no email address or account value was found in the store; the receiver had only loopback connections. The receiver had been started by `enable`. A `sync begin` record had an empty `session.id`.
  - Run 2: the receiver was stopped at 16:03:28 local and port 14318 was free. After a new desktop session started, `qrtx telemetry serve` was listening from 16:03:33 (parent pid 1), with `CLAUDE_CODE_ENTRYPOINT=claude-desktop` and the temporary `QRTX_TELEMETRY_DIR` in its environment. Events, metrics and the `change status` record carried that session's id. No `sync begin` record was stored; why the two runs differ was not established.
  - Each run left one request unattributed (D14). After each `disable` the settings equalled the earlier copy, and the real store did not exist.

## Assumptions

- User-wide scope is acceptable, since project settings cannot enable export.
- Starting the receiver from a session hook is acceptable; it keeps running until `disable` or `telemetry stop`.
- The `session.id` attribute equals the hook session id that `QRTX_SESSION` carries. V1.5 checks it.
- The desktop app reads the same user settings. V1.5 checks it.
- Non-`OTEL_*` values in the settings `env`, such as `QRTX_TELEMETRY_DIR`, reach hook commands. The documentation read did not confirm it; V1.5 checks it.

## Non-goals

- Sending, uploading or forwarding telemetry anywhere.
- Controlling what Claude Code itself sends to Anthropic, or what managed settings export.
- Guaranteeing that no record is lost.
- Protecting exports from another local program that takes the port while the receiver is not running.
- Storing prompts, replies or tool content, even if the user enables them in Claude Code.
- Importing old transcripts.

## Deferred

- Publishing aggregates to a dashboard (the dashboard project's own plan).
- Traces.
- Forwarding to a user's own collector.

## Tasks

### Phase local receiver and store
{: id="phase-01" status="accepted" file="phases/01-receiver.md"}

### Phase setup, status and session start
{: id="phase-02" status="accepted" file="phases/02-setup.md"}

### Phase command records and report
{: id="phase-03" status="accepted" file="phases/03-report.md"}

## Validate

- [x] V1.1 `go test ./... -count=1 -run 'TestTelemetryReceiver|TestTelemetryStore'` covers S6,S7,S8
- [x] V1.2 `go test ./... -count=1 -run 'TestTelemetryEnable|TestTelemetryDisable|TestTelemetryStatus|TestTelemetryOff'` covers S1,S2,S3,S4,S5,S14,S18,S19
- [x] V1.3 `go test ./... -count=1 -run 'TestTelemetryStart|TestTelemetryRecord'` covers S9,S10,S11,S12,S13,S17
- [x] V1.4 `go test ./... -count=1 -run 'TestTelemetryReport'` covers S15,S16,S20
- [x] V1.5 manual: with a temporary `CLAUDE_CONFIG_DIR` and a temporary `QRTX_TELEMETRY_DIR`, without sync hooks, enable, run one session in a qrtx project, and confirm stored metrics and events whose `session.id` equals `QRTX_SESSION`, no email or account id in the files, and no connection from qrtx to a non-loopback address; repeat in the desktop app with `QRTX_TELEMETRY_DIR` set in no shell, and confirm the hook wrote to the temporary store
- [x] V1.6 `go test ./... -count=1`

## Constitution

- C1 Rule 1 → planned here with `qrtx change new` and `propose-context`; code waits for accepted phases and `finish-propose`.

## Review

- R1 Q10, S12, D7, `cli/sync.go` → D11 and S17; V1.5 runs without sync hooks.
- R2 hint [.claude/skills] `cli/setup.go` → not a conflict because `init` writes only the project's skills, not user settings or the store.
- R3 C1 → not a conflict because the plan is still in planning and no code has changed.
- R4 Q7 vs task 3.1 → Q7 states both exclusions; D12.
- R5 Q3, S5 vs task 3.1 → D12: `telemetry` commands are never recorded and only `enable` creates the store.
- R6 Q10, S12 → D13 and S20.
- R7 Q10, S15 → D14; task 3.2 follows it.
- R8 Q6, Q8, D3, D10 → D15; V1.5 uses a temporary store.
- R9 S5, D10 → D10 names the path rule, S5 reworded.
- R10 Q2, S1 → Q2 and S19.
- R11 Q9 vs Risks → Q9 names the layers checked.
- R12 Q8 → S18.
- R13 Acceptance 2, S10 → D16 and S19; the later port takeover is a Non-goal and a risk.
- R14 task coverage → tasks 1.2, 2.3, 2.4 and 3.2 reassigned.
- R15 `SECURITY.md` says qrtx makes no network calls → task 2.4 updates it.
- R16 Rollback vs S4 → Rollback keeps edited keys.
- R17 hint [QRTX_SESSION] `cli/sync.go` → D11 sets the id; the cited warning path is unchanged.
