```change
name: keep-root-chat
status: complete
packages: []
issues: ["kaneo:k9xv00to5fydri8kqdvzs0tj"]
```

## Why

In Orca the chat the user started still closes itself: after the merge on a `--delegate` handoff, and after the chain ends. The user wants to decide when that chat goes. The approach: no printed step, launch prompt or skill asks a chat with no parent to close itself after it finishes. Sessions that hand off to a replacement, checked children and workers close as before.

## User request

{: id="user-request"}
"just to make sure, when we create a root chat, all that comes next will be closed but the root can`t be closed unless the user manually does, thats the rule?" and then "yes, propose it: the root stays open until I close it"

Asked whether a root that is replaced because its context is full should stay open too, the user chose "Old one may close".

Tracker: `kaneo:k9xv00to5fydri8kqdvzs0tj`

## Acceptance

- In Orca, the chat the user planned in is still open after the change is merged, under every `handoff_close` value, until the user closes it, unless a replacement took over as the root.
- A chat that hands the change to a replacement still closes, and the replacement stays open until the user closes it.
- With `handoff_chain` on, the chat that ran the chain stays open after the chain ends.
- Build and validate children and Orca workers still close as they do today.

## Requirements

- Q1 The Orca steps of a `--delegate` handoff SHALL hold no step that closes the root's own chat.
- Q2 A session that takes over as the root SHALL be started with no instruction to close itself.
- Q3 The chain handoff steps SHALL keep the chat that ran the chain open.
- Q4 The close of a replaced chat, of a checked child and of a worker, and `qrtx orca close-self`, SHALL keep working as they do.
- Q5 The installed skills, the docs and the `handoff_close` config text SHALL say that only the user closes the root.
- Q6 A session the chain starts SHALL be told in its own prompt when to close itself.

## Scenarios

- S1 (Q1) MODIFIES orca-report-to-root/S8 WHEN `qrtx change handoff --change demo --delegate` runs inside Orca, under any `handoff_close` THEN no step closes this chat (`close-self` appears only inside the child's prompt in step 1), and the last numbered step says to keep this chat open because only the user closes it, after the merge too.
- S2 (Q1) WHEN those steps cover the PR link with no task open THEN they still link the worktree, check CI and release the child by `handoff_close`, and give `qrtx change cleanup demo` as the user's command to run from the main checkout when done with this chat, saying that cleanup refuses while a chat was active in the worktree in the last 15 minutes and that removing the worktree may close it.
- S3 (Q2) MODIFIES handoff-closes-old-chat/S8, finish-before-close/S9 WHEN the handoff runs inside Orca without `--delegate` and without the chain, under `always` THEN the launch prompt holds no `close-self` and says it is the root that only the user closes, the old chat keeps its `close-self --handed-off` step, and the steps say the same of the new session.
- S4 (Q3) MODIFIES handoff-closes-old-chat/S7, finish-before-close/S9 WHEN `handoff_chain` is on for a build handoff, under any `handoff_close` THEN no step holds `close-self` and step 3 says to keep this chat open.
- S5 (Q4) WHEN the role is validate and there is no `--delegate` THEN the old chat still closes with `close-self --handed-off` only after the PR is linked, by `handoff_close`.
- S6 (Q4) WHEN the child's launch prompt and the root's release step are read THEN they are unchanged: the child closes on `CLOSE: demo`, sent by `handoff_close`.
- S7 (Q4) WHEN `qrtx orca close-self --change demo` is run by hand THEN it closes the chat once the merge is in origin's default branch, and otherwise says what is pending.
- S8 (Q5) MODIFIES finish-before-close/S11 WHEN the installed sdd-apply and sdd-propose references, the sdd-archive skill, `docs/orca.md`, `docs/sync.md`, `docs/config.md` and `qrtx config`'s question for `handoff_close` are read THEN none tells the root, or a replacement, to close itself after finishing, and the skills and docs say a chat closes itself then only when its own launch prompt says so.
- S9 (Q6) WHEN the chain starts a build or validate session, as a worker or by `agent launch` THEN its prompt says that once it has archived the change and nothing is left it runs `close-self --change demo`: under `always`, under `ask` only when the go-ahead named archiving, and under `never`, or when the chain runs with `--keep`, the prompt holds no such sentence.

## Decisions

- D1 The root never closes itself under any `handoff_close` value; the key now covers replaced chats and checked children. Rejected: a new key or value, because the request has no condition; rejected: telling the user to set `never`, because it keeps the children open too.
- D2 A replaced root closes as today (the user's choice), and its replacement is the root, so the printed launch prompt loses the self-close sentence. Rejected: keeping the replaced chat open, which the user turned down.
- D3 No chat closes itself after finishing unless its own launch prompt says so: qrtx writes that sentence into the chain's prompts, and writes "only the user closes this chat" into a replacement's. Rejected: a skill exception for Orca workers, because it rests on a worker preamble nobody has read and leaves chain sessions of an older Orca open.
- D4 `close-self --change` stays as a command; the chain's line for a worker it could not release still names it. Rejected: removing it, because the user can run it.

## Risks

- Root chats pile up in the sidebar → accepted: that is the request.
- An older installed skill still says to close after the merge → the replacement's prompt says only the user closes it, and `qrtx update` refreshes the skills.
- `qrtx change cleanup` removes the worktree and may close a chat that lives in it (`docs/orca.md` records this as assumed, not checked) → it is the user's command, and S2 says so.
- PRs: one for the change.

Deploy: ship the binary, then `qrtx update` for the skills. A session already started by an old binary keeps its old steps and prompt.

Rollback: revert the commit; nothing persists.

## Observed

- `handoffOrcaDelegateSteps` in `src/core/handoff.go`: step 7 ends "run qrtx change cleanup ... once this chat has closed", and step 8 closes the root with `close-self --change` after the merge, by `handoff_close`.
- `handoffOrcaSteps`, same file: without `--delegate` it appends `handoffCloseSentence` to the launch prompt under `always`, so the replacement closes itself once it finishes. Its step 3, and step 5 for validate, close the old chat with `--handed-off`.
- The chain branch of the same function: step 3 is `handoffCloseStep(..., slug)`, which closes the chat that ran the chain, and step 1 already says the chain never closes this one.
- `handoffCloseSentence`, `handoffFinishedCmd` and `handoffPendingClose` are used only by those paths and their tests.
- `src/core/handoff_chain.go` builds its own prompts without the close sentence, starts both kinds of session through `chainStartWorker` (tests in `src/core/handoff_chain_test.go`), releases workers with `worker-release`, and names `close-self --change` in the line for a worker chat left open.
- Skill text that asks for the close: `src/core/skills/sdd-apply/references/handoff.md` lines 8 and 15, `src/core/skills/sdd-propose/references/handoff.md` line 5, `src/core/skills/sdd-archive/SKILL.md` step 5. `src/core/skills/skills_test.go` pins sentences (`TestSkillsNameHandoffClose`) and paragraph hashes of them.
- Docs: `docs/orca.md` ("The chat that stays as the root", "Closing finished chats"), `docs/sync.md` ("Inside Orca"), `docs/config.md` (`handoff_close`). `handoffCloseOption` in `src/core/config_options.go` asks about "the root after the merge".
- Tests of the steps: `src/core/handoff_orca_close_test.go`, `src/core/cli/handoff_test.go`, `src/core/cli/handoff_chain_test.go`.
- `src/core/change_cleanup.go`: `checkOrcaAgents` refuses only agents at work, but `activeElsewhere` also refuses while another session was seen in the worktree in the last 15 minutes.
- `src/core/handoff_orca_report_test.go` pins step 8, "once this chat has closed" and the plain steps' `close-self --change demo`.
- `chainReleaseFinished` in `src/core/handoff_chain.go` leaves a validate worker open when it reports before the merge, and never releases it later.
- `changelog.d/README.md`: each change adds one fragment file there.
- The planning chat already stays open while children work (change `orca-report-to-root`, merged as #311).

## Assumptions

- The root is the chat the user started, or the chat that replaced it. A `--delegate` handoff is only run by a root.
## Non-goals

- The Claude desktop app steps.
- Changing when a child or a worker is released.

## Deferred

- None.

## Tasks

### Phase The root stays open
{: id="phase-01" status="accepted" file="phases/01-root.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'HandoffOrca'` covers S1,S2,S3,S4,S5,S6
- [x] V1.2 `go test ./src/core/cli -run 'HandoffOrca'` covers S1,S3,S4
- [x] V1.3 `go test ./src/core -run 'CloseSelf|Chain'` covers S7,S9
- [x] V1.4 `go test ./src/core/skills -run 'Skills'` covers S8
- [x] V1.5 `git grep -n "after the merge" -- docs src/core/skills src/core/config_options.go` and `git grep -nE "close-self --change|until the (change is )?merge" -- docs/orca.md docs/sync.md docs/config.md src/core/skills` show no line that tells a root or a replacement to close itself covers S8

## Constitution

- C1 Rule 1 → planned here with `/sdd-propose`.
- C2 Rule 2 → plan, code and archive go in one PR from `keep-root-chat`, cut from `origin/main`.
- C3 Rule 3 → every Validate test line has a `-run` filter.
- C4 Rule 4 → edits go through the Edit tool, with tests run as their own calls.
- C7 Rule 7 → one go-ahead naming push, PR and the `millerscout` account.
- C9 Rule 9 → `qrtx change sync-base` runs after the archive commit, before the push.

## Review

- R1 S1,S6 step 1's launch line holds the child's `close-self --handed-off` → S1 excepts the child's prompt.
- R2 S1,S2,S3 `handoff_orca_report_test.go` pins the old steps → added to Observed and tasks 1.1, 1.2.
- R3 A4,Q4,D3,S8 a chain validate worker reports before the merge and relies on the skill to close → the chain's prompts now carry that instruction (D3, S9).
- R4 S2 a root seen in the worktree in the last 15 minutes blocks cleanup → S2, step 7 and Observed say so.
- R5 S3,S4 `finish-before-close/S9` also changes → added to MODIFIES.
- R6 K2 the replacement never sees the printed steps → its prompt says only the user closes it (D3, S3).
- R7 A1 contradicted a replaced root → A1 excepts it.
- R8 V1.5 the grep missed other wordings → widened.

## Gaps

- None: each Acceptance bullet has a task and a check (A1 1.1, A2 and A3 1.2, A4 1.2 and 1.3), and the edited files match the callers the reviewer read.

## Notes

The installed binary still prints the old steps for this change's own handoff. Skip any step that closes the root.
