```change
name: parent-handback
status: complete
packages: []
issues: ["kaneo:it2n7r3rvgukrp3ilwz1nir4"]
```

## Why

`qrtx change handoff` in the desktop app starts a fresh session and then archives the session that ran it. For a plan-to-build or build-to-validate handoff that leaves the child with no parent: when the child needs an answer (a manual check, a `gh` account switch) its message cannot be delivered, and the follow-up work (CI, landing the card, removing the worktree and branch, archiving the child) falls to the child and the user. The approach is to keep the starting session open as the child's parent when the handoff is a delegation, name the parent to the child, and have the child hand its PR back to the parent, which continues and archives the child. A handoff made only because the context is full keeps archiving the old session.

## User request

{: id="user-request"}
"i noticed that we need to further improve the session handling, when the pr as created it should get back to the parent session so it continues and archive the chield". Then "yes, plan the parent hand-back change".

Tracker: `kaneo:it2n7r3rvgukrp3ilwz1nir4`

## Acceptance

- After a plan-to-build or build-to-validate handoff the starting session is still open, and the new session knows its id.
- When the child opens its PR, its last message starts with the PR link and lists what is left, and that report reaches the parent.
- The parent then continues the flow (CI, landing the card, cleanup) and archives the child, and archiving the child needs the user's go-ahead that named it.
- A child started while its parent is archived or gone says so in its first message and asks its questions of the user.
- A handoff made for a full context archives the old session as today, and a project with `handoff_in_app` off sees no change.

## Requirements

- Q1 A delegating handoff SHALL leave the starting session open and tell the new session its id.
- Q2 A rotation handoff SHALL archive the starting session as before.
- Q3 A child SHALL check that its parent is open when it starts, and when it is not SHALL say so and route its questions to the user.
- Q4 A child that opens its PR SHALL hand it back to its parent in its last message and SHALL NOT archive itself.
- Q5 The parent SHALL archive a child that handed back only when the user's go-ahead named archiving, and a refused or unanswered archive SHALL leave the child open.
- Q6 Without `handoff_in_app` or outside the desktop app the handoff output SHALL be what it is today.

## Scenarios

- S1 (Q1) WHEN `qrtx change handoff --delegate` runs with `handoff_in_app: true` in the desktop app THEN its steps hold no archive step, say the starting session stays open as the parent, and name the parent's id in the background given to the new session.
- S2 (Q2) WHEN `qrtx change handoff` runs without `--delegate` THEN its steps are byte for byte those of today, archive step included.
- S3 (Q3) WHEN the steps are read THEN they tell the new session to read its parent with `mcp__ccd_session_mgmt__get_session` first, and when the parent is archived or missing to say so in one line and put its questions to the user instead of messaging it.
- S4 (Q4) WHEN the steps and the sdd-apply skill are read THEN they tell the child that after the PR is open its last message starts with the PR link and the follow-ups left, that the app relays it to the parent, and that it archives nothing.
- S5 (Q5) WHEN the steps are read THEN they tell the parent to archive the child with `mcp__ccd_session_mgmt__archive_session` only after the child's report and only when the go-ahead named archiving, and to leave it open on a refusal.
- S6 (Q6) WHEN `handoff_in_app` is off, or `CLAUDE_CODE_ENTRYPOINT` is not the desktop app THEN `change handoff --delegate` prints the prompt and launch lines as without the flag and no steps.
- S7 (Q1) WHEN `--delegate` is combined with an unknown role THEN it fails as `--role` does today and writes no file.

## Decisions

- D1 A new flag `--delegate` on `qrtx change handoff` chooses the delegating steps, and the skills pass it for plan-to-build and build-to-validate. Rejected: inferring it from `--role` because a build session continued after a full context is also role build and must still archive its predecessor. Rejected: dropping the archive step for every handoff because a rotation then leaves two sessions on one change.
- D2 The parent's id travels in the new session's background text, and the child reads it back with `get_session`. Rejected: a new field in `handoff.md` because the file is regenerated, committed with the change and removed by archive, while the parent is a session fact.
- D3 The hand-back is the app's own relay of the child's final report to the session that started it, made explicit in the child's last message. Rejected: a new `qrtx` command that sends the message because the app already delivers the report and a second channel would deliver it twice.
- D4 The parent, not the child, archives the child. Rejected: the child archiving itself on PR open because it could not then fix a failing check or answer a review comment.
- D5 The go-ahead question of sdd-propose names "archiving each child that hands back" instead of "each session that hands off". Rejected: a separate question because Rule 7 allows one go-ahead per change.

## Risks

- The parent session is closed by the user before the child finishes → S3 makes the child say so and ask the user; no work is lost.
- The relay does not reach a parent that is busy → the app queues it; the child's report also names the PR so the user can pick it up.
- The skills in `src/core/skills` are copied to `~/.claude/skills` by `qrtx install`, so an old copy keeps the old wording → the change's changelog says to run `qrtx update`.

PRs: one for the change

Deploy: binary and embedded skills ship together. A new binary with old skills simply never passes `--delegate`, so the handoff behaves as today. Old binary with new skills fails on the unknown flag with its usage line.

Rollback: revert the commit; no data persists.

## Observed

- `src/core/handoff.go` `handoffAppSteps` builds the steps; its step 3 is "Archive this session with mcp__ccd_session_mgmt__archive_session and session_id self", run after the new session starts, for every handoff. `WriteHandoffRole` is the only caller and passes `slug`, `worktree`, `prompt`, `model`.
- `src/core/cli/cli.go` (`case "handoff"`) parses `--change`, `--session`, `--role` and `--json` and rejects anything else with a usage line.
- `src/core/cli/handoff_test.go` covers the output for `--role`, `--json`, and the app steps; `go test ./src/core/cli -run Handoff -count=1` is the narrow run.
- `src/core/skills/sdd-propose/SKILL.md` step 10 and `src/core/skills/sdd-apply/SKILL.md` "Session rotation" and "Sessions by role" name `qrtx change handoff` and the archive of the old session; `src/core/skills/sdd-archive/SKILL.md` step 5 tells the user to start the next change in a new session.
- `docs/config.md` has the `handoff_in_app` row that names `change handoff` and its steps; `changelog.d/README.md` says each change adds `changelog.d/<slug>.md`.
- On 2026-12-26, `SendMessage` to the session that started the change `global-tracker-defaults` returned "session local_641039bb-9474-46fe-a991-c88da690fbd0 is archived; unarchive it first" (delivery: undelivered), so the child's V1.7 and `gh` questions went to another top session by hand.
- `qrtx change handoff` hands the start-session call to the agent; the app note "Your report is relayed to the session that started you" is in the child's system prompt, so the relay exists and needs no code.

## Assumptions

- The desktop app keeps relaying a child's wrap-up recap and last message to the session that started it, and `get_session` reports an archived session as archived.
- A parent kept open stays idle at no cost until the report arrives.

## Non-goals

- Changing how the app relays reports or archives sessions.
- A parent reviving an archived child, or a child outliving its parent's archive.
- Cloud sessions and other hosts: only the desktop-app steps change.

## Deferred

(none)

## Tasks

### Phase Hand-back steps and skills
{: id="phase-01" status="accepted" file="phases/01-handback.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'Handoff' -count=1` passes; covers S1,S2,S3,S4,S5,S6,S7
- [x] V1.2 `go test ./src/core/skills -run 'Skills' -count=1` passes; covers S4,S5

## Constitution

- C1 Rule 1 → the change is planned and archived with sdd, in one PR (Rule 2) with its changelog fragment.
- C2 Rule 3 → V1.1 and V1.2 each name one package with a `-run` filter.
- C3 Rule 4 → tasks edit with the Edit tool; tests run as their own calls.
- C4 Rule 7 → D5 keeps one go-ahead naming push, PR, starting sessions and archiving each child that hands back.

## Review

- R1 S1,S2 the steps text is shared by both paths and a refactor could change the non-delegating bytes → S2 compares the output with and without the flag, and V1.1 runs both.
- R2 S3 `get_session` is a tool of the app that may be missing → the steps already say a missing tool is reported in one line and not worked around; the child then asks the user.

## Gaps

- G1 Acceptance the sdd-archive skill tells the user to start the next change in a new session but not that the parent archives the child → applied: task 1.3 adds the line to the sdd-archive skill.
- G2 Scenarios nothing prints how the child learns the parent's id when `QRTX_SESSION` is unset → none: the id is the starting session's own id from the app, named by the agent in the background text; the steps say to use "session_id self".
