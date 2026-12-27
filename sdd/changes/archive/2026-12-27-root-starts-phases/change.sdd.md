```change
name: root-starts-phases
status: complete
packages: []
issues: ["kaneo:ml29zp9gcnqqgecu3uif30bf"]
```

## Why

With `handoff_in_app: true`, whichever session finishes a phase starts the session of the next one. Each phase session becomes the parent of the next, so the sidebar shows a chain, reports go to the finished phase instead of the session that holds the plan, and nobody checks a phase before the next one begins. The approach: one root per change starts every session. A phase session reports to the root and ends; the root checks the work and starts the next.

## User request

{: id="user-request"}
"i noticed that the new session creation we got an issue, phases shouldn't know each other or create child sessions. it should sent to the root session so the root confirms the task done and create a new session for the next phase". The screenshot shows "Build phase 2: 3D world and camera" nested under "Build phase 1 of colony-survival-foundation", itself under the root "Rust 3D Surviving Mars-like game".

Tracker: `kaneo:ml29zp9gcnqqgecu3uif30bf`

## Acceptance

- In the sidebar every phase session and the validate session of a change sits directly under the root session, never under another phase.
- A session that finishes a phase starts no session, also when the user types "continue" in it: it reports to the root and stops.
- The root confirms the phase (ticks, uncommitted files, the phase's own checks) before it starts the next session, and says the result to the user.
- A phase that fails the root's check goes back to the session that built it, and no next session starts.
- A project with `handoff_in_app` off, or a session outside the desktop app, sees no change.

## Requirements

- Q1 A child session SHALL start, move and archive no session.
- Q2 A child session SHALL report to the root when its phase is done, its context is full, every task is built or the PR is open.
- Q3 The root SHALL confirm a reported phase before it starts the next session.
- Q4 The root SHALL have at most one session working on the change at a time.
- Q5 The root SHALL reach the end of the change: validation, PR, landing and archiving of children.
- Q6 A session that no other session started for the change SHALL keep the replacement it has today when its context is full.
- Q7 Without `handoff_in_app` or outside the desktop app the output SHALL be what it is today.
- Q8 The rotation lines and the skills SHALL NOT tell a child to start a session.

## Scenarios

- S1 (Q1) WHEN `qrtx change handoff` runs in the desktop app with `handoff_in_app: true`, with or without `--delegate` THEN the first step line says that a session which another session started to build or validate this change is a child, whatever words its background uses, and that a child starts, moves and archives no session and skips the numbered steps.
- S2 (Q1) WHEN the child lines are read THEN they say that a child stops and reports when its phase is done, at any context size and whatever its brief says, and that a user's "continue" or request for the next phase in a child is answered with the report to the root and one line saying that the root starts the next phase.
- S3 (Q2) WHEN the child lines are read THEN they give the first line of the last message for each case: `PHASE DONE: <slug> <phase>`, `CONTEXT FULL: <slug> <next task>`, `BUILT: <slug>`, or the PR link; and they ask for the ticked tasks, the checks run with their results, the uncommitted files and what is left; they put before the report, in this order, `qrtx change handoff`, filling its Notes and releasing the session's claims; and they say to send the same report with SendMessage as well when the user wrote in the child during that turn.
- S4 (Q3) WHEN a `PHASE DONE`, `CONTEXT FULL` or `BUILT` report reaches the root THEN its steps tell it to check `qrtx change status`, `git status --short` and the `verify:` commands of the tasks ticked since the last report, and to tell the user the result, before anything starts.
- S5 (Q3) WHEN the root's check fails THEN its steps tell it to send what failed to the same child and to start nothing.
- S6 (Q4) WHEN the root's check passes THEN its steps tell it to start one session, by `qrtx change handoff --change <slug> --delegate` while a task is open and with `--role validate` when none is, only once the reporting child has ended its turn, and to show it as a card when the app refuses to start it on that turn.
- S7 (Q5) WHEN a report starts with a PR link THEN the root's steps say: with tasks still open (`pr_mode: phase`) go on as for a finished phase; with none open check CI, land the card after the merge, archive the children when the go-ahead named archiving, and clean up last.
- S8 (Q1) WHEN `--delegate` steps are read THEN the text for the new session's background names the root as its parent, says to build only the next open phase (or to validate), and says to start no session and archive nothing.
- S9 (Q6) WHEN a session that nobody started for the change runs the plain handoff for a full context THEN its steps start, move and archive as today, preceded by the line that a root with a child still working waits for the child's report instead.
- S10 (Q7) WHEN `handoff_in_app` is unset or false, or the host is not the desktop app THEN `change handoff`, with and without `--delegate` and `--json`, prints byte for byte what it prints before this change.
- S11 (Q8) WHEN the phase or ceiling line is printed with `handoff_in_app: true` THEN it says to follow the steps the handoff output lists and does not say to start a session; with it off the line is unchanged.
- S12 (Q8) WHEN `sdd-apply`, `sdd-propose` and `sdd-archive` are read THEN they say only the root starts sessions, that a child reports and stops, and that the go-ahead covers a session per phase and one for validation, and they name no host tool.
- S13 (Q1) WHEN the child line is read THEN it says that a session started to plan the change is the root and not a child, also when another session started it.
- S14 (Q6) WHEN a root replaces itself by the plain steps THEN the background they give the new session says "You replace session <id> as the root of this change; you are not a child", and the child line exempts a session whose background says so.
- S15 (Q7) WHEN `sdd-apply` is read THEN the rule that a child stops after its phase is worded for projects that set `handoff_in_app: true` only.

## Decisions

- D1 The root of a change is the session that started its first build session, normally the planning session, whatever that session is itself nested under. Rejected: the topmost session of the sidebar tree because planning sessions are often children of unrelated work.
- D2 Whether a session is a child is decided by the agent from its own first message: another session started it to build or validate this change. A session started to plan it is the root (D1), and so is one whose background says it replaces the root (D7). The rule is the first line of the steps, and is printed with and without `--delegate`. Rejected: a flag or an exact phrase, because the root of `colony-survival-foundation` briefed phase 1 in its own words and without `--delegate`, so neither was there. Rejected: a role stored by qrtx because qrtx never sees which session started which.
- D3 The report is the child's last message with a fixed first line. Rejected: SendMessage alone, because the app refuses to start a session on a turn that a message from another session began, while a turn begun by the app's own report may. SendMessage is added only for a turn the user drove, whose report the app holds back.
- D4 A full context in a child is reported to the root too, which starts the replacement. Rejected: letting a child replace itself, because the replacement would again hang under a phase or lose its tie to the root.
- D5 The root re-runs the phase's `verify:` commands and reads the state; it does not review the whole diff. Rejected: trusting the report because the user asks that the root confirms. Rejected: a full review for each phase because the critic already runs once per change.
- D6 The validate session is started by the root, not by the build session. This MODIFIES parent-handback/S4, whose build session passed a grandchild's report up. Rejected: keeping the one exception because it is the same chain.
- D7 The root's own context limit keeps today's replacement, but not while a child works, and tells the replacement that it is the root. Rejected: replacing it at any time because the child's report would then go to an archived session.
- D8 The limits at which a phase line comes (55% of the compaction point, or `session_rotate_at_phase`) stay for the lines, but a child does not wait for a line: it stops and reports at the end of its phase at any context size, whatever its brief says. Rejected: letting a child below the limit go on with the next phase because the root would not have confirmed the first one.
- D9 A child builds one phase, so a change with n phases takes n build sessions and one for validation. Rejected: several phases in one session because the root would have nothing to confirm between them.

## Risks

- More sessions than before on a change with many small phases → D9 follows the request; the plan's author keeps phases large enough to be worth a session.
- The rules are text that an agent follows, not code that stops it → the child line comes first in the output, and the rotation line, the skill and the brief say the same.
- The app refuses the root's start on a turn that a message began → S6: the root shows a card, and the user starts it with a click.
- The root was archived → the child says so and puts its report to the user, as the brief already says.

PRs: one for the change

Deploy: the binary carries the skills. An old binary with new skills prints the old steps, so the skill text also says that a child starts nothing; a new binary with old skills prints the child line first. Run `qrtx update` for both; it leaves a project skill the user edited as it is, and there the first line of the steps still carries the rule. Sessions already open keep the skill text they loaded.

Rollback: revert the commit and release; nothing persists except the text in a session that was already started.

## Observed

- `leben`, 2026-12-27: the root `local_fa7e6049` started phase 1 (`local_e3eecb72`) with a brief in its own words that named the change and "build phase 1 only"; it ran `qrtx change handoff` without `--delegate`. The user typed "continue" in phase 1 at 01:30:06Z and that session started phase 2 (`local_59e286c1`) at 01:30:26Z; `list_sessions` gives phase 2 `startedBy: local_e3eecb72`.
- `src/core/handoff.go`: `handoffAppSteps` (no `--delegate`) says "Start the session", "Move the new session to top level", "Archive this session"; `handoffDelegateSteps` step 4 says "Do no work on the change until a report from the child starts with the PR link", so a root ignores a phase report. `handoffChildBrief` speaks of "you or a session you started", so it allows a child to start sessions. `WriteHandoffRole` picks between the two and sets `App` only with `handoff_in_app` on and `CLAUDE_CODE_ENTRYPOINT` equal to `claude-desktop`.
- `src/core/cli/cli.go` (`case "handoff"`) prints "Fill its Notes section, then start a fresh session with this prompt:" in every mode and "Start it yourself, in <folder>:" when `App` is set.
- `src/core/rotation.go` `rotationHandoffEnding(true)` says "start the fresh session when its output lists the steps for that".
- `src/core/skills/sdd-apply/SKILL.md` "Sessions by role" makes the build session run `--role validate --delegate`; "Session rotation" says a rotation handoff "replaces this session, so it never takes `--delegate`". `src/core/skills/sdd-propose/SKILL.md` step 10 and `src/core/skills/sdd-archive/SKILL.md` step 5 name the hand-back.
- `docs/sync.md` describes today's steps in the rotation table, two example lines and the paragraphs "Sessions by role", "Handing the PR back" and "When the old session stays open"; `docs/config.md` has the `handoff_in_app` row and `README.md` the `change handoff` row. `changelog.d/README.md` asks for one fragment per change, here `changelog.d/root-starts-phases.md` (new), checked by `scripts/changelog-collect.sh --check`.
- Checked against `main` at 46b5af9 (v0.11.75). `propose-read-rule` (881aa7e) made a `session_rotate_at_phase` from 1 to 100 a share of the compaction point: `78` in `leben` meant 78 tokens up to v0.11.74, so a phase line came after every phase, and means 78% since v0.11.75, so most phases end with no line. A child can therefore not depend on the line to stop (D8).
- Tests that pin the text: `src/core/cli/handoff_test.go` (`TestChangeHandoffDelegate`), `src/core/cli/rotation_test.go` (`TestRotationHandoffInApp`), `src/core/skills/skills_test.go` (`TestSkillsByRole`, `TestSkillApplyReadRules`, `TestSkillsHandoffToggle`).
- `sdd/changes/archive/2026-12-26-parent-handback/change.sdd.md` introduced `--delegate` and promises (its S2) that the plain steps do not change; this change replaces that promise for the in-app output.

## Assumptions

- One session per phase is what the user wants ("create a new session for the next phase").
- The app continues the root with a child's last message when the child's turn ends, and holds back the report of a turn the user drove.
- `get_session` and `SendMessage` stay available to a child, as the present brief already needs.

## Non-goals

- Moving sessions that are already nested wrongly, such as phase 2 of `colony-survival-foundation`.
- A block in code that stops a child from starting a session.
- Phases built at the same time.
- Cloud sessions and hosts other than the desktop app.

## Deferred

(none)

## Tasks

### Phase Root starts every session
{: id="phase-01" status="accepted" file="phases/01-root-starts-sessions.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'Handoff' -count=1` passes; covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S13,S14
- [x] V1.2 `go test ./src/core/cli -run 'Rotation' -count=1` passes; covers S11
- [x] V1.3 `go test ./src/core/skills -run 'Skill' -count=1` passes; covers S3,S4,S12,S15

## Constitution

- C1 Rule 1 → planned here with sdd before any code changes.
- C2 Rule 2 → plan, code, archive and the changelog fragment go in one PR (the `PRs:` line).
- C3 Rule 3 → V1.1 to V1.3 each name one package and a `-run` filter.
- C4 Rule 4 → the tasks edit with the Edit tool; tests run as their own calls.
- C5 Rule 6 → the worktree `qrtx-root-starts-phases` is removed after the merge.
- C6 Rule 7 → S12 keeps one go-ahead that names push, PR, a session per phase, validation and archiving children.
- C7 Rule 5 → the Validate runs are narrow; the one whole-tree run goes in the background.
- C8 Rule 9 → `.sdd.yaml` here sets no `pr_sync`, so the rule does not apply; the build session still rebases before the first push if main moved.

## Review

- R1 D8,Q2,S2 D8 let a child below the limit go on to the next phase, which is the reported bug → D8, D9 and S2 changed: a child always stops after its phase.
- R2 D9,S8 a risk line offered grouping phases, which the fixed brief cannot say → the offer is removed.
- R3 D6,S12 `TestSkillsByRole` pins the wording that D6 removes → task 1.4 names the strings to replace.
- R4 S12 `qrtx update` leaves an edited project skill alone → the `Deploy:` line says so, and the first line of the steps carries the rule there.
- R5 C3 rules 5 and 9 had no line → C7 and C8 added.
- R6 S10 the task did not say which pinned head line changes → task 1.1 says it: the default-output test stays, the desktop-app test changes.

## Gaps

- G1 Tasks a child may finish its phase with no rotation line, and then nothing printed tells it to stop → applied: task 1.4 puts the stop at the end of a phase in the skill itself.
- G2 Scenarios `PHASE DONE` and `BUILT` both fit the last phase → applied: task 1.2 says `BUILT` replaces `PHASE DONE` when no task is open.
- G4 Decisions the child rule also caught a planning session started by another session, and the replacement of a full root → applied: D2, D7, S13 and S14.
- G5 Scenarios the stop after a phase would have changed projects with the toggle off → applied: S15.
- G6 Scenarios a child that stops with no rotation line left stale Notes and held claims → applied: S3 and tasks 1.2 and 1.4.
- G3 Non-goals sessions already nested wrongly stay so → none: the running `leben` sessions were told the rule by message.
