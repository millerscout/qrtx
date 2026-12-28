```change
name: handoff-closes-planning-chat
status: complete
packages: []
issues: ["kaneo:k2filhu1g039w3z36zrypkbl"]
```

## Why

`handoff-closes-old-chat` (#299) made `handoff_close` default to `always` and told the `sdd-apply` and `sdd-archive` skills, but the `sdd-propose` skill's `references/handoff.md` was left as it was. It still says the planning chat "stays open as the build session's parent" and archives only a child, and it tells a change without phases to ignore the printed steps, the close step included. So a planning chat that writes a handoff and starts the next session inside Orca follows that text and stays open. The fix is to make that reference follow `handoff_close` the way `sdd-apply`'s reference does.

## User request

{: id="user-request"}
"when a handoff is written and started it should close the current chat." Then: after the user wrote the handoff and started the session from a chat inside Orca, the old chat stayed open "because it wasnt explicit". Fix `src/core/skills/sdd-propose/references/handoff.md` so it follows `handoff_close` (always, ask, never) like `src/core/skills/sdd-apply/references/handoff.md`, cover a handoff the user asks for on a change without phases, and add a check to `src/core/skills/skills_test.go`.

Tracker: `kaneo:k2filhu1g039w3z36zrypkbl`

## Acceptance

- With `handoff_close` at its default, a planning chat inside Orca that wrote a handoff and started the next session is told by the skill to close itself with `qrtx orca close-self`, with no question about archiving.
- The skill says what `ask` and `never` do, and that a change without phases, where the user asks for the handoff by hand, closes the same way.
- A test fails when the sdd-propose reference stops naming `handoff_close`.

## Requirements

- Q1 The sdd-propose handoff reference SHALL say, for a session inside Orca, that `handoff_close` decides whether the planning chat closes after the next session started: `always` (default) closes it with `qrtx orca close-self` with no archiving question, `ask` only when the go-ahead named archiving, `never` leaves it open.
- Q2 The reference SHALL NOT tell a session inside Orca to stay open as the next session's parent, because Orca relays no reports.
- Q3 The reference SHALL apply the same close rule to a handoff the user asks for on a change without phases.
- Q4 The outside-Orca rules (desktop steps, plain launch line, a child that reports) SHALL stay as they are.
- Q5 A test SHALL fail when the reference loses the `handoff_close` rule.

## Scenarios

- S1 (Q1) WHEN the reference is read with `handoff_close` at `always` THEN it says the planning chat closes with `qrtx orca close-self` once the new session has started, with no question about archiving.
- S2 (Q1) WHEN the reference is read for `ask` and `never` THEN `ask` closes only when the go-ahead named archiving and `never` leaves the chat open.
- S3 (Q2) WHEN the reference describes the planning chat inside Orca THEN it holds no sentence that keeps the chat open as the build session's parent, and says that the session it started is the root and does the work after the PR is open.
- S4 (Q3) WHEN a change has no phases and the user asks for a handoff THEN the reference says the printed steps run, close step included, instead of being ignored.
- S5 (Q4) WHEN the reference is read for outside Orca THEN the parent rule for the desktop app and a plain launch line is still there.
- S6 (Q5) WHEN a line naming `handoff_close` is removed from the reference THEN `go test ./src/core/skills -run TestSkillsNameHandoffClose` fails.

## Decisions

- D1 The planning chat closes after the new session started when `handoff_close` is `always`, the default. Rejected: keeping it open as the parent because Orca relays no reports, so there is no parent to report to (docs/orca.md and the sdd-apply reference already say so).
- D2 Edit the step 10 paragraph in place and move its hash in `skills_test.go`. Rejected: appending a second paragraph and leaving the old sentence because the old "stays open as the build session's parent" would still contradict it.
- D3 Test by phrase like S12 of `handoff-closes-old-chat`. Rejected: running a real handoff, because it needs a live Orca.
- D4 The post-PR work the paragraph gives to the planning chat (CI, landing the card, cleanup) goes to the session it started inside Orca. Rejected: keeping it with the planning chat, because with `always` that chat is closed.

## Risks

- A closed planning chat leaves nobody to land the card or clean up → the started session is the root inside Orca, and the reference says it does that work; `ask` and `never` keep the old behaviour.
- The reference is longer → the size cap in `skills_test.go` counts the SKILL.md cores, not the references, and the test run checks it.

PRs: one for the change

Deploy: n/a (a skill text and a test; `qrtx update` carries the skill to projects)

Rollback: n/a (revert the commit; nothing persists)

## Observed

- `src/core/skills/sdd-propose/references/handoff.md` has no `handoff_close` and says "this session stays open as the build session's parent" and "ignore the rest of that output" for a change without phases (`grep -n -i "close\|archiv" src/core/skills/sdd-propose/references/handoff.md`, read in this session).
- `src/core/skills/sdd-apply/references/handoff.md` lines 8 and 15 already carry the `handoff_close` rule.
- `src/core/handoff.go:751` `handoffCloseStep` already prints the close step for the Orca steps, so the code is right and only the skill text is behind.
- `src/core/skills/skills_test.go` `TestSkillsNameHandoffClose` checks the apply reference and the archive skill only; the step 10 paragraph hash of sdd-propose is kept in the moved-lines test near line 305.
- The user reported the old chat stayed open after writing a handoff and starting the session from a chat in Orca; installed binary v0.11.105 and installed skills equal the repo's.

## Assumptions

- The planning chat is the session the user means; it started the next session from the printed Orca steps.
- The printed steps already hold the close step (`handoff.go:751`), so no Go change is needed.

## Non-goals

- Changing `qrtx orca close-self`, `handoff_close` or the printed steps.
- The Claude desktop steps.

## Deferred

(None)

## Tasks

- [x] 1.1 In `src/core/skills/sdd-propose/references/handoff.md` edit the step 10 paragraph: inside Orca no parent, close by `handoff_close` (always, ask, never), the started session does the work after the PR, a no-phases handoff the user asks for follows the printed steps; covers S1,S2,S3,S4,S5. verify: `grep -c "handoff_close" src/core/skills/sdd-propose/references/handoff.md` prints 1 or more
- [x] 1.2 In `src/core/skills/skills_test.go` add the sdd-propose reference to `TestSkillsNameHandoffClose` and update the step 10 hash; covers S6. verify: `go test ./src/core/skills -run 'TestSkillsNameHandoffClose|TestSkillCores' -short`

## Validate

- [x] V1.1 `go test ./src/core/skills -short` passes; covers S1,S2,S3,S4,S5,S6
- [x] V1.2 negative check: remove the `handoff_close` sentence from the reference and `TestSkillsNameHandoffClose` fails; covers S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned and archived with sdd.
- C2 Rule 2: plan, code and archive in one PR → PRs: one for the change.
- C3 Rule 3: Validate lines are targeted → V1.1 runs the skills package only.
- C4 Rule 4: Agents edit with the Edit tool → tasks 1.1 and 1.2 are Edit calls, run apart from tests.
- C5 Rule 5: Long test runs go in the background → the skills package test is short.

## Review

- None: no review packet was run and no second reader saw the plan; it is a two-file text and test change, and the author checked the plan against `handoff.go:751` and the sdd-apply reference.

## Gaps

- None: the author re-read acceptance, scenarios and tasks once and found them lined up; the test hash move is task 1.2. No separate gap pass ran.
