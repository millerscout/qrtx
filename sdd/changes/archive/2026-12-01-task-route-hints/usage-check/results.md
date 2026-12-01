# Usage check results

## Fixed conditions (written 2026-11-29, before any real run)

| Setup | `--model` | Effort | Advisor |
|---|---|---|---|
| `single` | `opus` | `medium` | off (`CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1`) |
| `standard` | `sonnet` | `medium` | off (`CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1`) |
| `advisor` | `sonnet` | `medium` | `advisorModel` `opus` |

- **Prompt:** `testdata/task/prompt.md`, sha256 `7a0b986d2235659eae8739436152ee158a5ee2f9e6acec3aedcd7037a7745960`.
- **Test:** `testdata/task/hidden/zz_hidden_test.go`, sha256 `d301f12900e29209241af911455f16210f302022e34f42777f27375bd4556d42`.
- **Script:** `run.sh`, sha256 `61573f766b02d7f66650cac13a2fd226611495a2762fe2d7e29b671dbf5b98fa`; `meter.py`, sha256 `34d7bfea5a4072cbc0dbd7839f641d06ce2f1916d211f8bee84effa749adc368`.
- **Permission mode:** `acceptEdits`, with `--strict-mcp-config`.
- **Tools:** `Bash,Read,Edit,Write,Glob,Grep`.
- **Allowed tools:** `Read`, `Edit`, `Write`, `Glob`, `Grep`, `Bash(go test *)`, `Bash(go vet *)`, `Bash(go build *)`, `Bash(gofmt *)`.
- **Hooks:** off through `--settings` (`disableAllHooks`).
- **Time cap:** 900 s per run.
- **Run count:** 45 per setup (raised from 20 to 35 on 2026-11-30 before the first block, and to 45 the same day after the void `single` attempt).
- **Background model:** `claude-haiku-5-5`.

## Rule (Q4)

A block's points are its last reported utilization in percent, divided by its run count for points per run. With points per run for each setup, the tiered estimate is 13/21 of `single` plus 8/21 of `standard`. The result is `go` only when the `single` block moves the meter at least 20 points, the `standard` block passes the task at least as often as the `single` block, and the estimate is at least 10 percent below both `single` and `advisor`; otherwise `stop`. It is also `stop` when the trial cannot show the advisor running under `-p`, hooks switched off, or a run count that fits.

A block is in a fresh window when its first report is at most 2 percent and every report names one reset time.

## Caveat

The prompt, and this machine's global `CLAUDE.md`, ask for advisor consultation. That raises the advisor block's usage and so favours `go`.

## Telemetry screen (written 2026-11-29, before any screen run)

- **Task:** `testdata/telemetry-task`; `task.json` sha256 `5487f49dca7a109af01a1465123c81f94d00c214fd60a0aa1fac38d360253805`. Prompt and hidden test have the hashes above.
- **Runs:** calibration of `opus` at `medium`, 5 runs; then `opus` and `sonnet` at `medium` alternating, 5 each. The advisor tool is off.
- **Rule (Q12):** blocks run only when `qrtx telemetry compare` says `improvement` and 13/21 of the median Opus cost plus 8/21 of the median Sonnet cost is at most 0.9 of the median Opus cost. Any other verdict is `stop` and stands. An `inconclusive` from a cut-short or unusable run allows one rerun of both groups in new directories; a second is `stop`.
- **Not used:** the `merge-ranges` runs under `~/bench/opus-sonnet`.
- **Directories:** `~/bench/route-cal` and `~/bench/route-ab`; the one allowed rerun uses `~/bench/route-cal-2` and `~/bench/route-ab-2`.
- **Result, 2026-11-29, first attempt (run by the agent at the user's request, from a clean shell environment):** **passed**, so the blocks run. This is not the check's final `go`.
- **Smoke (`--model sonnet`):** `plain`, `subagent`, `parallel` and `change` passed; `advisor` not run.
- **Runs files:** `~/bench/route-cal/runs.jsonl` sha256 `e13feab7474e950e300b1db5fcb26bb599d337aeca4e88e0863c6077f0ba6408`; `~/bench/route-ab/runs.jsonl` sha256 `ec62e447ba89a6dfc0233c12c74eb159cfc52d00b1d7b687070bc1969329d515`.
- **`qrtx telemetry compare`:** `improvement`, change -51.1%, noise band 20.4%, 15 of 15 runs usable and passed.

| Group | Version | Runs passed | Median cost (USD, API-price estimate) |
|---|---|---|---|
| calibration | `opus` | 5/5 | 0.4293 |
| A | `opus` | 5/5 | 0.4278 |
| B | `sonnet` | 5/5 | 0.2090 |

- **Cost estimate:** 13/21 × 0.4278 + 8/21 × 0.2090 = 0.3445, at most 0.9 × 0.4278 = 0.3850. It is 19.5% below Opus. The comparison group's Opus median is used.

## Trial

- **`single`, 2026-11-29, 1 run:** passed in 113 s, 8 turns. Models: `claude-opus-5-5` (output 13332, cache read 90182, cache write 16827) and `claude-haiku-5-5` (input 1950, output 18, a background model). No hook events, no advisor tool, `apiKeySource` `none`. One denied compound command that included `go version`.
- The run started inside the desktop app's terminal with a Claude session active.
- The stream's `rate_limit_event` showed five-hour utilization 0.27, then 0.28.
- `summarize.py` crashed on a real event whose `message` is a string; fixed and re-run on the saved stream. `run.sh` is unchanged.
- **`standard`, 2026-11-29, 1 run:** passed in 98 s, 13 turns. Models: `claude-sonnet-5-5` (output 13907, cache read 82665, cache write 17601) and the Haiku background model. No hook events, no advisor tool. One denied compound command.
- **`advisor`, 2026-11-29, 1 run:** passed in 235 s, 13 turns, 2 advisor calls. Models: `claude-sonnet-5-5` (output 11271, cache read 125268, cache write 21413), `claude-opus-5-5` (input 35339, output 15847) and the Haiku background model. No hook events. One denied compound command.
- **Trial conditions:** models as named, hooks off, advisor runs under `-p`, `apiKeySource` `none`. Background model: `claude-haiku-5-5`.

| Setup | Claude Code cost estimate (USD) | Five-hour utilization seen in the stream |
|---|---|---|
| `single` | 0.420 | 0.27 to 0.28 |
| `standard` | 0.218 | 0.29 to 0.30 |
| `advisor` | 0.666 | 0.30 to 0.32 |

The estimates are not subscription usage. Utilization has steps of 0.01 and includes any other use, so one run cannot separate the setups. All three runs reported the same reset time.

**Decision, 2026-11-29 (user):** a block may last one window instead of one hour, utilization comes from the run output, and the run count is 20. Fixed before the first block.

**Decision, 2026-11-30 (user):** the run count is 35, before any block. Meter readings in the screen's streams put an Opus run at about 0.8 to 1 point, so 20 runs might move the meter fewer than the required 20 points. The readings are in whole points and include other use. The rule (Q4) is unchanged.

**Decision, 2026-11-30 01:45 (user), before any block:** the agent sets up a delayed start of the `single` block, to run after other Claude work finishes.

- **Script:** `wait_and_run.py`, sha256 `27a3e82f0a2d85ae7a053f3b1220dffaa5b54dfc81887b7e505186ce42aeacbc`. `run.sh` and `meter.py` are unchanged.
- **Start rule:** at least 60 s after the window reset of 2026-11-30 06:39:59 (-03:00), with no model reply in any `~/.claude/projects/**/*.jsonl` for 10 minutes. A reply after that reset opens a window, so the start then waits until 5 h 2 min after the latest such reply.
- **Deadline:** 2026-11-30 12:00 (-03:00). Past it, no run starts.
- **Environment:** a new process session, `env -i` with `HOME`, `USER`, `LOGNAME`, `PATH`, `TMPDIR` and `LANG`, under `caffeinate -is`. Log: `~/uc-block-single.wait.log`.
- **Other use:** after the block the log lists any local transcript with a reply during it, apart from the block's own. Use on claude.ai or another device is not visible.


## Blocks

### `single`, attempt 1, 2026-11-30: **void** (other Claude use)

- **Folder:** `~/uc-block-single`, started by `wait_and_run.py` at 06:41:05, ended 07:49:22 (-03:00). `summary.txt` sha256 `584d5bc700a08c4c9815ae34b5cd38485d708ac10778e8d8059ea83f820d1012`; wait log sha256 `3fa775943c2344144098689532a30900b8479f3474505707ba0f893ec00a28a6`.
- **Runs:** 35 of 35 passed, all exit 0; model `claude-opus-5-5` in every run, no advisor calls, no hook events.
- **Meter:** first 0%, last 23%, one reset time (1796049600). `meter.py` says `ok` because it checks only the fresh window and the reset.
- **Void reason (Q3):** model replies during the block from a session in another project and two of its subagents (07:33 to 07:49), and from this check's own agent session (07:34 to 07:35, answering a status question).
- **Not counted.** One rerun is left; a second void ends the check in `stop`.
- **Sizing note:** the meter read 15% after run 27, which ended before the first other reply in the log, and 23% after run 35. At 15 to 16 points per 27 runs, 35 clean runs would reach about 19 to 21 points, against the 20 required.

**Decision, 2026-11-30 (user), after the void attempt and before any counted block:** the run count is 45 for all three setups, for the rerun and the blocks after it.

- **Why:** the void attempt's clean part suggested 35 runs would reach about 19 to 21 points, too close to the required 20. This count was chosen after seeing `single` data and before any `standard` or `advisor` block. The rule (Q4) is unchanged.
- **Rerun:** `wait_and_run.py` (same file), folder `~/uc-block-single-2`, window reset 2026-11-30 11:40:00 (-03:00), deadline 2026-12-01 06:00 (-03:00), log `~/uc-block-single-2.wait.log`, same environment as the first attempt. This is the one rerun of `single`.

### `single`, attempt 2, 2026-11-30: **void** (other Claude use)

- **Folder:** `~/uc-block-single-2`, started 11:41:01 (-03:00), planned 45 runs. It ran to the end at 13:21:07: 45 of 45 runs passed, meter 0% to 51%, one reset time (1796067600).
- **Void reason (Q3):** local transcripts show model replies from sessions in another project from 12:00:20, from another qrtx session at 12:13:27 and from this check's agent session from 12:23:43.
- **Not counted.** This was the one rerun.

## End of the check

**Decision, 2026-11-30 (user):** implement the routing behind a feature toggle, off by default, and do a before/after comparison later. The usage check no longer gates the build. No `go` or `stop` was computed from blocks: neither `single` attempt counted, and `standard` and `advisor` never ran. The saving on a subscription limit is unmeasured. Earlier requirement, decision and scenario numbers in this file refer to `plan-before-2026-11-30.md`.

