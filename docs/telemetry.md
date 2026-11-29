# Local telemetry

Opt-in collection of Claude Code and qrtx telemetry on this machine. qrtx sends it nowhere.

```bash
qrtx telemetry enable            # edits the user's Claude Code settings; every project
qrtx telemetry status
qrtx telemetry report            # per change: commands, tokens and cost
qrtx telemetry report --session <id>   # one session: models, tools, errors
qrtx telemetry disable           # keeps the data
qrtx telemetry disable --purge   # deletes it too
```

Restart Claude Code sessions that were open before `enable`.

## What `enable` changes

In `$CLAUDE_CONFIG_DIR/settings.json` (else `~/.claude/settings.json`) it adds `CLAUDE_CODE_ENABLE_TELEMETRY`, `OTEL_METRICS_EXPORTER`, `OTEL_LOGS_EXPORTER`, the OTLP protocol and endpoint variables, `QRTX_TELEMETRY_DIR`, and a `SessionStart` hook, `qrtx telemetry start --hook`. The `qrtx` found on `PATH` must be one that has `telemetry`. It refuses, changing nothing, when it is not, when one of those already holds another value, when another exporter, endpoint, protocol or header variable is set, or when the port is taken. The settings file is rewritten with its keys sorted.

Project and local settings cannot enable the export: Claude Code ignores exporter variables there. Managed settings are not checked and can override these.

## The receiver

It listens on `127.0.0.1:14318` (`enable --port` changes it), accepts OTLP over HTTP with JSON, optionally gzipped, and runs until `telemetry stop` or `disable`. The session hook starts it again. Requests naming another host are refused.

Exports made while it is not running are lost. If another program takes the port while it is down, that program receives the exports; `status` reports it.

## What is stored

Daily files in `$QRTX_TELEMETRY_DIR`, else `qrtx/telemetry` under `$XDG_CONFIG_HOME` or `~/.config` (`%AppData%` on Windows), readable by the owner only:

| File | Content |
|---|---|
| `events-<date>.jsonl` | Claude Code events: name, time and allowlisted attributes |
| `metrics-<date>.jsonl` | Claude Code metric points |
| `qrtx-<date>.jsonl` | qrtx commands: subcommand, change slug, project name and hash, session id, success, duration, version |

Only listed attributes are kept (`telemetry/receiver.go`): session id, model, token counts, cost, durations, tool names and similar. Prompts, replies, tool content, log bodies, email address and account ids are dropped, even if you turn on their `OTEL_LOG_*` variables. Tool, skill and agent names can reveal what you work on. Records stay until `disable --purge`.

qrtx records commands run inside a qrtx project, except `telemetry` commands and the sync hooks that run on every prompt.

## The report

Usage counts toward the change named by the latest earlier command in the same session. Usage before a session's first such command is unattributed. `missing` means no usage arrived, which is not zero.

`report --session <id>` shows one Claude Code session instead: requests, tokens and cost per model, query source and agent name, calls, failed calls and result bytes per tool, and API errors. `--json` gives the same as data, with `"usage": null` when no request is stored. It cannot be combined with `--change`.
