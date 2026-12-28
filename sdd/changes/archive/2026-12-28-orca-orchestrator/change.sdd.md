```change
name: orca-orchestrator
status: complete
packages: []
issues: ["kaneo:e9va05gfh8gcv90slcpq9btb"]
```

## Why

In Orca the user starts every qrtx session by hand: `qrtx workspace start <slug>` for one change, `qrtx change chain` to go from build to validate for that one change, `qrtx change cleanup` after the merge. Nothing looks across changes: which are ready, which are waiting on a session, how many agents are already spending tokens, what the user said about how much to launch. The user wants qrtx to be the orchestrator of the sessions in Orca, with a tighter fit.

The chosen shape is a coordinator agent, `qrtx-orchestrator`, which the user starts in Orca. It reads the sync daemon's events (the daemon already watches ticks, claims and merged cards), schedules whole-change sessions through qrtx commands that hold the rules (cap, no duplicates, level), and tells the user at each decision point. Alternatives (a smarter CLI only, a new daemon) are in Decisions.

## User request

{: id="user-request"}
Can qrtx become an agent that is properly the orchestrator of sessions on Orca, with a better and seamless integration?

The code it touches: `src/core/skills/agent.go` and `src/core/skills/agents/` (a second bundled agent), `src/core/handoff_chain.go` and `src/core/orca_start.go` (the launch it reuses), `src/core/sync.go` (the daemon's events), `src/core/config_options.go` (the key) and `docs/orca.md`.

The user chose: shape = coordinator agent, "but we do have a daemon already" (the existing `qrtx sync serve`, so the agent builds on it and does not add another); autonomy = ask before each launch by default, "but may change mid flight" (the level can be changed while the run goes on, without restarting it).

Tracker: `kaneo:e9va05gfh8gcv90slcpq9btb` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/e9va05gfh8gcv90slcpq9btb)

## Acceptance

- With `orchestrator: on`, `qrtx orchestrate start` (run by the user) opens a `qrtx-orchestrator` chat in Orca on the main checkout. With the key off or unset, `qrtx orchestrate` refuses and says which key to set.
- Asked "what is going on?", the orchestrator shows one view from `qrtx orchestrate status`: each active change with its phase and task counts, the session that holds it, the Orca agents in the project, the level and the launches left.
- In `ask` level, every session it wants to start is put to the user first; nothing starts on a no. The user can say "auto, up to 3" or "stop" at any time and the next launch obeys it, with no restart.
- It never starts a second session on a change that already has one, and never starts more than the cap in `auto` level.
- It reacts to the daemon's events (a phase done, a card merged) and does not poll Orca in a loop; Orca is read only to start a session, to check for a duplicate and when `qrtx orchestrate status` runs.
- `docs/orca.md` and `docs/config.md` describe it and say what was checked on the installed Orca and what is assumed.

## Requirements

- Q1 `qrtx orchestrate` SHALL work only when `orchestrator` is `on`, and the default SHALL be `off`.
- Q2 The orchestrator SHALL start a session only through `qrtx orchestrate launch`, which alone checks the level, the cap and duplicates.
- Q3 In `ask` level `launch` SHALL start nothing unless the caller says the user approved that launch.
- Q4 The user SHALL be able to change level (`ask`, `auto` with a cap, `stop`) while the orchestrator runs, and the next `launch` SHALL read it.
- Q5 `launch` SHALL refuse a change that already has a launch record, a live claim by a session other than the caller (named by `ORCA_AGENT_SESSION_ID`, else `QRTX_SESSION`), or an Orca agent listed in its checkout; two `launch` calls at once SHALL start one session.
- Q6 `qrtx orchestrate wait` SHALL return on a daemon event for a change the run covers, or on timeout, without calling Orca.
- Q7 The orchestrator SHALL not tick tasks, close or archive sessions, or start sessions that `launch` did not record; the session that holds the claims alone ticks.
- Q8 The run state SHALL survive the orchestrator's own context filling up: a new orchestrator session reads the same run and continues without repeating a launch.
- Q9 `qrtx orchestrate status` SHALL show the launches made, their state and the reason for any refusal, so the operator can see why nothing started.

## Scenarios

- S1 (Q1) WHEN `orchestrator` is unset or `off` and any `qrtx orchestrate` subcommand runs THEN it exits non-zero with a line naming `qrtx config set orchestrator on` and starts nothing.
- S2 (Q2) WHEN the orchestrator needs a session on change `x` THEN the only Orca writes it makes are the `orca agent launch` that `qrtx orchestrate launch x` runs and the `chat rename` that names that session, and `status` lists it.
- S3 (Q3) WHEN the level is `ask` and `launch x` runs without `--approved` THEN exit code 3, a line `needs approval: x build`, and no Orca call; with `--approved` it starts the session.
- S4 (Q4) WHEN the user runs `qrtx orchestrate level auto --cap 2` while the run is open THEN the next `launch` starts without `--approved` until two launches are made since that `level` call (it resets the count; a started or `unknown` launch counts, a refused one and a `--forget` do not give a slot back, D11), and the third refuses with `cap reached (2)`; `level stop` makes every `launch` refuse with `stopped`.
- S5 (Q5) WHEN two `launch x` calls run at once THEN one starts the session and the other exits non-zero saying a launch of `x` is recorded; `orca agent list` shows one new agent.
- S6 (Q5) WHEN another live session holds a claim of change `x`, or Orca lists an agent working in `x`'s checkout, THEN `launch x` refuses and names the holder.
- S7 (Q5) WHEN Orca answers a launch with an error after the record was made THEN the record is kept as `unknown`, a later `launch x` refuses and says to check `orca agent list`, and `launch x --forget` removes the record only after the caller says it checked.
- S8 (Q6) WHEN a phase of change `x` is ticked in a worktree THEN `wait` prints that event as one JSON line and exits 0 within the daemon's tick, with no `orca` process started; with no event, it exits 0 with `timeout` after `--timeout`.
- S9 (Q6) WHEN the daemon is not running THEN `wait` starts it (as `heartbeat` does) and still returns on an event; with `QRTX_NO_DAEMON=1` it says it cannot wait and exits non-zero.
- S10 (Q7) WHEN the orchestrator's agent file is read THEN it forbids ticking, archiving, `orca worktree rm` and any `orca agent launch` it did not get from `launch`, and `qrtx install` does not allow `launch` without a prompt.
- S11 (Q8) WHEN the orchestrator session ends and the user starts `qrtx orchestrate start` again THEN the new session reads the same run (level, cap used, launch records) and a change launched before is not launched again.
- S12 (Q9) WHEN a launch is refused THEN `qrtx orchestrate status --json` lists it with `reason` (`stopped`, `cap`, `duplicate`, `unknown`, `claimed`, `busy`, `needs-approval`, `no-orca`, `not-startable` for a change no launch can be made for, such as one no checkout holds).
- S13 (Q1) WHEN `qrtx orchestrate start` runs outside an Orca-ready setup (no Orca CLI, Orca not ready) THEN it prints the `claude` line to start the agent by hand and exits non-zero, and `launch` refuses with `no Orca CLI`.
- S15 (Q6) WHEN `wait` runs for longer than the lease with no event THEN the caller's lease is renewed each tick, the daemon is still running afterwards and a `--timeout` above 30 minutes is refused.
- S14 (Q2) WHEN a launch is made THEN the `orca agent launch` flags it passes (`--agent`, `--model`, `--effort`, `--surface`) are the same builder `qrtx change chain` uses, so `TestOrcaCLIContract` of `orca-cli-contract-test` covers them.

## Decisions

- D1 A coordinator agent `qrtx-orchestrator`, written by `qrtx install` like `qrtx-builder`, and started by the user with `qrtx orchestrate start`. `claude --agent qrtx-orchestrator` (present in the installed Claude CLI, read from `claude --help`) runs a session as that agent, but `orca agent launch` has no flag that passes it, so `start` launches a plain Claude chat whose prompt says to read `~/.claude/agents/qrtx-orchestrator.md` and follow it; the agent's tool list then does not bind, so Q7 rests on the file's rules and on `launch` being the only door. The printed hand-start line uses `--agent`. Rejected: waiting for an Orca flag, because the prompt route works today. Rejected: a smarter CLI only, because it cannot read a worker's report or answer the user in words; and a new background process that launches by itself, because the sync daemon already exists and an unattended launcher breaks the rule that a launch is the user's act.
- D2 The sync daemon is the event source. `qrtx orchestrate wait` reads its `events.jsonl` through the same reader as `sync watch`; `launch` appends one `orchestrate` event so the launches show in every session's inbox. Rejected: polling `orca agent list` in a loop, because it costs a call each time and `chain` already shows how weak it is (a launch returns no id, `agent wait` follows only a send).
- D3 One session per change per role, started by `launch`, which wraps what `qrtx change chain` and `workspace start` already do (same launch flags, same record style: created exclusively, kept as `unknown` when the answer is unread). Rejected: a second launcher, because two code paths would drift on the flags the contract test checks.
- D4 Level is a file in the state folder (`orchestrate-run.json`: level, cap, launches used), changed by `qrtx orchestrate level`, read by `launch` at every call. The user runs it in any terminal or tells the orchestrator to. Rejected: level as an argument of the agent's prompt, because a running agent cannot be changed that way.
- D5 `--approved` is a claim by the caller that the user said yes in this conversation; qrtx cannot prove it. It enforces level, cap, stop and duplicates, which it can prove, and the agent file says that approving by itself is a breach. Rejected: a token the user must type in a terminal, because it kills the "seamless" the request asks for; to be revisited if the agent is seen to approve itself.
- D6 Starting the orchestrator is the user's consent to its launches, up to the cap in `auto`; `start` is user-run, never run from a hook or another command, and not allowed without a prompt, as `workspace start` is. Rejected: letting a hook start it, because it spends usage on nobody's request.
- D7 The unit is a whole change (build session, validate session) and the orchestrator may run several changes at once up to the cap. Phase-level parallelism inside one change stays with `orca-parallel-fanout`; this change does not read `after:` and does not start `<slug>-p<n>` worktrees. Rejected: taking over fanout, because its plan is accepted and the two would collide on the same worktrees.
- D8 Orca's `orchestration` protocol (run, task, dispatch, inbox) is not used in this change; the user's replies and the daemon events are enough for whole-change scheduling. It stays for the card `orca-orchestration-backend`, where builders report blockers. Rejected: using runs and gates now, because their flags were read only from the top-level help (per-command help works for `run-create` only on the installed 1.4.304) and nothing here needs a second message channel.
- D9 The orchestrator opens in the project's main checkout, which is a qrtx project. Rejected: opening at an Orca task root, because it holds none of `.sdd.yaml`, `go.mod` or `.git`, so its hooks are silent; that is the change `orca-task-root-hooks`.
- D11 In `auto` level a launch counts when it was started or left `unknown` (it may have started); a refused launch does not count, and `--forget` gives no slot back. `level auto --cap N` resets the count, so raising the cap mid flight is one command. Rejected: counting refusals, because a duplicate or a missing approval would use up a slot while nothing started.
- D10 The agent file is installed whether or not the key is on; the key gates the commands. Rejected: installing it only when on, because `qrtx install` would then change with a setting and an old copy would go stale.

## Risks

- The agent approves its own launch in `ask` level (D5) → the agent file forbids it, `status` shows every launch with its approval flag, and the cap still holds in `auto`; no technical block on `ask` is promised.
- Cost: an agent that reads events and talks costs tokens all the time it runs → off by default, it sleeps in `wait` and reads `status` only after an event, and the level `stop` ends all launching; the cost is not measured (Deferred).
- Two orchestrators in one project launch the same change → the exclusive record in Q5 refuses the second; `status` shows both runs.
- The daemon misses an Orca-only change of state (a session blocked, waiting) because it watches files, not Orca → `status` reads `orca agent list` on demand, and `chain` (already running per change) stops on blocked or waiting; the orchestrator relays that stop.
- A multi-repo project (Orca task folder) is not covered → Non-goals.
- `wait` is one long call, so no hook renews the orchestrator's lease; past `sync.lease` (1h) the daemon could exit → `wait` renews the caller's lease each tick and caps `--timeout` at 30 minutes (S15).

Deploy: ship the `orchestrator` key and the run file first, then `launch`, `wait` and `status`, then the agent file, `start` and the docs; the key is off, so no old behaviour changes, and an old qrtx ignores the run file and the `orchestrate` event kind. `qrtx update` refreshes the installed agent.

Rollback: set `orchestrator: off` (every `orchestrate` command then refuses), or revert the commit. Launch records and `orchestrate-run.json` stay in the state folder and are not read by anything else; delete them by hand. Sessions already started keep running; Orca closes none of them.

PRs: one for the change

## Observed

- `src/core/skills/agent.go:14` `AgentName = "qrtx-builder"` and `src/core/skills/agents/qrtx-builder.md` are the one bundled agent; `qrtx install` writes it to `~/.claude/agents/`. A second agent needs a second name, file and state check there.
- `docs/sync.md` "The daemon": the daemon expires leases, sends the outbox, watches `sdd/changes/*` checkboxes and polls trackers; `src/core/sync.go:49` `SyncEvent` has `Kind`, `Change`, `Task`, `Worktree` and `Detail`, in `events.jsonl`. It does not watch Orca.
- `docs/sync.md` "The chain in Orca": `qrtx change chain` starts and names a build session, polls `orca agent list --worktree` every 15 s, and starts validate; it keeps `chain-<slug>.json` in the state folder, created exclusively; it closes no session.
- `docs/orca.md` "Start a change": `workspace start` is run by the user only, never from a hook or another command, is not allowed without a prompt, refuses when another live session claims the change or Orca lists an agent working there, and passes `--surface chat`.
- `src/core/orca_cli.go:22` `findOrcaCLI`, `:43` `runOrca`; `src/core/orca_start.go:38` is the start and `orcaBusyAgent` the agent-list read.
- `src/core/config_options.go:204` `handoff_chain` and `:238` `apply_builder` are the enum options with a default of `off`; a new key follows them.
- Orca 1.4.304 (`orca --help`, run here): `Orchestration:` lists `run-create`, `run-use`, `send`, `check`, `ask`, `reply`, `inbox`, `task-create`, `dispatch`, `worker-start`, `gate-create`, `gate-resolve`; `coordinator-start` and `coordinator-stop` are marked "Retired: load the current orchestration skill". `orca orchestration run-create --help` prints its usage; the other commands' help was not read.
- `sdd/changes/orca-parallel-fanout/change.sdd.md` D5 rejects `orchestration run-create/dispatch` for phases and defers it; the backlog card `orca-orchestration-backend` owns that.
- `sdd/changes/orca-cli-contract-test/change.sdd.md` Q4: the flags it checks come from the argument builders qrtx runs, so a new launch path that reuses a builder is covered without editing the test.

## Assumptions

- A chat started by `orca agent launch --prompt` that is told to read and follow the agent file behaves as the agent; unverified until task 3.3's manual check runs it once on the installed Orca.
- `orca agent launch --prompt` can carry the orchestrator's first prompt, as it does for `workspace start`.
- A user who runs `qrtx orchestrate start` accepts the cost of the agent itself and of each launch it is allowed (D6).
- The orchestrator reports to the user in its own chat; it needs no Orca message channel (D8).

## Non-goals

- Phase-level parallel builds (`orca-parallel-fanout`), and Orca `orchestration` runs, tasks, dispatch and gates (`orca-orchestration-backend`).
- Orca task folders and multi-repo projects (`orca-task-root-hooks`).
- Closing, archiving or removing sessions and workspaces: Orca cannot close a session, and `change cleanup` stays user-run.
- Choosing which changes to plan: the orchestrator schedules changes that exist; `/sdd-propose` stays the user's.
- Any edit to `.sdd.yaml` by this plan; the key is written only by `qrtx config set`.

## Deferred

- Measuring the cost of a run against hand-started sessions: a card after the first real run (`lean-builder-trial` style).
- `qrtx change chain` reading the daemon's events instead of polling Orca: a later slug, `chain-on-daemon-events`.
- Orca decision gates as the approval path for `ask` level, once `gate-create` is read and tried: with `orca-orchestration-backend`.

## Tasks

### Phase Run state, level and the key
{: id="phase-01" status="accepted" file="phases/01-run-state.md"}

### Phase Launch, wait and status
{: id="phase-02" status="accepted" file="phases/02-launch-wait.md"}

### Phase The agent, start and the docs
{: id="phase-03" status="accepted" file="phases/03-agent-docs.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestOrchestrate(Key|Level|Run)' -count=1` covers S1,S4,S11
- [x] V1.2 `go test ./src/core -run 'TestOrchestrate(Launch|Wait|Status)' -count=1` covers S2,S3,S5,S6,S7,S8,S9,S12,S13,S14,S15
- [x] V1.3 `go test ./src/core/skills -run 'TestOrchestratorAgent' -count=1` and `go test ./src/core/install -run 'TestOrchestrator' -count=1` covers S10
- [x] V1.4 `go test ./src/core -run 'TestOrcaDocs' -count=1` covers S1,S13

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this change is planned with `/sdd-propose` and built with `/sdd-apply`.
- C2 Rule 2 (plan, code and archive in one PR) → one PR for the change (`PRs:` line); the plan stays uncommitted until the code is ready.
- C3 Rule 3 (Validate lines are targeted) → V1.1 to V1.4 each name a test run and the scenarios they cover.
- C4 Rule 4 (Edit tool, no chained edit and test) → the agent file of task 3.1 says it, and the tasks edit and test in separate steps.
- C5 Rule 5 (long test runs in the background) → the chain and wait tests use a fake Orca and a short timeout; the full `go test ./...` runs in the background.
- C6 Rule 6 (no empty or useless folders) → no new folder is made; the state files are created on first use.
- C7 Rule 7 (one go-ahead between plan and PR) → the go-ahead names push, PR and starting a session for each phase, as `handoff_in_app` asks; the orchestrator's own launches are consented by `start` (D6) and are a separate, runtime act.
- C8 Rule 9 (sync the base before the PR) → task 3.4 ends with the base sync before the PR.

## Review

- R1 A5,K4,A2 A5 said Orca is read only to start and to check a duplicate, but `status` also runs `orca agent list` → A5 now names `status` as an Orca read.
- R2 S12,S7,S13,Q9 the reason list left out the `unknown` and no-Orca refusals → S12 lists `unknown` and `no-orca`.
- R3 S4,D4,S11,S7 the count of launches was undefined across `level` calls and `--forget` → S4 says `level` resets the count and a forgotten or refused launch still counts.
- R4 D3,S14 the flag builder is `orcaLaunchArgs` at `src/core/handoff.go:676`, already shared with `chainStartSession` (`src/core/handoff_chain.go:237`); nothing needs extracting → task 2.2 cites both and keeps the chain's record and rename in the chain.
- R5 S8,D2 `wait` reads only `events.jsonl` and `src/core/sync*.go` has no Orca call → not a conflict because S8 holds as written.
- R6 scripts/telemetrybench/claude.go:22 only lists inherited variables dropped for benchmark runs → not a conflict because it touches no launch, wait or status path.
- R7 src/core/cli/sync.go:1162 and Q5 the claim check needs the caller's identity, which the plan did not name → Q5 names `ORCA_AGENT_SESSION_ID`, else `QRTX_SESSION`.
- R8 src/core/cli/telemetry.go:245 `QRTX_SESSION` is written to the env file only when telemetry is on, so it is not always set in an Orca session → not a conflict because Q5 now reads `ORCA_AGENT_SESSION_ID` first.

## Gaps

- G1 Observed M1 whether a prompted chat behaves as the agent is not proven → applied: D1 launches by prompt, since `claude --agent` cannot be passed through `orca agent launch`; task 3.3 has a manual check on the real Orca and `docs/orca.md` says what was seen.
- G5 Operations `wait` held no lease → applied: S15 and the risk line.
- G6 Counting a refused launch used a slot → applied: D11.
- G2 Scenarios `wait` with the daemon running but the project's worktrees on another daemon (two qrtx binaries) is not covered → none: the docs say two binaries do not stop each other's daemon, and `wait` reads the shared `events.jsonl`.
- G3 Tasks nothing records approval in the run file, yet K1 says `status` shows it → applied: task 2.2 records `approved` in each launch record and task 2.5 shows it.
- G4 Scope `qrtx change cleanup` after a merge is user-run (Non-goals); the orchestrator only tells the user the card landed → none: stated in Non-goals.
