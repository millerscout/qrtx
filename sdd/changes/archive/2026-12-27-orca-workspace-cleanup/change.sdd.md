```change
name: orca-workspace-cleanup
status: complete
packages: []
issues: ["kaneo:s8ydjkpwwmrsrj24kxb80l5q"]
```

## Why

`qrtx change cleanup` removes a merged change's worktree with `git worktree remove`. A workspace that Orca made keeps its entry in Orca's sidebar, and the `scripts.archive` hook of `orca.yaml` (it deletes `bin/` and warns about uncommitted plan files) runs only when Orca itself removes the workspace with `--run-hooks`. `orca-workspace-start` deferred this as `orca-workspace-cleanup`. The chosen approach swaps only the removal call: when Orca lists the worktree, `change cleanup` asks Orca to remove it, behind every check it already makes.

## User request

{: id="user-request"}
Orca workspace cleanup: remove a change's workspace with `orca worktree rm --run-hooks` when it lands.

Started from qrtx change `orca-workspace-cleanup`.

Tracker: `kaneo:s8ydjkpwwmrsrj24kxb80l5q` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/s8ydjkpwwmrsrj24kxb80l5q)

The user chose that the person runs `qrtx change cleanup`, not auto-land in the background, to trigger the removal.

## Acceptance

- After a merge, `qrtx change cleanup <slug>` on a workspace Orca made removes it through Orca: the workspace leaves Orca's sidebar and the `scripts.archive` hook of `orca.yaml` runs.
- Every check `change cleanup` makes today still happens before anything is removed, and Orca is never told to force the removal.
- When Orca is missing, not running, does not list the worktree or cannot be asked, `change cleanup` removes the worktree as it does today, and its plan gains one `check:` line that says why Orca was not used.
- A worktree where Orca shows an agent working, blocked or waiting is not removed.
- `--dry-run` says which way the worktree would be removed.

## Requirements

- Q1 `qrtx change cleanup` SHALL remove a worktree that Orca lists with `orca worktree rm --run-hooks` and never pass `--force`.
- Q2 `qrtx change cleanup` SHALL keep every check it makes today before it removes anything, and SHALL make the same removal as today, with the same step and result lines, whenever Orca is not used.
- Q3 `qrtx change cleanup` SHALL refuse to remove a worktree where Orca lists an agent as working, blocked or waiting.
- Q4 `qrtx change cleanup` SHALL stop with a failure line and keep the branch when Orca's removal fails, and a run after that SHALL finish the cleanup.
- Q5 `qrtx change cleanup` SHALL print which way it removes the worktree, in its steps and in its result line.
- Q6 The removal through Orca SHALL start only from a person's `qrtx change cleanup`, never from a hook, the daemon or auto-land.
- Q7 The tests of `change cleanup` SHALL never reach a real Orca app.

## Scenarios

- S1 (Q1) WHEN the change is merged, its worktree is clean, Orca answers `worktree show` for it and lists no busy agent there THEN Orca is called with `worktree rm --worktree path:<worktree> --run-hooks`, the call has no `--force` and no `--allow-failed-archive-hook`, the output says `worktree: removed <path> (Orca, hooks run)`, and the branch is deleted with its restore line as before.
- S2 (Q1) WHEN Orca's removal leaves a folder that holds only qrtx state (`.sdd`) THEN that folder is removed as today, and a folder that holds anything else is reported as left.
- S3 (Q2) WHEN the merge cannot be proven, or the worktree holds uncommitted or unpushed work, or a live session claims it THEN the command refuses and Orca receives no `worktree rm` call.
- S4 (Q2) WHEN the Orca CLI is not found, or `worktree show` fails for any reason (`selector_not_found`, a non-zero exit, no answer in time, an answer that cannot be read) THEN the worktree is removed with `git worktree remove`, the `worktree:` line is the one printed today, no `open` call is made, and a `check:` line names why Orca was not used.
- S5 (Q2) WHEN Orca reports the worktree as its repository's main worktree THEN `worktree rm` is not called and the git path is taken.
- S6 (Q3) WHEN `agent list` shows an agent working, blocked or waiting in the worktree THEN the plan refuses with `an agent is <state> in <path>`, nothing is removed and no `worktree rm` call is made, and an agent whose state is `done` does not refuse.
- S7 (Q3) WHEN an agent becomes busy in the worktree after the plan was made, or `agent list` cannot be read at plan time or at run time while Orca lists the worktree THEN the plan refuses, or the run fails the `worktree` step, the branch is kept with `kept: the worktree was not removed`, and nothing is removed.
- S8 (Q4) WHEN `worktree rm` answers an error, exits non-zero or gives no answer in time, and git still lists the worktree THEN the output says `worktree: failed: <what Orca said>`, `git worktree remove` is not tried, the branch is kept, and the exit code is non-zero.
- S9 (Q4) WHEN a run after S8, or the same run after an error from `worktree rm`, finds the worktree gone from `git worktree list` THEN the leftover folder is removed when it holds only qrtx state or reported as left when it holds anything else, the run goes on to delete the branch, and a later run prints `worktree: already done: <branch> has none`.
- S10 (Q5) WHEN `--dry-run` runs THEN the steps name `orca worktree rm --run-hooks` or `git worktree remove (<why not Orca>)`, the only Orca calls are `worktree show` and `agent list`, and nothing is removed.
- S11 (Q2) WHEN Orca is not used THEN the steps and result lines of the git path are those printed today, and the plan has one more `check:` line.
- S14 (Q3) WHEN `agent list` holds an agent whose `worktreeId` cannot be read and no agent busy in this worktree THEN cleanup is not refused, while `workspace start` still fails on that list as before.
- S12 (Q6) WHEN auto-land runs on a merged change whose workspace Orca lists THEN no Orca call is made and the workspace stays.
- S13 (Q7) WHEN the tests of `change cleanup` run on a machine with the Orca app installed THEN no call reaches the real CLI: the fake CLI records the calls or none is found.

## Decisions

- D1 The removal starts only from a person's `qrtx change cleanup` (the user's answer). Rejected: removing from auto-land too, because it would delete from a background run with no person present and needs its own authorization rules.
- D2 Only the removal call inside `CleanupPlan.removeWorktree` changes, and every existing check stays before it. Rejected: a new `qrtx workspace remove` command, because it would copy the checks and name a second way to delete, next to Orca's own `workspace cleanup` verbs.
- D3 Orca is asked whether it lists the worktree with `orca worktree show --worktree path:<path>`, and the plan never calls `orcaReady` or `open`. Rejected: opening Orca, because a cleanup run is a git chore and must not launch an app.
- D4 The git removal is the fallback only when Orca cannot be asked (no CLI, or `worktree show` fails for any reason, or `isMainWorktree`), and never after an error from `worktree rm`. The error is not told apart by its code, so `runOrca` is not changed. Rejected: falling back to git after a failed Orca removal, because the archive hook may have run and a second remover hides what failed; and a typed error with Orca's code, because every failure of `worktree show` takes the same path as today.
- D10 When `worktree show` succeeded but `agent list` cannot be read, at plan time or at run time, cleanup refuses. Rejected: falling back to git, because Orca manages the worktree and its agents cannot be ruled out. `checkWorktree` makes the Orca agent check again at run time, so S7 holds for an agent that starts after the plan.
- D5 No `--force` and no `--allow-failed-archive-hook`. Probed on Orca 1.4.304: a clean worktree is removed, and a worktree with an untracked file is refused with the file named, so Orca's own check agrees with qrtx's. Rejected: `--force`, because it deletes files qrtx's checks have not cleared.
- D6 A busy agent is read from `orca agent list` (states working, blocked, waiting), with the parsing taken out of `OrcaStart.checkAgents` into a reader that returns each busy agent with its state, title and path, and an empty path for a `worktreeId` it cannot read: `checkAgents` keeps failing on such an id as today, cleanup skips it and compares the others with its own worktree. Rejected: relying on `activeElsewhere` alone, because it only sees sessions that hold a claim or a heartbeat.
- D7 The branch stays qrtx's to delete. Orca answers `branchDeleted: false, branchDeleteOutcome: skipped` (probed), so `deleteBranch` and its restore line run after the removal as today. Rejected: asking Orca to delete the branch, because qrtx's deletion proves the merge and prints the sha to restore.
- D8 The build happens on a new branch `orca-workspace-cleanup` cut from `origin/main`. The branch of this checkout, `orca-handoff-rename-kind`, is merged (PR 276), and the uncommitted plan sits in it. Rejected: building on the merged branch, because Rule 2 asks for one branch and one PR per change.
- D9 One PR for one phase (`pr_mode: change`). Rejected: splitting the agent refusal from the removal, because the removal without the refusal would delete under a running agent.

## Risks

- A removal through Orca runs `orca.yaml`'s archive hook from the primary checkout, which may be behind main or hold no `orca.yaml` → the hook only deletes `bin/` and warns, always exits 0, and an absent hook removes nothing wrongly.
- Orca's removal closes chats or terminals that are still open in the worktree (assumed, not probed) → agents in `working`, `blocked` or `waiting` refuse, only `done` ones are closed, and the docs say so.
- An Orca call that times out may still have removed the worktree → S9: the run lists the worktrees again, and a later run finds it gone and finishes. A run while Orca is still removing may see the worktree listed, ask for a second removal and fail (S8), and the next run finishes.
- The test machine has the real Orca app, and `findOrcaCLI` falls back to its bundle path → Q7 and S13: the cleanup tests point `OrcaBundleCLI` and `PATH` at a fake or at nothing.
- Orca's answer shape changes (`worktree show`, `worktree rm`) → both answers are decoded on the fields used, anything unreadable counts as "Orca not usable" before the removal (git path) and as an error after it (S8).

PRs: one for the change

Deploy: n/a (one binary; the only stored datum is the git setting `branch.<name>.qrtxremoving`, written before a removal through Orca so a later run can finish S9; the new calls need Orca 1.4.304 or newer, and an older Orca or none means the git path of S4).

Rollback: n/a (a leftover `qrtxremoving` setting is ignored by older code; revert the commit. A workspace already removed through Orca is restored as before: the branch is kept with its sha printed, so `git worktree add` recreates it).

## Observed

- `src/core/change_cleanup.go:919` `removeWorktree` runs `git worktree remove <path>` without force and then `removeStateFolder`; `RunCleanup` (line 615) checks the worktree again at line 629, lands the card, releases claims, removes the worktree and then deletes the branch. Nothing in it calls Orca.
- `src/core/tracker_autoland.go` has no `worktree remove`, `worktree rm` or `removeWorktree` (`grep` output: none); it lands cards only.
- `src/core/orca_start.go:611` `checkAgents` reads `orca agent list` and refuses when an agent is working, blocked or waiting in a guarded checkout (`s.guard`), and fails on a `worktreeId` it cannot read; `worktreeId` is `<repo id>::<path>` with an optional `::workspace:<id>`.
- `src/core/orca_cli.go:43` `runOrca` runs the CLI with `--json` and a timeout and returns the `result` or an error that carries Orca's error object; `findOrcaCLI` (line 22) falls back to `/Applications/Orca.app/Contents/Resources/bin/orca` on macOS, so a test that does not replace `OrcaBundleCLI` reaches the real app on this machine.
- `src/core/orca_start_test.go:17` has the fake CLI (`newFakeOrca`, `answer`, `agents`, `calls`) that answers from `<verb>.json` and records each call; `cleanupEnv` in `src/core/change_cleanup_test.go:28` has no Orca setup.
- `orca --help` (Orca 1.4.304) lists `orca worktree rm --worktree <selector> [--force] [--run-hooks] [--allow-failed-archive-hook] [--json]`.
- Probe on the real Orca, with a scratch workspace made by `orca worktree create --repo path:<main> --name qrtx-probe-rm --setup skip --no-parent`, then removed (the scratch branch was deleted by hand afterwards):
  - `orca worktree rm --worktree path:<p> --run-hooks --json` with two untracked files answered `ok: false`, `runtime_error`, `Failed to delete worktree at <p>. ?? ignored/a\n?? untracked.txt`, and left the folder.
  - After the files were deleted the same call answered `{"removed": true, "branchDeleted": false, "branchDeleteOutcome": "skipped"}`, the folder was gone, the branch stayed in `git branch --list`, and `worktree show` for the path answered `selector_not_found`.
- `orca agent list --json` entries carry `state`, `kind`, `title` and `worktreeId`; every session that has ended its turn has `state: done`, so a finished build chat does not count as busy.
- `orca worktree show --worktree path:<p> --json` answers `result.worktree` with `isMainWorktree`, `path`, `branch` and `head`.
- `git log origin/main..HEAD` in this checkout lists only 80da662, and `gh pr list --head orca-handoff-rename-kind --state all` shows PR 276 MERGED.
- This plan is the uncommitted folder `sdd/changes/orca-workspace-cleanup/` in a checkout whose branch is merged (see the `git log` line above); `CHANGELOG.md` has 58 `### Added` headings, which the fragment in `changelog.d/` uses for this change.
- The fake CLI of `src/core/orca_start_test.go` answers a call `<a> <b>` from the fixture `<a>_<b>.json`, so `worktree show` is answered from `worktree_show.json`; `PlanCleanup` (`src/core/change_cleanup.go:76`) is the plan step that makes every check before `RunCleanup` writes.
- `newCleanupEnv` (`src/core/change_cleanup_test.go:28`) is the one constructor of the test environment of `change cleanup`; every cleanup test goes through it.
- Names this plan adds, none of which exists yet (`grep -rn` over `src` finds no hit): `orcaBusyAgent`, `viaOrca`, `orcaRemoveTimeout`, `TestAutoLandNoOrca`, `TestChangeCleanupOrcaRemoves`, `TestChangeCleanupOrcaFallback`, `TestChangeCleanupOrcaAgent` and `TestChangeCleanupOrcaFails`. The functions it changes exist: `checkWorktree` (`src/core/change_cleanup.go:879`), `removeWorktree`, `removeStateFolder`, `checkAgents`, `runOrca` and `orcaReady`.
- `docs/orca.md` says the archive script runs only with `--run-hooks` and that the plan is lost without a warning otherwise; `docs/sync.md:134` describes `change cleanup`; `src/core/orca_docs_test.go` asserts phrases in `docs/orca.md`.

## Assumptions

- Orca closes the chats and terminals open in a worktree it removes. Not probed; an agent that is not `done` refuses anyway.
- Orca runs `orca.yaml`'s archive script from the primary checkout as `docs/orca.md` says; the checked fact is that `--run-hooks` exists, not that the hook ran in the probe (the scratch repository's primary checkout is this project's).
- `selector_not_found` is the answer for a path Orca does not list, as the probe showed after the removal; the plan does not depend on it, because any failure of `worktree show` takes the git path.
- `findWorktree` already refuses or keeps the main checkout, so `isMainWorktree` from Orca matters only for a main worktree that git does not list as the first one (S5 is a guard).
- A worktree under a folder project (`::workspace:<id>`) is out of reach of this change: cleanup removes git worktrees of a git project only.

## Non-goals

- No removal from auto-land, hooks or the daemon, and no new command.
- No `--force`, no `--allow-failed-archive-hook`, and no removal of the branch by Orca.
- No removal of multi-repo task folders (`orca-multi-repo-start`).
- No change to the Orca start, the handoff steps or `orca.yaml`.

## Deferred

- `orca-multi-repo-start`: task folders with several repositories.
- `orca-task-root-hooks`: hooks at an Orca task root.
- `orca-qrtx-panel`: a panel in Orca for changes and tasks.

## Tasks

### Phase Remove the workspace through Orca
{: id="phase-01" status="accepted" file="phases/01-orca-removal.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestChangeCleanup' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S13,S14
- [x] V1.2 `go test ./src/core -run 'TestAutoLandNoOrca' -count=1` covers S12
- [x] V1.3 `go test ./src/core -run 'TestOrcaDocs|TestOrcaStart' -count=1` covers S6

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/orca-workspace-cleanup/`, built with `/sdd-apply`.
- C2 Rule 2 → D8: the plan, code and archive go on a new branch from `origin/main` in one PR; task 1.1 moves the checkout there before any code.
- C3 Rule 3 → every Validate line has a `-run` filter.
- C4 Rule 6 → Orca's removal plus `removeStateFolder` leaves no worktree folder (S2), and the leftover folder is reported when it holds more than state.

## Review

- R1 A3,S4,D4,K5 `worktree show` can fail in ways D4 did not list, and an unreadable `agent list` had no rule → D4 now sends every failure of `worktree show` to the git path, D10 makes an unreadable `agent list` a refusal, S4 and S7 say so, and A3 says "cannot be asked".
- R2 M3,S4,D4 `runOrca` returns a flat error string, so the code of `selector_not_found` cannot be read → D4: the code is not needed, `runOrca` is not changed, and M3 says the plan does not depend on it.
- R3 A3,Q2,S11 "exactly as today" against a new `check:` line → A3, Q2 and S11 now say the same removal, the same step and result lines, and one more `check:` line.
- R4 S9,C4 a leftover folder after an Orca error was not cleaned and the `already done` line was loose → S9 now covers the run that finds the worktree gone (state folder removed or reported) and names the exact `already done: <branch> has none` line; task 1.4 lists the worktrees again after an error.
- R5 S7,D6 the run-time agent check and an unreadable list at run time were not placed → D10 puts the check in `checkWorktree` and S7 covers an unreadable list at plan and run time.
- R6 D6,S14 `checkAgents` fails on any unreadable `worktreeId`, which would block every cleanup on an unrelated agent → D6 returns busy agents with an empty path for an unreadable id, `checkAgents` keeps failing on it, cleanup skips it (S14, task 1.3).
- R7 D4,S5 `findWorktree` already keeps the main checkout → not a conflict because S5 guards Orca's own idea of a main worktree; Assumptions says it is redundant in the common case.
- R8 K3,S8 a run while Orca is still removing may ask for a second removal → not a conflict for correctness, because the second removal fails and the next run finishes; K3 says so.
- R9 GIT_SSH_COMMAND (`src/core/tracker_exec.go:736`) the hint is a comment about the environment of tracker subprocesses → not a conflict because this change adds no tracker call and no git network call; it runs `orca` and `git worktree` only.

## Gaps

- G1 Tasks the skills and the handoff text (`src/core/handoff.go:389`, `sdd-archive`, `sdd-apply`) describe `change cleanup` as removing "the merged worktree", which stays true for both ways → none: no wording to change, and the docs task 1.6 carries the new detail.
- G2 Scenarios a finished build chat open in the worktree is `done` and Orca closes it with the workspace (assumed, M1), while a chat still working blocks the removal (S6) → none: the refusal names the agent, which is what the user needs.
- G3 Tasks task 1.4 is the largest, but its parts share `viaOrca` and one test group, and a split would leave a task with no check of its own → none: kept as one task.
- G4 Oversights the Orca behaviours of M1 and M2 (chats closed, archive hook run) are assumed, not probed → applied: V1.3 and task 1.6 state them as assumptions in `docs/orca.md`, and the first real run after the merge should look for the `bin/` removal.
- G5 Opportunities this checkout, whose branch `orca-handoff-rename-kind` is merged, is the first workspace to clean with the new command → deferred: after this change merges, run `qrtx change cleanup orca-workspace-cleanup` from the main checkout as the manual check.
