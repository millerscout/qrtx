```change
name: task-route-before-after
status: planning
packages: []
```

## Why

Model routing shipped off by default and its saving is unmeasured: a subagent starts without the main conversation and the main session keeps running, so routing can cost more than it saves. This change runs one small fixed change with the toggle off and on, several times each, and judges the difference with the existing comparison. `telemetrybench` already compares two versions, but both start from the same files, so the toggle in `.sdd.yaml` cannot differ between them.

## User request

"lets implement with a feature toggle and later do the b4 after". On 2026-12-01, asked where each run should start, the user answered "Fixed small change" over a saved long session, then said: "plan the before/after benchmark with a fixed small change".

## Acceptance

- **Fair pair:** the off and on runs start from the same fixed change and differ only in `routing.enabled`.
- **Verdict:** the result is one verdict of `qrtx telemetry compare` on cost per change, from five calibration runs and five alternating runs of each side, with the pass counts.
- **Trustworthy:** for every run it is visible whether its records, subagent calls and stored usage agree with its side, how many retries it took, and what each model cost.
- **Spend only on request:** nothing starts Claude Code until the user agrees to the measured runs.
- **Honest claim:** the routing text in `README.md` says what this one change showed and nothing wider.

## Requirements

- Q1 `telemetrybench run` SHALL let each version name a folder whose files, dot files included, are copied over the task's starting files before each of its runs, SHALL drop `QRTX_REPO` from every run, and SHALL otherwise behave as before for a version that names none.
- Q2 Each line of `runs.jsonl` SHALL hold the five-hour utilization the run reported, when it reported one; readers and the verdict SHALL treat files with and without it the same.
- Q3 The repository SHALL ship a routing task: one small change with two phases that both route `standard`, an `off` and an `on` folder that differ only in `routing.enabled`, the shipped `sdd-apply` text, and a check the untouched start fails and a reference solution passes.
- Q4 `telemetrybench routes` SHALL read finished runs and show for each its usage cost by model, its routing attempts and whether they, the subagent calls in its stream and its stored usage agree with its side, for the phases the task names; it SHALL start no Claude Code and no receiver and change no file.
- Q5 The measured result SHALL be recorded with the conditions that were fixed before the first run, without session ids, and the documentation SHALL claim only what it shows.

## Scenarios

- S1 (Q1) WHEN the routing task runs with its `off` and `on` folders THEN `change route` on each run's working directory reports `enabled` false or true as its side says, and the runs still alternate.
- S2 (Q1) WHEN a version's folder is missing or is a file THEN the command exits non-zero before Claude Code starts; WHEN a folder holds a symlink THEN that run is not started and the command exits non-zero.
- S3 (Q1) WHEN no version names a folder THEN the arguments given to Claude Code and the working files are the same as before; WHEN the caller has `QRTX_REPO` set THEN no run receives it.
- S4 (Q2) WHEN a run reports a utilization THEN its line holds it, and WHEN it reports none THEN the key is absent; `compare` gives the same verdict for runs files with and without the key.
- S5 (Q3) WHEN `change route` reads the task's start with the `off` or the `on` folder over it THEN the block is configured, `enabled` is false or true respectively, both phases are `standard` on `sonnet` and the two folders differ in no other setting; WHEN the reference solution is applied and every box ticked THEN finish-apply succeeds on it.
- S6 (Q3) WHEN the check runs on the untouched start THEN it fails; WHEN it runs on the reference solution THEN it passes, also when the working directory holds an extra test file that does not compile.
- S7 (Q3) WHEN `skills/sdd-apply/SKILL.md` changes and the task's copy does not THEN a test fails.
- S8 (Q4) WHEN an off run has one attempt for each phase with `enabled` false and no model, no `Agent` call and no subagent request THEN it is shown as followed. WHEN an on run has for each phase an attempt 1 with `enabled` true on a model whose name contains `sonnet`, plus at most an attempt 2 after a `fail` on a name containing `opus`, exactly one `Agent` call with a matching model for each attempt, and stored subagent requests on those models THEN it is too.
- S9 (Q4) WHEN a run lacks the record of a phase that should have been attempted, has `enabled` that contradicts its side, has an `Agent` call that no attempt accounts for, is an on run without a subagent request or an off run with one or with a second attempt THEN it is shown as not followed with the reason and the command exits non-zero. WHEN a phase's last attempt is `fail` THEN missing records of later phases are shown as stopped, not as not followed. WHEN a run did not end `ok` THEN it is shown as not judged.
- S10 (Q4) WHEN a phase has a second attempt THEN it is counted as one retry; WHEN a record has an empty session THEN it still counts for the run whose working directory it names.
- S11 (Q4) WHEN `routes` runs without `QRTX_TELEMETRY_BENCH` THEN it works, starts no Claude Code and no receiver and changes no file; WHEN a run's stored usage does not match its reported tokens THEN no cost is shown for it and it is marked not usable; WHEN a run's working directory is missing THEN the command says so and exits non-zero.
- S12 (Q5) WHEN the measured phase is done THEN `results.md` holds the conditions, the verdict, the medians, pass counts, retries, cost by model and utilization readings, holds no session id, and the routing text in `README.md` agrees with it.

## Decisions

- D1 A `files=<dir>` key on `--version`, copied over `start/` for that version's runs, with dot files keeping their names. Rejected: two task folders under one task name because one bench invocation takes one task, so the sides would no longer alternate; an environment override of `routing.enabled` in qrtx because it changes the product for the bench.
- D2 The existing `compare` rule, unchanged: side `a` is `off` and `b` is `on`; calibration is `off` alone, 5 runs, then `off` and `on` alternating, 5 each. Only `improvement` supports recommending routing; `no difference` or `regression` leaves it off by default and stands. Rejected: a new threshold because the comparison rule is fixed and was set before this result.
- D3 `routes` is read on all runs files before `compare` is run. One full rerun (new `--out` folders, calibration included, after asking the user again) is allowed when `routes` shows a run not followed, decided before the verdict is seen, or when the verdict is `inconclusive` only because runs were cut short, unusable or stopped at the utilization limit. A run that failed stays in the comparison. Every other `inconclusive`, and a second one of the allowed kinds, ends the measurement as `inconclusive`. Rejected: replacing single runs because it lets the expensive or odd ones be dropped; a rerun after seeing a verdict because it picks the result.
- D4 Both sides run `model=opus`, `effort=medium`, both written out on every `--version`, with the same installed `qrtx` (0.9.0 or later) and the same Claude Code version, its updater off (`DISABLE_AUTOUPDATER=1`) and the version checked before each command; `standard` on `sonnet`, `strong` on `opus`; the advisor disabled by the runner. The user's own Claude Code settings and agents load in both, and the shared prompt forbids any subagent that the routing step does not ask for. Rejected: the runner's default `haiku` because routing to a stronger model than the main one cannot save; dropping the `Agent` tool from the off side because both sides come from one task file.
- D5 A run's records are found by the project id of `<runs folder>/<run>/work`, so runs folders stay where they were written until the result is recorded; the store is the one the user settings name, resolved without starting a receiver, and `compare` is pointed at the same one. Rejected: the session id alone because it depends on a hook and can be empty.
- D6 The check for following a side is a `routes` subcommand of the developer program; it takes the task folder for the slug and phase ids, and reads each run's `stream.jsonl` for `Agent` calls and their model. Rejected: new fields in `compare` because it reads runs files of any harness and knows nothing about routing; phase ids from the records or the run's manifest because a missing phase would not show and the run can edit its manifest.
- D7 Utilization is an optional key under runs format 1 and is reported only. Rejected: format 2 because an older `qrtx` would refuse the file; judging on it because the five-hour window counts all of the user's use.
- D8 The hidden test sits in its own package of the task and the check tests only that package. Rejected: a shell command that removes the run's tests because it needs `sh` and deletes files.
- D9 A fresh session on a small fixed change (the user's choice). Rejected: forking a saved long session in this change because it needs resume support and a private transcript that cannot be part of a public repository.
- D10 Results are written by hand into `sdd/changes/task-route-before-after/results.md` as numbers. Rejected: committing `runs.jsonl` or the records because they hold session ids and local paths.

## Risks

- A small fresh session has little context to keep away from the subagent → `no difference` or `regression` is likely; it measures the overhead of delegating, and the claim is limited to this change (D9).
- The agent does not follow the skill → `routes` shows it per run and the result then does not count (D3). It cannot prove which phase a subagent worked on: records are the agent's own report, matched only by count and model.
- The calibration spread is wider than the difference → the verdict is `no difference`; it is reported as it is.
- The runs spend usage → they start only after the user agrees to the total: smoke (5 short runs), a pilot of 2, then 15, and up to 15 more for a rerun. The runner stops at 70 percent of the five-hour window, but the first run of each command starts unconditionally, so usage is checked before each command.
- The check runs code Claude wrote, unsandboxed → as documented for `telemetrybench`; the task is tiny and its tools are limited to a listed set.
- Another Claude session runs during the measurement → cost is matched per session and unaffected; utilization readings are, and are labelled so.
- A personal `sdd-apply` skill may be used instead of the task's copy → the prompt names the file to read, and `routes` checks the behaviour.

Deploy: n/a (a developer program, test data and one optional key that older readers ignore).

Rollback: n/a (nothing is migrated; removing the key, the folder option and the task restores the earlier behaviour).

## Observed

- `scripts/telemetrybench/run.go`: `version` accepts `name`, `model` (default `haiku`), `effort`, `path` and `settings`; `compareRuns` takes one task, copies `start/` into `<out>/<run>/work` and alternates versions.
- `scripts/telemetrybench/task.go`: `tools` and `allowed` come from `task.json` (the shipped one allows rules such as `Bash(go test *)`); `copyTree` removes a destination before writing and refuses non-regular files; `judge` copies the work, adds `hidden/` and runs `check` there. Only `testdata/task` is embedded.
- `scripts/telemetrybench/smoke.go`: the `subagent` check already requires a stored subagent request, so subagents need no runner change.
- `scripts/telemetrybench/claude.go`: runs drop `QRTX_SESSION` and `CLAUDE_CODE_SUBAGENT_MODEL`, and `parseStream` reads the five-hour `utilization`, which `telemetry.Run` has no field for.
- `scripts/telemetrybench/run_test.go`: the stand-in `taskRun` writes only `ranges.go`.
- `telemetry/runs.go`: `parseRun` requires named keys and ignores others. `telemetry/compare.go`: at least 5 calibration runs and 5 of each side, one main model and effort per version; the cost is the stored cost of the whole session.
- `verify.go`: `RepoRoot` lets `QRTX_REPO` override the project root, so a caller that sets it would redirect a run's `qrtx` commands.
- `route.go`: `LogRoute` writes `project`, `enabled`, `tier`, `model`, `attempt`, `result` and `session` to `routing-<date>.jsonl`; `routeRiskTerms` sends a phase to `strong`. `telemetry.Read` counts a line without a name as broken, so it cannot read these records.
- 2026-12-01, a folder without git, scratch store: `qrtx change status`, `route`, `route-log`, `finish-apply` and `qrtx sync claim` (skipped) each exited 0, so the runner needs no `git init`.
- `sdd/changes/archive/2026-12-01-task-route-hints/change.sdd.md`: the one manual routed apply cost 0.18 USD on Opus and 0.04 USD on Sonnet (API-price estimates) for one phase; there was no off run.
- Existing names the tasks use: `README.md` ("Whether this saves anything is unmeasured." in its routing section), `docs/telemetry.md`, `compareRuns`, `RouteChange`, `LogRoute`, `FinishApply` in `finish.go`, the task files `task.json`, `prompt.md`, `go.mod.in`, `start/` and `hidden/` that `task.go` reads, `runs.jsonl` and `stream.jsonl` that `run.go` and `claude.go` write, the `subagent` check of `smoke.go`, the `.sdd.yaml` routing block with `routing.enabled`, the `check` and `utilization` keys, `telemetry.Run`, and `skills/sdd-apply/SKILL.md`.
- Not in the repository yet (2026-12-01): `scripts/telemetrybench/testdata/route-task/` with its `versions/off/`, `versions/on/`, `zzcheck` package and `.claude/skills/sdd-apply/SKILL.md` copy, `sdd/changes/task-route-before-after/results.md`, the `files=` key and the `routes` command. `DISABLE_AUTOUPDATER=1` sets a Claude Code variable the repository does not use.

## Assumptions

- The user wants the comparison on a fixed small change; a saved long session is later work.
- Fifteen runs of a two-phase task cost a few US dollars at API prices (a guess from the one manual run).
- The main agent can start a subagent on a named model in a headless run, as the manual run did.

## Non-goals

- No measurement of long sessions, and no claim about a subscription limit.
- No change to the comparison rule, to routing rules or to qrtx commands.
- No Haiku tier.

## Deferred

- `task-route-long-session`: the same comparison started from a saved long session, where routing has context to keep out of the subagent.
- `task-route-light-tier`: a Haiku tier, only if a measurement shows routing saves.
- `task-route-host-hook`: only if the records show misroutes the rules cannot fix.

## Tasks

### Phase runner compares two setups
{: id="phase-01" status="accepted" file="phases/01-runner.md"}

### Phase routing task
{: id="phase-02" status="accepted" file="phases/02-route-task.md"}

### Phase measure and report
{: id="phase-03" status="accepted" file="phases/03-measure.md"}

## Validate

- [ ] V1.1 `go test ./scripts/telemetrybench/` covers S1,S2,S3,S5,S6,S7,S8,S9,S10,S11
- [ ] V1.2 `go test ./telemetry/ ./scripts/telemetrybench/` covers S4
- [ ] V1.3 `go test ./... && go vet ./... && GOOS=windows go vet ./...` covers S3
- [ ] V1.4 manual: spends usage, only after the user agrees: `results.md` holds the measured result and `README.md` agrees with it, covers S12

## Constitution

- C1 Rule 1 → the plan lives in this repository under `sdd/changes/task-route-before-after/`, passes `finish-propose` before any code changes, is applied with `/sdd-apply` (phase files) and is filed with `/sdd-archive` after V1.4.

## Review

- R1 S8,S9,D3,D4,A1 both sides get the `Agent` tool and the user's own agents load, so an unrelated delegation would break a side → D4, S9 and task 2.3: the shared prompt forbids it and `routes` flags it.
- R2 S8,S9,S10,A3 a legitimate retry on `strong` and full model names were undefined → S8, S9 and task 1.3.
- R3 S9,D2,D3,K2 a run that stops after a failure looked not followed, which would discard real failures, and a rerun could follow a seen verdict → S9 and D3.
- R4 Q1,D1,S1,S5 reusing `copyTree` on a folder would rename `.sdd.yaml` → D1, S1 and task 1.1: tested with the real `on` folder through the runner.
- R5 M3,K4,D3 problems of the on side would show only after paid calibration → task 3.2: an uncounted pilot of both sides.
- R6 Q3,S6 nothing proved the small change can finish or that its commands are allowed → S5 and tasks 2.1, 2.3.
- R7 D2,D3,S12 a Claude Code update or a missing `model=opus` makes the verdict `inconclusive` → D4, D3 and task 3.2.
- R8 A3,Q4,S8 following cannot be proved per phase → A3, Q4, D6 and the narrowed risk: matched by count and model.
- R9 Q4,S9,D6 `routes` had no source for the expected phases → D6 and task 1.3: `--task`.
- R10 Q4,S11,D5 reading must start no receiver, use the store the runs wrote, and parse routing lines → Q4, S11, D5 and task 1.3.
- R11 D5,S10 the join breaks when a folder moves and `QRTX_REPO` would redirect records → Q1, S3, S11, D5 and task 1.1.
- R12 D8,S6 the task needs `go.mod.in`, exported functions and a named check path → task 2.1.
- R13 A4,K4,M2 the first run of a command starts unconditionally and the run total was understated → the usage risk and phase 3.
- R14 S12,D10 `results.md` had no path → D10.
- R15 A5 the README sentence was misquoted → task 3.4.
- R16 C1 Rule 1 also covers apply and archive → C1.
- R17 D1,D7,RB `sdd/changes` is used by change.go, cli/cli.go, cli/tracker.go and others → not a conflict because those use the repository's planning folder, this change alters bench flags and runs data, and the task's nested folder lives under `testdata`.
