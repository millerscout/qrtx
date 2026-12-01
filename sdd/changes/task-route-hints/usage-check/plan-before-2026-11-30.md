```change
name: task-route-hints
status: planning
packages: []
```

## Why

Every phase of a change is applied on whatever model the agent happens to run, so a docs phase costs as much as a locking phase. The idea taken from AgentCompress (arXiv 2601.05191) is "choose compute per task". qrtx hosts no model, so here it would become a tier hint per roadmap phase: `standard` or `strong`. No source says how much subscription limit a smaller model saves, so this change first checks usage alone and builds the hint only if a cheaper tier shows a clear saving.

## User request

Plan the integration of https://github.com/Mudassiruddin7/AgentCompress, possibly as a rewrite inside qrtx, with the research cited in its own document. After the integration plan recommended a rewrite as a model or effort tier per phase, the user answered "Yes, plan it". After later research recommended measuring first with two tiers, the user answered "Yes, revise it" to revising this change to measure before building. A review showed that replaying old phases could not be judged fairly, and the user chose "Usage-only check" instead.

## Acceptance

- **Usage checked first:** one fixed task run as a block under each setup is recorded in `usage-check/results.md` with the usage-limit change per block, ending in `go` or `stop` by a rule written before the blocks.
- **Safe rules:** on a table of archived phases that the user has reviewed, no phase labelled `strong` is routed `standard`.
- **Benchmark counts:** the benchmark prints exact matches of the rules and of always-`standard`, and how many phases the rules route `standard`.
- **Visible hint:** `qrtx change route --change <slug>` shows a tier and its reasons for each phase, and `--json` gives the same as data.
- **Override:** a `tier` attribute on a roadmap line wins over the rules and survives accepting a phase and writing phase tasks.
- **Nothing else moves:** `change status` output, existing manifests and `sdd-apply` behave as before, and `route` writes no file.

## Requirements

- Q1 The check SHALL run one fixed task, not taken from qrtx history, as a block of the same number of runs under three setups: `single` (Opus at `medium`, advisor off), `standard` (Sonnet at `medium`, advisor off) and `advisor` (Sonnet at `medium` with an Opus advisor), with one prompt, permission mode, tool list and time limit.
- Q2 Blocks SHALL be started by the user from a script, or by a waiting script that starts it because the user asked, with no other Claude use, each in a fresh five-hour window: the first utilization its runs report is at most 2 percent and every report in the block names the same reset time. The script SHALL stop a block that breaks either, work only in a new directory outside any repository and not edit user settings.
- Q3 `usage-check/results.md` SHALL hold, per run, the models that ran, tokens per model and whether the task's test passed, and per block the first and last five-hour utilization and the reset time from the run output. A block SHALL be void when a run uses a model that is neither its setup's nor a background model listed from the trial, a setup without an advisor shows one, no run of the `advisor` block consults it, a run is cut by the limit or time cap, the block is not in a fresh window or crosses a reset, or there is other Claude use. A void block is rerun whole once; a second void ends the check in `stop`.
- Q4 A block's points are its last reported utilization in percent, divided by its run count for points per run. With points per run for each setup, the tiered estimate SHALL be 13/21 of `single` plus 8/21 of `standard`. The result SHALL be `go` only when the `single` block moves the meter at least 20 points, the `standard` block passes the task at least as often as the `single` block, and the estimate is at least 10 percent below both `single` and `advisor`; otherwise `stop`. It is also `stop` when the trial cannot show the advisor running under `-p`, hooks switched off, or a run count that fits. When labels or rules later give another `strong` share, the estimate SHALL be recomputed with it and a failed threshold turns the result to `stop`.
- Q12 Before any block, a telemetry screen SHALL run the same task with `scripts/telemetrybench`: calibration of Opus at `medium` for 5 runs, then Opus and Sonnet at `medium` alternating for 5 runs each, judged by `qrtx telemetry compare`. The blocks SHALL run only when the verdict is `improvement` and 13/21 of the median Opus cost plus 8/21 of the median Sonnet cost is at most 0.9 of the median Opus cost. Any other verdict gives `stop` and stands, except that an `inconclusive` caused by a cut-short or unusable run allows one rerun of both groups in new directories; a second `inconclusive` gives `stop`.
- Q5 The rules SHALL give `strong` to phase text that holds a listed risk term, matched without regard to case where a word starts: at the start of the text or after any character that is not a letter or digit. Every other readable phase SHALL get `standard`.
- Q6 A benchmark test SHALL run the rules over labelled rows stored under `testdata/fixtures/route_bench/`, fail when a `strong` row is routed `standard`, and log the three counts in Acceptance.
- Q7 `qrtx change route --change <slug>` SHALL print one entry per roadmap phase in roadmap order, whatever its status. A change whose roadmap names no phase file SHALL get one entry for its task files: `phases/*.md` when that folder exists, else the `## Tasks` section.
- Q8 A non-empty `tier` attribute of `standard` or `strong` on the attribute line of a roadmap phase SHALL replace the computed tier, with source `override`, even when the phase file cannot be read. Any other non-empty value, or a `tier` in a roadmap that names no phase file, SHALL be an error.
- Q9 A phase without an override whose file is missing, unnamed, unreadable, empty or outside the change directory SHALL get `standard` with source `rules` and a reason saying so.
- Q10 `--json` SHALL print `slug` and `phases`, each with `id`, `phase`, `file`, `status`, `tier`, `source` (`rules` or `override`) and `reasons`, all keys always present.
- Q11 `route` SHALL write nothing, and existing commands, JSON goldens and manifests without `tier` SHALL behave as before.

## Scenarios

- S1 (Q1) WHEN the check reaches blocks THEN `results.md` shows one run count for all three setups, and the prompt, permission mode, tool list, time cap, background models, run count and rule dated before the first block.
- S2 (Q2) WHEN the script runs THEN it refuses a target directory inside a git repository and leaves `~/.claude/settings.json` byte-identical; a block whose first report is above 2 percent, whose reset time changes or that reports no utilization stops and is printed as void.
- S3 (Q3) WHEN a block meets a void condition THEN it is recorded with the reason, left out of the arithmetic and rerun once; a second void for that setup gives `stop`.
- S4 (Q4) WHEN the estimate is less than 10 percent below `single` or `advisor`, the `single` block moves fewer than 20 points, `standard` passes less often, or a trial condition fails THEN the result says `stop` with the arithmetic or the reason; WHEN the labelled or rule share makes a threshold fail later THEN the result changes to `stop`.
- S16 (Q12) WHEN the screen verdict is `no difference` or `regression`, the cost estimate is above 0.9 of Opus, or a second `inconclusive` arrives THEN `results.md` ends in `stop` with the verdict and no block is run; WHEN the task's check runs on the starting files THEN it fails.
- S5 (Q5) WHEN a phase of one documentation task also says "Migrate the stored claims" THEN its tier is `strong` and a reason names the matched term; "embrace" does not match the term `race`, and "block" does not match `lock`.
- S6 (Q5) WHEN a phase says `QRTX_CREDENTIALS`, "lockfile" or "goroutine" on a continuation line THEN its tier is `strong`; a phase with no term is `standard`.
- S7 (Q6) WHEN `go test . -run TestRouteBench -v` runs THEN it passes and logs the three counts; a table test shows that the same check fails for a `strong` row routed `standard`.
- S8 (Q7) WHEN the change has roadmap phases marked `review`, `accepted` and `planning` THEN all three are listed in order with their status.
- S9 (Q7) WHEN the change keeps its checkboxes in `change.sdd.md`, or has `###` headings and no phase file THEN there is exactly one entry with empty `phase` and `file`; when it also has a `phases/` folder, a risk term in one of those files makes the entry `strong`.
- S10 (Q8) WHEN a roadmap line holds `tier="strong"` on a phase the rules call `standard` THEN the entry shows `strong` and source `override`; `tier=""` is ignored.
- S11 (Q8) WHEN a roadmap line holds `tier="light"` or `tier="huge"` THEN the command exits non-zero and the error names the phase, the value and the two allowed values; a `tier` in a roadmap that names no phase file also exits non-zero, saying why.
- S12 (Q8) WHEN a roadmap with `tier` attributes goes through `AcceptFirstReviewPhase` and `WritePhaseTasks` THEN each `tier` attribute is still on its line, and `renderRoadmap` writes the attribute for a phase that carries a tier.
- S13 (Q9) WHEN a phase file is missing, empty, or its `file` attribute is `../../x.md` THEN the entry is `standard` with a reason, the command exits 0 and the outside file is not read; the same phase with `tier="strong"` shows `strong` and `override`.
- S14 (Q10) WHEN `route --change <slug> --json` runs THEN every entry has all seven keys; without `--change`, or with an unknown slug, the command exits non-zero with a message.
- S15 (Q11) WHEN `route` runs THEN no file under the repository changes, and `go test ./...` passes with the existing goldens unchanged.

## Decisions

- D1 Deterministic rules in `route.go`. Rejected: porting the AgentCompress controller because qrtx hosts no weights, the repository has no license file, and the authors' notebook does not reach the paper's results.
- D2 This change covers measuring and showing the hint. Rejected: adding the model mapping and the `sdd-apply` change now because nothing shows yet that tiers are worth acting on.
- D3 Check usage before building anything. Rejected: labels and rules first because a negative result would waste them.
- D4 Two tiers: `standard` (Sonnet at `medium`) and `strong` (Opus at `medium`, the same as `single`). Rejected: a `light` tier because nothing shows a third tier saves usage, and `strong` at `high` effort because it could cost more than not routing and needs a fourth block.
- D5 One fixed task and usage only. Rejected: replaying archived phases because their tests call names the phase text never gives (from reading, not compiled), one is judged only by CI, and a later solution is in the local module cache.
- D6 The five-hour utilization reported in the run output decides; tokens are recorded as support. Rejected: deciding on estimated dollar cost because a subscription is limited by usage windows.
- D18 A block may last as long as one window, with 45 runs (20, then 35 before the first block because the screen's meter readings showed 20 might not move `single` 20 points, then 45 on 2026-11-30 because the void first `single` attempt showed 35 might not either) and utilization taken from the run output. Rejected: the one-hour limit with a meter page read by the user because only 15 advisor runs fit in an hour, which may not move the `single` block 20 points, and all trial runs reported one fixed reset time.
- D19 A telemetry screen on API-price cost comes before the usage blocks, and only the blocks cover the advisor and the subscription limit. Rejected: blocks only because they spend about five times more before saying anything, and telemetry only because it measures neither the limit nor an advisor.
- D7 `## Rollback:`, `Deploy:` and `## Risks` do not affect the tier. Rejected: forcing `strong` on a non-n/a `Rollback:` because those lines are per change, and five of the six archived changes with phase files have one.
- D8 The benchmark fails only on `strong` routed `standard`; exact matches are reported. Rejected: an 80% held-out gate because the author of the rules sees all 21 phases, which come from only six changes.
- D9 Fixture rows hold a copy of each phase's text. Rejected: reading `sdd/changes/archive/` from the test because the fixture must stay stable and part of the module download.
- D10 A separate `route` subcommand. Rejected: new keys in `change status` because its output is read by hosts and pinned by tests.
- D11 A bad `tier` value is an error. Rejected: warning and using the rules because a typo in an override would silently lower a phase.
- D12 `RouteChange` is exported for `cli` and listed as unstable in `doc.go`. Rejected: declaring it stable before anything uses the hint.
- D13 `WriteRoadmap` replans from the request and resets statuses, so it also starts without tiers. Rejected: merging old tiers into a new plan because phase ids may name different work.
- D14 Accepting a phase is the user's approval of what came before: phase 1 approves spending usage, phase 2 accepts a `go` result, phase 3 approves the labels. Rejected: an approval inside a task because apply would carry on past it.
- D15 On `stop`, the user decides whether to drop the later phases and archive the result. Rejected: building the hint anyway because its only purpose is to save usage.
- D16 Quality is not measured beyond the task's own test; `task-route-apply` logs it on real phases. Rejected: claiming equal quality from one task.
- D17 `go` must beat the advisor setup too, although that is hard when advisor runs are mostly Sonnet: the advisor needs no code, so a router that does not use clearly less is not worth building. Rejected: comparing with `single` only.

## Risks

- One task may not resemble real phases → the result is only a gate; no saving size is claimed.
- The check ignores retries on a stronger tier, so it favours tiers → the result says so.
- The screen's noise band is the spread of 5 Opus runs; a spread wider than Sonnet's saving gives `no difference` → the result says `stop`, and no calibration runs are added to chase a verdict.
- The screen's check runs Claude-written code unsandboxed → the task is a small exercise run in a new directory outside any repository.
- `stop` is the likely outcome if the advisor setup uses little of the meter → that is the intended answer (D17).
- The 13/21 share comes from a term search, not from labels → recompute the estimate after phase 2 and show it.
- The meter may be coarse or include other use → 20-point minimum, 10 percent margin, fresh window, void rules.
- The reported utilization may lag the last request, and the reset time was seen only across seven minutes → the same measure applies to every setup, and a changed reset time stops the block.
- Global memory, skills and hooks load into runs → they are the same in every setup, hooks are switched off by a per-run setting that the trial must confirm, and a global instruction to consult an advisor is noted in the result.
- Blocks spend the user's limit: about a fifth of a five-hour window or more for each of three setups → the user starts each one.
- Labels are judgment → the user reviews them before accepting the rules phase.
- 21 phases from one repository can overfit the term list → no claim of savings is made from the benchmark.
- `sync-hardening` and `fix-subcommand-help` are being worked on in other worktrees, and phase 4 edits `runChange` in `cli/cli.go` → rebase before apply.

Deploy: n/a (read-only command, a script and a results file; nothing persists).

Rollback: n/a (revert the commit; nothing persists).

## Observed

- `roadmap.go`: `parseRoadmap` reads `id`, `status` and `file` with `parseBlockLine`; `blockAttr` can read a further `tier` attribute. `AcceptFirstReviewPhase` replaces only the status text, and `WritePhaseTasks` drops only the `needs-user` block. `renderRoadmap` rebuilds attribute lines from `roadmapPhase`.
- `change.go`: `SummarizeChange` and `taskFiles` give status and task files. `cli/cli.go` `runChange` dispatches the `change` subcommands, and its usage string lists them.
- `propose_score.go` `proposeBand` is an existing deterministic score. `propose_bench.go` has `loadPlanJSONL`, used by `propose_bench_test.go` with fixtures under `testdata/fixtures/`.
- `find sdd/changes/archive -path '*/phases/*.md'` finds 21 phase files in 6 of 14 archived changes. Of those 6, only `regression-suite` has `Rollback: n/a`.
- `doc.go` lists stable and unstable API. `CONTRIBUTING.md` asks for a test and `docs/format.md` on manifest format changes, and `examples/tic-tac-toe` must keep verifying.
- No `contract.sdd.md` exists outside `testdata/`. A search of Aurora's Go files for `status=%q` found no second writer of roadmap lines.
- `README.md` has the command table.
- The stream output of the three trial runs on 2026-11-29 held `rate_limit_event` entries with five-hour utilization in steps of 0.01 and a reset time.
- `~/.claude/settings.json` sets `advisorModel` to `opus` on this machine, and the reviewer reported an `effortLevel` of `high` for Opus under `modelSettings`. Anthropic's model configuration page ranks `--effort` above saved settings.
- `claude --help` of version 2.1.332 lists `--model`, `--effort`, `--settings`, `--permission-mode` and `--output-format`. Whether an advisor runs under `-p`, and whether a per-run setting switches hooks off, were not checked.
- Anthropic's docs checked on 2026-11-29 (`https://code.claude.com/docs/en/advisor`, `https://code.claude.com/docs/en/costs`) say advisor use counts toward plan limits, that `CLAUDE_CODE_DISABLE_ADVISOR_TOOL=1` turns it off, that team allowances use rolling five-hour and weekly windows, and give no per-model limit rate.
- A case-insensitive `grep` for the M2 terms at word starts matches 13 of the 21 archived phase files.

## Assumptions

- The user agrees to spend usage on the trial and three blocks, and approves this by accepting phase 1.
- The check compares the tiered estimate with `single` and with `advisor`. Neither is exactly this machine's saved settings (Opus with an Opus advisor), so it does not say whether routing beats those.
- The agent drafts the 21 labels (`standard`, `strong`: the lowest tier judged safe).
- The initial risk terms are `migrat`, `concurren`, `race`, `deadlock`, `credential`, `secret`, `authoriz`, `delet`, `data loss`, `lock` and `goroutin`. Phase 3 may change the list while Q5, Q6 and S6 hold.

## Non-goals

- No model or effort setting in qrtx, no change to `sdd-apply`, no host hook and no outcome log.
- No `light` tier and no quality comparison between models.
- No code from the AgentCompress repository.
- No weight precision routing.
- No handling of Claude credentials by qrtx.

## Deferred

- `task-route-apply`: `routing:` block in `.sdd.yaml`, `sdd-apply` follows the tier, escalates to `strong` on a failed test and logs outcomes.
- `task-route-host-hook`: optional host router, only if the outcome log shows misroutes the rules cannot fix.
- `task-route-light-tier`: a third tier on Haiku, and later experiments across Haiku, Sonnet and Opus (asked for 2026-11-30). A tier is added only if a measurement shows it saves usage.

## Tasks

### Phase usage check
{: id="phase-01" status="accepted" file="phases/01-usage-check.md"}

### Phase labelled rows
{: id="phase-02" status="review" file="phases/02-labelled-rows.md"}

### Phase rules and benchmark
{: id="phase-03" status="review" file="phases/03-rules-and-benchmark.md"}

### Phase read-only route command
{: id="phase-04" status="review" file="phases/04-route-command.md"}

## Validate

- [ ] V1.1 manual: read `sdd/changes/task-route-hints/usage-check/results.md` for the dated rule, the blocks, any void block and the `go` or `stop` line. covers S1,S2,S3,S4,S16
- [ ] V1.2 `go test . -run 'TestRoute' -v` covers S5,S6,S7,S8,S9,S10,S12,S13
- [ ] V1.3 `go test ./cli/ -run 'TestChangeRoute|TestSkillCommandsExist'` covers S11,S14,S15
- [ ] V1.4 `go test ./... && go vet ./...` covers S15

## Constitution

- C1 Rule 1 → the plan lives in this repository under `sdd/changes/task-route-hints/` and passes `finish-propose` before any code changes; `task-route-apply` is planned here too.

## Review

- R1 Q4,S4,M4 `go` against `advisor` is hard to reach → D17 keeps it and Risks says `stop` is then likely.
- R2 Q2,Q3,S3 void rules could loop and missed two cases → Q3 and S3: background models, both cases, one rerun.
- R3 1.2,Q4,S1 nothing gave a basis for the run count → 1.2 reads the meter around the trial.
- R4 Q3,Q4,D16 cheap failures could count as saving → Q4 requires `standard` to pass as often as `single`.
- R5 1.1,1.2 hooks off, effort and time cap were not made checkable → 1.1, 1.2, Q4 and Observed.
- R6 D14,D15,1.2,1.3 apply could run past the stops → explicit stops in 1.2 to 1.4 and a first check in phase 2.
- R7 Q4,Q1,S1 dropping `advisor` left the rule undefined → Q4: no advisor under `-p` means `stop`.
- R8 Q4,K3 no task recomputed the share → Q4, tasks 2.2 and 3.3.
- R9 [uncited-writer] other users of `sdd/changes` → not a conflict because they read changes, print the path or write other sections, the check adds files only under this change, `route` writes nothing, and the term list M4 is data of new code.
- R10 S16,D18 "no block is run" against a block lasting one window → not a conflict because D18 sets how long a block lasts once it runs, and S16 says a `stop` from the screen starts none.
