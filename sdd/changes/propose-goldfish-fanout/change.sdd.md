```change
name: propose-goldfish-fanout
status: planning
packages: []
```

## Why

Propose is one agent doing every step in a row: discover, fill the sections, a cold review that the author waits for, `finish-propose`, then the gap check as one more serial pass. Steps that read the plan or the code and write nothing do not depend on each other, so they can run at the same time in fresh-context read-only agents (goldfish), while the main session stays the only writer of `change.sdd.md`. The approach is skill text only: the `sdd-propose` skill names where to fan out, how many agents, what each is told, and how to fall back to the serial path. There is no timing data for propose today (telemetry is off), so the change makes no speed claim beyond the structure, and measuring is deferred.

## User request

{: id="user-request"}
"Check how we may run multiple parallel agents (goldfish) to fulfill the propose needs, it seems we spend a lot of time on propose now, this is an effort to speed up things." The user then chose the scope "skill-level fan-out": edit the `sdd-propose` skill so the orchestrator starts read-only goldfish for discovery and for the review together with the gap check, with no new CLI command. The change was first meant to share the pull request of `propose-gap-check`; that one merged on its own (#214), and the user then asked to push this plan to its own branch to continue on another machine.

## Acceptance

- The `sdd-propose` skill tells the main session to start up to two read-only goldfish during discovery, one per area, when the change reaches two or more areas, and to merge their findings into **Observed** itself.
- The skill tells the main session to start the cold reviewer and a gap goldfish at the same time on one snapshot of the finished plan, to edit the plan only after both return (running `review-packet` again first when a gap fix adds a claim), and to run `finish-propose` after the fixes are applied, and again only when a later edit follows.
- The skill states the limits: the main session is the only writer of `change.sdd.md`, a goldfish is read-only and gets a one-page brief rather than a fork, no more than three agents are alive at once, and the serial path stays when no subagent can start.
- The skill says there is no fan-out in the `simple` band, nor before a `needs user:` question is answered.
- The existing skill checks still pass (`TestSkillProposePlanMode`, `TestSkillProposeGaps`, `TestProposeNoArg`), and the skill no longer says the gap check can only start after `finish-propose`.

## Requirements

- Q1 The skill SHALL fan out discovery to at most two read-only goldfish, one per area, only when the change reaches two or more areas.
- Q2 The skill SHALL have the review and the gap check run together on one snapshot of the plan, and SHALL have the main session apply both sets of findings in one pass, running `review-packet` again first when a gap fix adds a claim.
- Q3 The skill SHALL keep the main session as the only writer, bound goldfish to read-only work with a one-page brief and at most three live agents, and keep the serial path as the fallback.
- Q4 The skill SHALL start no goldfish for the `simple` band or while a `needs user:` question is open.
- Q5 The skill's steps 6b and 9 SHALL stay consistent with the new order (gap check no longer only after `finish-propose`).

## Scenarios

- S1 (Q1) WHEN the skill text is read THEN the discovery step names at most two goldfish, one per area, a brief of the one-line request and the area's paths, and `Observed:` bullets with `path:line` as the answer.
- S2 (Q1) WHEN a change reaches one area THEN the skill says the main session reads it itself and starts no discovery goldfish.
- S3 (Q2) WHEN the skill text is read THEN the cold reviewer and the gap goldfish start together on one snapshot, the plan is edited only after both return, `review-packet` runs again when a gap fix adds a claim, and `finish-propose` runs after the fixes and again only when a later edit follows.
- S4 (Q2) WHEN the two readers' scopes are read THEN the reviewer owns contradictions and the gap goldfish owns gaps, improvements, oversights and opportunities.
- S5 (Q3) WHEN the skill text is read THEN it names the main session as the only writer, goldfish as read-only with a one-page brief and no fork, the limit of three live agents, and the serial fallback.
- S6 (Q4) WHEN the band is `simple`, or a `needs user:` task is open THEN the skill says to start no goldfish.
- S7 (Q5) WHEN the skill's steps 6b, 8 and 9 are read together THEN none says the gap check can only start after `finish-propose` exits 0, and a gap fix that adds a claim still sends the agent back to `review-packet`.
- S8 (Q3) WHEN `TestSkillProposePlanMode`, `TestSkillProposeGaps` and `TestProposeNoArg` run THEN they pass with the added text.

## Decisions

- D1 The main session is the only writer of `change.sdd.md`, and goldfish return text. Rejected: goldfish writing sections, because one file and shared Q and S ids need one writer, and the user's parallel-agent rules allow one writer per worktree.
- D2 Fan out only the independent read-only steps: discovery per area, and the review with the gap check. Rejected: writing the tasks of each phase in parallel, because the phases share scenario ids and one file; it goes to Deferred.
- D3 At most three agents alive, two of them for discovery. Rejected: one goldfish per package, because the user's limit is three and parallel agents cost more tokens, not fewer.
- D4 The change is skill text and its test. Rejected: a `qrtx change goldfish-brief` command now, because the user chose the skill-level scope and a brief is a few lines; it goes to Deferred.
- D5 The serial path stays as the fallback. Rejected: requiring subagents, because the skill also runs where none can start, as step 6b already says.
- D6 The gap goldfish runs on the plan before `finish-propose`, with the reviewer. Rejected: keeping the gap check after `finish-propose`, because the check reads the plan text and does not need the score; `finish-propose` still runs once at the end and catches a malformed `## Gaps`.

## Risks

- Two readers report the same defect or conflicting fixes → the scopes are split (S4), and the main session applies the findings one at a time, re-running `review-packet` when a fix adds a claim.
- Parallel agents add tokens and may not save time on a small plan → the caps (two for discovery, none for one area or the simple band) and the serial fallback; `propose-timing` in Deferred measures it.
- The gap goldfish reads a plan that `finish-propose` has not yet accepted and may report a defect that `finish-propose` would also report → harmless, since the main session runs `finish-propose` once after applying both and the duplicate finding is recorded once.
- A goldfish runs a command that writes → the brief lists only the plan-mode-safe `qrtx` commands the skill already names, and S5 states read-only.

PRs: one for the change (its own, from branch `propose-goldfish-fanout`)

Deploy: n/a (skill text shipped inside the binary; no data persists, and it builds on `propose-gap-check`, merged in #214).

Rollback: n/a (revert the commit; the serial path in the skill is unchanged).

## Observed

- `src/core/skills/sdd-propose/SKILL.md` today: step 2 Discover, 6b Cold review ("Where you can start a subagent, give it the packet text"), 8 Finish propose, 9 Gap check ("Once `finish-propose` exits 0"). Nothing names parallel agents.
- `goldfish` in Go is only a request band (`ProposeBand` in `src/core/propose_score.go`, `goldfishPassed` in `src/core/propose_phases.go`), not an agent mechanism.
- `speed-plan.md` in `/Users/aurora/projects/mimile` (2026-12-03): model thinking is 10 to 25 percent of active time, human waits and uncached tests dominate, and it ranks "parallel sessions for file-disjoint work, max 3 agents, one writer per worktree" as item 7.
- `qrtx telemetry status` prints `enabled: no` and a store of 0 bytes, so propose has no timing data.
- `src/core/skills/skills_test.go` holds `TestSkillProposePlanMode`, `TestSkillProposeGaps` and `TestProposeNoArg`.
- Names this change adds (none exist yet): the test `TestSkillProposeGoldfish` in `src/core/skills/skills_test.go` and the file `changelog.d/propose-goldfish-fanout.md`.
- `scripts/changelog-collect.sh` exists and exits 0 on `--check` (run for `propose-gap-check`); `changelog.d/README.md` says one fragment per change.
- `TestSkillProposeGaps` pins the sentence "run `qrtx change finish-propose --change <slug>` again", so the reworded step 9 keeps it.

## Assumptions

- "Goldfish" means a fresh-context, read-only subagent with a one-page brief, as the user's parallel-agent rules describe.
- The gap check may run before the first `finish-propose`; the user asked only for it to run after the first propose run and be added to the plan, which the single combined pass still does. The user has not confirmed this reorder (D6 records it, and the summary names it).

## Non-goals

- No new `qrtx` command and no Go code outside the skill test.
- No change to the score bands, `sdd-apply` or `sdd-archive`.
- No claim of a measured speed-up.

## Deferred

- `propose-timing`: enable telemetry and record per-step propose time, to choose the next lever from data.
- Parallel task writing per phase.
- `qrtx change goldfish-brief` to print each brief.

## Tasks

### Phase 1 Parallel goldfish in the propose skill

- [ ] 1.1 In `src/core/skills/sdd-propose/SKILL.md` add the paragraph "Parallel goldfish" (orchestrator, read-only, one-page brief, three agents, fallback, no fan-out for the simple band or before a `needs user:` answer) and the discovery fan-out under step 2; verify: `go test -run TestSkillProposeGoldfish ./src/core/skills`; covers S1,S2,S5,S6
- [ ] 1.2 In `src/core/skills/sdd-propose/SKILL.md` reword steps 6b, 8 and 9 so the reviewer and a gap goldfish start together, the plan is edited after both return, `review-packet` runs again when a gap fix adds a claim, and the old wording "Once `finish-propose` exits 0, the plan is complete" is gone while "run `qrtx change finish-propose --change <slug>` again" stays; verify: `go test -run TestSkillProposeGoldfish ./src/core/skills`; covers S3,S4,S7
- [ ] 1.3 In `src/core/skills/skills_test.go` add `TestSkillProposeGoldfish` (the limits, both fan-out points, the exceptions, the fallback, and the absence of the old step 9 wording); verify: `go test -run TestSkillPropose ./src/core/skills`; covers S1,S2,S3,S4,S5,S6,S7,S8
- [ ] 1.4 Add `changelog.d/propose-goldfish-fanout.md`; verify: `scripts/changelog-collect.sh --check`; covers S8

## Validate

- [ ] V1.1 `go test -run TestSkillPropose ./src/core/skills`; covers S1,S2,S3,S4,S5,S6,S7,S8
- [ ] V1.2 `go test -run TestProposeNoArg ./src/core/skills`; covers S8

## Constitution

- C1 Rule 1: sdd plans with sdd → planned here with `qrtx change new` and `propose-context`, built with `/sdd-apply`.
- C2 Rule 2: plan, code and archive in one PR → one PR for plan, code and archive. The plan is pushed ahead of the code only because the user asked for it, to move the work to another machine; no PR is opened until the code and archive are on the branch.
- C3 Rule 3: Validate lines are targeted → V1.1 uses a `-run` filter and one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → each task is edited with the Edit tool and tested alone.
- C5 Rule 5: Long test runs go in the background → V1.1 runs for a few seconds, and any longer run goes in the background.
- C6 Rule 6: Leave no empty or useless folders → no folder is added.
- C7 Rule 7: One go-ahead per change between plan and PR → the user's go-ahead for this plan stands; push of the plan was asked for by the user; the PR is asked once when the code is ready.

## Review

- R1 A2,S3,D6 the plan said `finish-propose` runs once, but step 9 says to run it again after any edit and `TestSkillProposeGaps` pins that sentence → changed A2 and S3: it runs after the fixes are applied, and again only when another edit follows it; task 1.2 keeps the pinned sentence.
- R2 M2,K1,Q2 "one pass" conflicts with a gap fix that adds a claim, which needs `review-packet` again, and the gap goldfish runs beside the reviewer so its fix can make the packet stale → changed Q2, A2 and S3: `review-packet` runs again before `finish-propose` when a gap fix adds a claim.
- R3 C1 to C7 the reader checked the constitution rules against the C lines and the packet had no hints → not a conflict because no rule is broken, and Q5 leaving out step 8 is covered by S7.

## Gaps

- G1 Acceptance a clause said `finish-propose` and `finish-apply` accept the plan, which no task checks → applied: the clause is replaced by the skill checks and the absent wording.
- G2 Validate `-run TestSkillPropose` does not run `TestProposeNoArg`, which S8 names → applied: V1.2 runs `TestProposeNoArg`.
- G3 Tasks 1.1 had a verify that was a manual read and could not fail → applied: `TestSkillProposeGoldfish` asserts the new text and the absence of the old step 9 wording.
- G4 Tasks 1.1 was one edit across steps 2, 6b, 8 and 9 → applied: split into 1.1 (paragraph and discovery) and 1.2 (review and gap reorder).
- G5 Assumptions the reorder of the gap check before `finish-propose` goes past the user's wording → none: D6 records it, the assumption says it is unconfirmed, and the summary tells the user.
- G6 Observed `scripts/changelog-collect.sh` was not cited → applied: cited in Observed.
