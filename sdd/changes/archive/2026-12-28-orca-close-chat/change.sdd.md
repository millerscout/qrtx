```change
name: orca-close-chat
status: complete
packages: []
issues: ["kaneo:v5lnjqgsaorakwsyegl0q1f0"]
```

## Why

Two gaps in how qrtx runs sessions in Orca.

1. Nothing closes a finished session. In Claude Desktop qrtx archives it with `mcp__ccd_session_mgmt__archive_session` (`src/core/handoff.go:329,391,392`); in Orca the steps say "Orca has no way to close or archive a session" and every build and validate chat stays open (`src/core/handoff.go:700,712`, `docs/sync.md:108`, `docs/orca.md:89`).
2. Nothing tells a session that another one finished. Phases that run at the same time and wait on each other (`apply_parallel`, `after:`) have no signal: the phase that finished triggers nothing in the chats that waited for it, and `orca agent wait` only follows a message sent with `agent send` (the plan of orca-parallel-fanout uses it for this in S4).

Orca's supervised workers answer both. A worker started with `orca orchestration worker-start` is a chat, reports with `worker_done`, which Orca delivers to the coordinator chat as mail that wakes it, and `worker-release` closes it with its transcript kept (probed here, see Observed). So the root chat becomes the coordinator: it starts the ready phases as workers, wakes on each report, lets the session merge, test and tick as orca-parallel-fanout already says, then releases the worker and starts the phases that became ready. qrtx keeps the dependency graph and the verification; Orca only carries the messages.

## User request

{: id="user-request"}
Close the chat when we are done: qrtx needs that, Orca seems to lack it, in Claude Desktop it worked. Then: use Orca's orchestration workers, they may help qrtx pretty nicely. Then: with four phases running at once and one phase needing a task from another, the finished phase did not trigger the chats that waited for it; plan the event-driven version properly.

Started from qrtx change `orca-close-chat`.

Tracker: `kaneo:v5lnjqgsaorakwsyegl0q1f0` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/v5lnjqgsaorakwsyegl0q1f0)

## Acceptance

- In Orca, `qrtx change chain` starts the build and validate sessions as workers, and each one closes by default after it reports done and its work is verified, with its history still readable, so no finished chat is left in the IDE.
- With `qrtx change advance`, when a phase is merged and ticked, the next phase starts as a worker in its own worktree. Each phase waits for the one before; starting several at once arrives with `after:` and `apply_parallel` in orca-parallel-fanout (amended at apply, the user's choice).
- A phase is never started because Orca marked a task completed; only qrtx's own check (merged, tested, ticked) unblocks a dependent.
- A worker that dies or stalls does not hang the run: the root is told within the stall limit and the phase is built in the session as today.
- The root chat closes too, as the very last step after its final message, through Orca's internal `agentSession.close` (the only call that closes a chat qrtx did not start as a worker); when that call is missing or refuses, the root stays open and says so in one line. `--keep` leaves it open.
- Closing is the default: a verified worker is released without asking. `--keep` leaves the chats open, for a user who wants to read them live.
- With an Orca that lacks the worker commands, everything behaves as today and says the chat stays open.

## Requirements

- Q1 The chain and the phase runner SHALL start sessions with `orca orchestration worker-start --keep-open` as chats.
- Q2 qrtx SHALL release a worker by default once its work is verified done, never before, and SHALL leave it open only when `--keep` is given.
- Q3 A released worker SHALL stay readable and qrtx SHALL never delete a chat.
- Q4 qrtx SHALL close only the session named by `ORCA_AGENT_SESSION_ID` or a worker it started, SHALL close the root only after the change is done and its final message is sent, and SHALL never close any other session.
- Q11 When the internal close call is missing, refused or changed, the root SHALL stay open with one line saying so, and nothing else SHALL fail.
- Q5 qrtx SHALL start a phase only when every phase it waits for is merged, tested and ticked, never on Orca's task status.
- Q6 When several phases become ready at once, qrtx SHALL start all of them, and two `advance` calls at once SHALL start each phase once.
- Q7 A failed, stalled or silent worker SHALL leave its phase unmerged and its dependents waiting, and the root SHALL be told.
- Q8 The run SHALL survive the root's context filling up or a restart: a replacement root continues from the record without starting a phase twice.
- Q9 When Orca lacks the worker commands or a release is refused, qrtx SHALL fall back to today's behaviour and say in one line that the chat stays open.
- Q10 The printed steps and the docs SHALL stop saying Orca cannot close a session where a release now exists.

## Scenarios

- S1 (Q1) WHEN the chain starts a build session in Orca THEN `orca orchestration worker-start --keep-open --agent claude --worktree current` runs with the build brief and `orca orchestration task-list` shows its task.
- S2 (Q2) WHEN a worker reports `worker_done` and its work is verified (tasks ticked, and for a phase merged) THEN `worker-release` runs without a prompt and the chat leaves `orca agent list`.
- S3 (Q2) WHEN `--keep` is given, or the work is not verified THEN no release runs and one line says the chat stays open and why.
- S4 (Q3) WHEN a worker was released THEN `orca agent read --id <session>` still prints its messages and no chat delete call was made.
- S5 (Q4) WHEN the chain or the phase runner ends THEN it closes no root session itself; only `qrtx orca close-self` run as the root's last step closes the session in `ORCA_AGENT_SESSION_ID`, and it refuses an id that is not a chat listed by `orca agent list`.
- S17 (Q4) WHEN `qrtx orca close-self` runs as the last step THEN it waits a few seconds, sends `agentSession.close` for `ORCA_AGENT_SESSION_ID` over the local socket named in `orca-runtime.json`, the chat leaves `orca agent list` and `orca agent read --id <it>` still prints its messages.
- S18 (Q11) WHEN the runtime file, the socket or the method is missing, or the call answers an error THEN `close-self` prints one line, leaves the chat open and exits as success.
- S6 (Q5) WHEN phases 2 and 3 wait for phase 1 and phase 1's worker reports `worker_done` but its branch is not yet merged and ticked THEN `advance` starts neither, although Orca shows phase 1's task `completed`.
- S7 (Q5,Q6) WHEN phase 1 is merged, tested and ticked THEN `advance` starts every phase that waited only for it, each with `--worktree new-child`, named `<slug>-p<n>` (one phase today; several once a plan can say so).
- S8 (Q6) WHEN two `advance` calls run at once THEN each ready phase has one worker and the second call says so, because the first wrote a `launching` state under the record lock before it called `worker-start`.
- S16 (Q7,Q8) WHEN the root's turn was busy and two reports arrived before the next `advance` THEN that call reads the whole run inbox, handles both reports, and an unread report is never dropped.
- S9 (Q7) WHEN a worker reports `outcome: failed` THEN its phase is not merged, its dependents stay waiting, `advance` names the phase and the root builds it in the session.
- S10 (Q7) WHEN a worker has not reported for the stall limit (the 3 minutes of `chainQuiet` while its agent is idle, D13) THEN the watch command exits non-zero naming the phase and the root is woken by that exit.
- S11 (Q8) WHEN a replacement root runs `advance` after the record exists THEN it joins the Run with `orchestration run-use`, starts nothing already started and starts the phases that are ready.
- S12 (Q9) WHEN `orca orchestration worker-start` is missing or exits non-zero THEN qrtx records a launching phase, checks `orca agent list` for a session it may have started, and only then starts the session as before and says the chat stays open.
- S13 (Q9) WHEN `worker-release` is refused or answers `release_unknown` THEN the chat is left open, one line says so and the command exits as success.
- S14 (Q10) WHEN `qrtx change handoff` prints Orca steps THEN no step says Orca cannot close a session, and the closing step is conditioned on the go-ahead naming archiving.
- S15 (Q5,Q8) WHEN the plan of orca-parallel-fanout is not installed or no phase has `after:` THEN each phase waits for the one before it and `advance` starts one phase at a time.

## Decisions

- D1 Start sessions as workers and close them with `worker-release`. Rejected: Orca's internal `agentSession.close` over its socket, because it is undocumented and can change in any release, while `worker-release` is in the CLI help and closes the chat with its transcript archived.
- D2 qrtx owns the dependency graph (`after:`, merged and ticked state) and creates each Orca task when its phase starts. Rejected: pre-creating every task with `orchestration task-create --deps` and starting on `task-list --ready`, because probed here Orca marks a task `completed` on `worker_done` before qrtx has merged, tested or ticked, so a dependent would start on unverified work; gates (`gate-create`) on every task would fix that but add a second state to keep in step.
- D16 The root closes itself as its last act with `qrtx orca close-self`, which sends Orca's internal `agentSession.close` over the unix socket named in `orca-runtime.json` (one JSON line with the file's token, as the Orca CLI does), after a short delay so the final message is sent first. Rejected: waiting for a supported `orca chat close`, because the user wants no clutter now and the call fell back safely in a probe on a throwaway chat; this reverses the earlier rule that qrtx never closes the root, and Q11 is its fallback. Rejected: using it for workers, because `worker-release` is supported.
- D3 The root chat is the coordinator and Orca wakes it with the worker's `worker_done` mail; `qrtx change advance` is the one deterministic command it runs on each wake. Rejected: a background command blocked on `orchestration check --wait`, because the wake already exists, and whether a background process can use the root's Run is unverified.
- D4 A background `qrtx change advance --watch` is a watchdog only: it exits when a worker stalls or dies, and the harness wakes the root on exit. Rejected: trusting the report alone, because a worker killed or never reporting would hang the run silently.
- D5 The session merges, tests and ticks each finished phase, as orca-parallel-fanout D3 says; `advance` only reads reports, starts, and releases. Rejected: `advance` merging and ticking, because it would copy the merge-abort recipe of the fanout skill into Go and give two places to fix.
- D6 Waits are between phases, never inside one. A task that two phases need becomes its own phase that both wait for. Rejected: waking a worker mid-phase with `orchestration send`, because it needs a half-finished branch merged into another worktree.
- D7 Parallel phases start with `--worktree new-child` named `<slug>-p<n>`, which orca-parallel-fanout S4 names too; the chain keeps `--worktree current`. Rejected: one shared checkout for parallel phases, because two builders then write the same files.
- D8 Workers are always started with `--keep-open` and released only by `worker-release`. Rejected: relying on Orca's auto-release about 2 minutes after `worker_done`, because it can close a chat before the tasks are ticked and before the go-ahead is checked; probed here, a `--keep-open` worker stayed listed after 3 minutes with no `autoReleaseAt`.
- D9 Releasing a verified worker is the default; `--keep` on `qrtx change chain` and `qrtx change advance` leaves the chats open, and is stored in the record. Rejected: closing only when the go-ahead named archiving, because the user asked that a finished chat close, else the IDE fills with chats; the go-ahead of Rule 7 already covers what the session does, and a verified worker holds nothing that is not on disk.
- D10 One Run per change; every command passes `--run`; the record holds the run id and, per phase, a map of task id, dispatch id and launch state (`launching`, `started`, `reported`, `released`). Rejected: relying on the Run bound to the caller, because `run-create` binds the Run to the chat that made it and a replacement root has none.
- D11 The plan of orca-parallel-fanout keeps `after:` and the git backend; this change replaces its Orca backend: its D5, S4, its Non-goal and Deferred item on `run-create`, `dispatch` and the inbox protocol, which now land here because the user asked for the event-driven version. Rejected: folding both into one change, because the `after:` parser serves the git backend too and should land on its own.
- D12 MODIFIES the orca-orchestrator plan: its Q7 and Non-goal on closing sessions (workers the chain or `advance` started may be released by them; the orchestrator closes nothing itself) and its D8 on not using the orchestration protocol. Rejected: leaving the plans contradicting each other.
- D13 The stall limit is `chainQuiet`, 3 minutes, counted while the worker's agent is idle in `orca agent list` and has not reported; a working agent is never stalled. Rejected: a new setting, because the chain already has this rule for the same kind of silence.
- D14 `advance` itself checks that a phase is merged (its branch is an ancestor of the change branch, `git merge-base --is-ancestor`) and ticked; tested follows from ticked, because the session ticks only after the phase's test passes (fanout S5). Rejected: adding `merged` and `tested` fields to `qrtx change status --json`, because the status command would then need git state it does not read today.
- D15 Every `advance` call reads the whole run inbox and rebuilds the state from it, and holds the record lock across the check, the `launching` write and the start. Rejected: acting only on the mail that woke the root, because a report that arrives during a busy turn would be missed.

## Risks

- A worker is a supervised agent that may behave differently from a launched chat (setup hooks, permission prompts) → three probes here each showed one start, one report and one release; S12 keeps the launch path as the fallback.
- Orca's task status runs ahead of qrtx's checks → D2: qrtx never reads it to decide; S6 proves it.
- A worker started in `new-child` is a new worktree that Orca keeps open → D8 and S2 release it, and the fanout plan's S10 removes the worktree and branch.
- `after:` is not parsed until the fanout plan's task 1.1 lands → S15: without it every phase waits for the one before, so the runner degenerates to the linear chain; land that change first.
- A mail footer says "Status never wakes" → the runner relies only on `worker_done`, which probed here woke the root chat twice; nothing depends on a status message.
- `agentSession.close` is internal to Orca 1.4.304 and can change; closing a chat from inside its own running turn is untested → Q11 and S18 leave the chat open; task 1.6 tests it on a throwaway chat first, with a delay so the last message is sent; a test checks the call's name against the installed app bundle only when it is present.
- A released worker takes unsaved work with it → release only after the session merged and ticked the phase and `git status` was checked.

PRs: one for the change
Deploy: land the orca-parallel-fanout change first, at least its tasks 1.1 (`after:` and the ready set) and 1.4 (the "Parallel phases" paragraph that phase 2 edits), then this change; within it, phase 1 before phases 2 and 3, because phase 3 prints the release step that phase 1 creates; old qrtx keeps working with new Orca because workers are optional (S12).
Rollback: revert the commit. A record written with the new fields is read by the old code, which ignores them; workers still open can be released by hand with `orca orchestration worker-release --dispatch <id>`.

## Observed

- `orca --help` (1.4.304) and https://orca.dev/docs/cli/reference: `chat` has only `rename`; `terminal close` is for terminals; `orca bot chats close` is for bot chats. No documented chat close, close hook or auto-close setting.
- `orca orchestration worker-start --help`: "Finished workers close on their own unless started with --keep-open"; `worker-release --help`: "an accepted worker_done already schedules this release about 2 minutes later", "Chat workers follow autoReleaseAt too", idempotent.
- Probe 1, run here: `orca orchestration worker-start --spec … --worktree current --agent claude --task-title close-probe --json` → `mode: structured`, `runId run_03eb38502397`. The `worker_done` arrived in this chat as agent mail; `orca orchestration task-list` showed the task `completed` with no step by the coordinator. `orca orchestration worker-release --dispatch ctx_2323def89960 --json` → `{"state":"released","processAction":"closed_agent_terminal","archive":"transcript [captured]"}`; afterwards the id was gone from `orca agent list` and `orca agent read --id d5deef8c-…` still returned its messages.
- Probe 2, run here: `orca orchestration run-create --objective deps-probe`, task A, task B with `--deps '["<A>"]'`: `task-list --ready` listed only A; after `task-update --id <A> --status completed` it listed B as `ready`. Nothing started B. So `--deps` computes readiness only.
- Probe 3, run here: the same `worker-start` with `--keep-open --run run_d4fcfd30ea4c` → `"keptOpen":true`; its `worker_done` woke this chat; after 3 minutes `worker-show` gave `terminalState: retained` with no `autoReleaseAt` and `orca agent list` still showed it; `worker-release` then closed it.
- The chain starts its sessions with `orca agent launch` (`src/core/handoff_chain.go:237-259`, `orcaLaunchArgs` in `src/core/orca_start.go:346`), names them with `chat rename`, and polls `orca agent list --worktree` every 15 s (`chainPoll`, `src/core/handoff_chain.go:17,147`).
- The printed steps that say Orca cannot close are `src/core/handoff.go:692,700,712`; the docs lines are `docs/sync.md:108` and `docs/orca.md:89`.
- The plan of orca-parallel-fanout (not yet committed) names the session as the one that merges, tests and ticks (S5, D3), keeps a conflicting phase in the session (S6, S7), and removes merged worktrees (S10); its S4 and D5 use `orca agent wait`.
- Not found: the earlier four-phase run in which the finished phase triggered nothing. A search with `orca search` and of the archived changes with four phase files named no run that used parallel Orca chats. Assumed: it was a run where the session started the chats by hand.
- Not verified: whether `worker-start --worktree new-child --base-branch <ref>` branches from the change branch with the plan files present; task 2.1 checks it.

## Assumptions

- The four-phase failure was phases started as separate chats with no reporting channel; this change gives them one. If it was something else, say so before the build starts.
- Orca versions that lack `worker-start` or `worker-release` are handled by the fallback, not by a version check.
- The user wants finished chats closed by default (said in this conversation); the Desktop steps' condition on the go-ahead naming archiving is dropped for Orca workers.
- The brief a worker receives is the prompt the chain sends today, plus the phase file path for a phase worker.

## Non-goals

- Closing any session other than the root named by `ORCA_AGENT_SESSION_ID` and the workers qrtx started.
- Deleting chats, and workspace cleanup rules.
- Waking a worker in the middle of its phase (D6): a task two phases need is split into its own phase.
- The multi-change coordinator (orca-orchestrator) and the `after:` parser and git backend (orca-parallel-fanout).

## Deferred

- The four-phase parallel check (2 and 3 wait for 1, 4 for both) and several starts at once: with orca-parallel-fanout, which replaces `advanceWaits`.
- An upstream request to Orca for a supported `orca chat close`, so `close-self` can drop the internal call: file it with Orca, no qrtx slug.
- Small Orca wins from the research: `--workspace-status` on `worktree set`, `--precheck` on automation recipes, passing the build's last reply to validate. Put them in the backlog with `qrtx tracker from-deferred --change orca-close-chat`.

## Tasks

### Phase Workers and release in the chain
{: id="phase-01" status="accepted" file="phases/01-workers-release.md"}

### Phase Event-driven phases
{: id="phase-02" status="accepted" file="phases/02-event-driven-phases.md"}

### Phase Printed steps and docs
{: id="phase-03" status="accepted" file="phases/03-text-docs.md"}

## Validate

- [ ] V1.1 `go test ./src/core -run 'TestChain|TestHandoffOrca|TestOrcaFlags'` (targeted; the full suite runs in CI), covers S1,S2,S3,S4,S5,S12,S13,S14,S17,S18
- [ ] V1.2 `go test ./src/core -run 'TestAdvance'` covers S6,S7,S8,S9,S10,S11,S15,S16
- [x] V1.3 manual, run on 2026-12-28 (amended from the four-phase parallel run, which needs orca-parallel-fanout): a scratch change with two phases run with `change advance`; phase 2 did not start on phase 1's report alone, started after phase 1 was merged, ticked and released, and no phase chat was left, covers S2,S5,S6
{: nodiff}

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this change is planned here and passes `finish-propose` before code.
- C2 Rule 2 (plan, code and archive in one PR) → one PR for the change (`PRs:` line).
- C3 Rule 3 (Validate lines are targeted) → V1.1 and V1.2 name test patterns, V1.3 is one manual run.
- C4 Rule 4 (Edit tool, no chained edit and test) → every task's `verify:` is its own command.
- C5 Rule 5 (long test runs go in the background) → V1.1 and V1.2 are targeted; no full suite locally.
- C6 Rule 7 (one go-ahead) → starting and closing workers need no further prompt (Q2, D9); the one go-ahead covers the session's work, and `--keep` is the user's opt-out.

## Review

- R1 Q5,S6,D5 the status JSON has no merged or tested field, so `advance` could not tell a ticked phase from a merged one → D14: `advance` checks merge ancestry itself and tested follows from ticked.
- R2 Q6,S8,D10 the chain record holds one phase's state → D10 and task 1.2: a per-phase map of task, dispatch and launch state.
- R3 Q6,S8 two wakes could both start a phase → D15 and task 2.1: the record lock is held across the check, the `launching` write and the start.
- R4 Q7,S16 a report during a busy turn could be missed → D15, S16 and task 2.2: every call reads the whole inbox.
- R5 D11,D12 the fanout Non-goal and Deferred item and the orchestrator D8 reject the protocol this change adds → D11 and D12 extended, task 3.3 rewords them; the user asked for the event-driven version, so it lands here.
- R6 Q7,S10 the stall limit had no value → D13: `chainQuiet`, 3 minutes while idle.
- R7 DP phase order, fanout tasks 1.1 and 1.4 → Deploy line now names them and orders phase 1 before 3.
- R8 chainDecide stops on a busy kept-open worker → task 1.3 ignores finished workers the chain started; minor sync.md line fixed to 110.

## Gaps

- G1 Acceptance the user wants no clutter, yet the root chat stayed open → applied: the user chose the internal call; D16, Q11, S17, S18 and task 1.6 close the root with a fallback.
- G2 Tasks `--archive` became `--keep` → applied: tasks 1.2, 1.4, 2.1, 2.4 and 3.2 use `--keep`.
- G3 Validate S16 had no test line → applied: V1.2 covers S16.
- G4 Oversights the fanout plan's tasks 1.1 and 1.4 must land first → applied: the Deploy line says so.
- G5 Opportunities small Orca wins from the research → deferred: Deferred names them for the backlog.
