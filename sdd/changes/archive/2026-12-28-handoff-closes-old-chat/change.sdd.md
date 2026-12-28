```change
name: handoff-closes-old-chat
status: complete
packages: []
issues: ["kaneo:eurk4jr6cm2vvizd97n5jds5"]
```

## Why

Inside Orca, with `handoff_in_app: true`, a handoff starts the replacement chat but leaves the old one open, because the close step (`qrtx orca close-self`) runs only when "the user's go-ahead named archiving". The go-ahead of Rule 7 only has to name push and PR, and no skill asks about archiving, so the step is skipped unless the user volunteers the word. Idle chats pile up during multi-change work. The close of a finished Orca chat loses nothing: `orca agent read` still reads it. The chosen approach is a `handoff_close` setting (`always`, `ask`, `never`) whose default closes, so no extra question is needed; `ask` keeps today's rule for users who want it. The context-size hook also names one change for a session that worked several, so the same fix makes it stop guessing.

## User request

{: id="user-request"}
Handoff closes old chat

Started from qrtx change `handoff-closes-old-chat`.

Report (qrtx v0.11.95, `handoff_in_app: true`, Orca): after a handoff starts a replacement session the old chat stays open. Step 3 of the Orca handoff steps closes it only when the go-ahead named archiving, and no flow asks about archiving. Related: a root working on several changes got context-size prompts for one change (`cell-recycling`) pointing at a builder's worktree; there is no config key for closing behaviour; a child that hands back cannot close itself; Orca has no CLI call to close another chat. Suggested: ask archiving with push and PR or add `handoff_close: always|ask|never`; let a session that handed off and finished close itself; make the hook name the session's own change or skip it; document the rule in the sdd-apply skill and the handoff output.

Tracker: `kaneo:eurk4jr6cm2vvizd97n5jds5` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/eurk4jr6cm2vvizd97n5jds5)

## Acceptance

- In Orca with `handoff_in_app: true` and no `handoff_close` set, a handoff whose start steps worked ends with the old chat closed, with no question about archiving.
- `qrtx config set handoff_close ask` brings back today's rule (close only when the go-ahead named archiving) and `never` leaves the old chat open; a bad value is refused.
- The close never runs before the new session started, never closes a chat that still has a step to do (the validate chat waits for the PR link), and never touches a Claude desktop session.
- A session that worked on more than one active change gets no context-size line that names one of them.
- The sdd-apply skill, the handoff output and `docs/` state the rule.

## Requirements

- Q1 `handoff_close` SHALL accept `always`, `ask` and `never`, default `always` when unset, and refuse any other value.
- Q2 The Orca handoff steps SHALL close the old chat under `always` once the start steps worked, SHALL close it only when the go-ahead named archiving under `ask`, and SHALL leave it open under `never`.
- Q3 The close SHALL stay after the step that still needs the chat (the PR link of a validate handoff) and after a stopped or refused step.
- Q4 A session that has handed off and reported SHALL close itself in Orca under `always`, because Orca has no parent to close it and no call closes another chat.
- Q5 The context-size hook SHALL name a change only when the session's claims resolve to exactly one active change.
- Q6 The desktop steps and the rule that a desktop child archives nothing SHALL stay as they are.
- Q7 The skills and docs SHALL state the setting and its default.

## Scenarios

- S1 (Q1) WHEN `handoff_close` is unset THEN `qrtx config get handoff_close` prints `always`; `config set handoff_close ask` and `never` are stored; `config set handoff_close maybe` exits non-zero and changes nothing.
- S2 (Q2) WHEN `qrtx change handoff` prints Orca steps with `handoff_close` unset or `always` THEN step 3 closes the chat with `qrtx orca close-self` when step 1 succeeded and step 2 succeeded or was skipped for a terminal kind or a missing sessionId, with no mention of archiving.
- S3 (Q2) WHEN `handoff_close` is `ask` THEN step 3 closes only when the go-ahead named archiving, and otherwise says the chat stays open (today's text).
- S4 (Q2) WHEN `handoff_close` is `never` THEN step 3 says the chat stays open and prints no close-self command.
- S5 (Q3) WHEN the role is validate THEN step 3 still says not to close yet, and the last step closes only after the PR is linked and steps 1 and 2 succeeded: under `always` always, under `ask` only when the go-ahead named archiving, and under `never` not at all.
- S6 (Q3) WHEN a launch step fails or Orca refuses it THEN the printed steps still say no later step runs, the close included.
- S7 (Q2) MODIFIES orca-close-chat/S14 WHEN `handoff_chain` is on THEN the chain's last step closes under `always` only when the chain ended without stopping and the change is archived (as today, minus the go-ahead); under `ask` it also needs the go-ahead named archiving; under `never` it does not close.
- S8 (Q4) WHEN a build or validate session started by an Orca handoff finishes with its report THEN the prompt it was started with tells it to close itself as its last act under `always` and not under `ask` or `never`.
- S9 (Q5) WHEN a session's claims, released or not, resolve to two or more distinct active (root, slug) pairs, or a card linked by several changes disagrees with the one found, THEN `SessionChange` returns no change; the context-size line then prints only its ceiling wording with no handoff command, and `qrtx change compact` and the rotate hook write no handoff for it.
- S10 (Q5) WHEN the claims resolve to one active pair (several task keys of one slug count once), or to one active and one archived change, THEN `SessionChange` returns that active pair (an archived claim older than an active one does not hide it); WHEN the newest claim is archived and the branch names no active change THEN it returns none, as before.
- S11 (Q6) WHEN the entrypoint is `claude-desktop` THEN the steps are as before: archive with the session tool only when the go-ahead named archiving.
- S12 (Q7) WHEN the installed sdd-apply skill and the docs are read THEN each names `handoff_close` and its default.

## Decisions

- D1 The key is `handoff_close` with `always`, `ask`, `never`, default `always`. Rejected: asking about archiving in the go-ahead, because Rule 7 allows one go-ahead naming push and PR and a second word nobody is asked for is the reported bug; rejected: default `ask`, because it keeps the reported pile-up for everyone who does not set the key.
- D2 The default closes only in Orca, through `qrtx orca close-self`, which keeps the chat readable and refuses an id that is not a chat. Rejected: closing desktop sessions, because archiving there needs the user's approval for each one and Q6 keeps it.
- D3 The key governs only the session's own chat. Rejected: a root closing its children, because Orca has no call to close another chat (observed in the report) and the earlier change `orca-close-chat` D16 chose self-close for that reason.
- D4 A child that handed back in Orca closes itself through the same step, written into the prompt it is started with. Rejected: a separate "child" rule, because Orca relays no reports and every Orca session is a root for starting sessions (`src/core/handoff.go:731`).
- D5 `SessionChange` returns no change when the session's claims resolve to more than one distinct active change. Rejected: keeping the newest claim, because a root that released its claims to start builders is named for whichever claim is newest, the reported `cell-recycling` case. Rejected: skipping the hook, because the context line without a change name still tells the user the context is large.
- D7 Under `always` the chain's closing step keeps both of its conditions (the chain ended without stopping and the change is archived) and drops only the go-ahead. Rejected: dropping the archived condition, because in worker mode `RunChain` waits for the validate worker's report before it returns (`src/core/handoff_chain.go:384-390`, `:601-625`), so the condition holds on a good run and guards the case where the validate worker reported without archiving; with `--keep` the chain returns when validate starts and the chat then stays open, as today.
- D8 `SessionChange` itself becomes the multi-change check, so every caller (`rotation.go`, `compact.go`, `rotate.go`) goes quiet or generic for a session with two changes. Rejected: a second function only for the context line, because a handoff written for a guessed change is the reported fault and two pickers would disagree.
- D6 This reverses the condition of `orca-close-chat` D16 and S14 ("closing step conditioned on the go-ahead naming archiving") for the default, and `ask` keeps it. Rejected: leaving that condition as the only behaviour, because no flow asks the question, so the close never ran, which is the reported bug.

## Risks

- A default of `always` closes a chat the user wanted to keep reading → the chat stays readable with `orca agent read`, `never` opts out, and the close waits 15 seconds after the last message (`src/core/orca_close.go` `closeSelfDelay`).
- The close fires after a step that silently failed → the steps keep the condition "steps 1 and 2 succeeded", checked in S5 and S6.
- A root that legitimately works two changes loses the change name, the handoff command in the ceiling line and the automatic handoff file → the line still prints its ceiling wording and the user can run `qrtx change handoff --change <slug>` by hand (S9); the event log is trimmed, so older claims may be missed (best effort).

PRs: one for the change

Deploy: ship the binary and run `qrtx update` so the installed skills agree; an old binary ignores `handoff_close`, and a new binary with an old skill only changes the printed steps.

Rollback: n/a (the key is read when a handoff is printed and nothing persists; removing it from `.sdd.yaml` restores the default).

## Observed

- `src/core/handoff.go:704`, `:716` and `:729` condition the close on "the user's go-ahead named archiving"; `src/core/handoff.go:693` defines the close command; `:731` says Orca sessions are roots for starting sessions.
- `src/core/skills/sdd-apply/SKILL.md:29` says a go-ahead that named archiving covers archiving each child and a replaced session; it never asks the user to name archiving, and Rule 7 (`sdd/constitution.md:70`) lets the go-ahead name only push and PR.
- `qrtx config get handoff_close` prints `qrtx: unknown key "handoff_close"` (v0.11.95), so the key does not exist; `src/core/config_options.go:159` and `:204` show how `handoff_in_app` and `handoff_chain` are declared with `enumOption`.
- `src/core/handoff.go:122` `SessionChange` walks `sessionClaims` newest first (`:250`, sorted by time) and returns on the first claim that resolves (`:151`, `:172`), so a session with claims on several changes is named for the newest.
- `src/core/cli/rotation.go:325` takes the change from that pick for the rotation line; `src/core/cli/compact.go:27`, `:60` and `src/core/cli/rotate.go:63` call it too, and `src/core/rotation.go:225` prints only the ceiling line when the slug is empty.
- Cold review: the claim loop returns at the first resolving claim (`src/core/handoff.go:151`, `:172`), so distinct changes need a loop that collects every resolution.
- `qrtx change propose-context` (with `packages:` filled) printed no `existing_behaviour` for these packages; the archived promises read by hand are `orca-close-chat/S14` and `D16` (reversed here, marked on S7 and in D6), and `parent-handback/S5` and `archive-confirmed-phases/S3` (desktop archiving, unchanged by Q6).
- `src/core/handoff.go:488-502` passes one `prompt` to the desktop steps, the Orca steps and the launch lines (`:631`), so the closing sentence cannot go into `prompt` itself.
- `src/core/orca_close.go:40` `closeSelf` closes only the id in `ORCA_AGENT_SESSION_ID` and only when `orca agent list` shows it as a chat.
- `docs/orca.md:89`, `docs/sync.md:109` and `docs/config.md:21` state the go-ahead condition.
- Not observed here: the report's `cell-recycling` run. Its cause is read from the code above, not reproduced.

## Assumptions

- The reporter's wish is that finished chats close without a new question; `ask` stays for anyone who wants the old rule.
- A session that handed off has nothing left to do in its chat once the report is sent.
- `qrtx orca close-self` keeps working as described in the report.

## Non-goals

- Closing another chat from a root: Orca has no CLI call for it.
- Changing archiving of desktop sessions or the `mcp__ccd_session_mgmt__archive_session` rules.
- Changing `worker-release` of chain workers (`orca-close-chat` D9).

## Deferred

None.

## Tasks

- [x] 1.1 `src/core/repoconfig.go` and `src/core/config_options.go`: add `handoff_close` (`always`, `ask`, `never`, default `always`) next to `handoff_chain`, with the resolver and the refusal of other values; list it in the setup wizard and the `config` usage text (the wizard tests `src/core/cli/wizard_test.go` and `src/core/cli/wizard_global_test.go` count its question; `src/core/repoconfig_test.go` pins the key). verify: `go test ./src/core -run 'TestHandoffCloseConfig|TestRepoConfig' -count=1`, covers S1
- [x] 1.2 `src/core/handoff.go`: `handoffOrcaSteps` takes the mode; step 3 (and the chain's and validate's closing steps, the last one repeating the condition that steps 1 and 2 succeeded) closes under `always`, keeps the archiving condition under `ask`, and prints no close under `never`; the closing sentence of Q4 is appended to the prompt only inside `handoffOrcaSteps` (the `launch` it builds), never to `HandoffPrompt`, `HandoffPromptFor` or the desktop and plain launch lines at `handoff.go:500` and `:631`, which share `prompt`; add a desktop and a plain-launch assertion that the prompt has no closing sentence. Update `src/core/handoff_orca_close_test.go`, `src/core/cli/handoff_test.go`, `src/core/cli/handoff_chain_test.go`. verify: `go test ./src/core ./src/core/cli -run 'TestHandoffOrca|Handoff|Chain' -count=1`, covers S2,S3,S4,S5,S6,S7,S8,S11
- [x] 1.3 `src/core/handoff.go` `SessionChange`: collect every resolution of the session's claims (task keys of one slug count once, an issue key linking several changes keeps today's branch pick, roots compared by canonical path), and return none when there are two or more distinct active pairs. Add S9 and both S10 cases to its test, and the two-change ceiling line and compaction to `src/core/cli/rotation_test.go`. verify: `go test ./src/core -run 'SessionChange' -count=1`, covers S9,S10
- [x] 1.4 Text: `src/core/skills/sdd-apply/references/handoff.md` (the go-ahead line and the Orca child rule; the core `SKILL.md` was slimmed and holds neither), `src/core/skills/sdd-archive/SKILL.md`, `docs/orca.md`, `docs/sync.md`, `docs/config.md`, and the fragment `changelog.d/handoff-closes-old-chat.md` (this repo's changelog rule); update `src/core/skills/skills_test.go` pins. verify: `go test ./src/core/skills -count=1`, covers S12

## Validate

- [x] V1.1 `go test ./src/core -run 'TestHandoffCloseConfig|TestRepoConfig|TestHandoffOrca|TestSessionChange' -short -count=1`, covers S1,S2,S3,S4,S5,S6,S7,S9,S10
- [x] V1.2 `go test ./src/core/cli ./src/core/skills -run 'TestChangeHandoffOrca|TestChainCmd|TestHandoff|TestRotationSessionChange|TestSkills|TestWizard' -short -count=1`, covers S8,S11,S12

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan was made with `/sdd-propose` and is built with `/sdd-apply`.
- C2 Rule 2 (plan, code and archive in one PR) → `PRs: one for the change`; the archive travels in the same PR.
- C3 Rule 3 (Validate lines are targeted) → V1.1 and V1.2 name `-run` filters, not the whole suite.
- C4 Rule 7 (one go-ahead) → D1 adds no second question; the default closes under the go-ahead naming push and PR.
- C5 Rule 5 (long test runs in the background) → only targeted tests are run, none long.

## Review

- R1 Q5, D5, S9, K3 `SessionChange` also feeds `compact.go` and `rotate.go`, and an empty slug prints only the ceiling line → applied: D8, S9 and K3 name every caller and the generic ceiling wording.
- R2 S9, S10 the claim loop returns at the first resolving claim and an archived newest claim returns none → applied: S9 and S10 speak of distinct active (root, slug) pairs, S10 keeps the none case, task 1.3 collects every resolution.
- R3 S7, A1 the reviewer said the chain ends once validate starts, so "the change is archived" rarely holds → applied the other way: the code shows the chain waits for the validate worker in worker mode, so D7 and S7 keep the condition and drop only the go-ahead; with `--keep` the chat stays open as today.
- R4 S5, K2 the validate close did not repeat the success condition or cover `ask` and `never` → applied: S5 and task 1.2.
- R5 A3, Q2, S2 close before the session starts → not a conflict because step 3 is gated on step 1 and a non-zero exit stops the later steps; a skipped step 2 now counts as success in S2.
- R6 S5, S7 validate and chain paths → not a conflict beyond R3 and R4, since the chain applies to the build role only.
- R7 S8 the prompt text → not a conflict because no cited code contradicts it.
- R8 C1 to C5 constitution → not a conflict because Rules 6 and 9 are untouched.

## Gaps

- G1 Tasks the setup wizard and `qrtx config` help list handoff keys, and task 1.1 does not name them → applied: task 1.1 also updates the wizard and the key list in the `config` usage text, checked by `src/core/cli/config_test.go`.
- G2 Acceptance the reporter's second ask, a child that finishes closing itself, is covered only through the started prompt (S8), not for a session no handoff started → none: such a session has no handoff step to carry the rule, and Non-goals keeps desktop archiving unchanged.
- G3 Opportunities a root cannot close its children (Orca has no call) → deferred: Non-goals; revisit when Orca adds `chat close`.
