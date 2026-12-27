```change
name: orca-launch-handoff
status: complete
packages: []
issues: ["kaneo:yq4o2bv67ipmfn69ckygu8ie"]
```

## Why

Inside Orca, `qrtx change handoff` already prints steps by which the agent starts the next chat (PR #273). After a build handoff the user still has to notice that the build session is done and ask for validation by hand. The wait cannot be `orca agent wait`: it waits only for the turn of an `agent send`, for at most 600 seconds, and `agent launch` returns no request id. A long wait spent in an agent's own context is the cost session rotation exists to avoid. So a qrtx command does the waiting: it starts the build session, polls Orca and the plan in the background, and starts the validate session when the tasks are done. It is opt-in, behind `handoff_chain`, because it starts agents that spend the user's usage by itself.

## User request

{: id="user-request"}
Orca launch handoff: when a handoff starts the next session in Orca, wait for that session to finish, and after a build session start the validate session by itself, so the user does not have to notice the build ended and start validation. Only the wait and the chain; starting, naming and linking the chat already shipped in `orca-native-handoff` (PR #273). The user chose a qrtx command (not agent-followed steps), switched on by a config key. The code lives in `src/core/handoff.go` (the Orca steps), a new `src/core/handoff_chain.go`, `src/core/cli/cli.go` (the command) and `src/core/repoconfig.go` (the key).

Tracker: `kaneo:yq4o2bv67ipmfn69ckygu8ie` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/yq4o2bv67ipmfn69ckygu8ie)

## Acceptance

- With `handoff_chain: on`, after a build handoff in Orca the user can leave: the validate session starts without a prompt from them once the change's tasks are done and no session is still at work in the checkout.
- A build that stops to ask a person, goes quiet with tasks open, or whose Orca stops answering does not start validation; the command says which and how to continue.
- A build that is long, or that hands over to a successor session within the quiet time when its context fills, is not cut off or mistaken for finished; a successor that starts later is picked up with `--resume`.
- With the key unset or `off`, and outside Orca, `qrtx change handoff` prints what it prints today.

## Requirements

- Q1 `handoff_chain` SHALL default to off, and with it off or unknown `qrtx change handoff` and the existing Orca steps SHALL be unchanged.
- Q2 With `handoff_chain: on`, the Orca steps of a build handoff SHALL have the agent run one `qrtx change chain` command in the background in place of launching and naming the session itself.
- Q3 `qrtx change chain` SHALL start the build session in the change's checkout, name it, and record it, and it SHALL start no second writer in a checkout where a session is already at work.
- Q4 The command SHALL start the validate session only when every task is done and no other session has been at work in the checkout for the quiet time, and a long build or a rotation successor that starts within the quiet time SHALL NOT end the wait early.
- Q5 The command SHALL start no validate session, and SHALL say why and how to continue, when a session needs a person, the checkout stays quiet with tasks open, Orca stops answering, or the time limit passes.
- Q6 The command SHALL leave a record that lets `--resume` pick up the same wait, and SHALL refuse a second watcher for one change.
- Q7 The command SHALL close or archive no session, SHALL start each session at most once, and SHALL remove its record when validate has started and when the change is archived.
- Q8 The command SHALL print one line for each event and a last line that names the outcome, with an exit code that tells a started validate from a stop.

## Scenarios

- S1 (Q1) WHEN `handoff_chain` is unset, `off` or any other word, with `handoff_in_app: true` inside Orca, THEN the `app` object and its steps are byte-identical to the ones `orca-native-handoff` prints.
- S2 (Q2) MODIFIES orca-native-handoff/S1 WHEN `handoff_chain: on`, `handoff_in_app: true`, `ORCA_AGENT_SESSION_ID` is set, the entrypoint is not `claude-desktop`, an Orca CLI is found and the role is build THEN the steps tell the agent to run `qrtx change chain --change <slug>` in the background, tell it to say the command's last line in one line when it ends, and contain no `orca agent launch` or `orca chat rename` step.
- S3 (Q2) WHEN `handoff_chain: on` and the role is validate, or the host is the Claude desktop app, or no Orca CLI is found, THEN the output is the same as with the key off.
- S4 (Q3) WHEN `qrtx change chain --change <slug>` runs with the key on THEN one `orca agent launch --agent claude --worktree path:<checkout> --surface chat --model <id> --prompt <prompt> --json` is made, the new chat is renamed `<slug> · build` when its kind is structured, and the record names its session id.
- S5 (Q3) WHEN the launch answer is a terminal, or has no session id, THEN the rename is skipped with one line saying why and the wait goes on.
- S6 (Q3) WHEN a session other than the caller's own is `working`, `blocked` or `waiting` in the checkout at the first launch (not with `--resume`) THEN nothing is launched and the line names that session; a `blocked` or `waiting` predecessor left by a rotation counts, because it needs a person.
- S7 (Q4) WHEN every task is ticked and no other session in the checkout has been `working` for the quiet time THEN one validate session is launched with the validate prompt, renamed `<slug> · validate`, and the last line says it started.
- S8 (Q4) WHEN tasks are open and the build session ends its turn but a successor session starts in the checkout within the quiet time THEN the wait goes on and no validate session is started.
- S9 (Q4) WHEN the build runs for hours with a session `working` THEN the wait goes on until the time limit, and nothing is stopped before then.
- S10 (Q5) WHEN a session in the checkout is `blocked` or `waiting` THEN the command stops, the line names the session's title, nothing more is launched, and the record is kept.
- S11 (Q5) WHEN no session has been `working` for the quiet time and tasks are still open THEN the command stops, says how many tasks are open and that `--resume` goes on if a session starts later, starts no validate session and keeps the record.
- S12 (Q5) WHEN `orca agent list` fails or is unreadable on three polls in a row THEN the command stops with that error and keeps the record; one failed poll alone does not stop it.
- S13 (Q5) WHEN the time limit passes THEN the command stops, says so, and keeps the record.
- S20 (Q5) WHEN the build session archives the change itself (no phases, `handoff_in_app` off) THEN the command stops with a line that says the change is archived and no validate session is needed, removes the record, and does not report it as a failed poll.
- S14 (Q6) WHEN the command is run again with `--resume` after a stop, or after its process was killed, THEN it reads the record and goes on polling without launching a second build session; WHEN there is no record it refuses.
- S15 (Q6) WHEN a record was updated within the last 90 seconds by a watcher that has not stopped and the command is run again THEN it refuses and names the watcher; WHEN the watcher stopped (a stop, a refused launch) THEN `--resume` goes on at once; WHEN two first runs start together THEN only one creates the record and launches.
- S16 (Q7) WHEN validate has started THEN the record is removed; WHEN `qrtx change archive <slug>` runs THEN a record left from a stop is removed with the handoff file.
- S17 (Q7) WHEN the command runs from start to finish THEN no `orca agent` close, archive or sleep call and no second launch of the same role is made.
- S18 (Q8) WHEN the command runs THEN it prints a line for the build start, the rename, each stop reason and the validate start, nothing for a quiet poll, and exits 0 only when the validate session started.
- S19 (Q1) WHEN `qrtx change chain` runs with `handoff_chain` off or unset THEN it refuses in one line naming the key and launches nothing; WHEN no Orca CLI is found or Orca is not ready THEN it prints the build prompt and the `claude` launch line and launches nothing.

## Decisions

- D1 The wait is a poll of `orca agent list --worktree path:<checkout>` and the plan's task counts. Rejected: `orca agent wait`, because it takes the request id of an `agent send`, waits at most 600 seconds, and `agent launch` returns none (Observed).
- D2 Done means every task ticked and no other session `working` in the checkout for the quiet time, not Orca's `done` state. Rejected: a session's `done` as the signal, because it means a turn ended, and a build that stops to ask a question, or hands over to a successor, is `done` too.
- D3 The command watches the checkout, not one session id, and leaves out the caller's own `ORCA_AGENT_SESSION_ID`, which holds for a chat caller (a chat keeps its id across `/clear`); with no id set, or a terminal caller, it prints one line that the caller may be counted. Rejected: watching only the build session started here, because a rotation hands the build to a new session and the watch would end early.
- D4 A qrtx command does the launching and waiting, run by the agent in the background. MODIFIES orca-native-handoff/D2 (qrtx only prints steps): that decision rejected a hook-time launch, and this one is opt-in by `handoff_chain`, runs only when the agent follows the printed step, and shares only the launch helper, not `workspace start`. Rejected: agent-followed polling steps, because the root session would spend its context on the wait.
- D5 `handoff_chain` is a new key with `on` and `off`, any other value counts as off. Rejected: reusing `handoff_in_app`, because that key only prints steps and this one makes qrtx start agents.
- D6 The chain ends when the validate session has started. Rejected: also waiting for validate and linking the PR, because it is a second long wait with its own stops; deferred.
- D7 The record is a file in the state folder, `chain-<slug>.json`, written atomically, with the build session id, the checkout, the start time and an update time. Rejected: keeping it in `handoff.md`, because that file is rewritten by every handoff and is committed in the change folder.
- D8 `qrtx install` does not allow the command without a prompt. Rejected: adding it to the allowed list, because it starts agents that spend usage; the agent is asked once.
- D9 Both launches take the model and effort the handoff uses (`handoff_model`, `handoff_effort`). Rejected: a separate model for validate, because no one asked and the key would be unmeasured.

## Risks

- The agent that runs the command in the background is closed by the user, which kills the watcher → the record stays and `--resume` continues it; the last line says so.
- Two sessions finish and both start validation → S15 refuses a second watcher, and the validate launch is made once after the record says validate started (S17).
- A build that finishes its tasks but still edits files when validate starts → the quiet time and the rule that no session is `working` (S7); the validate prompt itself runs `finish-apply`.
- Orca flags change under the command → the launch reuses the flags `orca-native-handoff` already pins, and the backlog card `kaneo:k28xr2btw1dol40fe2yqsshf` guards them.
- It spends usage without a person watching → off by default (D5), not allowed without a prompt (D8), and the user can stop it by closing the background task.
- PRs: one for the change.

Deploy: ship the key and the command first, then the changed steps and docs in the same PR; with the key off nothing changes, and an old `qrtx` that does not know the key ignores it. Sessions already open keep the old steps until `qrtx update` and a restart.

Rollback: set `handoff_chain: off`, or revert the commit; a leftover `chain-<slug>.json` in the state folder, a background `qrtx change chain` process still polling, and the build or validate session it started are not undone, so stop the process, keep or close the sessions by hand and delete the file.

## Observed

- `src/core/handoff.go:656` `handoffOrcaSteps` prints agent-followed steps: `orca agent launch ... --json`, read `result.outcome.kind` and `result.outcome.sessionId`, `orca chat rename`, then it tells the old session to stay open and do no work. For `--delegate` it says "Orca does not relay reports between sessions, so this handoff has no parent".
- `src/core/handoff.go:483-488` the Orca steps are built only when `HandoffInAppOn`, the entrypoint is not `claude-desktop`, `ORCA_AGENT_SESSION_ID` is set and `findOrcaCLI` finds a CLI; `src/core/handoff.go:292` `HandoffPromptFor(slug, role)` builds the build and validate prompts.
- `src/core/cli/handoff_test.go:1393-1400` (fixture of a real `agent launch --json` answer): `result.outcome` carries `kind` and `sessionId`, and `prompt` carries `delivery` and `outcome`. It holds no request id.
- `orca --help` (Orca 1.4.304, run here): `orca agent wait <request-id> [--timeout <seconds>]`, "Wait for the turn that took an `agent send` message to end", timeout default 60 and at most 600. The request id is the one `orca agent send` prints.
- `orca agent list --help` (run here): `--worktree <selector>`, `--state <working|blocked|waiting|done>`; "blocked and waiting both mean the agent needs a person". `orca agent list --json` (run here) gives `agents[]` with `orcaSessionId`, `kind`, `state`, `worktreeId` and `title`.
- `orca agent read --help` (run here): "No state means unknown, never done."
- `src/core/orca_start.go:408-470` `OrcaStart.Run`, `launch`, `orcaLaunched` and `checkAgents` (line 633) already launch once, check the answer, and refuse when an agent is at work in the checkout; `src/core/orca_start.go:14-19` holds the poll and timeout variables tests shorten; `src/core/orca_cli.go:22,43` `findOrcaCLI` and `runOrca`.
- `src/core/orca_start_test.go:15-49` `fakeOrcaScript` and `newFakeOrca` record each call and answer from `<verb>.json`.
- `src/core/tracker_state.go:14` `StateDir(repoRoot)`; `src/core/repoconfig.go:258` `HandoffInAppOn` and `:306` `HandoffEffortValue` are the patterns for a key; `src/core/config_options.go:157,202` register keys.
- `src/core/cli/cli.go:532-558` the `handoff` case of `change`; `changeUsage` lists its flags.
- `sdd/changes/archive/2026-12-27-orca-native-handoff/change.sdd.md` S1, S4, S8 and D2; `docs/sync.md:100` "The command itself starts nothing."; `docs/orca.md` says `workspace start` is never run from `change handoff`.
- The sibling plan `sdd/changes/orca-parallel-fanout/change.sdd.md` S4 and its Assumptions rely on `orca agent wait` after `worktree create --agent`; the help above says that does not work for a launch. Not changed here; flagged for that plan.
- `qrtx change status --change <slug> --json` gives `tasks_done` and `tasks_total` (`src/core/change.go:319`).

## Assumptions

- `orca agent list --worktree path:<checkout>` lists the chats of the checkout; a chat that ends its turn shows `done`, one at work shows `working`. `orca agent list --help` says a terminal agent shows no id until it reports to Orca and one put to sleep mid-turn is not listed, so a terminal session at work can be invisible; the chain starts chats only and accepts that blind spot (Non-goals).
- The agent's shell can run a command in the background and is woken when it exits; the command's own exit then reports to the old session.
- Quiet time 3 minutes (one value, used before validate starts and for a stop with tasks open), poll 15 seconds and time limit 6 hours are defaults, shortened in tests and changed by flags `--quiet` and `--timeout`.
- Task 1.4 first reads where `change archive` removes `handoff.md` and where `change handoff --role validate` writes it, because neither is read in full here.

## Non-goals

- Waiting on the validate session, linking its PR, or any step after the validate session starts (D6).
- Closing, archiving or sleeping a session (Orca has none, and S17 forbids it).
- A status command or a UI for the wait.
- Seeing a terminal agent at work that Orca does not list, or a caller that is a terminal agent after `/clear`.
- Finding a rotation successor that starts after the quiet time without `--resume`.
- Running the chain for `--delegate` as a parent that confirms reports; the existing "no parent" line stays.
- Fixing `orca-parallel-fanout`'s use of `agent wait`.
- Measuring what the chain costs.

## Deferred

- Wait for the validate session and link the PR from the chain: put it in the backlog with `qrtx tracker from-deferred --change orca-launch-handoff`.
- Fix the `agent wait` assumption in `orca-parallel-fanout`.

## Tasks

- [x] 1.1 `src/core/repoconfig.go` and `src/core/config_options.go`: add `handoff_chain` (`on`, `off`; anything else is off), `HandoffChainOn()`, shown by `qrtx config list`, and its row in `docs/config.md`'s settable-key sentence. covers S1. verify: `go test ./src/core/ -run 'TestHandoffChainConfig|TestConfigOptions' -count=1`
- [x] 1.2 `src/core/handoff.go`: split `orcaLaunchCmd` into an argument list (`orcaLaunchArgs`) that it and the chain share, with no change to the printed line. covers S1. verify: `go test ./src/core/cli/ -run TestHandoff -count=1`
- [x] 1.3 `src/core/handoff_chain.go`: the record (`chain-<slug>.json` in `StateDir`, atomic write, 90-second liveness), `ChainStart` (refuse when the key is off, no Orca or not ready, a record is live, or a session is at work in the checkout; launch once, rename, record). covers S4,S5,S6,S14,S15,S19. verify: `go test ./src/core/ -run 'TestChainStart|TestChainRecord' -count=1`
- [x] 1.4 `src/core/handoff_chain.go`: the pure decision `chainDecide(tasks, sessions, quietFor, errs, elapsed)` and the poll loop, then the validate start (refresh the validate handoff the way `change handoff --role validate` does, launch with `HandoffPromptFor`, rename, remove the record). Read first where handoff.md is written for a role. covers S7,S8,S9,S10,S11,S12,S13,S17,S20. verify: `go test ./src/core/ -run 'TestChainDecide|TestChainRun' -count=1`
- [x] 1.5 `src/core/cli/cli.go`: `qrtx change chain --change <slug> [--resume] [--quiet <s>] [--timeout <m>]`, the event lines and exit code, `changeUsage`. covers S18,S19. verify: `go test ./src/core/cli/ -run TestChainCmd -count=1`
- [x] 1.6 `src/core/handoff.go` and `src/core/cli/handoff_chain_test.go`: when `HandoffChainOn` and the role is build, `handoffOrcaSteps` gives the chain steps of S2; role validate, desktop host and no CLI keep today's output. covers S1,S2,S3. verify: `go test ./src/core/cli/ -run TestHandoffOrcaStepsChain -count=1`
- [x] 1.7 `src/core/change.go` archive path: `change archive` removes `chain-<slug>.json` where it removes `handoff.md`. Read that code first. covers S16. verify: `go test ./src/core/ -run TestChainArchive -count=1`
- [x] 1.8 Docs: `docs/config.md` row, `docs/sync.md` (the "starts nothing" line now names the chain), `docs/orca.md` section, `changelog.d/orca-launch-handoff.md`. verify: `scripts/changelog-collect.sh --check` and `grep -c handoff_chain docs/config.md`

- [x] 1.9 `src/core/cli/wizard_test.go` and `src/core/cli/wizard_global_test.go`: the wizard asks one more question for the new key, so each scripted answer count and `handoff_chain=off` in the `--set` list grow by one, as `orca-native-handoff` did for `handoff_effort`. verify: `go test ./src/core/cli/ -run 'TestInitOrca|TestWizard' -count=1`

## Validate

- [x] V1.1 `go test ./src/core/ -run 'TestHandoffChainConfig|TestConfigOptions' -count=1` covers S1
- [x] V1.2 `go test ./src/core/ -run 'TestChainStart|TestChainRecord|TestChainDecide|TestChainRun|TestChainArchive' -count=1` covers S4,S5,S6,S7,S8,S9,S10,S11,S12,S13,S14,S15,S16,S17,S20
- [x] V1.3 `go test ./src/core/cli/ -run 'TestHandoffOrcaStepsChain|TestChainCmd|TestHandoff' -count=1` covers S1,S2,S3,S18,S19
- [x] V1.4 manual: ran `qrtx change chain` against the real Orca 1.4.304 in a scratch git repo with no remote and a one-task phased change (`handoff_chain: on`, `handoff_in_app: true`): the build chat started and was named `smoke2 · build`, the validate chat started and was named `smoke2 · validate`, `orca agent list --worktree path:` showed exactly those two, the command printed `chain: done` and exited 0, and the record was gone. A first run on a change without phases showed that the build chat archives it itself, which stopped the chain with a misleading poll error; S20 and its fix came from that. The `change handoff` step text (S2) was checked by unit tests only covers S4,S7,S17,S18,S20

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, finished with `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 name one test pattern each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → tasks edit one file at a time; the chain steps themselves run one command.
- C5 Rule 5: Long test runs go in the background → the chain tests use a fake Orca and short waits; the real wait of the command is itself run in the background by S2.
- C6 Rule 6: Leave no empty or useless folders → S16 removes the record on success and at archive.
- C7 Rule 7: One go-ahead per change between plan and PR → one go-ahead after this plan.
- C8 Rule 9: Sync the base before the PR → the working branch was cut from `origin/main` and is synced before the PR.

## Review

- R2 Q4,S7,S8,M3 a 2-minute settle shorter than the 3-minute quiet time let validate start before a successor that begins in between → fixed: one quiet time of 3 minutes serves both (Q4, S7, M3 changed; `--settle` removed).
- R3 Q4,S11,A3 a successor that starts after the quiet time is missed, which the claim "SHALL NOT end the wait early" denied → fixed: Q4 and A3 now promise only a successor within the quiet time, S11 names `--resume`, Non-goals name the later case.
- R4 M1,S7 a terminal agent can be unlisted, so "no session working" can pass while one works → fixed: M1 states the blind spot and Non-goals accept it; the chain starts chats only.
- R5 D3 excluding `ORCA_AGENT_SESSION_ID` holds for a chat caller but not a terminal one after `/clear` → fixed: D3 says so and prints one line; Non-goals name the terminal caller.
- R6 S6,S14 the busy-checkout refusal could trip on the build session the command started, or on a rotation predecessor → fixed: S6 applies at the first launch only and says a `blocked` or `waiting` predecessor counts.
- R1 D7 the hint lists readers of `sdd/changes` (rotationbench, compact, rotate, evidence and others) as users of the same data → not a conflict because the record is `chain-<slug>.json` in `StateDir` (the git common dir's `sdd/` folder, `src/core/tracker_state.go:14-22`), never under `sdd/changes/`; the only code that touches the change folder is the archive removal of task 1.7.

## Gaps

- G1 Scenarios the chain starts validate while the old session's own handoff step 3 says "do no work" and the old session is woken when the background command exits → none: S2 tells it to say the last line in one line, which is no work.
- G2 Tasks the Claude desktop host also runs `handoff` and could use a chain → deferred: Non-goals keep the chain to Orca; the key does nothing on the desktop host (S3).
- G3 Oversights tests need a fake Orca that answers `agent list` over time → none: task 1.4 uses the `fakeOrca` harness at `src/core/orca_start_test.go:15-49` with one answer per call in order.
