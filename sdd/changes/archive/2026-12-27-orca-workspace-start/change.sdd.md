```change
name: orca-workspace-start
status: complete
packages: []
issues: ["kaneo:tjn8058omnkf6nqtn1vlnoiu"]
```

## Why

Starting work in Orca takes several manual steps: open the app, register the repository, pick or make a workspace, start an agent, type a prompt. One command the user runs does them, so a fresh session per change costs one line.

## User request

{: id="user-request"}
"so qrtx may start the orca on its own and create the workspace and configure other things?" Answered with a proposal for a user-run `qrtx workspace start <slug>`; the user said "Plan it", and answered "Yes, create it" to: for a change with no plan yet, create a workspace and start planning there. The goal behind it: "control over sessions so after a while we consolidate archive and open a new session so we improve token usage".

Tracker: `kaneo:tjn8058omnkf6nqtn1vlnoiu`

## Acceptance

- A1 For a change that a checkout of this repository already holds, one command opens Orca and starts a Claude agent in that checkout with a prompt that continues the change. No workspace is made and `orca.yaml` setup does not run.
- A2 For a change that no checkout holds, the same command makes an Orca workspace on a branch named after the change, runs `orca.yaml` setup, and starts an agent that plans it (or continues it, when the default branch already holds the plan).
- A3 The repository is registered in Orca on first use, without a manual step in the app.
- A4 The command refuses when it can see another writer (a claim of another live session, or an Orca agent at work), and it never repeats a launch on its own.
- A5 qrtx still starts no session from a hook, from `change handoff` or from any other command.

## Requirements

- Q1 `workspace start` SHALL pick the checkout that holds the change before it makes a new one.
- Q2 A new workspace SHALL be on a branch named exactly `<slug>`, cut from the default branch, with setup run.
- Q3 The prompt SHALL match the state of the change.
- Q4 The command SHALL bring Orca and the repository to a usable state itself.
- Q5 The command SHALL refuse when another writer is at work on the change.
- Q6 A failure SHALL report what was done and SHALL NOT be retried by the command.
- Q7 `--dry-run` SHALL change nothing.
- Q8 No other qrtx path SHALL start a session.

## Scenarios

- S1 (Q1) WHEN a linked worktree is on branch `demo` THEN `qrtx workspace start demo` run from the main checkout launches the agent with that worktree as `--worktree path:` and calls no `worktree create`.
- S2 (Q1) WHEN no checkout is on branch `demo` and exactly one has uncommitted files under `sdd/changes/demo/` THEN the agent is launched in that checkout; when two have them, or a checkout is on branch `demo` without the plan while another has it uncommitted, the command exits non-zero, names both and starts nothing.
- S3 (Q1) WHEN no checkout is on branch `demo`, none has uncommitted files for it, the default branch does not hold it and exactly one checkout does THEN the agent is launched in that checkout; with two or more such checkouts the command exits non-zero and names them.
- S4 (Q2) WHEN nothing holds `demo` and no local or origin branch `demo` exists THEN the command calls `worktree create` with `--branch demo`, `--base-branch` of the default branch, `--setup run` and the main checkout as `--repo`, and prints the new checkout path and branch, also when the default branch already holds the plan; when Orca answers with another branch name the command exits non-zero, says the agent is already running there, and prints the `git branch -m` line that renames it.
- S5 (Q2) WHEN S1 to S3 choose no checkout and a local or origin branch `demo` exists with no checkout THEN the command exits non-zero, prints the `git worktree add` line that would give it one, and creates nothing.
- S6 (Q2) WHEN `demo` is archived in this checkout, on the default branch, in a checkout on branch `demo` or in the chosen checkout THEN the command exits non-zero and says so.
- S7 (Q3) WHEN no plan of `demo` exists THEN the prompt asks for `/sdd-propose demo`, ends with the `--request` text when one is given, and no `--model` is passed.
- S8 (Q3) WHEN the plan's status is `planning` THEN the prompt names `change.sdd.md`, `handoff.md` when it exists, `/sdd-apply` for an accepted plan and `/sdd-propose` otherwise, and no `--model` is passed; when the status is `applying` the same prompt goes with `--model` from `handoff_model`; when it is `complete` the prompt is `HandoffPromptFor(demo, validate)` with that model, or, with no `handoff.md`, the same request without the sentence that reads it.
- S9 (Q4) WHEN Orca is closed THEN the command runs `orca open` and waits until `status --json` reports the runtime `ready`; after 60 seconds without it the command exits non-zero and starts nothing.
- S10 (Q4) WHEN the main checkout is not registered THEN the command adds it with `repo add --kind git`; when it is registered, also through a symlinked path, no `repo add` runs.
- S11 (Q4) WHEN no Orca CLI is found THEN the command exits non-zero, says where it looked and prints the prompt, and writes nothing.
- S12 (Q5) WHEN another live session claims a task or a linked issue of `demo` THEN the command exits non-zero naming the session and calls neither `agent launch` nor `worktree create`; the caller's own claims do not block it.
- S13 (Q5) WHEN Orca lists an agent as `working`, `blocked` or `waiting` in the target checkout or in another checkout that has `demo` uncommitted or is on branch `demo` THEN the command exits non-zero and starts nothing; an agent listed `done` does not block.
- S14 (Q6) WHEN `agent launch` or `worktree create` answers `ok: false`, exits non-zero or times out THEN the command calls it once, prints Orca's error as given (with its retry id when there is one), says to check `orca agent list` before running it again, and exits non-zero.
- S15 (Q7) WHEN `--dry-run` is given THEN the command prints the chosen checkout or the workspace it would make, the prompt and the Orca commands, and the fake CLI records no call.
- S16 (Q8) WHEN `qrtx change handoff` runs or a prompt hook fires THEN no Orca command runs, as before.
- S17 (Q4) WHEN the slug is missing or invalid, or the project root is not the repository root, THEN the command exits non-zero, says why and runs no Orca command.

## Decisions

- D1 A new subcommand `qrtx workspace start <slug> [--request <text>] [--dry-run]`, run by the user. Rejected: a `--launch` flag on `change handoff` because handoff is run by agents and hooks name it, so agents would start sessions.
- D2 Session-rotation D4 ("qrtx advises and prints; it never starts a session") is narrowed to hooks and `change handoff`: only this explicit command launches. This takes up its deferred `rotation-auto-launch` for the user-run case only. Rejected: launching from the rotation hook because a session would start without the user asking.
- D3 Orca-project-setup D6 ("`import-orca` and nothing else" under `workspace`) is narrowed to allow `start`. Rejected: `qrtx orca start` because a `workspace` command now exists.
- D4 Checkout choice, in order: on branch `<slug>` (refused when it lacks the plan and another checkout has it uncommitted); else the one with uncommitted plan files; else, when the default branch lacks the plan, the only one that holds it; else a new workspace. Rejected: always a new workspace because an uncommitted plan would be missing from it (Rule 2). Rejected: any checkout that holds the plan because every checkout holds a committed one.
- D5 The repository is registered by its main checkout, the first entry of `git worktree list`. Rejected: the current worktree because `repo show` does not resolve a linked worktree to its project.
- D6 qrtx runs the Orca CLI with an argument list, `--json`, and reads the answer. Rejected: running the shell line `handoffLaunch` prints because quoting and errors are lost.
- D7 No `--model` while planning; `handoff_model` when building or validating. Rejected: one model for all because planning sessions use the user's own choice.
- D8 The command passes no permission or surface flag; Orca's Agents settings apply. Rejected: overriding them because the CLI has no permission flag.
- D9 `--setup run` runs the repository's `orca.yaml` from the base branch with no approval step (seen with 1.4.304). The command prints that setup will run. Rejected: `--setup inherit` because A2 promises setup.
- D10 A project the command itself adds to Orca also gets `repo set --external-worktree-visibility show`, so the checkout appears in Orca's sidebar; a project the user added is not changed. Rejected: leaving it `hide` because the agent the command starts would be hard to find.

## Risks

- Two runs close together can start two agents, because a new terminal agent is not listed until it reports → the command prints what it started; documented; no lock.
- Orca may start Claude with `--dangerously-skip-permissions` by default (from Orca's documentation, not verified) → `docs/orca.md` says to check Settings → Agents before using the command.
- An Orca update changes JSON fields → an answer qrtx cannot read is treated as a failure, never as success.
- An agent can run the command from its shell → the docs say it is for the user; it is not added to the commands `qrtx install` allows without a prompt.
- A writer with no claim that Orca does not list (a planning session in a terminal or the desktop app) is not seen → the command names the other live qrtx sessions in the target checkout as a warning; A4 promises only what can be seen.
- PRs: one for the change.

Deploy: n/a (one binary; nothing qrtx stores changes; older binaries answer `unknown workspace subcommand`).

Rollback: n/a (qrtx persists nothing; a workspace or project the command made in Orca is removed there).

## Observed

- `src/core/handoff.go` `handoffLaunch` finds the Orca CLI (`orca`, `orca-ide` on Linux, else `OrcaBundleCLI`) and only prints a launch line. `HandoffPromptFor` and `RepoConfig.HandoffModelID` give the validate prompt and the model. `gitOutput`, `gitBranch`, `listWorktrees` (`src/core/sync_watch.go`) and `defaultBranchRef` (`src/core/diffcheck.go`) exist.
- `src/core/cli/workspace.go` `runWorkspace` knows only `import-orca`.
- `docs/orca.md` says Orca asks you to approve a script before it first runs; `README.md` lists the `workspace` commands.
- Change statuses are `planning`, `applying`, `complete` (`src/core/change.go`).
- `sessionClaims` and `SessionChange` in `src/core/handoff.go` read claims and session leases from the sync state.
- A plan stays uncommitted until its code is ready (constitution Rule 2). `orca.yaml` setup runs only when a workspace is created.
- Orca 1.4.304, probe on a throwaway repository: after `orca repo add` the project's external worktree visibility is `hide`, and `orca worktree show` and `orca terminal create` still work on `--worktree path:<git worktree made outside Orca>`. `orca agent launch` there was not run.
- `orca repo show --repo path:<linked worktree>` answers `repo_not_found`.
- `orca worktree create` without `--branch` names the branch `<user>/<name>`. Its `--setup run` ran setup with no approval step.
- `orca open` can return before the runtime is ready (`graph_not_ready`); `orca status --json` has `result.runtime.state`.
- `orca agent list --json` gives `worktreeId` (`<repo id>::<path>`, with a `::workspace:` suffix for folder workspaces) and `state` (`working`, `blocked`, `waiting`, `done`).

## Assumptions

- `agent launch --worktree path:` works on a hidden external worktree as `terminal create` does (checked by V2.2).
- The project root is the repository root; a qrtx project in a subfolder is refused.
- macOS and Linux; on Windows the CLI is used only when it is on `PATH`.

## Non-goals

- No detection of a writer that holds no claim and that Orca does not list; the command only warns about other live sessions.
- No cleanup or removal of workspaces, no multi-repo task folders, no `--force`, no other agent than Claude, no change to hooks or `change handoff` output.

## Deferred

- `orca-workspace-cleanup`: remove a change's workspace with `orca worktree rm --run-hooks` when it lands.
- `orca-multi-repo-start`: task folders with several repositories.
- `orca-task-root-hooks`: hooks at an Orca task root.
- `orca-qrtx-panel`: a panel in Orca for changes and tasks.

## Tasks

### Phase Start where the change is
{: id="phase-01" status="accepted" file="phases/01-start-here.md"}

### Phase Create the workspace
{: id="phase-02" status="accepted" file="phases/02-create-workspace.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestOrcaStart' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S12,S13,S14,S15
- [x] V1.2 `go test ./src/core/cli -run 'TestWorkspaceStart' -count=1` covers S15,S16,S17
- [x] V1.3 `scripts/changelog-collect.sh --check`
- [x] V2.1 `go test ./src/core -run 'TestOrcaDocs|TestHandoff' -count=1` covers S16
- [x] V2.2 manual, before the PR, with the built binary and the real Orca app: `workspace start` on a linked worktree starts a Claude agent there, and `workspace start v-probe` makes a workspace on branch `v-probe` with `bin/qrtx` built and an agent started; then both are removed covers S1,S4

## Constitution

- C1 Rule 1 → this plan.
- C2 Rule 2 → plan, code and archive go in one PR; nothing is pushed before.
- C3 Rule 3 → V1.1, V1.2 and V2.1 name tests by `-run`.
- C4 Rule 4 → edits with the Edit tool; tests, commits and pushes run alone.
- C6 Rule 6 → tests use temporary folders; V2.2 removes what it made.
- C7 Rule 7 → one go-ahead covering push, PR, account and sessions.

## Review

- R1 A4 Q5 S12 S13 a writer with no claim and no listed agent starts a second writer → A4 narrowed to what can be seen, S13 widened to the other checkouts of the change, a warning and a Non-goal for the rest.
- R2 D4 S1 S2 the branch checkout could win while another holds the uncommitted plan → S2 and D4 refuse and name both.
- R3 Q2 S4 another branch name left a workspace a rerun would not find → S4 exits non-zero with the rename line.
- R4 S6 a change archived on its own branch would be planned again → S6 checks the `demo` checkouts and the chosen one.
- R5 S3 S5 both could apply → S5 applies only when S1 to S3 choose none.
- R6 D9 `docs/orca.md` says Orca asks before a script runs → not a conflict because setup ran from the CLI without asking and task 2.2 corrects the sentence.
- R7 S8 the validate prompt names a `handoff.md` that may not exist → S8 drops that sentence then.
- R8 `src/core/cli/evidence.go` → not a conflict because evidence files are real uncommitted state of the change.
- R9 `src/core/cli/rotate.go` → not a conflict because it starts no session.
- R10 `src/core/cli/cli.go` → not a conflict because a plan `change new` makes is an uncommitted file that D4 finds.
- R11 `src/core/cli/tracker.go` → not a conflict because `tracker start` makes the plan in the current checkout and launches nothing.
- R12 `src/core/doc.go` → not a conflict because it only documents the layout.
- R13 `scripts/rotationbench/main.go` → not a conflict because it only reads transcripts.
- R14 `scripts/telemetrybench/smoke.go` → not a conflict because it works in its own temporary project.

## Gaps

- G1 Scenarios nothing covered a missing or invalid slug or a project in a subfolder → applied: S17, cited in task 1.4.
- G2 Decisions a newly added project hides worktrees made outside Orca, so the launched agent may not show → applied: D10, checked by V2.2.
- G3 Scenarios a committed plan with no holder on the slug branch was only implied → applied: S4 says it, task 2.1 reads the status from the default branch.
- G4 Deferred the Orca archive hook does not run for workspaces removed by `change cleanup` → deferred: `orca-workspace-cleanup`.
