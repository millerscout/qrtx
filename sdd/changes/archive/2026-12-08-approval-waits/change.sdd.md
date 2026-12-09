```change
name: approval-waits
status: complete
packages: []
issues: [file:sdd-ytziv7]
```

## Why

The 2026-12-07 re-run of the go test measurement shows full-suite time is no longer the bottleneck, so the speed plan's rule (`speed-plan.md` step 5, "Cut human waits") applies: the next lever is the time a change spends waiting for the user to approve. Each change asks several times: plan approval, "start session", "push", "PR", and often a scope question. The approach is one go-ahead per change between plan and PR, written as a rule next to the agent-habit rules, plus no plan mode for a single-file edit. This closes backlog item `file:sdd-ytziv7` (speed-check). The plan does not claim any change to go test time.

## User request

The user chose to plan how to cut human approval waits per change, and approved this approach in chat: (1) fold the recurring confirmations (scope, "start session", "push", "PR") into one go-ahead per change between plan and PR; (2) add that as a short rule in the same place `agent-habit-rules` put its rules, with a scenario that a change needs at most one go-ahead between plan and PR; (3) skip plan mode for single-file edits; (4) re-measure in a week. Asked whether that one go-ahead also accepts every phase, the user answered: one go-ahead covers phases.

## Acceptance

- `qrtx constitution show` lists a Rule 7 that says a change needs at most one go-ahead between plan and PR, and what the go-ahead covers.
- An agent reading `/sdd-apply` and `/sdd-propose` finds the same rule, and finds that a single-file edit (`propose-context` prints `score: simple`) does not enter plan mode.
- The rule does not remove a question that the skills already require (a Decision proves wrong, a task would break a constitution rule, a constitution proposal waits), and it voids itself when scope grows or a Decision is changed.
- The re-measure is reproducible on this machine: the waits script, with its cap, is at a named path and the plan says how to run it.

## Requirements

- Q1 A change SHALL need at most one user go-ahead between the accepted plan and the opened PR, and that go-ahead SHALL cover scope, starting the implementation session, pushing, opening the PR and accepting every phase of the plan.
- Q2 The go-ahead SHALL name push and PR in the user's own words, and SHALL become void when scope grows or a Decision is changed; the agent SHALL then ask again.
- Q3 The rule SHALL NOT suppress the asks that `/sdd-apply` requires: a Decision that proves wrong, a task that would break a constitution rule, and a waiting constitution proposal. A failing test stays on its phase and asks nothing, as apply says today.
- Q4 A request that names exactly one file and one acceptance check (the `simple` band as `sdd-propose` defines it) SHALL NOT enter plan mode; the agent writes the one-task plan, runs `finish-propose`, then edits.
- Q5 A change that is not a single-file edit SHALL keep plan mode and its one `ExitPlanMode` approval.
- Q6 The rule SHALL sit in `sdd/constitution.md` and in the sdd skills, so the constitution check at planning and the skill text at apply both carry it.
- Q7 The re-measure SHALL use a script that counts waits per session and caps each wait, kept at a path the plan names.

## Scenarios

- S1 (Q1) WHEN a change has an accepted plan and the user said "go ahead, push and open the PR" once THEN the agent starts the implementation session, pushes and opens the PR with no further question, and the transcript shows no other `AskUserQuestion` or `ExitPlanMode` between plan and PR.
- S2 (Q1) WHEN the plan has several phases and the user gave the go-ahead THEN the agent sets every roadmap line to `accepted` in that same step and apply does not ask for a per-phase approval.
- S3 (Q2) WHEN the go-ahead did not mention push or PR THEN the agent asks once, naming both, and does not push.
- S4 (Q2) WHEN scope grows or a Decision is changed after the go-ahead THEN the agent asks again before continuing, and the earlier go-ahead is not reused.
- S5 (Q3) WHEN a Decision proves wrong, a task would break a constitution rule, or `Constitution proposals waiting:` prints during apply THEN the agent still stops and asks the user, even though the go-ahead was given.
- S6 (Q4) WHEN the request names exactly one file and one check and `qrtx change propose-context` after `change new` prints `score: simple` THEN the agent writes the one-task plan, runs `finish-propose` to exit 0 and edits the file, with no plan mode and no `ExitPlanMode`.
- S7 (Q5) WHEN the request names no file, or `propose-context` prints `context` or `goldfish` THEN the agent uses plan mode and one `ExitPlanMode`, as today; if the score is not `simple` after the agent skipped plan mode on its reading of the request, it stops and enters plan mode before going on.
- S8 (Q6) WHEN `qrtx constitution show` runs and `TestSkillApplyAgentHabits` and `TestSkillProposePlanMode` run THEN Rule 7 is listed and both tests pass on these sentences: `A change needs at most one go-ahead between its accepted plan and its pull request` and `stands in for `accepted`` in `sdd-apply`; `Skip plan mode` for the `simple` band in `sdd-propose`.
- S9 (Q7) WHEN `python3 -I /Users/aurora/projects/mimile/speed-measure/waits.py` runs THEN it prints waits per session (median, max) and per day and tool, with each wait capped at 600 s.

## Decisions

- D1 The rule goes in both `sdd/constitution.md` (Rule 7) and the sdd skills, with a test pinning the skill text. Rejected: skills only, because a constitution rule is read at planning and is the only place a plan must cite with a `C<n>` line; and constitution only, because agents read the skill at apply and `agent-habit-rules` D3 kept the habits in both for the same reason. Rule 7 is hand-written in this plan, as Rule 6 was in #125, because the user approved it in chat; the proposal queue is not used since there is no proposal to answer.
- D2 One go-ahead covers scope, starting the session, push, PR and all phases. Rejected: one approval per phase, because the user answered that one go-ahead covers phases, and Rejected: one approval per action (scope, push, PR), because that is the current cost.
- D3 The go-ahead is void when scope grows or a Decision changes, and never covers failing tests, a Decision that proves wrong or a waiting constitution proposal. Rejected: a blanket "never ask again", because the harness only allows commit or push when the user asked for it and apply must stop on a wrong Decision.
- D4 "Single-file edit" means the `simple` band as `sdd-propose` states it (the request names one file, one acceptance check); the agent reads it from the request, and confirms with `propose-context` after `change new`, which is a writer and so cannot run before plan mode. If the printed score is not `simple`, the agent enters plan mode then. `proposeBand` in `src/core/propose_score.go` checks a path or identifier, under two bullets and no overlap, not "one file", so it can be looser than the skill text; that is accepted. Rejected: running `change new` before plan mode to get the score, because it writes files and the plan-mode lists keep it a writer; and rejected: tightening `proposeBand`, because that is a Go change outside this request.
- D7 The go-ahead stands in for the `accepted` mark: the agent writes `accepted` on every roadmap line when the go-ahead arrives, and `sdd-apply` and `sdd-propose` text say so. Rejected: changing apply to ignore the mark, because `status` and `open_phase` read it.
- D8 A failing test stays on its phase and asks nothing, as `sdd-apply` line 19 says. Rejected: adding an ask on a failing test, because that adds a wait.
- D5 The re-measure runs the waits script from `/Users/aurora/projects/mimile/speed-measure/waits.py`. That folder is not under git (no `.git` above `mimile/`), so the script is not tracked and the re-measure reproduces on this machine only; that loss is accepted. Rejected: committing it under `scripts/` of this repository, because it reads one user's `~/.claude` transcripts and is not part of qrtx.
- D6 The re-measure is a separate backlog item in a week (Deferred), not a task here. Rejected: a task here, because it needs a week of new sessions to exist.

## Risks

- An agent treats an old go-ahead as covering new scope → S4 and the "void" wording in the rule, tested in the skill text.
- The wait counts under-state the saving, since permission prompts, prose questions and idle time between sessions are not measured → say so in Assumptions and compare only `AskUserQuestion` and `ExitPlanMode` waits per session before and after.
- The rule is not followed since nothing enforces it mechanically → accepted; Rules 4 and 5 are also unenforced, and the re-measure shows whether it holds.

Deploy: n/a (Markdown skill text and a Go test in this repository; nothing persists outside git).

Rollback: n/a (revert the commit; no data written).

## Observed

- Re-run on 2026-12-07 of `python3 -I /Users/aurora/projects/mimile/speed-measure/gotest_before_after.py`: go test per session before #90 is 610.2 min over 51 sessions, about 12.0 min; after #94 it is 270.3 min over 27 sessions, about 10.0 min. Targeted `-run` is 134.3 of 270.3 min (about 50%); full `./...` is 14 runs over 27 sessions, about 0.5 per session. So full-suite time is no longer the bottleneck.
- Re-run on 2026-12-07 of `python3 -I /Users/aurora/projects/mimile/speed-measure/waits.py` (this plan extended it with `start_session` and a 600 s cap): medians of `AskUserQuestion` and `ExitPlanMode` are 38 to 196 s on 12-05 to 12-07; capped daily totals about 14, 47 and 43 min; 46 sessions had a wait, median 5 waits per session, max 33; 12-07 alone had 28 `ExitPlanMode` calls. `start_session` offers return in 0 to 9 s because the card answers at once, so they are not a measured wait.
- `sdd/constitution.md` holds Rules 1 to 6; Rule 4 and Rule 5 came from the proposal queue and Rule 6 from #125 (`git log -S "Rule 6"`).
- `src/core/skills/sdd-apply/SKILL.md` lines 20 to 23 hold the agent habits and `src/core/skills/skills_test.go:252` `TestSkillApplyAgentHabits` pins them; `sdd-propose/SKILL.md:24` holds the `Plan mode:` paragraph and `TestSkillProposePlanMode` (line 291) pins it.
- `sdd/changes/archive/2026-12-04-agent-habit-rules/change.sdd.md` D3 kept the habits in both the constitution and the skill.
- `git -C /Users/aurora/projects/mimile/speed-measure rev-parse --show-toplevel` fails: the folder is not tracked.
- `qrtx change propose-context --change approval-waits` printed `score: context`, no overlap, and backlog item `sdd-ytziv7 speed-check`.

## Assumptions

- Cutting the count of decisions per change, not the length of each wait, is what saves time; waits include time the user was away, so the plan judges by medians and by waits per session, not by totals.
- Permission prompts and idle time between sessions are not measured; the saving may be larger or smaller than the wait counts show.
- A single-file edit is a request naming one file and one check; other small edits keep plan mode. `propose-context` may still print `simple` for a looser request (D4).
- The user's go-ahead in chat is allowed to name push and PR; the harness allows them only on that instruction.
- Prose confirmations and `wrap_up` buttons are not counted by `waits.py`.
- This change does not alter go test time.

## Non-goals

- Reducing go test time or the Validate lines (Rule 3 already does).
- Mechanically enforcing the rule.
- Changing permission prompts or `settings.json` allow rules.
- Auto-merging a PR; merge stays the user's decision.

## Deferred

- `approval-waits-remeasure`: in a week (about 2026-12-14), run `waits.py` and `gotest_before_after.py` again and compare waits per session before and after the rule. Offer `qrtx tracker from-deferred --change approval-waits`.

## Tasks

### Phase constitution Rule 7
{: id="phase-01" status="accepted" file="phases/01-constitution-rule.md"}

### Phase go-ahead and plan-mode text in the skills
{: id="phase-02" status="accepted" file="phases/02-skills-and-tests.md"}

### Phase the waits script for the re-measure
{: id="phase-03" status="accepted" file="phases/03-waits-script.md"}

## Validate

- [x] V1.1 `go test ./src/core/skills/ -run 'TestSkillApplyAgentHabits|TestSkillProposePlanMode' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8
- [x] V1.2 manual: `qrtx constitution show` lists Rule 7 covers S8
- [x] V1.3 manual: `python3 -I /Users/aurora/projects/mimile/speed-measure/waits.py | head -1` prints the per-session line covers S9

## Constitution

- C1 Rule 1 → this plan is the sdd plan for the change; it passes `finish-propose` before any edit.
- C2 Rule 2 → plan, code (skills, tests, constitution) and archive land in one PR; the plan is committed locally only and not pushed until apply is done.
- C3 Rule 3 → V1.1 names two tests with `-run`, no `./...`.
- C4 Rule 4 → tasks 1.1 to 1.3 are Edit-tool edits, each followed by its own test command, never chained.
- C5 Rule 5 → both tests run in seconds, so nothing needs the background.
- C6 Rule 6 → this session's worktree is removed after the work ends and no scratch folder is left; the waits script lives in `speed-measure/`, which the user already keeps.

## Review

- R1 A3,Q3,S5 apply line 19 says a failing test asks nothing, and no ask exists for scope growth → dropped "test fails" from A3, Q3 and S5, added D8, and made scope growth a void condition of the new rule rather than an existing ask.
- R2 S2,Q1,D2 the skills keep `review` until the user accepts, with no mechanism for the go-ahead → D7: the agent writes `accepted` on every roadmap line when the go-ahead arrives; pinned in task 1.2 and 1.3.
- R3 Q4,S6,D4,M3 `proposeBand` does not check for one file → D4 and M3 reworded to the skill's definition (one file, one check) and the looser code band is accepted.
- R4 S6,Q4 the score exists only after `change new`, a writer → D4: judge from the request first, confirm after `change new`, fall back to plan mode if the score is not `simple` (S7).
- R5 S6,C1 Rule 1 needs a plan before code → S6 and Q4 now say the agent writes the one-task plan and runs `finish-propose` before the edit, with no plan mode.
- R6 A4,S9,D5 the script is untracked → A4 narrowed to this machine; D5 records the loss.
- R7 S8,D1 sentences unnamed → S8 and tasks 1.2 and 1.3 name the pinned sentences and which test gets entries.
