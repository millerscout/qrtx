```change
name: chain-chat-closes
status: complete
packages: []
issues: ["kaneo:l510o8g2esls3covtl3npo1m"]
```

## Why

A chain's validation chat stays open after its change merges. A replacement for a full context is told it is the root, and even the first chat only closes if something runs `close-self` again after the merge. The approach: qrtx leaves a small waiting process behind that closes the chat once the merge lands, and a chain session tells its replacement that it came from a chain.

## User request

{: id="user-request"}
"plan a fix for the chain validate chat that stays open"

Asked how it should close, the user chose "Close on its own": something waits for the merge and closes chain validation chats, the first ones and replacements. This reverses the earlier "nothing waits" rule for them.

Tracker: `kaneo:l510o8g2esls3covtl3npo1m`

## Acceptance

- After its change merges, a chain's validation chat closes by itself, with nobody returning to it.
- The same holds for a chat that replaced it because its context was full, and for that chat's replacement.
- A chat in the middle of a turn is not closed under the user.
- The user's root chat, `handoff_close: never` and chats started under `change chain --keep` stay open as today.

## Requirements

- Q1 `close-self --change` SHALL, when asked to wait, close the chat once the merge lands.
- Q2 The wait SHALL leave a busy chat alone and SHALL end on its own when it can no longer succeed.
- Q3 The wait SHALL survive what happens to the checkout after the archive is pushed.
- Q4 A chain session and every replacement of a chain validation chat SHALL be told to close by waiting.
- Q5 Chats that do not come from a chain SHALL close, or stay open, as they do today.

## Scenarios

- S1 (Q1) WHEN `qrtx orca close-self --change demo --wait` runs and the merge is already in origin's default branch THEN it closes as without `--wait` and leaves no process.
- S2 (Q1) WHEN the archive of `demo` is committed and pushed on its branch and not merged, or the first fetch then fails THEN the command prints one line saying it waits, and to open the PR if there is none, exits 0 at once, and a waiting process stays behind.
- S3 (Q1) WHEN `demo` is not archived, or its archive is not committed or not pushed THEN it prints the pending step, naming the `--wait` form to run again, and leaves no process.
- S4 (Q1) WHEN the merge lands while the chat is idle THEN the chat closes within one poll (3 minutes) and the wait's log says so.
- S5 (Q2) WHEN the chat's state is anything but `done` at that moment THEN it is not closed and the next poll tries again.
- S6 (Q2) WHEN `--wait` runs again for a chat with a live wait on the same change and archive THEN no second process starts and one line says so; a dead wait, or one for another change or archive, is replaced.
- S7 (Q2) WHEN a fetch or an Orca call fails during the wait THEN it retries; WHEN the chat is gone from `orca agent list`, or 14 days pass, THEN it exits and the log says why.
- S8 (Q2) WHEN Orca cannot close this chat (no session id, no unix socket, not a chat) THEN the command says so at once and leaves no process.
- S9 (Q3) WHEN the checkout switches branch, the branch is deleted or the worktree is removed after the wait began THEN the merge is still seen.
- S10 (Q4) MODIFIES keep-root-chat/S9 WHEN the chain starts a session under `always` or `ask` THEN its close sentence runs `close-self --change demo --wait`; under `never` or `--keep` there is no sentence; and the chain's line for a validate chat it leaves open names the `--wait` form.
- S11 (Q4) WHEN the chain's validation prompt has that sentence THEN it also says to add `--from-chain` when handing off; without the sentence it does not.
- S12 (Q4) MODIFIES keep-root-chat/S3, keep-root-chat/S5 WHEN `qrtx change handoff --change demo --role validate --from-chain` runs inside Orca THEN the launch prompt holds the close sentence and the `--from-chain` instruction by `handoff_close`, not the root sentence, the printed steps do not say only the user closes the new chat, and the old chat closes with `close-self --handed-off` right after the launch, by `handoff_close`, with no step to link the PR; with `handoff_in_app` off, the prompt and launch lines hold the same sentences.
- S13 (Q4) WHEN `--from-chain` comes with `--delegate` or without `--role validate` THEN the command exits non-zero and writes nothing.
- S14 (Q5) WHEN a handoff runs without `--from-chain` THEN its prompt and steps are as today, and `close-self` without `--wait` behaves as today.
- S15 (Q5) WHEN the installed sdd-apply reference and the docs are read THEN they name `--from-chain` for a chain validation chat that hands off, and say which chats wait for the merge.

## Decisions

- D1 The wait is a process qrtx detaches from the chat. Rejected: a background command of the agent, because Claude Code stops one after 2 hours at most and a merge can take days; rejected: the chain command, because it ends before the merge and never learns of a replacement; rejected: the sync daemon, because not every project runs it.
- D2 Only a pushed, unmerged archive starts a wait. Rejected: waiting from any state, because the agent still has work to do there.
- D3 The wait records the archive's folder, manifest, the project's path inside the repository and the main checkout when it starts, and then runs from the main checkout against origin's default branch only. Rejected: calling the current check again, because it reads the checkout, which may have switched away or been removed.
- D6 The wait reads the chat's state right before the close call, with no delay between them, and closes only on `done`. Rejected: reusing the 15-second delay of `close-self`, because a turn can start inside it.
- D7 `--keep` covers the sessions started under it; a `--resume --keep` does not reach a chat already told to close. Rejected: the wait reading the chain record, because the record is gone once the chain ends.
- D9 A chat replaced under `--from-chain` closes right after the launch. Rejected: keeping the validate steps that wait to link the PR, because nothing wakes the old chat when the PR opens, and the chain links no PR anyway.
- D8 The lock of a wait and one shared log live in qrtx's state folder; the wait removes its lock when it exits. Rejected: files in the worktree, because cleanup refuses or removes them.
- D4 `--from-chain` carries the fact to a replacement. Rejected: looking the caller up in the chain record, because the record is gone after a fallback launch, with `--keep` or once the worker reports, and never holds a second replacement.
- D5 Only chain sessions are told to wait. Rejected: waiting in every `close-self --change`, because the request is about chain chats.

## Risks

- The chat closes while the user reads it → only when it is idle, and `orca agent read` still reads it.
- A reboot ends the wait → the chat stays open; running the command again restarts it.
- `agentSession.close` is an internal Orca call → a refused call is logged and the chat stays open.
- A replacement drops `--from-chain` → it gets the root sentence and stays open, as today.
- PRs: one for the change.

Deploy: ship the binary, then `qrtx update` for the skills. Sessions started by an old binary keep their old prompt.

Rollback: revert the commit; a wait already running ends on its own within 14 days.

## Observed

- Reproduced in a throwaway project (`handoff_in_app: true`, `handoff_chain: on`): `qrtx change handoff --change demo --role validate` prints a launch prompt with "You are the root of this change, and only the user closes this chat", exit 0.
- `src/core/handoff.go`: `WriteHandoffRole` calls `handoffOrcaSteps`, which appends `handoffRootSentence` to every non-chained, non-delegate launch; `handoffChainCloseSentence` builds the chain's sentence.
- `src/core/handoff_chain.go`: `chainStartWorker` appends that sentence unless the chain keeps; `chainReleaseFinished` leaves the chat open when the validate worker reports before the merge; `chainWaitValidate` watches only the worker's own session, so it stops once a replacement takes over.
- `src/core/change_merged.go` `ChangeMerged` checks once and reads the archive from the checkout.
- `src/core/orca_close.go` `closeSelf` needs `ORCA_AGENT_SESSION_ID`, `ORCA_USER_DATA_PATH` and a unix socket, and closes after 15 seconds.
- `src/core/detach_unix.go` and `src/core/detach_windows.go` hold the helper that the sync daemon uses to outlive the session that started it.
- `orca agent show` answers a `state` of a chat (`done` when idle).
- Flags: `src/core/cli/orca.go` for `close-self`, `src/core/cli/cli.go` for `change handoff`.
- With the chain on, a build handoff prints "run `change chain`", and `RunChain` refuses that while a chain record exists (read from the code, not reproduced).
- `handoff_chain` is off in this project.
- `changelog.d/README.md`: each change adds one fragment file there.
- The close call is `agentSession.close`, sent from `src/core/orca_close.go`.
- Tests: `orca_close_test.go`, `change_merged_test.go`, `handoff_chain_test.go`, `handoff_orca_report_test.go` in `src/core`, and `cli/handoff_test.go`; the skill reference is `references/handoff.md` of sdd-apply (`src/core/skills/sdd-apply/references/handoff.md`), pinned by `skills_test.go`.
- `docs/orca.md` and `docs/sync.md` describe the close and the handoff.

## Assumptions

- A detached process of an idle Orca chat keeps the chat's environment and survives its turns, as the sync daemon does. Task 1.1 checks it in Orca before the rest is built.

## Non-goals

- The chain watcher following a replacement.
- The root, `--delegate` children and phase workers.
- A handoff after the archive, which already fails.

## Deferred

- A chain build chat with a full context cannot replace itself through the printed steps.

## Tasks

### Phase Chain chats close after the merge
{: id="phase-01" status="accepted" file="phases/01-wait.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'CloseSelf|ChangeMerged'` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S14
- [x] V1.2 `go test ./src/core -run 'HandoffOrca|Chain'` covers S10,S11,S12,S14
- [x] V1.3 `go test ./src/core/cli -run 'Handoff|CloseSelf'` covers S12,S13
- [x] V1.4 `go test ./src/core/skills -run 'Skills'` covers S15
- [x] V1.5 manual, run by the root chat before validation: in Orca, a throwaway chat runs the wait with a binary built from the branch, in a temporary repository with a local bare origin, stays idle, and closes after the push that merges; the folder and any wait process are removed covers S2,S4

## Constitution

- C1 Rule 1 → planned here with `/sdd-propose`.
- C2 Rule 2 → plan, code and archive in one PR from `chain-chat-closes`, cut from `origin/main`.
- C3 Rule 3 → every Validate test line has a `-run` filter.
- C4 Rule 4 → edits use the Edit tool; tests run as their own calls.
- C6 Rule 6 → the wait removes its lock (D8), and task 1.1 and V1.5 remove their throwaway change and worktree.
- C7 Rule 7 → one go-ahead naming push, PR and the `millerscout` account.
- C8 Rule 8 → the wait reads Orca's token from its runtime file when it closes and stores it nowhere.
- C9 Rule 9 → `qrtx change sync-base` runs after the archive commit.

## Review

- R1 S6,D3,Q2 a changed manifest or a second change kept the old wait → S6 replaces it.
- R2 S9,Q3,D3,S7 a removed worktree broke every check → D3 pins the main checkout and the project path.
- R3 S5,A3 the 15-second delay could close a new turn → D6, and S5 closes only on `done`.
- R4 S2,S3 the waiting line lost "open the PR" → S2 keeps it.
- R5 S3,Q4,A1 the pending line named the form without `--wait`, and a failed first fetch was unspecified → S2 and S3.
- R6 A2,Q4,S12 `handoff_in_app` off lost the sentences → S12 covers it.
- R7 A4,S10 `--resume --keep` comes too late for a started chat → D7, and A4 narrowed.
- R8 A1 the chain's left-open line was wrong with a wait → S10.
- R9 Rule 6 had no line → C6.
- R10 omitempty-vs-presence S10 → not a conflict because S10 is about prompt text, and a missing `keep` reads back as false.

## Gaps

- G1 S12 a replaced validation chat waited for a PR that nothing told it about → applied: D9, S12 and task 1.3.
- G2 Tasks a child may start no session, so it cannot test a close of another chat → applied: the root runs task 1.1 and V1.5 with a throwaway chat.
