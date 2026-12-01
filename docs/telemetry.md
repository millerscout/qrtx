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

## Routing records

`qrtx change route-log` appends one line to `routing-<date>.jsonl` in the same directory, readable by the owner only. It works whether or not telemetry is enabled, and creates the directory if needed; it refuses a directory inside the repository.

Each line has `time`, `project`, `project_hash`, `slug`, `phase`, `tier`, `source`, `enabled`, `attempt`, `result`, `model`, `agent` and `session`. `phase` is the phase id that `change route` shows, empty for a whole change; `model`, `agent` and `session` are empty when unknown. `project` matches the project name in `qrtx-<date>.jsonl`.

`telemetry report` and `telemetry status` do not read these files. `telemetry disable --purge` deletes them, also when telemetry was never enabled. Plain `disable` keeps them, and `disable` does not stop `route-log`: remove the `routing` block for that.

## The report

Usage counts toward the change named by the latest earlier command in the same session. Usage before a session's first such command is unattributed. `missing` means no usage arrived, which is not zero.

`report --session <id>` shows one Claude Code session instead: requests, tokens and cost per model, query source and agent name, per-model totals from metrics, calls, failed calls and result bytes per tool, and API errors. A model such as an advisor sends no request event: its tokens appear only in the metric totals, and the event rows count its cost under the model that consulted it. `--json` gives the same as data, with `"usage": null` when no request is stored. It cannot be combined with `--change`.

## Smoke test

From a clone of this repository, check whether stored usage can be trusted before comparing anything:

```bash
QRTX_TELEMETRY_BENCH=1 go run ./scripts/telemetrybench smoke
```

**It starts Claude Code and spends your usage.** Without `QRTX_TELEMETRY_BENCH=1` it starts nothing. Do not run it while another usage measurement is running: it cannot detect one, and other use voids such a measurement.

| Check | Runs | Passes when |
|---|---|---|
| `plain` | 1 | tokens in the stored metrics equal the run's reported tokens for every model |
| `subagent` | 1 | the same, and a subagent request is stored under the session |
| `parallel` | 2 at once | both sessions match and their requests overlap in time |
| `change` | 1 | the same, a command naming a new change is recorded for the session, and `report` credits usage to it |
| `advisor` | 1, only with `--advisor` | the same, and usage of the advisor model is stored |

Each is `pass`, `fail` or `not run`, and the command exits non-zero unless every requested check passes. A setup whose check does not pass cannot be compared.

Before starting, telemetry must be enabled and its receiver running; the installed `qrtx` on `PATH` is used to start it. `--settings` may not set a telemetry variable or disable hooks. The first run starts unconditionally. Each later one starts only if the run before it reported a five-hour utilization below `--max-utilization` (default 0.70). Runs use `haiku` unless `--model` says otherwise. The advisor run uses `sonnet` as its main model, and `--advisor-model` defaults to `opus`. Apart from the advisor check, the advisor tool is disabled.

Run output, including replies, goes to a new directory outside any repository (`--out`, else a temporary one). **The runs stay in the telemetry store**, counted as unattributed usage, and the `change` check leaves a `telemetry-smoke-…` row in `report`.

## Comparing two versions

Answers one question: on one task, does version B use more or less than version A, without passing less often?

**It starts Claude Code many times and spends your usage**, and runs on your machine, unsandboxed, whatever code the task's check executes, including code Claude wrote. Run `smoke` first.

```bash
# 1. Calibration: version a alone, at least 5 runs. Its spread is the noise band.
QRTX_TELEMETRY_BENCH=1 go run ./scripts/telemetrybench run --version name=a --out ~/bench/cal
# 2. Both versions, alternating.
QRTX_TELEMETRY_BENCH=1 go run ./scripts/telemetrybench run \
  --version name=a --version name=b,path=$HOME/bench/qrtx-new --out ~/bench/ab
# 3. Verdict. Reads only.
qrtx telemetry compare --calibration ~/bench/cal/runs.jsonl --runs ~/bench/ab/runs.jsonl --a a --b b
```

A version is `name=` plus optional `model=` (default `haiku`), `effort=` (default `medium`), `path=<dir>` put first on `PATH`, `settings=<file>` passed to Claude Code, and `files=<dir>`: the files under it, dot files included, are copied over the task's `start/` before each run of that version (see below). `--runs` sets runs per version (default 5). The advisor tool is disabled. The utilization limit of `smoke` applies: a stop leaves the finished lines in `runs.jsonl`, and a run that reports no utilization stops the bench.

### The verdict

The measure is the stored metric cost of each run's session. The noise band is (highest − lowest) / median over the calibration runs. With the change = (median B − median A) / median A:

| Verdict | When |
|---|---|
| `regression` | B passes fewer runs than A by more than the allowed failures, or the change is above the band |
| `improvement` | the change is below minus the band and B passes at least as many runs as A |
| `no difference` | otherwise |
| `inconclusive` | any run is not usable; fewer than 5 runs in a group; A and B counts differ; calibration is not version A or more than 1 in 5 of it failed; task or Claude Code version differ; model or effort differ within a version, or between calibration and A; a session appears twice |

Allowed failures = calibration failures × runs per version ÷ calibration runs, rounded down. A and B may use different models or effort. The band is the smallest change that can be reported, so a noisy task hides small savings. The rule is fixed: decide it is the right one before running, and keep the first verdict.

### Tasks

The shipped task (`scripts/telemetrybench/testdata/task`) is a small Go function with a hidden test. **It does not use qrtx planning**, so it shows differences between models, effort levels or settings, not changes to how `qrtx` helps a plan. For those, write a task directory and pass `--task <dir>`:

```
task.json   name, prompt (a file), tools, allowed, check (command), timeout_seconds
start/      copied into the run's working directory
hidden/     copied over a copy of that directory before the check runs
```

The run passes when the check exits 0. A file name ending `.in` loses that ending when copied. Compare one task at a time.

### Two setups of one task

`files=<dir>` on a version gives that version its own files while the task, and so the alternation, stays one. The folder is checked when the flag is read: it must exist, be a folder and hold only folders and regular files (a link stops the command before any run starts, and is checked again at each copy). Its files keep their names, dot names included, and replace those of `start/`. It changes nothing else about the version; only `.in` names are not stripped. The runner also drops `QRTX_REPO` from every run, because it would send a run's `qrtx` commands to another repository.

Each line the runner writes may hold `"utilization"`, the five-hour share the run reported; the key is absent when none was reported. It is shown and never judged, because the window counts all of your Claude Code use, and `compare` gives the same verdict with or without it.

`telemetrybench routes` reads finished runs and needs no opt-in; it starts no Claude Code and no receiver and writes no file:

```bash
go run ./scripts/telemetrybench routes --task <dir> --runs <runs.jsonl> [--runs <runs.jsonl>] --off <name> --on <name>
```

The task's `start/sdd/changes/` must hold one change; its slug and roadmap phase ids say what to expect. A run's records are found by the project id of `<folder of runs.jsonl>/<run>/work`, so keep the folders where the bench wrote them. For each run it prints whether it ended `ok`, whether it passed, and one of: `followed`, `stopped` (a phase's last attempt failed, so later phases are not expected), `not followed` with the reason, or `not judged` (the run did not end `ok`); then attempts, retries, the utilization it reported, and the cost by model when its stored usage equals its reported tokens, else why not. An `off` run follows its side with one attempt per phase, `enabled` false, no model, no `Agent` call and no stored subagent request. An `on` run follows with, per phase, an attempt on a `sonnet` model, at most a second on `opus` after a `fail`, one `Agent` call per attempt on a matching model in its stream and a stored subagent request on each attempt's model. The command exits non-zero when a run is not followed or its working directory is missing.

What it does not show: records are what the agent reported, so it cannot tell which phase a subagent worked on, only that the counts and models agree; and a cost is the stored cost of the whole session, never a limit.

### Another harness

`compare` accepts runs files from any harness: one JSON object per line.

```json
{"format":1,"run":"a-1","version":"a","task":"merge-ranges","session_id":"<id>","model":"haiku","effort":"medium","claude_version":"2.1.0","ended":"ok","passed":true,"models":{"<model id>":{"input_tokens":4,"output_tokens":181,"cache_read_tokens":58199,"cache_write_tokens":15784}}}
```

`models` holds the totals Claude Code reported per model, and is `null` for a run with no result. `ended` is `ok` or how the run was cut short. A run is usable only when the tokens in the stored metrics of its session equal those totals for every model; its cost is the stored metric cost. If an export is received twice, the totals no longer match and the run is not usable. A harness that disables hooks must start the receiver itself.
