```change
name: agent-habit-rules
status: complete
packages: []
```

## Why

A speed investigation of four agent sessions (`speed-plan.md`) found two habits that cost the most time: scripted edits chained with a test run (about 80 minutes of test time hidden in commands that looked like edits) and long test runs that block the agent. `sdd/changes/archive/2026-12-04-constitution-proposals/` added the queue, and the user accepted both rules from it with `qrtx constitution accept P1` and `P2`. Accept writes the rules into `sdd/constitution.md` but never commits them, and Rule 1 requires every change to this repository to travel in an sdd plan. This plan is that plan: it carries the two accepted rules to main.

## User request

The user accepted proposals P1 ("Agents edit with the Edit tool and never chain an edit with a test, commit or push") and P2 ("Long test runs go in the background") in chat, then asked for a small sdd plan so the two rules written into `sdd/constitution.md` can be committed under Rule 1.

## Acceptance

- `qrtx constitution show` in this repository lists Rule 4 and Rule 5 after Rules 1 to 3, with the titles the user accepted.
- The change reaches main in one pull request that also archives the plan (Rule 2).
- `qrtx constitution list` shows P1 and P2 as accepted with the user's answer; no rule text other than the two accepted proposals is added.

## Requirements

- Q1 `sdd/constitution.md` SHALL hold the accepted Rule 4 and Rule 5 as numbered rules after Rule 3, with Rules 1 to 3 unchanged.
- Q2 The plan SHALL not rewrite what the user accepted: the rule titles and bodies stay as `qrtx constitution accept` wrote them.

## Scenarios

- S1 (Q1) WHEN `qrtx constitution show` runs after the change THEN it lists Rule 1, Rule 2, Rule 3, Rule 4 and Rule 5 in that order.
- S2 (Q2) WHEN the diff of `sdd/constitution.md` against main is read THEN it only adds the Rule 4 and Rule 5 headings and their paragraphs, and no line of Rules 1 to 3 changes.

## Decisions

- D1 The rules go in as `qrtx constitution accept` wrote them. Rejected: rewording them in this plan, because the user accepted that text and a changed text would need a new accept.
- D2 The plan has one task and no phases. Rejected: a phase per rule, because both are one edit to one file that already exists in the working tree.
- D3 The agent-habit text also stays in `skills/sdd-apply/SKILL.md`, where agents read it. Rejected: removing it from the skill now that the constitution has it, because the constitution is read when planning and the skill is read when applying, and `TestSkillApplyAgentHabits` would fail.

## Risks

- Rule 4 and Rule 5 bind every later change, so a plan cannot show compliance with how an agent edits files → each later plan cites them with a one-line `C<n>` that points at its tasks; the rules were accepted by the user knowing that.
- The rules sit uncommitted in the working tree and can be lost by a checkout → this plan is committed on `feat/constitution-agent-rules` first.

Deploy: n/a (one Markdown file in the repository; nothing persists outside git).

Rollback: n/a (revert the commit; the queue keeps P1 and P2 recorded as accepted, which only records the decision).

## Observed

- `qrtx constitution show` run in `/Users/aurora/projects/mimile/qrtx-constitution-queue` on branch `feat/constitution-agent-rules` lists `sdd/constitution.md` with Rule 1: sdd plans with sdd, Rule 2: archive in the implementing PR, Rule 3: Validate lines are targeted, Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push, Rule 5: Long test runs go in the background.
- `git status --short` on that branch shows ` M sdd/constitution.md` and nothing else: the Rule 4 and Rule 5 edit is uncommitted.
- `constitution_queue.go` `AcceptProposal` appends `## Rule <n>: <title>` and the body to the first constitution file and does not commit; the note it prints says the edit must travel in an sdd plan.
- `skills/sdd-apply/SKILL.md` already carries the three habits as sub-bullets of the implement step, with `TestSkillApplyAgentHabits` in `skills/skills_test.go`.

## Assumptions

- The user wants both accepted rules committed as they are; nothing in the thread asks to change their wording.

## Non-goals

- Changing the skill text or the proposal queue.
- Enforcing the rules mechanically; Rule 3 has a warning in `manifest_quality.go`, these two have none.

## Deferred

(None.)

## Tasks

- [x] 1.1 Commit the Rule 4 and Rule 5 headings that `qrtx constitution accept` wrote into `sdd/constitution.md`, unchanged, with this plan; verify: `qrtx constitution show` lists five rules. covers S1,S2

## Validate

- [x] V1.1 manual: `qrtx constitution show` lists Rules 1 to 5 and `git diff origin/main -- sdd/constitution.md` adds only the Rule 4 and Rule 5 paragraphs covers S1,S2

## Constitution

- C1 Rule 1 → this plan is the sdd plan that carries the accepted rules (task 1.1).
- C2 Rule 2 → the change is archived with `/sdd-archive` on this branch before the pull request is opened.
- C3 Rule 3 → the one Validate line is manual and runs no `go test`.
- C4 Rule 4 → the plan and its apply use the Edit tool and run each command alone.
- C5 Rule 5 → no step here runs a test longer than a minute.

## Review

- None: read the review packet myself (no hints, no uncited code beyond `constitution_queue.go`): A1 to A3 and S1, S2 both test the same file diff with no overlap; C1 to C5 name the five rules in `sdd/constitution.md` and each points at a task or step; D3 matches `TestSkillApplyAgentHabits`, which still requires the skill text. A one-line plan was not sent to a separate reader.
