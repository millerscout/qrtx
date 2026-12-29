```change
name: move-keeps-build
status: complete
packages: []
issues: ["kaneo:tgway5aihmyweez54p41t69x"]
```

## Why

`workspace move` can carry a plan away from code that is being built in the folder, because it only knows a build from the `handoff.md` build folder line or another session's claim. The approach: also count any live task claim, the caller's own included, and changed files that the change's tasks name; and let only one move of a change run at a time.

## User request

{: id="user-request"}
workspace move: a build under way with no build folder line can still be moved

Follow-up of change-workspace (PR #315), chosen by the user on 2026-12-29: merge, then plan this.
F1 (reproduced by the critic): with a task ticked, uncommitted code in the folder and another agent working, the --delegate handoff says to move and the move is accepted, leaving the code behind. Needs no build folder line and no other session's claim: /sdd-apply in the planning chat, a build started by an older binary, or a non --delegate handoff with no accepted phase. Breaks 'a build already under way is never moved'. A fix revisits D5, which rejected judging by ticked tasks.
F3 (narrowed, not closed, no test): two moves of one change at once can still make the rollback delete the target.

Asked what counts as "already building here", the user answered: "changed task files but we got kaneo, also qrtx tracks which session holds the task doesnt?"

Tracker: `kaneo:tgway5aihmyweez54p41t69x`

## Acceptance

- A change is not moved out of a folder while a task claim of it is live, or a file its tasks name is changed there.
- Without either sign, a busy folder still moves the plan as before.
- A refused move leaves the plan and this folder as they were, names anything it left behind, and says how to go on.
- Two moves of one change at once never lose the plan.

## Requirements

- Q1 A move SHALL be refused while a session holds a live task claim of the change, or a file its tasks name, with an extension qrtx knows, has uncommitted or unmerged edits in the folder.
- Q2 Without those signs, the build folder line or another session's claim, the move SHALL go ahead.
- Q3 Only one move of a change SHALL run at a time, and each SHALL judge the state as it is when it runs.

## Scenarios

- S1 (Q1) WHEN the folder is busy and a file a task of `demo` names is uncommitted here THEN `workspace move demo` exits non-zero, names the file, changes nothing and makes no Orca call, and the `--delegate` handoff steps start nothing and offer `--here`.
- S2 (Q1) WHEN such a file is committed on this folder's branch and not merged into the default branch THEN the move is refused, and the line says to merge it or build here with `--here`.
- S3 (Q1) WHEN any session, the caller's own included, holds a live claim `demo/<task>` THEN the move is refused and names the claim.
- S4 (Q2) WHEN the only changes are files no task names, files named only by `nodiff` tasks, files under `sdd/changes/` or committed files that match the default branch (a squash merge delivered them, with or without later unrelated commits), and the caller's only claims are `demo/plan` and the card THEN the move happens as before.
- S5 (Q1) WHEN a task claim or a named file appears while the workspace is being made THEN the plan stays here, the exit code is non-zero and the line names the workspace left behind.
- S6 (Q3) WHEN a move of `demo` starts while another one is running THEN it exits non-zero saying so, changes nothing and makes no Orca call.
- S7 (Q3) WHEN the earlier move has ended, by finishing or by its process dying THEN the next one runs and finishes or says it is done.

## Decisions

- D1 Two more signs of a build: a live task claim of any session, and a changed file the tasks name (the user's choice). Rejected: ticked tasks, because change-workspace ticked its spike before any code; the Kaneo card status, because planning already sets it to In Progress; requiring a tick and a file together, because an unticked build would be moved. The build folder line and other sessions' claims count as before.
- D2 Changed means uncommitted, or, while `unmergedCommits` is true, committed since the merge base and different from the default branch and its copy on origin, file by file. Named files match as `matchTouched` does, as the diff check reads them. Rejected: everything since the merge base, because squash-merged files would count after one new commit; exact paths only, because tasks often name a bare file.
- D3 The refusal lives in `PlanWorkspaceMove`, so the command and the handoff share it and the existing stuck steps with `--here` handle it. Rejected: a check in the handoff only, which leaves the command open.
- D4 A move holds a lock file per change in qrtx's state folder under the git common dir, takes it without waiting before the move is planned, refreshes it more often than every 60 seconds until it releases, and checks the build signs again between making the workspace and copying. The handoff's own check takes no lock. Rejected: waiting, because making a workspace takes long; a second check of the source alone, because it narrows the race and does not close it.

## Risks

- Other work edits a file this change also names, or one with the same bare name → the move is refused, nothing is lost; for uncommitted files the message says to stash only those files and run again, else to merge the commits; `--here` builds here in both cases.
- The default branch edits a squash-merged file again while this folder stays on the old branch → refused; switching the folder to the default branch clears it.
- A build that touches only files no task names and holds no claim is still moved → named in Non-goals.
- A lock left by a killed move → the lock is released with the process on unix, and `tryLockFile` takes over a dead owner's on Windows.
- PRs: one for the change.

Deploy: ship the binary; no data format changes and no skill changes.

Rollback: revert the commit; a leftover lock file is never read by the old binary.

## Observed

- `PlanWorkspaceMove` in `src/core/orca_start.go` skips the caller's own claims and the `/plan` claim, and looks at no file but the plan folder and `handoff.md`.
- Reproduced with a temporary test run through `go test -overlay`: a task names `code.go`, it is uncommitted, and `PlanWorkspaceMove` accepted the move both with the caller's own claim `demo/1.1` and with no claim.
- `WorkspaceMove.Run` takes no lock; `carry` in the same file removes a placed target when the source changed, after one existence check.
- `taskClaims` and `matchTouched` in `src/core/diffcheck.go` give the files each task names and match them to changed files; `NoDiff` marks `nodiff` tasks. `claimPaths` knows a fixed list of extensions.
- `touchedFiles` in the same file counts everything since the merge base; `unmergedCommits` in `src/core/handoff.go` sees a squash merge.
- `tryLockFile` and `refreshLock` in `src/core/lock_unix.go` and `lock_windows.go`; Windows takes over a lock older than 60 seconds unless refreshed.
- `gitCommonDir` in `src/core/git_places.go`.
- `handoffBusySteps` in `src/core/handoff.go` already prints the start-nothing steps with `--here` when `PlanWorkspaceMove` fails.
- `TestWorkspaceMoveRefuses` in `src/core/orca_start_test.go` covers another session's claim only.
- `docs/orca.md` says the move changes nothing "when a build is under way".
- `changelog.d/README.md`: one fragment per change.

## Assumptions

- Sessions release a task claim when the task is done or they stop, as `/sdd-apply` says, so a live one means a build.

## Non-goals

- A build that touches only files no task names, or files without a known extension, and holds no claim.
- A move run at the same moment by a binary without this change.
- Moving the uncommitted code along with the plan.

## Deferred

- None.

## Tasks

### Phase A build under way is not moved
{: id="phase-01" status="accepted" file="phases/01-keep.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'WorkspaceMove|HandoffBusy'` covers S1,S2,S3,S4,S5,S6,S7

## Constitution

- C1 Rule 1 → planned here with `/sdd-propose`.
- C2 Rule 2 → plan, code and archive in one PR from branch `move-keeps-build`, cut when the build starts.
- C3 Rule 3 → the Validate line has a `-run` filter.
- C4 Rule 4 → edits use the Edit tool.
- C6 Rule 6 → the only new file is the lock in qrtx's state folder; tests use temporary folders.
- C7 Rule 7 → one go-ahead naming push, PR and the `millerscout` account.
- C9 Rule 9 → `qrtx change sync-base` after the archive commit, with the local `pr_sync` line stashed around it.

## Review

- R1 K3,D4,S6 Windows takes a lock over after 60 seconds even from a live owner → D4 refreshes it until release, task 1.2 tests it.
- R2 A2,Q2,A1,K1,K2 the promises were wider than the two signs → narrowed A1, A2 and Q2.
- R3 K1,S2 stashing does nothing for committed work → the message differs for committed files; stash names only those files.
- R4 D2,S4 `unmergedCommits` answers for the whole branch → D2 decides file by file; the later-edit case is in Risks.
- R5 D2 matching by suffix was unstated → D2 and Risks.
- R6 Q1 unknown extensions are not seen → Q1 says so; in Non-goals.
- R7 A3,S5 a late refusal leaves a workspace → A3 reworded.
- R8 D4,S6 planning ran before the lock → D4 takes the lock first.
- R9 RB,A4 rollback against no loss → not a conflict because the rollback reverts code only and restores no data.
- R10 K4 other users of `tryLockFile` → not a conflict because the move locks its own file.

## Gaps

- G1 Tasks the message for committed files and the file-by-file rule were in no task → applied: task 1.1.
- G2 Tasks the lock is taken in the command before planning, which lives in the CLI → applied: task 1.2 names `src/core/cli/workspace.go`.
