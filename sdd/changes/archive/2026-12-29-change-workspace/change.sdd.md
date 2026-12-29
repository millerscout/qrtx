```change
name: change-workspace
status: complete
packages: []
issues: ["kaneo:gf7qs1ciag5bxxmay3pzpwdc"]
```

## Why

Every Orca handoff starts the build in the planning chat's folder, so two changes built from one folder share its branch and files. The approach: when that folder is busy, the handoff first has qrtx make a workspace for the change and move the plan there, then hands off from it as today.

## User request

{: id="user-request"}
"sometimes the orca starts building, but the build works in the same workplace and it conflicts with other tasks, we should fix that when possible"

Asked when a build should get its own workspace, the user chose "Only when busy": a new workspace only if another change or agent is active in that folder, otherwise build in place.

Tracker: `kaneo:gf7qs1ciag5bxxmay3pzpwdc`

## Acceptance

- When another change or agent is active in the planning chat's folder, the build runs in a workspace of its own and nothing of the other work changes.
- When the folder is free, the handoff behaves as today.
- The plan is never lost: after any failure it is in the old folder or in the new one, whole.
- The root chat still checks the work, starts validation and gets the PR; cleanup after the merge removes the workspace.
- A build already under way is never moved.

## Requirements

- Q1 A `--delegate` build handoff in Orca SHALL detect a busy folder and then give steps that move the change before anything starts.
- Q2 The move SHALL make a workspace on branch `<slug>` and carry only that change's folder to it.
- Q3 A move that cannot be done safely SHALL change nothing, and a failed one SHALL be safe to run again.
- Q4 A free folder, and every handoff after the first, SHALL keep building where they are.
- Q5 The root SHALL run its checks and later handoffs in the change's folder.
- Q6 The skills and docs SHALL state the rule, and planning SHALL NOT switch the branch of a shared folder.

## Scenarios

- S1 (Q1) WHEN `qrtx change handoff --change demo --delegate` runs inside Orca and another agent in the folder is `working`, `blocked` or `waiting`, another session holds a live claim there for another change, another active change names this folder as its build folder, or the branch is neither the default nor `demo` and has commits not yet merged THEN it says which, and its steps are to run `qrtx workspace move demo` and then the handoff again from the new folder, with no launch.
- S2 (Q4) WHEN the only other things in the folder are this chat, idle chats or uncommitted files THEN the steps are as today, chain included.
- S3 (Q1) WHEN `orca agent list` fails THEN the other two signals decide, and one line says agents could not be checked.
- S4 (Q4) WHEN the handoff is a build replacement without `--delegate`, a validate handoff, or a later one of a change whose `handoff.md` names a build folder THEN nothing moves.
- S5 (Q2) WHEN `qrtx workspace move demo` runs and no branch or checkout `demo` exists THEN a workspace on branch `demo` from the default branch is made with its setup and no agent, `sdd/changes/demo/` is there byte for byte and gone from the old folder, every other file is untouched, and the last line gives the folder and the handoff command.
- S6 (Q3) WHEN a local or origin branch `demo` exists and no checkout on it can be reused THEN nothing changes, the exit code is non-zero and the line says how to free the name.
- S7 (Q3) WHEN git already tracks a file of `sdd/changes/demo/` here THEN nothing changes and the line says to build here or move the commits first.
- S8 (Q3) WHEN Orca refuses the workspace or answers another branch, or the copy fails or does not match THEN the old folder keeps the plan and the line names any workspace left behind.
- S9 (Q3) WHEN the move runs again after a failure or a success THEN it reuses the workspace on `demo` and finishes, or says it is done; a different `sdd/changes/demo/` already there, `handoff.md` aside, makes it refuse.
- S10 (Q2) WHEN `.sdd.yaml` here differs from the new folder's THEN one line says those settings do not follow.
- S11 (Q5) WHEN the steps of a `--delegate` or chain handoff are read THEN they name the change's folder for their commands and checks, keep `change cleanup` to the main checkout, and say it removes the workspace and may close a chat in it.
- S12 (Q4) WHEN the chain runs for a moved change THEN its workers start in that folder, whatever folder the caller is in, although the old folder still has an agent at work.
- S14 (Q3) WHEN the folder is busy and the move cannot be done THEN no step launches anything, the output says why, and running the handoff with `--here` builds in this folder.
- S15 (Q4) WHEN `handoff.md` is written again, by a child or after a compaction THEN its build folder line stays; a handoff that prints no launch or chain step never adds one.
- S16 (Q5) WHEN a merged change's workspace holds only ignored files named by `cleanup_ignore` in `.sdd.yaml` THEN `change cleanup` removes it; any other file still refuses it.
- S13 (Q6) WHEN the installed sdd-propose and sdd-apply references and the docs are read THEN the go-ahead question names a new workspace for a busy folder, and planning is told to create or switch no branch.

## Decisions

- D1 A workspace only when the folder is busy (the user's choice). Rejected: always from the main checkout; rejected: asking each time.
- D2 Busy is one of four signals: an agent at work, another change's live claim, another active change building here, or unmerged commits of another branch. Rejected: any uncommitted file or idle chat, because idle root chats stay open and local files would make the folder always busy.
- D3 `workspace move` first, then the ordinary handoff from the new folder, so launch, `handoff.md`, chain and PR link need no second form. Rejected: a handoff that creates the workspace itself, because it starts nothing today.
- D4 The workspace is created without an agent and the plan moved before any launch. Rejected: `worktree create --agent`, because the agent would start before the plan arrives.
- D5 Only the `--delegate` build handoff moves, and `handoff.md` records the build folder. Rejected: judging by ticked tasks, because a build may start with tasks ticked and a replacement must stay with the uncommitted code.
- D7 The chain names the change's folder to `worker-start`. Rejected: `current`, because Orca reads it as the caller's own workspace.
- D8 A busy folder with a change that cannot move starts nothing until `--here` is given. Rejected: building there anyway, because that is the collision.
- D9 `cleanup_ignore` lists ignored paths that cleanup may delete, and this repository lists `bin/`. Rejected: ignoring every ignored file, because `.env` files would be lost; rejected: skipping the setup, because other projects need it to build.
- D6 A taken branch name is refused. Rejected: another name, because cleanup finds a change by the branch named like it.

## Risks

- Two handoffs from one free folder at the same moment both see it free → accepted; both chats are visible to the next check.
- The workspace setup still runs when the build starts → accepted; this repository's setup only builds a binary.
- A planner switched the branch anyway → S6 refuses and says how to free it, or `--here` builds in place.
- A build started by an old binary has no build folder line → its claims and agent still mark the folder busy while it works.
- PRs: one for the change.

Deploy: ship the binary, then `qrtx update` for the skills. A handoff printed by the old binary builds in place as today.

Rollback: revert the commit; a workspace already made stays and `change cleanup` removes it after its merge.

## Observed

- `handoffOrcaStartStep` in `src/core/handoff.go` says "It starts no new worktree"; `handoffOrcaDelegateSteps` and `WriteHandoffRole` use the current folder.
- `src/core/orca_start.go`: `createArgs` makes a workspace on branch `<slug>` with `--agent` and `--prompt`; `register` adds the project to Orca; `runWorkspaceStart` in `src/core/cli/workspace.go` is the command beside which `move` goes.
- `chainSessions` and `chainBusy` in `src/core/handoff_chain.go` list and judge the agents of a folder; `RunChain` refuses a busy one.
- `ReadScopedClaims`, used by `ChangeHolders` in `src/core/change_holders.go`, gives each claim's worktree and liveness.
- `orca.yaml` setup downloads modules and builds `bin/qrtx`, which `.gitignore` ignores.
- `worktreeLosses` in `src/core/change_cleanup.go` counts ignored files outside qrtx's state folders, so cleanup refuses such a workspace.
- `chainStartWorker` in `src/core/handoff_chain.go` passes `--worktree current`; `orca orchestration worker-start --help`: current means the coordinator worktree, and `path:<path>` is a selector.
- `src/core/cli/compact.go` rewrites `handoff.md` after a compaction.
- Chain tests are in `src/core/handoff_chain_test.go` (`handoff_chain_test.go`).
- No `cleanup_ignore` key exists in `.sdd.yaml` today (`src/core/repoconfig.go`); `docs/config.md` lists the keys.
- `orca worktree create --help`: without `--agent` it makes the workspace only; a taken `--branch` gets a numeric suffix (read, not tried).
- No skill under `src/core/skills` tells planning to cut a branch; the planning chat of this change did.
- Tests: `src/core/handoff_orca_report_test.go`, `src/core/orca_start_test.go`, `src/core/cli/handoff_test.go`, `src/core/skills/skills_test.go`.
- Docs: `docs/orca.md`, `docs/sync.md`. `changelog.d/README.md`: one fragment per change.
- `orca-parallel-fanout` (active) plans `worktree create` per phase inside `/sdd-apply`; it does not touch the handoff's folder.

## Assumptions

- `worktree create` without `--agent` answers with `worktree.path` and `worktree.branch`, and uses the given `--branch` when it is free. Task 1.1 checks it.

## Non-goals

- Moving planning: `/sdd-propose` stays where the user started it.
- A change built in the planning chat itself (no handoff).
- The Claude desktop app.
- Protecting the other work from a user who switches branches by hand.

## Deferred

- A busy folder for a change without phases that `/sdd-apply` builds in place.

## Tasks

### Phase A busy folder gets its own workspace
{: id="phase-01" status="accepted" file="phases/01-move.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'HandoffOrca|HandoffBusy|WorkspaceMove|Chain'` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S12,S14,S15
- [x] V1.5 `go test ./src/core -run 'Cleanup'` covers S16
- [x] V1.2 `go test ./src/core/cli -run 'Handoff|Workspace'` covers S1,S4,S5
- [x] V1.3 `go test ./src/core/skills -run 'Skills'` covers S13
- [x] V1.4 manual, run by the root chat before validation: in a throwaway repository with a real Orca workspace, move a plan, check both folders and remove the workspace covers S5,S9

## Constitution

- C1 Rule 1 → planned here with `/sdd-propose`.
- C2 Rule 2 → plan, code and archive in one PR from `change-workspace`.
- C3 Rule 3 → every Validate test line has a `-run` filter.
- C4 Rule 4 → edits use the Edit tool.
- C6 Rule 6 → task 1.1 and V1.4 remove the workspaces, branches and folders they make.
- C7 Rule 7 → one go-ahead naming push, PR, the `millerscout` account and the test workspaces.
- C9 Rule 9 → `qrtx change sync-base` runs after the archive commit.

## Review

- R1 S12,D3,Q5 the chain's `current` worktree is the caller's → D7, S12.
- R2 S6 a taken branch gets a suffix, origin included → S6 refuses any, S8 checks the answer.
- R3 S1,S6,S7,A1 a busy, unmovable change had no next step → D8, S14.
- R4 S4,D5 a rewrite dropped the build folder line → S15.
- R5 A4 setup's `bin/` makes cleanup refuse → D9, S16.
- R6 D2,A1 an idle child with uncommitted work read as free → fourth signal in S1.
- R7 S1 a squash-merged branch stayed busy → S1 counts unmerged commits only.
- R8 S8,S9 a partial copy blocked the rerun → task 1.2 copies to a temporary folder and renames; S9 sets `handoff.md` aside.
- R9 S11 chain steps still said this checkout → S11.

## Gaps

- G1 Tasks setup output blocks cleanup in any project with ignored build files → applied: D9 as a list each project sets.
- G2 Deferred a change without phases still builds in a busy folder → deferred: under Deferred.
