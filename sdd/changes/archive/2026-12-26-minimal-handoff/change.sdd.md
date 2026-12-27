```change
name: minimal-handoff
status: complete
packages: []
issues: ["kaneo:wnp35wjmt7tc4xxe2oa728el"]
```

## Why

A session that starts from `handoff.md` should read as little as it needs. Today the file keeps every earlier session's Notes byte for byte, so each handoff appends to the one before: the `global-tracker-defaults` file carried six sessions of history, including facts the plan already held and steps long done. Its open-task and uncommitted-file lists run to 30 lines each, though `git status` and the phase file give the same facts. The approach is to keep the generated facts short, to warn when the Notes have grown past what a next session needs, and to tell the writing session to replace its Notes, not append to them.

## User request

{: id="user-request"}
"when we write the handover did we summarize ? i mean we should only send minimal to the session to work", then "yes, plan the minimal handoff change".

Tracker: `kaneo:wnp35wjmt7tc4xxe2oa728el`

## Acceptance

- `handoff.md` lists at most 10 open tasks of 120 characters and at most 10 uncommitted files, each list ending with a count of what was left out and where to read it.
- When the Notes run past 20 lines, `qrtx change handoff` says so and names the limit, and still writes the file with the Notes untouched.
- The sdd-apply skill tells a session to replace the Notes with what the next session needs and the plan does not hold, in at most 15 lines, and to drop history.
- The prompt and the in-app steps are unchanged, and a short file is written exactly as before.

## Requirements

- Q1 `handoff.md` SHALL list at most 10 open tasks, each cut at 120 characters, and at most 10 uncommitted files, with a final line naming how many were left out.
- Q2 `qrtx change handoff` SHALL warn when the Notes of the file it keeps exceed 20 lines and SHALL keep them byte for byte.
- Q3 The sdd-apply skill SHALL tell the session to replace the Notes, not append, within 15 lines, with no history the plan or git holds.
- Q4 The handoff output of a short file, its JSON fields and its launch lines SHALL stay as they are.

## Scenarios

- S1 (Q1) WHEN a change has 14 open tasks and 25 uncommitted files THEN `handoff.md` lists 10 tasks of at most 120 characters and 10 files, then `… and 4 more in the phase files` and `… and 15 more: run git status`.
- S2 (Q1) WHEN a change has 3 open tasks and 2 uncommitted files THEN both lists are exactly as before and no "more" line appears.
- S3 (Q2) WHEN the kept Notes hold 40 lines THEN the command prints `warning: Notes are 40 lines; keep them under 20`, writes the file and the Notes are byte for byte as before.
- S4 (Q2) WHEN the kept Notes hold 20 lines or fewer THEN no warning is printed.
- S5 (Q3) WHEN the shipped sdd-apply skill is read THEN it says to replace the Notes, to keep them to 15 lines and to leave out what the plan, the phase file or git already hold.
- S6 (Q4) WHEN `qrtx change handoff --json` runs on a short file THEN its fields and values are those of today.

## Decisions

- D1 The limits are 10 tasks, 120 characters, 10 files and 20 Notes lines, fixed constants. Rejected: config keys because nobody asked for tuning and `qrtx config` would grow four options.
- D2 The Notes are never cut by the command, only warned about. Rejected: truncating them because the Notes hold what nothing else holds and a cut would lose it silently.
- D3 The 15-line advice in the skill sits under the 20-line warning. Rejected: the same number because a session at the advised length would be warned.
- D4 The "Uncommitted files" heading stays, with a shorter list. Rejected: removing the section because `handoffNotes` finds the Notes after that heading in files written earlier.

## Risks

- A cut list hides a task the next session needs → the last line names where the rest is (the phase files, `git status`), and the skill already makes the session read the open phase file.
- A warning is ignored → it costs nothing and the file is still correct.

PRs: one for the change

Deploy: binary and embedded skills ship together; an old binary with the new skill just ignores the 20-line figure.

Rollback: revert the commit; no data persists.

## Observed

- `src/core/handoff.go` `handoffOpenTasks` cuts a task at `handoffMaxTask` (200) and `handoffList` cuts a list at `handoffMaxLines` (30) with `… and N more`; `handoffNotes` returns the Notes of an earlier file byte for byte, which is why they grow.
- `src/core/cli/cli.go` (`case "handoff"`) prints the prompt, the model and the launch lines after `WriteHandoffRole`.
- `src/core/cli/handoff_test.go` has the Open tasks, Uncommitted files and Notes cases; `go test ./src/core/cli -run Handoff -count=1` is the narrow run.
- `src/core/skills/sdd-apply/SKILL.md` "Session rotation" tells the session to write under `## Notes` what the plan does not hold and to keep the Notes current; it never says to replace them.
- On 2026-12-26 the `handoff.md` of `global-tracker-defaults` held an "Earlier handoff" block per session in its Notes, several of them restating the plan's roadmap and the state of tasks since done.

## Assumptions

- A next session needs the open phase's tasks, not the list of every open task of later phases.
- 20 lines is enough for what the plan does not hold; a session that needs more can still write more and is only warned.

## Non-goals

- Summarizing the Notes for the writer, or reading the conversation to draft them.
- Changing the prompt, the model, the launch lines or the in-app steps.

## Deferred

(none)

## Tasks

### Phase Short handoff file
{: id="phase-01" status="accepted" file="phases/01-short.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'Handoff' -count=1` passes; covers S1,S2,S3,S4,S6
- [x] V1.2 `go test ./src/core/skills -count=1` passes; covers S5

## Constitution

- C1 Rule 1 → the change is planned and archived with sdd, in one PR (Rule 2) with its changelog fragment.
- C2 Rule 3 → V1.1 and V1.2 each name one package.
- C3 Rule 4 → tasks edit with the Edit tool; tests run as their own calls.
- C4 Rule 7 → one go-ahead naming push, PR, starting the build session and archiving each child that hands back.

## Review

- R1 S1,S2 the cut changes the output of a file that has more than 10 entries, which the existing tests may assert → V1.1 runs the whole Handoff group, and task 1.2 updates the ones that assert the old limits.
- R2 S3 the warning counts lines of the kept Notes, which include blank lines → the count is of non-blank lines, so a spaced file is not over-counted.

- R3 A4 S6 expects the JSON fields of today, and `app` is tagged `omitempty` in `src/core/handoff.go` so it is absent outside the desktop app → not a conflict because S6 runs a short file outside the app, where `app` is absent today too, and the warning is a message on stderr, not a new JSON field.

## Gaps

- G1 Acceptance the warning reaches only the session that runs the command, and the parent that starts the child writes its own Notes → none: the parent follows the same skill, and a long Notes file is warned the next time it is written.
- G2 Scenarios no scenario covers a missing Notes heading → none: `handoffNotes` already keeps a file without the heading whole and the warning counts it.
