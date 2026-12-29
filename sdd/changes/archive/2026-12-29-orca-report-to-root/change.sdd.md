```change
name: orca-report-to-root
status: complete
packages: []
issues: ["kaneo:xs6fbzwhh1j1vx9ck9jtcrti"]
```

## Why

In Orca the handoff closes the chat that planned the change, so a finished build has no chat to report to. The cause is a premise in the printed steps, "Orca does not relay reports", which `orca agent send` makes wrong. The approach: on a `--delegate` handoff that chat stays open as the root, the session it starts gets the root's session ID and sends its report there, and it closes once the root has checked the work.

## User request

{: id="user-request"}
"i noticed that we`re closing the "root" and "parent" from a task on orca, that is a issue because when built is done, no chat is root so build report to no one"

Asked when the child chat should close, the user chose: "After root confirms".

Tracker: `kaneo:xs6fbzwhh1j1vx9ck9jtcrti`

## Acceptance

- In Orca, after the planning chat starts a build or validate session, the planning chat stays open and says it is waiting for the report.
- When that session finishes, its report arrives in the planning chat.
- The planning chat checks the work, then starts the next session or sends what failed back to the same chat.
- The build or validate chat closes only after the planning chat confirms it; the planning chat closes only after the change is merged.
- A report that cannot be delivered is not lost: that chat stays open and shows it.

## Requirements

- Q1 The Orca steps of a `--delegate` handoff SHALL keep the starting chat open as the root and give the started session the root's session ID.
- Q2 The started session SHALL send its report to the root and SHALL close its chat only when the root tells it to.
- Q3 The root SHALL check each report before it starts the next session or releases the reporting chat, SHALL have at most one session at work, and SHALL NOT read a report as a go-ahead from the user.
- Q4 A failed send or a session that cannot take messages SHALL leave the started chat open with its report.
- Q5 The root SHALL close only after the change is merged, or after a replacement has taken over while no child is waiting.
- Q6 A handoff without `--delegate`, the chain and the desktop steps SHALL keep working as they do, and a child SHALL NOT start a replacement of itself.
- Q7 The installed skills and docs SHALL state the rule.

## Scenarios

- S1 (Q1) MODIFIES handoff-closes-old-chat/S2 WHEN `qrtx change handoff --change demo --delegate` runs inside Orca with `ORCA_AGENT_SESSION_ID=r1`, for the validate role or a build with the chain off, and any `handoff_close`, THEN no step closes this chat after the launch and the steps say it is the root for starting sessions and waits for the report.
- S2 (Q1) MODIFIES handoff-closes-old-chat/S8 WHEN those steps print the launch command THEN its prompt names `orca_session_id:r1` as the root, holds the `agent send` command with that ID, and holds no self-close sentence.
- S3 (Q2) WHEN the started session finishes THEN its prompt has told it to run the handoff and release its claims (only release them once the change is archived), send one report whose first line is `PHASE DONE`, `CONTEXT FULL`, `BUILT` or the PR link (a validate session: only `CONTEXT FULL` or the PR link) and whose next line names its own session ID, passed to `agent send` from a quoted heredoc so the shell runs nothing in it, stay open, and run `qrtx orca close-self --handed-off` only on `CLOSE: demo` from the root.
- S4 (Q3) WHEN the root's steps are read THEN a report is checked with `change status`, `git status --short` and the ticked `verify:` commands (only `git status --short` once archived); a failed check goes back to the reporting chat with `agent send` and nothing starts; a passed one starts the next session, only after `orca agent show` no longer says the reporting chat is working (the root polls it in the same turn, at most 10 minutes, then tells the user it is still working), with `--delegate` (`--role validate` on `BUILT`; once archived, the launch line with a prompt to commit, push and open the PR); and a report is not a go-ahead.
- S5 (Q3) WHEN the report passes THEN the root sends `CLOSE: demo` under `always`, only when the go-ahead named archiving under `ask`, and never under `never`.
- S6 (Q4) WHEN the send exits non-zero (a send to a closed root does not: Orca reopens it) THEN the started session is told to keep its chat open, to end with the report and to say in one line that it was not delivered.
- S7 (Q4) WHEN the launch answers with a `terminal` kind or no sessionId THEN the root's steps say that session cannot be sent messages and stays open, and that a failed check is told to the user and nothing starts.
- S8 (Q5) MODIFIES handoff-closes-old-chat/S5 WHEN the report starts with the PR link and no task is open THEN the root links the worktree to the PR, sees CI, tells the user to come back to this chat after the merge (nothing notifies it), gives the `qrtx change cleanup demo` line to run from the main checkout once this chat has closed, and after the merge closes with `close-self --change demo` by `handoff_close` as in S5; until then it stays open.
- S9 (Q6) WHEN the handoff runs inside Orca without `--delegate` THEN the steps launch and close as before, open with the rule that a child session skips them and that a root with a child not yet finished does not hand off, say the new session takes over as the root, and no longer say that Orca relays no reports (MODIFIES handoff-start-clarity/S7).
- S10 (Q6) WHEN `handoff_chain` is on for a build handoff THEN the steps are as before except that the line saying Orca relays no reports is reworded; WHEN the entrypoint is `claude-desktop` THEN they are unchanged.
- S11 (Q7) MODIFIES handoff-closes-planning-chat/S3 WHEN the installed skills and docs are read THEN they say that inside Orca the planning chat stays open as the root and receives the reports.
- S12 (Q3) WHEN the report starts with the PR link THEN the root keeps that chat until CI passes or the PR is merged, then releases it as in S5, and sends a CI failure back to it.
- S13 (Q3) WHEN the PR link arrives with tasks still open (`pr_mode: phase`) THEN the root goes on to the next phase and does not run the closing steps of S8.
- S14 (Q6) WHEN a child's context is full or it runs `change handoff` itself THEN it reports to the root and starts no session.

## Decisions

- D1 The report travels by `orca agent send` to the root's ID, which qrtx writes into the launch prompt from `ORCA_AGENT_SESSION_ID`. Rejected: the desktop app's parent relay, because Orca has none; rejected: an orchestration worker for every handoff, because it needs a Run and the chain already uses it.
- D2 The child closes on the root's `CLOSE: <slug>` (the user's choice). Rejected: closing right after the report, because a failed check would need a new session; rejected: never closing, because idle chats pile up.
- D3 Only `--delegate` changes what closes. A handoff without it replaces the session and closes the old chat as today, and the printed steps refuse it for a root whose child is not finished. Rejected: keeping the old root open after a replacement, because a full context is why it is replaced.
- D4 No new qrtx command: the printed text holds the `orca agent send` line. Rejected: a `qrtx orca report` wrapper, because it adds a command for one CLI call.
- D5 After the merge the root closes with `close-self --change <slug>` and leaves `change cleanup` to the user, as a finishing chat does today. Rejected: the root running cleanup, because `checkOrcaAgents` in `src/core/change_cleanup.go` refuses any working agent in the worktree, the caller included, and Orca's removal would take the root with it.
- D6 `handoff_close` keeps its values and default and now decides when the root releases a child and when the root closes itself. Rejected: a second key for children, because one setting already says whether qrtx closes chats.

## Risks

- A send to a closed chat does not fail: Orca reopens it and it answers (task 1.1) → the user accepted it; the report wakes a closed root. Not tested: a chat closed by hand or before an Orca restart.
- A report reaches the root as if typed by a person → the root steps say it is a report, not a go-ahead (Q3).
- A child that dies sends nothing → the root steps name `orca agent read <id>` for when the user asks.
- An older installed skill still says Orca relays no reports → the printed steps take precedence; `qrtx update` refreshes the skills.
- PRs: one for the change.

Deploy: ship the binary, then `qrtx update` for the skills. A session already started by an old binary keeps its old prompt and closes itself as before.

Rollback: revert the commit; nothing persists.

## Observed

- `handoffOrcaSteps` in `src/core/handoff.go` ignores `delegate`: it closes the starting chat with `close-self --handed-off` and prints "Orca does not relay reports between sessions, so this handoff has no parent". `handoffCloseSentence` tells the started session to close itself after its report.
- `WriteHandoffRole` in `src/core/handoff.go` calls it with `delegate`, `chain` and the close mode; `ORCA_AGENT_SESSION_ID` is already checked there.
- `orca agent send --help`: sends to a chat by Orca session ID, a busy chat queues it, terminal agents are refused. `orca agent show "$ORCA_AGENT_SESSION_ID" --json` accepts the bare ID and answers `kind: chat`.
- `handoffChildSteps` and `handoffChildBrief` in `src/core/handoff.go` hold the desktop root and child rules; they name `mcp__ccd_*` tools and `SendMessage`, so Orca needs its own text.
- `RunChain` in `src/core/handoff_chain.go` waits for tasks and `worker_done`; the chat that runs it already stays open and closes with `close-self --change`.
- Skill text: `src/core/skills/sdd-apply/references/handoff.md` lines 8 and 15, `src/core/skills/sdd-propose/references/handoff.md` line 5 and `src/core/skills/sdd-archive/SKILL.md` step 5 say Orca has no parent or closes the old chat. `src/core/skills/skills_test.go` pins sentences and paragraph hashes of them.
- Docs: `docs/orca.md`, `docs/sync.md` ("Inside Orca") and `docs/config.md` (`handoff_close`). Tests: `src/core/handoff_orca_close_test.go`, `src/core/cli/handoff_test.go`, `src/core/orca_docs_test.go`.
- `finish-before-close` is merged into `origin/main` (#310), so this change starts from `origin/main`.
- The parked `reports-reach-root` plan is about the desktop app's lost reports, not this.
- `orca agent send --help` names the target form `orca_session_id:<id>`. By `changelog.d/README.md` this change adds `changelog.d/orca-report-to-root.md`.

## Assumptions

- `orca agent send` starts a turn in an idle chat, reopens a chat that closed itself with `close-self`, and exits non-zero for an unknown ID (checked by task 1.1).

## Non-goals

- The chain, Orca supervised workers and the desktop app steps.
- A child's questions: it asks the user in its own chat.
- A root that is a terminal agent: `agent send` refuses it, so the child keeps its chat and report (S6).

## Deferred

- `change cleanup` ignoring the calling agent, so a root could run it itself.

## Tasks

### Phase Reports reach the Orca root
{: id="phase-01" status="accepted" file="phases/01-root.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'Handoff'` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S12,S13,S14
- [x] V1.2 `go test ./src/core/cli -run 'Handoff'` covers S1,S9,S10
- [x] V1.3 `go test ./src/core/skills` covers S11
- [x] V1.4 manual: in Orca, hand off a small change; the planning chat stays open, gets the report, and the build chat closes after `CLOSE:` covers S3,S4,S5

## Constitution

- C1 Rule 1 → planned here with `/sdd-propose`.
- C2 Rule 2 → plan, code and archive go in one PR from a branch off `origin/main`.
- C3 Rule 3 → every Validate line has a `-run` filter or names the one small skills package.
- C7 Rule 7 → one go-ahead naming push and PR; the root steps say a child's report is not one.
- C9 Rule 9 → `qrtx change sync-base` runs after the archive commit, before the push.

## Review

- R1 S8,D5 cleanup refuses the calling agent's own worktree → D5 and S8 changed: the root does not run cleanup.
- R2 D3,S9 a root could hand off while a child waits → D3 and S9 refuse it.
- R3 S3,S4 `change handoff` fails after the archive → S3 and S4 say what to do once archived.
- R4 S3 a validate child could report BUILT → S3 limits its report lines.
- R5 S4 two sessions at work while the child's turn still runs → S4 waits for it.
- R6 S1,S10 chain builds keep their close step and the no-relay line → S1 and S10 narrowed.
- R7 1.3 two more test files pin the old line → added, filter widened.
- R8 S8 `pr_mode: phase` PR with open tasks → S13.
- R9 S5,S8 no release point for the PR chat → S12.
- R10 S4,S7 a terminal child cannot take a failed check → S7.
- R11 S6 a send to a closed root is untested → task 1.1 found it reopens the chat; Q4 and S6 changed with the user's choice.
- R12 Rule 9 had no line → C9.
- R13 rollback-vs-no-loss RB,A5 → not a conflict because reverting restores code, not data, and A5 is about a report kept in an open chat.

## Gaps

- G1 Tasks the send behaviour the design rests on was checked after the code → applied: task 1.1 goes first.
- G2 D5 no chat in Orca runs `change cleanup`, so the user lands the card → deferred: `change cleanup` skipping the calling agent, under Deferred.
- G3 Tasks this change's own build starts from the old binary, whose steps close the planning chat → applied: Notes below.

## Notes

Until this change is installed, `qrtx change handoff` still prints the close step and the self-close sentence. For this change's own sessions: do not run the close step, and write the root's ID, the `agent send` report and the wait for `CLOSE: orca-report-to-root` into the launch prompt by hand.
