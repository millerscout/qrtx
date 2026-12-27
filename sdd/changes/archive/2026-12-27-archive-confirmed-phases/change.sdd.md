```change
name: archive-confirmed-phases
status: complete
packages: []
issues: ["kaneo:kvpuxrmdndg8d1gogprnzkxc"]
```

## Why

The root of a change archives its phase sessions only after the PR, so finished phases stay open while later ones run. The approach: the root archives a phase as soon as it has confirmed that phase's report. This ships first and alone; whether the report fixes of `reports-reach-root` are still needed is judged after it is in use.

## User request

{: id="user-request"}
"archive when root confirmed", then "i think should be the first deployed, then we check if need the rest", and, asked which goes first: "Archive on confirmation".

Tracker: `kaneo:kvpuxrmdndg8d1gogprnzkxc`

## Acceptance

- A phase whose work the root has checked and passed is gone from the open sessions once the next session has started, unless the app will not archive it yet (working, or open on screen); the only thing the user may have to do is approve the app's archive prompt.
- A phase that failed the check, is still working, or waits for input stays open.
- Nothing is archived unless the go-ahead named archiving.
- A project with `handoff_in_app` off, or a session outside the desktop app, sees no change.

## Requirements

- Q1 The root SHALL archive a phase child once its report passed the check and the next session has started.
- Q2 The root SHALL NOT archive a child that failed the check, is working or waits for input.
- Q3 The root SHALL archive only where the go-ahead named archiving, and a denied or unanswered archive SHALL leave the child open.
- Q4 A child that handed back the PR SHALL be archived as it is today.
- Q5 Without `handoff_in_app` or outside the desktop app the output SHALL be what it is today.

## Scenarios

- S1 (Q1) MODIFIES root-starts-phases/S7 WHEN the `--delegate` steps are read THEN they say that after a `PHASE DONE`, `CONTEXT FULL` or `BUILT` report passed and the next session has started, the root archives the reporting child, a child that was replaced included; when the start only showed a card, the child stays open and is archived the next time the root acts on a report.
- S2 (Q2) WHEN the steps are read THEN they say that a child whose check failed is not archived, and that before archiving the root reads the child's state with `list_sessions` and leaves one that is working or waits for input, to be archived the next time the root acts on a report.
- S3 (Q3) WHEN the steps are read THEN they say to archive only when the go-ahead named archiving, and on a denial or no answer by the user to leave the child open and not ask for that child again, and that a child the app will not archive yet (working, or open on screen) is tried again the next time the root acts on a report.
- S4 (Q4) WHEN the steps are read THEN they say that after a PR-link report the root archives, as before, each child still open, except one whose archive the user denied or left unanswered, one whose check failed and one that is working or waits for input, and tells the user that a busy one stays open.
- S5 (Q5) WHEN `handoff_in_app` is unset or false, or the host is not the desktop app THEN `change handoff`, with and without `--delegate` and `--json`, prints what it prints before this change.
- S6 (Q1) WHEN `sdd-apply` and `sdd-propose` are read THEN they say the same as S1 to S4 and name no host tool.

## Decisions

- D1 Archive after the next session has started, not right after the check and not on a card the user may dismiss. Rejected: at the check itself because a start that fails would leave no open child to go back to.
- D2 Only the phase's own report moves the trigger; the go-ahead wording stays "archiving each child that hands back". Rejected: a second go-ahead because Rule 7 allows one.
- D3 A child that handed back the PR keeps today's timing. Rejected: archiving it on its report because CI failures are sent back to it.
- D4 A fault found later is fixed by the validating session, not sent to the archived phase. Rejected: keeping phases open for rework because the validate prompt already fixes what the checks find.

## Risks

- A phase the user still wants to talk to is archived → it is only archived when idle, and an archived session can be unarchived.
- Archiving cleans up a session's worktree → a child has none of its own: it works in the root's folder (see Observed and Assumptions).
- The app asks to approve each archive outside auto and bypass modes → the root works on without waiting on the answer; a user who wants no prompt picks the permission mode.
- The rule is text an agent follows → it stands in the steps and in both skills.

PRs: one for the change

Deploy: the binary carries the steps and the skills. Run `qrtx update` after the release; an old binary with new skills prints the old steps and the skill holds the new rule. Sessions already open keep the text they loaded.

Rollback: revert the commit and release; an archived session can be unarchived.

## Observed

- `src/core/handoff.go` `handoffDelegateSteps` step 5 starts one session after a passed check and archives nothing; step 6 archives "each child" only after a PR-link report.
- `src/core/skills/sdd-apply/SKILL.md` **Parent (the root)** says the same: archive the child on a report that starts with the PR link.
- `src/core/skills/sdd-propose/SKILL.md` step 10 names "archiving the children" after the PR.
- `docs/sync.md` "Handing the PR back" says the root archives the children after it lands the card.
- `src/core/cli/handoff_test.go` pins the root's steps; `src/core/skills/skills_test.go` pins "archive the child only when the go-ahead named archiving (a refused or unanswered archive leaves it open)".
- The app's description of `archive_session` (read 2026-12-27): it cleans up the session's own worktree, keeps about 30 days a local one with changes `git status` lists, asks the user to approve each call outside auto and bypass modes, refuses a session that is working or open on screen, and also archives the archived session's own side sessions that share its worktree or have finished. A phase child starts no session, so it has none: the root and the validation session are not its side sessions.
- The tool is `mcp__ccd_session_mgmt__archive_session`, already named in `src/core/handoff.go`.
- `changelog.d/` holds only `README.md`; `changelog.d/archive-confirmed-phases.md` does not exist yet; `scripts/changelog-collect.sh --check` validates the fragments.
- On 2026-12-26 the user asked why `leben` phase 8 reported but did not archive itself.

## Assumptions

- Archiving a child started with `use_worktree false` leaves the root's folder and its uncommitted files: the child did not create that folder. Not tested; it follows from the tool description in Observed.
- A child that ended its turn shows as not working in `list_sessions`.

## Non-goals

- A child archiving itself.
- A replacement root finding children its predecessor left open.

## Deferred

- `reports-reach-root`: repeating reports, messages when the app's note is lost, and the root reading quiet phases. Its plan is written and parked until this has been used.

## Tasks

### Phase Archive confirmed phases
{: id="phase-01" status="accepted" file="phases/01-archive.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'Handoff' -count=1` covers S1,S2,S3,S4,S5
- [x] V1.2 `go test ./src/core/skills -run 'Skill' -count=1` covers S6
- [x] V1.3 manual: before the PR, with the work committed, add one untracked and one git-ignored scratch file in this worktree, start a throwaway session with `use_worktree false`, archive it once idle, and confirm the folder and both files are still there; if not, stop and ask for a new Decision. covers S1

## Constitution

- C1 Rule 1 → this plan is made and filed with sdd in this repository.
- C2 Rule 2 → plan, code and archive go in one PR from branch `archive-confirmed-phases`.
- C3 Rule 3 → V1.1 and V1.2 each name one package and a `-run` filter.
- C4 Rule 4 → tasks edit with the Edit tool and run tests as their own commands.
- C5 Rule 5 → V1.1 and V1.2 are filtered single-package runs; one that would take over two minutes is started in the background.
- C7 Rule 7 → one go-ahead names push, PR, starting build and validation sessions and archiving them.
- C9 Rule 9 → `qrtx change sync-base` runs before the PR.

## Review

- R1 A1,S3,Q2 A passed child the app will not archive yet stays open although A1 said it is gone → A1 names that case.
- R2 M1 Side sessions sharing a worktree are archived too → not a conflict: they are the archived session's own, and a phase child starts none; the Observed line now says so.
- R3 C5 Rule 5 is touched by the test runs and no line covered it → C5 added.
- R4 M1,K2,M2,K1,K3,DP,RB,D1,D2,D3,D4 and task 1.2, Rules 6 and 8 → not a conflict: checked against the cited code by the second reader.

## Gaps

- G1 Scenarios a child left open because it was busy could have no later report → applied: the PR-link report archives each child still open; one still busy or waiting then stays open and the user is told (S4, found by the critic).
- G2 Tasks `sdd-archive` also says the root archives the child after the PR → none: it speaks of the child that hands back the PR, which is unchanged (D3).
- G3 Assumptions that archiving a child keeps the root's uncommitted files is untested, and phases are now archived while work may be uncommitted → applied: V1.3 tests it before the PR.
