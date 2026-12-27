```change
name: orca-handoff-rename-kind
status: complete
packages: []
issues: ["kaneo:vne675j40xuvfg3j09g1omwb"]
```

## Why

The Orca steps that `qrtx change handoff` prints (change `orca-native-handoff`, PR #273) tell the agent to rename the new session "when the kind is chat" and to skip the rename "when it is a terminal". A real launch on 2026-12-27 (Orca 1.4.304) answered with `outcome.kind: "structured"`, never `chat`, and Orca's own bundled guide says the same: "`outcome.kind` is `structured` (a chat) or `terminal`". An agent that follows the printed text literally finds no `chat`, so it skips the rename, or guesses, and the session keeps its default name. The fix is the words of one step, the test that pins them and two doc sentences. Nothing parses Orca's answer in code.

## User request

{: id="user-request"}
Plan the structured-kind rename fix as its own change. The Orca steps of `qrtx change handoff` say to rename the new session when the launch outcome's kind is `chat`, but Orca answers `structured` for a chat. The step text is in `src/core/handoff.go` (`handoffOrcaSteps`) and is pinned by `src/core/cli/handoff_test.go`.

Tracker: `kaneo:vne675j40xuvfg3j09g1omwb`

## Acceptance

- The Orca steps tell the agent to read `result.outcome.kind` and `result.outcome.sessionId` from the launch answer, to name the session when the kind is `structured` (a chat), and to skip the rename when the kind is `terminal`.
- An answer with another kind, or with no session id, skips the rename in one line and renames nothing, never the chat the agent is in.
- A recorded real launch answer is in a test and every path the step names exists in it.
- The docs name the same paths. Everything else `change handoff` prints stays as it is.

## Requirements

- Q1 The Orca steps SHALL name `result.outcome.kind` and `result.outcome.sessionId` of the `--json` answer as where the kind and the session id are read.
- Q2 The Orca steps SHALL rename only when the kind is `structured` and a session id is present, passing that id to `--session`.
- Q3 The Orca steps SHALL skip the rename, saying why in one line, for a `terminal` kind, for any other kind and for a missing session id.
- Q4 Every other line `change handoff` prints, its `--json` keys and the desktop steps SHALL stay as they are.
- Q5 The docs SHALL name the same two paths and the same two kinds.

## Scenarios

- S1 (Q1) WHEN the Orca steps are printed THEN step 2 contains `result.outcome.kind` and `result.outcome.sessionId`, and `structured`, and does not use the word `chat` as a value of the kind.
- S2 (Q2) WHEN the steps are printed THEN step 2 holds `chat rename --session <the sessionId from step 1> --name "<slug> · <role>"` and says to run it only when the kind is `structured`.
- S3 (Q3) MODIFIES orca-native-handoff/S9 WHEN the launch outcome is `terminal`, or any kind other than `structured`, or has no `sessionId` THEN step 2 says to skip the rename and to say why in one line, because the rename takes a chat session id and without `--session` renames the current chat.
- S4 (Q1) WHEN the recorded launch answer of the test is read THEN `result.outcome.kind` is `structured` and `result.outcome.sessionId` is a non-empty string, which are the two paths the step names.
- S5 (Q4) WHEN `change handoff` runs inside Orca with the toggle on, off, with no CLI, and in the desktop app THEN everything but step 2 is byte-identical to the output before this change, `--json` has the same keys, and the other Orca steps keep their text.
- S6 (Q5) WHEN `docs/sync.md` and `docs/orca.md` are read THEN each names `outcome.sessionId` and `structured`, and neither says the kind is `chat`.

## Decisions

- D1 Key the step on `structured` and `terminal`, the two kinds Orca documents and a real launch showed. Rejected: keeping `chat`, because no real answer has that kind.
- D2 Any other kind, or no `sessionId`, skips the rename. Rejected: renaming anyway or guessing, because a rename without the right session id renames the chat the agent runs in.
- D3 Only the words change; no code parses the answer. Rejected: having qrtx run the launch and read the answer, because `change handoff` starts nothing (decision D2 of `orca-native-handoff`).
- D4 Pin the paths with a recorded answer in the test. Rejected: calling the real Orca in the test, because a launch starts a real session and costs tokens.
- D5 No terminal rename. Rejected: `orca terminal rename` for a terminal outcome, because it takes a terminal handle, a different id, and a terminal session is not what the launch pins (`--surface chat`).

## Risks

- Orca renames the kind values again → the step says to skip for every kind but `structured`, so the failure is a missed rename, not a wrong one; the recording names the version it came from.
- The recording goes stale unnoticed → it is a note of a real answer, not a live check, and the drift test of `orca-native-handoff` still checks the flags against the installed CLI.
- PRs: one for the change.

Deploy: n/a (printed text and tests; nothing persists).

Rollback: n/a (nothing persists; revert the commit).

## Observed

- Command run on 2026-12-27: `orca agent launch --agent claude --worktree path:<checkout> --surface chat --model claude-sonnet-5-6 --prompt … --json`. The answer's `result.outcome` was `{"kind":"structured","sessionId":"299dac27-1fdb-4e97-bf1b-99608aec4d8f","handle":"structured-agent-session-299dac27-…","tabId":"structured-agent-session-299dac27-…"}`, with `result.receipt.mode` `structured` and `result.prompt.outcome` `journaled`.
- `orca chat rename --session 299dac27-1fdb-4e97-bf1b-99608aec4d8f --name "orca-projects-repos · build" --json` answered `{"ok":true,"result":{"name":"…","applied":true}}`, so that session id is the right `--session`.
- `orca skills get orca-cli` says: "`outcome.kind` is `structured` (a chat) or `terminal`" and "Use `ORCA chat rename --session <sessionId> --name … --json` with the `sessionId` `agent launch` printed; inside a chat, omit `--session` to rename that chat."
- `src/core/handoff.go:661` step 2 reads "Read the new session's id and the kind of outcome from the answer. When the kind is chat, name it: … When it is a terminal, skip this step: …"; that is the only place the word `chat` is used as a kind value. `docs/sync.md` says it more loosely (read "the new chat's session id from the answer", skip "when Orca opened a terminal"), which task 1.3 rewrites too.
- `src/core/cli/handoff_test.go:1265` `TestChangeHandoffOrcaSteps` pins `"When it is a terminal, skip this step"` and the rename line.
- `docs/sync.md` (the "Inside Orca" paragraph) says to read "the new chat's session id from the answer" and to skip the rename "when Orca opened a terminal"; `docs/orca.md` "Hand off to a fresh session inside Orca" says the next session is named `<slug> · build`.
- `orca-native-handoff/S1` says the agent reads the id "from that output"; `orca-native-handoff/S9` says "WHEN the launch outcome is a terminal and not a chat THEN the step says to skip the rename".

## Assumptions

- A `terminal` outcome has no `sessionId` that `chat rename` accepts; Orca's guide says a terminal agent has no id until it first reports.
- The kind `structured` stays Orca's name for a chat across 1.4.x.

## Non-goals

- Parsing the launch answer in qrtx, retrying a launch and renaming a terminal tab.
- Any change to the launch line, the validate step, `--json` or the desktop steps.

## Deferred

- None.

## Tasks

- [x] 1.1 `src/core/handoff.go`: rewrite step 2 of `handoffOrcaSteps` as in S1, S2 and S3; no other line changes. covers S1,S2,S3,S5. verify: `go test ./src/core/cli/ -run 'TestChangeHandoffOrca' -count=1`
- [x] 1.2 `src/core/cli/handoff_test.go`: update the strings `TestChangeHandoffOrcaSteps` pins (its assertion `"When it is a terminal, skip this step"` is the old S3 sentence and changes with it), add `TestChangeHandoffOrcaLaunchAnswer` with the recorded answer of Observed and check that the paths the printed step names are in it, and keep the byte check of the other lines. covers S1,S2,S3,S4,S5. verify: `go test ./src/core/cli/ -run 'TestChangeHandoffOrca' -count=1`
- [x] 1.3 Docs: `docs/sync.md` and `docs/orca.md` name `outcome.sessionId` and `structured`; `changelog.d/orca-handoff-rename-kind.md`. covers S6. verify: `go test ./src/core/ -run TestOrcaDocs -count=1` and `grep -c structured docs/sync.md docs/orca.md`

## Validate

- [x] V1.1 `go test ./src/core/cli/ -run 'TestChangeHandoffOrca' -count=1` covers S1,S2,S3,S4,S5
- [x] V1.2 `go test ./src/core/ -run TestOrcaDocs -count=1` covers S6
- [x] V1.3 manual: in an Orca session with `handoff_in_app: true`, run `qrtx change handoff` and read step 2 covers S1,S2,S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, finished with `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name one test pattern each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → one file per edit, tests in separate calls.
- C5 Rule 5: Long test runs go in the background → every test here is a targeted `-run`.
- C6 Rule 6: Leave no empty or useless folders → no folder is made; the worktree is removed by `qrtx change cleanup` after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → one go-ahead after this plan.
- C8 Rule 9: Sync the base before the PR → the branch is cut from `origin/main` and synced before the PR.

## Review

- R1 A4,Q5,S6 the old wording was said to live only in `src/core/handoff.go:661`, while `docs/sync.md` also says "the new chat's session id from the answer" and "skipped when Orca opened a terminal" → Observed now says so, and task 1.3 rewrites that sentence of `docs/sync.md` with `docs/orca.md`.
- R2 Q4,S3 the test pins the old terminal sentence → task 1.2 names that assertion as changing with S3.
- R3 Q5,S6 `docs/orca.md` never says `kind is chat` but lacks `outcome.sessionId` and `structured` → not a conflict because the gap is missing text, and task 1.3 adds both words.
- R4 Rule 8 is not touched → not a conflict because the change handles no credential.

## Gaps

- G1 Gaps the recorded answer holds a real session id of this machine → applied: task 1.2 keeps the id as an opaque string and the test only checks that it is non-empty.
- G2 Oversights the step text for the validate role (step 4) says to read the PR number "from that chat" → none: it does not use the kind or the id, so it stays as it is (Non-goals).
- G3 Improvements the drift test of `orca-native-handoff` checks flags only, not the answer shape → deferred: a live check starts a session (D4); the recording is the pin.
- G4 Opportunities the same wording check for `orca-projects-repos` and `orca-automations` steps → none: neither prints a rename step.
