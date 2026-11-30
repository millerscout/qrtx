```change
name: telemetry-compare
status: complete
packages: []
```

## Why

qrtx can say what a change cost, but not whether one version of a tool or workflow uses more or less than another, or whether the stored numbers for a given run are complete. Work meant to save tokens needs both before it can claim an improvement. The approach: prove per session that telemetry matches what Claude Code reports, then compare two versions from a file of runs under a rule written before the runs.

## User request

"i mean a smoke test on qrtx telemetry so we could use it on token reducer, compressor and validate improvements and regressions for example plan that". Offered the extended smoke test or a qrtx plan, the user answered "Plan".

## Acceptance

- **Telemetry proven first:** one smoke run says pass or fail on whether stored usage can be trusted for each session it started.
- **Improvement or regression:** two versions run on the same tasks end in a verdict that shows their usage and pass counts side by side.
- **No false verdicts:** a difference inside the measured noise, or a run with missing usage, is never reported as an improvement or a regression.
- **Reusable:** the token reducer work or the tier hint work can use the same comparison as an extra measure of cost and passes, without changing their own rules.

## Requirements

- Q1 `qrtx telemetry report --session <id> [--json]` SHALL show that session's requests and tokens, cost and API errors from stored events, split by model, query source and agent name, its per-model token and cost totals from stored metrics, and its tool calls, failed calls and result bytes per tool, counting a repeated event once.
- Q2 A session with no stored request SHALL be shown as missing, never as zero.
- Q3 `telemetry report` without `--session` SHALL keep its output.
- Q4 `qrtx telemetry compare --runs <file> --calibration <file> --a <version> --b <version> [--json]` SHALL treat a run as usable only when it ended normally, its runs line holds per-model totals, for every model the input, output, cache read and cache write totals in the stored metrics of its session equal those totals, its stored metric cost is above zero, and no other line has its session id; it SHALL name every other run with the reason.
- Q5 `compare` SHALL measure each run as the sum of the stored cost metrics of its session, and compute the noise band from the calibration runs as (highest − lowest) / median; calibration SHALL be at least 5 runs of version A, all usable, with at most 1 in 5 failed.
- Q6 With d = (median B − median A) / median A and allowed failures = calibration failures × runs per version / calibration runs, rounded down, `compare` SHALL answer `regression` when B passes fewer runs than A by more than the allowed failures or d is above the band; else `improvement` when d is below minus the band and B passes at least as many runs as A; else `no difference`; a d within 1e-9 of the band is inside it.
- Q7 `compare` SHALL answer `inconclusive`, and give no other verdict, when any calibration, A or B run is not usable; Q5's calibration limits are not met; A or B has fewer than 5 runs or their counts differ; the task or Claude Code version differs among all runs; model or effort differs within a version or between calibration and A; or a session id appears in both files. A and B may differ in model and effort.
- Q8 `compare` SHALL only read the store and the runs files, start no process and call nothing over the network.
- Q9 A bench program in `scripts/telemetrybench` SHALL call Claude Code only when `QRTX_TELEMETRY_BENCH=1`, and otherwise exit without calling it.
- Q10 `smoke` SHALL check one plain run, a run that uses a subagent, two runs at once and a run that names a new throwaway change, and, only with `--advisor`, an advisor run; a check passes only when every session it started reconciles and the store shows what it tests (a subagent request, advisor model usage, overlapping request times, a command record of that session), and `smoke` SHALL exit non-zero when a requested check fails or does not run.
- Q11 `run` SHALL run the shipped task, or the task in `--task <dir>`, a given number of times for one version (calibration) or two alternating versions, judge each run with a hidden test, and write one runs line per run, including how it ended, into a new directory outside any repository; it SHALL disable the advisor tool and clear inherited model, effort, subagent model and session variables.
- Q12 The bench SHALL use the store named in the user settings, refuse to start unless telemetry is enabled and its receiver is running, check the receiver before and after each run, and refuse a `--settings` file that sets a telemetry variable or disables hooks; after the first start it SHALL start no further run when the last finished run reported five-hour utilization at or above the limit (default 0.70) or reported none.
- Q13 A bench that stops or is interrupted SHALL end the Claude Code processes it started, keep the lines of finished runs, and never edit user settings.

## Scenarios

- S1 (Q1) WHEN stored events hold two models, a subagent request and a repeated export THEN `report --session` shows each group once with its totals, and tool calls, failures and result bytes per tool. A model present only in the metrics, such as an advisor, appears in the per-model totals.
- S2 (Q2) WHEN the session id has no stored request THEN the text says `missing`, `--json` has `usage: null`, and the exit code is 0.
- S3 (Q3) WHEN `report` and `report --change <slug>` run on the same store as before THEN their text and JSON are unchanged; WHEN `--session` and `--change` are both given THEN it exits 1.
- S4 (Q4) WHEN a run timed out or errored, has null totals, stored totals miss one request, hold a model the line lacks or lack one it has, has no stored metrics or zero stored cost, or shares its session id THEN it is listed as not usable with that reason.
- S5 (Q4) WHEN a runs file has a broken line, lacks `run`, `version`, `task`, `session_id`, `model`, `effort`, `claude_version`, `ended` or `passed`, or has a `format` newer than known THEN `compare` exits 1 naming the line, and gives no verdict; null totals are not a broken line.
- S6 (Q5) WHEN calibration costs are 1.0, 1.1, 1.0, 1.2 and 1.0 THEN the band shown is 0.20; WHEN there are 4 runs, one is not usable, 2 of 5 failed, or they are not version A THEN the verdict is `inconclusive`.
- S7 (Q6) WHEN the band is 0.20, median A is 1.0 and passes match THEN median B of 0.80, 1.0 and 1.20 give `no difference`.
- S8 (Q6) WHEN B is cheaper beyond the band but passes fewer runs than A by more than the allowed failures THEN `regression`; WHEN calibration allows 1 failure, A passes 5 of 5 and cheaper B passes 4 of 5 THEN `no difference`; both show the medians, pass counts, band and allowed failures.
- S9 (Q6) WHEN median B is 0.79 with equal passes THEN `improvement`; WHEN 1.21 THEN `regression`.
- S10 (Q7) WHEN one run of any group is not usable, counts differ, a second task or Claude Code version appears, model or effort differs within a version or between calibration and A, or a session id repeats across files THEN `inconclusive` names the cause; WHEN only B uses another model THEN a verdict is given and both models are shown.
- S11 (Q8) WHEN `compare` runs with an empty `PATH` and telemetry stopped THEN it gives the same result and no file in the store changes.
- S12 (Q9) WHEN the variable is unset THEN `smoke` and `run` exit non-zero, say how to opt in, and the Claude program is never started; `go test ./...` passes without a Claude sign-in.
- S13 (Q10) WHEN a stand-in Claude loses one subagent request, starts no subagent, or runs the two parallel runs one after the other THEN that check prints `fail` and `smoke` exits non-zero; WHEN a limit stop leaves a requested check not run THEN it exits non-zero; without `--advisor` the advisor check prints `not run` and does not change the exit code.
- S14 (Q10) WHEN the named change run finishes THEN the check passes only if the new slug has a command record with this run's session id and `report --change` shows requests for it, even when the bench was started with `QRTX_SESSION` set; the output says the row stays in the store.
- S15 (Q11) WHEN two versions are run 5 times each THEN the runs file has 10 lines in alternating order with session id, version, task, model, effort, Claude Code version, how it ended, pass or fail and per-model totals, and the advisor tool was disabled; a timed-out run is a line with `ended` `timeout`, `passed` false and null totals.
- S16 (Q11) WHEN the output directory exists or is inside a git repository THEN the bench exits non-zero before any run.
- S17 (Q12) WHEN telemetry is off, another program holds the port, or `--settings` sets a telemetry variable or disables hooks THEN no run starts; WHEN the first run reports utilization at the limit or none THEN no second run starts and the output says why; WHEN the receiver is gone after a run THEN the bench stops and that line has `ended` `error`.
- S18 (Q13) WHEN the bench is interrupted during the third run THEN two complete lines remain, no Claude process it started is left, and the user settings file is byte-identical (the signal case is skipped on Windows).

## Decisions

- D1 qrtx sums the stored `api_request` events of one session, counting a repeated export once as `BuildReport` does, and keeps `model`, `query_source` and `agent.name` apart so subagent and advisor requests stay visible. Rejected: reading only Claude Code's result output because it lacks per-request detail and tool result sizes.
- D2 A comparison reads runs files that a harness writes (`format` 1, one JSON line per run). Rejected: qrtx judging quality because telemetry stores no replies; pass or fail comes from the harness.
- D3 A run counts only when the tokens in the session's stored metrics equal the reported tokens for every model; its cost is the stored metric cost. Metric points are added as stored, so a repeated export fails the match. Rejected: matching events, because an advisor sends no request event; rejected: removing identical metric points, because two series can look identical once unlisted attributes are dropped; rejected: checking top-level totals because they cannot show a lost subagent or advisor model; rejected: a cost from the runs line because nothing would check it.
- D4 Anything that calls Claude Code runs only with `QRTX_TELEMETRY_BENCH=1`. Rejected: running it with the tests because they have no sign-in and it spends the usage limit.
- D5 `telemetry report` without `--session` keeps its output. Rejected: changing its table because `local-telemetry` promised it.
- D6 One primary measure, stored cost per run, with the band and allowed failures of Q5 and Q6; both are fixed here, and changing them is a new change. Rejected: judging several token counts because with enough measures one always moves; rejected: a significance test because a spread is readable without statistics.
- D7 The bench is a Go program in `scripts/telemetrybench`, and `compare` and `report --session` are in qrtx. Rejected: a qrtx subcommand that starts Claude Code because qrtx runs no model; rejected: a shell script because it could not be tested with the rest.
- D8 The task is written for this change and shipped with a hidden test. Rejected: reusing the tier hint plan's task because that plan is not merged and its check depends on it.
- D9 `compare` accepts runs from any harness. Rejected: only the shipped task because the ranked code search and tier hint work need their own tasks.
- D10 A version is a name plus model, effort, optional `--path <dir>` put first on `PATH` and `--settings <file>` passed to Claude Code. Rejected: switching branches or editing user settings because both change state outside the run.
- D11 Runs keep the user's settings so telemetry stays enabled, and use only the tools the task needs. Rejected: disabling hooks because the session hook is what starts the receiver and records the session id for the change check.
- D12 An unusable run makes A against B `inconclusive` instead of being dropped. Rejected: comparing the rest because the runs that fail to report may be the expensive ones.
- D13 The bench starts the receiver itself and checks it around each run, so a version whose `qrtx` runs the session hook cannot silently replace it. Rejected: refusing a `--path` that holds `qrtx` because comparing two qrtx builds is a main use.
- D14 One comparison covers one task; more tasks are compared one at a time. Rejected: pooling tasks because the spread between tasks would hide or fake a difference.
- D15 The advisor tool is disabled in bench runs except the advisor check, and `run` cannot compare advisor setups. Rejected: leaving it to user settings and instructions because it would change cost from run to run.
- D16 A task is a directory with `task.json`, starting files, hidden files and a check command, and `--task` selects one, because the shipped task does not use the tools being measured. Rejected: only the shipped task because it cannot show a change made to planning or to tier choice. The user asked to run tasks that measure the token reducer and compressor work.

## Risks

- There is one store and its records stay, so bench runs add to unattributed usage → the change check uses a slug starting `telemetry-smoke-` in a temporary project, and says it leaves a row (S14).
- Another harness that disables hooks gets no session start hook, so nothing starts the receiver → it must start it and key on `session_id`; a session without events is not usable (S4).
- Runs spend the usage limit → the first start is unguarded, later ones stop at the utilization limit (S17); the bench cannot see other usage measurements, which the docs say not to overlap.
- Exports may arrive after Claude Code exits, or be lost → the bench waits up to 30 seconds for a session to match, then writes the line as it is; `compare` marks it not usable (S4).
- A wide spread hides small improvements → `compare` prints the band, which is the smallest change it can report.
- Prompt caching and order change cost → versions alternate; the calibration spread includes the first, uncached run.
- Subagent or advisor usage may never match → `smoke` shows which; those setups are then not comparable.
- A metric export that is lost, repeated or sent as running totals → the session does not match and the run is not usable, so no verdict rests on it (S4).
- A runs line can be edited by hand → results are only as honest as the harness; `compare` proves agreement with the store, not that the harness judged well.

Deploy: ship the qrtx binary first, then use the bench from a clone at the same commit. The new commands need the new binary; an older one rejects them. The store format is unchanged.

Rollback: n/a (no stored data is changed; removing the code leaves the store and runs files as they are)

## Observed

- `telemetry/report.go`: `BuildReport` groups `api_request` events by change only. `Usage` has no split by model, and there is no per-session view. Usage before a session's first command naming a change is unattributed.
- `telemetry/receiver.go` stores `session.id`, `model`, `query_source`, `agent.name`, token counts, `cost_usd`, durations and `tool_result_size_bytes`. It stores no prompt or reply.
- `cli/telemetry.go`: `report` accepts `--change` and `--json`. `grep -n 'telemetry report' cli/help_test.go cli/json_golden_test.go` finds nothing.
- `claude -p` with Haiku and `--output-format json` on 2026-11-29: the two stored `api_request` events summed to input 4, output 181, cache read 58199, cache write 15784 and 0.00382969 USD, equal to the run's reported totals; `query_source` was `sdk`. One model, no subagent: nothing is shown about subagents, advisors or parallel runs.
- `recordCommand` in `cli/telemetry.go` stores a change slug even when the command fails, and only inside a qrtx project.
- Utilization of the five-hour window is not in the store. The tier hint plan's trial reads it from `rate_limit_info` in `stream-json` output; no sample is in this repository yet.
- `cli/cli.go` and `sync.go`: sync and telemetry session hooks run the `qrtx` on `PATH`, and a session id comes from the hook, then `QRTX_SESSION`, which a child process inherits.
- `qrtx change propose-context --change telemetry-compare` scores this `simple` with domain `(none)`. The archived `local-telemetry` plan used three phases, as this one does.
- Test inputs exist in `testdata/telemetry/logs.json` and `testdata/telemetry/metrics.json`.
- Live smoke test, 2026-11-30, `smoke --advisor` on `368466b`: `plain`, `subagent`, `parallel` and `change` passed; `advisor` failed with `model "claude-opus-5-5" is reported but not stored`. The advisor session stored one request event, for the main model, whose cost equalled the run's total, and no event for the advisor. Its stored metrics held both models with the reported tokens and costs. In every smoke session the metric tokens per model equalled the reported ones.
- Live smoke test rerun, 2026-11-30, `smoke --advisor` at `0daeca1`: `plain`, `subagent`, `parallel`, `change` and `advisor` all passed.
- Longer interactive sessions: in some without an advisor, metric tokens added as stored matched event tokens, including identical points that were separate series, so removing them lost tokens. In two sessions that consulted an advisor, the main model's own metric tokens fell short of its events: by 2 input tokens in one, and by about 2,400 output and 590,000 cache read tokens in another that spanned receiver restarts. Lost exports are a likely cause, not confirmed. The six sessions of the smoke run matched exactly. The points behaved as changes since the last export, not running totals.

## Assumptions

- The request covers measuring and comparing. Changing the ranked code search plan or the tier hint plan is not part of it.
- The user chose "Ship one small task": qrtx includes a fixed task and an opt-in runner, and other harnesses may also write runs files.
- Outcome: one command shows a session's stored usage and one compares two versions; a smoke run says which setups can be trusted.

## Non-goals

- Judging output quality: pass or fail comes from the harness.
- Detecting other usage measurements running at the same time.
- Comparing setups whose usage `smoke` shows cannot be matched, or advisor setups with `run`.
- Replacing the usage-limit rule of the tier hint plan or the file ranking rule of the ranked code search plan.
- Claiming an improvement from more passes alone.
- Measuring subscription usage limits per version.
- Changing the pass rules of the ranked code search plan or the tier hint plan.

## Deferred

- Applying the comparison to ranked code search and to tier hints, each in the plan that owns it.

## Tasks

### Phase per-session usage and reconciliation
{: id="phase-01" status="accepted" file="phases/01-sessions.md"}

### Phase pipeline smoke test
{: id="phase-02" status="accepted" file="phases/02-smoke.md"}

### Phase two-version comparison and verdict
{: id="phase-03" status="accepted" file="phases/03-compare.md"}

## Validate

- [x] V1.1 `go test ./... -count=1 -run 'TestTelemetrySession'` covers S1,S2,S3
- [x] V1.2 `go test ./... -count=1 -run 'TestTelemetryCompareRuns'` covers S4,S5
- [x] V1.6 `go test ./... -count=1 -run 'TestTelemetryCompareVerdict'` covers S6,S7,S8,S9,S10,S11
- [x] V1.3 `go test ./scripts/telemetrybench -count=1 -run 'TestOptIn|TestPreconditions|TestStop|TestSmoke'` covers S12,S13,S14,S16,S17
- [x] V1.7 `go test ./scripts/telemetrybench -count=1 -run 'TestRun'` covers S15,S18
- [x] V1.4 manual: with the user's go-ahead and no other usage measurement running, `QRTX_TELEMETRY_BENCH=1 go run ./scripts/telemetrybench smoke`, and record each check's result in this change; covers S13,S14
- [x] V1.5 `go test ./... -count=1`

## Constitution

- C1 Rule 1 → planned here with `qrtx change new` and `propose-context`; code waits for accepted phases and `finish-propose`.

## Review

- R1 Q5,Q6,Q7 mixed tasks could fake a verdict → D14, Q7 and S10: one task per comparison.
- R2 Q6,S8 a raw failure count as tolerance grew with calibration size → Q5 caps calibration failures and Q6 scales them; S6, S8.
- R3 Q5,D12 unusable or unrelated calibration runs narrowed the band → Q5 and Q7 require all usable runs of version A with its setup.
- R4 D3,D6,Q6 cost was unchecked and the comparison undefined → stored cost, above zero, with the formula and edge of Q6; S7, S9.
- R5 A4,Q7,D10 a model difference made tier comparisons impossible → Q7 lets A and B differ in model and effort; A4 narrowed to an extra measure and Non-goals names both plans' rules.
- R6 S5,S15 a timed-out run broke the runs file → `ended` and null totals in S4, S5, S15.
- R7 Q10,S13 smoke could pass an untested setup → Q10 requires stored evidence and a non-zero exit.
- R8 hint [QRTX_SESSION] `cli/sync.go`, `sync.go` write no runs file or store usage, so D2 holds, but an inherited id could pass the change check → Q11 clears it, S14 requires this run's id and a new slug.
- R9 Q10,Q11 the advisor could run unasked → D15, Q11, S15.
- R10 Q12,S17 no utilization exists before the first run → Q12 exempts the first start; task 2.1 captures a sample.
- R11 tasks 2.2, 3.1 matching was used before it existed → moved to task 1.4.
- R12 D10,D11,Q12 a version could change the receiver or the export → D13, Q12, S17.
- R13 Q13,S12,S18 tests could break CI or reach live data → tasks 2.1 and 3.3.
- R14 Deploy older binaries reject the new commands → Deploy reworded.
- R15 hint [omitempty-vs-presence session] `sync.go` → not a conflict because the session view of task 1.2 is a new type in `telemetry`, not the sync struct, and S2 requires its `usage` to appear as null.
- R16 hint [omitempty-vs-presence task] `sync.go` → not a conflict because runs lines are a new type read by task 1.4, not the sync struct, and S5 rejects a line without `task`.
- R17 D3,Q4,Q5 the live smoke test showed advisor tokens are missing from events → matching and cost use the stored metrics (D3), S1 and Q1 show them, and captured data tests it.
