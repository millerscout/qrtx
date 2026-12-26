```change
name: sessions-by-role
status: complete
packages: []
issues: ["kaneo:l32k6pjaihw3v1xhouw5dh2n"]
```

## Why

A handoff today ends with a terminal command (`cd <worktree> && claude '<prompt>'`) that the agent offers the user, even when the agent runs inside the Claude desktop app and could start the session there itself. Each handoff also leaves the old session open, so one change leaves a row of sessions behind. And one session still plans, builds and validates a change, although each of those jobs starts from files on disk (the plan and `handoff.md`) and gains nothing from the earlier conversation.

Chosen approach: `qrtx change handoff` stays the one place that says how the next session starts. When it runs inside the desktop app it prints the steps the agent does itself: start the session in the same checkout, move it to top level, archive the session that handed off. The skills stay free of host words and say only "follow what the command prints". The same command gets a role, so the planner hands off to a builder and the builder to a validator.

## User request

{: id="user-request"}
Sessions by role: one session plans the change (/sdd-propose), a fresh one builds it (/sdd-apply), and a fresh one valid…

Sessions by role: one session plans the change (`/sdd-propose`), a fresh one builds it (`/sdd-apply`), and a fresh one validates and archives it (`finish-apply`, `/sdd-archive`), each starting from the plan and `handoff.md`. Needs its own change: lines at the end of propose and after `finish-apply` that ask for the handoff, and skill text for the three roles. Asked by the user on 2026-12-20, after this plan was accepted.

Deferred from qrtx change `rotation-phase-boundary`.

Tracker: `kaneo:l32k6pjaihw3v1xhouw5dh2n` (http://localhost:5173/dashboard/workspace/Z0qy5G6a2TR5idns1vpSGElLQhc6vSkT/project/ku3moxj5q9g4xqo5dxavg9zn/task/l32k6pjaihw3v1xhouw5dh2n)

Added by the user on 2026-12-21, after the first handoffs under `rotation-phase-boundary`: "i noticed that it tries to create a new session on a terminal, but it should create a session in the current ide", "also archive the session that creates the session so we dont have infinite sessions open", and earlier "we should have a session for plan one to build and one to validation archive".

## Acceptance

- In the Claude desktop app, when a handoff is due, the agent starts the fresh session in the app, in the same checkout, with the handoff prompt. The user is not handed a terminal command.
- Once the fresh session has started, the session that handed off is in the app's Archived list, and the fresh one is a top-level session. When the app refuses that, the old session stays open and says why in one line.
- Outside the desktop app a handoff reads as it does today: the prompt and the terminal launch lines.
- In the desktop app a phased change runs in three sessions: the one that planned it, a fresh one that builds it, and a fresh one that validates it, archives it and opens the PR. Each starts from the plan and `handoff.md`.

## Requirements

- Q1 `qrtx change handoff` SHALL print, when it runs inside the Claude desktop app, the steps by which the agent starts the fresh session itself and then archives its own session.
- Q2 `qrtx change handoff` SHALL print outside the desktop app, for the default role, exactly what it prints today.
- Q3 `qrtx change handoff` SHALL take a role for the next session, `build` (the default) or `validate`, and print the prompt of that role.
- Q4 The phase and ceiling rotation lines SHALL tell the agent to start the fresh session the way the handoff command's output says, and no longer to give the user the prompt.
- Q5 The bundled skills SHALL hand a phased change from the planning session to a build session and from the build session to a validate session where the handoff command lists steps for starting a session, and SHALL keep one session where it lists none.
- Q6 The handoff steps SHALL archive a session only after its successor has started and been moved to top level, and SHALL leave the session open, with the reason in one line, when a step is refused.
- Q7 The docs SHALL describe the in-app handoff, the roles, and the cases where the old session stays open.

## Scenarios

- S1 (Q1) WHEN `qrtx change handoff` runs with `CLAUDE_CODE_ENTRYPOINT=claude-desktop` THEN stdout has the file path and the prompt as today, then a block that tells the agent to start the session itself and names, in this order, `mcp__ccd_session__start_session` with what the call needs (the worktree folder, `use_worktree` false and the words that it is this checkout and not a new worktree, a fresh context, the prompt, a background of the change and its files, and the `user_asked` start only when the user's go-ahead for this change named starting its sessions, otherwise a proposal card and no archive), `mcp__ccd_session_mgmt__detach_session` for the new session, and `mcp__ccd_session_mgmt__archive_session` with `self`; the launch lines follow under a line that says they are for when the session could not be started; no process is started.
- S2 (Q1,Q2) WHEN `--json` is passed inside the desktop app THEN the object has `path`, `prompt` and `launch` as in session-rotation/S13 plus `app` with `host` `claude-desktop`, `folder` and `steps` (a list of strings); WHEN it is passed outside the app THEN the object has no `app` key.
- S3 (Q2) WHEN `CLAUDE_CODE_ENTRYPOINT` is unset, empty or another value such as `cli`, and no `--role` is given THEN stdout is byte for byte what session-rotation/S12 describes: path, prompt, one line per agent CLI found, or "paste it into a new session".
- S4 (Q3) WHEN `--role validate` is passed THEN the prompt names `sdd/changes/<slug>/handoff.md`, `qrtx change finish-apply --change <slug>` and `/sdd-archive <slug>`, says the tasks are built, and every launch line carries that prompt; WHEN `--role build` or no `--role` is passed THEN the prompt is the one of today (`/sdd-apply <slug>`).
- S5 (Q3) WHEN `--role plan`, another unknown role, or `--role` with no value is passed THEN the command exits non-zero, the error names `build` and `validate`, and `handoff.md` is neither created nor changed.
- S6 (Q4) MODIFIES rotation-phase-boundary/S4 and rotation-phase-boundary/S6 WHEN the ceiling line or the phase line is due for a picked change THEN the line asks to run `qrtx change handoff --change <slug>`, fill the Notes, start the fresh session when the command's output lists the steps for that, otherwise give the user the prompt it prints, and stop, and no longer tells the agent to give the user the prompt in every case; WHEN the prepare line, the compacted line or the line without a picked change (session-rotation/S8) is due THEN it is byte for byte what it is today.
- S7 (Q5) MODIFIES rotation-phase-boundary/S17 WHEN the bundled skills are installed THEN `sdd-apply` says, for the phase and ceiling lines, to finish the task in hand, not start the next task or phase, run `qrtx change handoff --change <slug>`, fill the Notes, and then follow the command's output: do the steps it lists for starting the session, or, when it lists none, give the user the prompt and the launch lines; then stop. It no longer says "The user starts the fresh session; do not start one yourself".
- S8 (Q5) WHEN the bundled skills are installed THEN `sdd-propose` says that after the go-ahead, for a change with phases, the planning session writes `accepted` on each roadmap line, runs `qrtx change handoff --change <slug>`, writes in the Notes that the go-ahead was given and what it named, and follows the steps the command lists for starting the build session; and `sdd-apply` says that when every task of a phased change is ticked the session runs `qrtx change handoff --change <slug> --role validate`, fills the Notes and follows the listed steps, and that a session started with the validate prompt begins at the critic step, does finish-apply, the archive and the PR, fixes what those checks find, and adds `--role validate` to the handoff command when a rotation line asks it to hand off.
- S9 (Q5) WHEN the bundled skills are installed THEN `sdd-propose` and `sdd-apply` both say that when the handoff command lists no steps for starting a session, or the change has no phases, the session ignores the rest of that output and carries on as before this change: `sdd-propose` ends by suggesting `/sdd-apply`, and `sdd-apply` goes on to its critic step in the same session.
- S14 (Q5) WHEN the bundled skills are installed THEN `sdd-apply` says that when it is run in the session that wrote the plan of a phased change, that session hands off to a build session as `sdd-propose` describes instead of building, where the handoff command lists steps.
- S10 (Q6) WHEN the handoff runs inside the desktop app THEN its block says: archive this session only after the new session has started and was moved to top level; when the move to top level is refused, do not archive, because the new session works in this session's folder; when any step is refused or a tool is missing, say which step and why in one line and do not retry or work around it; when the user denies or does not answer the app's approval of the archive, the session stays open; when the session could not be started, give the user the prompt and the launch lines; and when this session is continued after the handoff, it does no work and says in one line that the change continues in the other session. `sdd-apply` and `sdd-propose` tell the agent to obey those conditions.
- S11 (Q6) manual: WHEN a session in the desktop app, working in a folder the app did not create as a worktree, runs the built `qrtx change handoff` on a scratch change and follows the steps it prints THEN the app shows a new top-level session in that folder whose first turn reads `handoff.md`, and the session that handed off is in the Archived list; no terminal command was shown to the user.
- S13 (Q5) WHEN the bundled skills are installed THEN `sdd-propose` and `sdd-apply` say to release the session's claims (`qrtx sync claim <key> --release`) before following the steps that start the next session, so that session's own claim does not fail against a session that is still alive.
- S12 (Q7) WHEN `docs/sync.md` is read THEN "Session rotation" says what the handoff prints inside the desktop app and outside it, has a "Sessions by role" part naming the three sessions and where each starts, and says when the old session stays open (the app refused, or the session works in a worktree the app made for it); `README.md` shows `--role` on the `qrtx change handoff` row.

## Decisions

- D1 The host-specific steps live in the output of `qrtx change handoff`; the skills say only to follow that output. Rejected: naming the app's tools in the skill text because the skills ship to every host, `TestSkillsHaveFrontmatterAndNoHostNames` keeps host words out of them, and an agent on another host would read steps it cannot do. Rejected: a hook that starts the session because qrtx hooks are processes and cannot call the app's tools.
- D2 The command knows it runs in the desktop app from `CLAUDE_CODE_ENTRYPOINT=claude-desktop` in its environment. Rejected: a flag the agent passes because the agent would have to decide what the command is meant to tell it. Rejected: printing the steps everywhere because a terminal session has no such tools.
- D3 The session that hands off archives itself (`session_id` `self`), after it has started the new session and moved it to top level. Rejected: the new session archives the one that started it because the new session is a side session of the old one: the app archives a session's side sessions with it and refuses while one of them is working, so the new session would be archiving itself.
- D4 The new session works in the same checkout, never in a new worktree. Rejected: a worktree per session cut from a local commit because the uncommitted plan and `handoff.md` would not be in it, each handoff would add a branch, and `PickChange` matches the change by branch name.
- D5 When the app refuses the move to top level or the archive, the old session stays open and says why; nothing is retried, stopped or deleted. This is the case of a session that works in a worktree the app made for it: the new session shares that worktree, the app does not move such a session to top level, and archiving the old one would remove the folder. Those sessions go when the user archives the first one, and the validate session says so in one line after it opens the PR. Rejected: archiving anyway once the new session is idle because the app removes the worktree with the session.
- D6 The role is an explicit `--role build|validate`, default `build`. Rejected: deriving it from the open tasks because Validate lines are checkboxes too, and the compaction hook writes `handoff.md` without knowing what comes next.
- D7 The role handoffs happen only where the command lists steps (the desktop app) and only for a change with phases. Elsewhere, and for a one-task change, one session does the whole change as today. Rejected: stopping at each role boundary on every host because a terminal user would paste a prompt twice per change for no gain; rejected for one-task changes because three sessions cost more than the one edit.
- D8 The validate session does steps 5 to 7 of `sdd-apply`: the critic, `finish-apply`, `/sdd-archive`, the base sync, push and PR. The build session does steps 1 to 4: it stops when its last task is ticked and the Validate commands exist. The validate session runs them through `finish-apply`, ticks the Validate lines, and fixes what the checks find itself. Rejected: the build session runs `finish-apply` and hands off after it (the wording of the tracker card) because the check would then be run by the session that wrote the code, which is what a fresh session is meant to replace.
- D9 The planning session writes `accepted` on the roadmap and records the go-ahead in the Notes of `handoff.md`. Rejected: leaving it to the build session because the go-ahead is given in the planning session's conversation, which the build session never sees.
- D10 `handoff.md` itself does not record the role. Rejected: a `Next session:` fact because the compaction hook rewrites the facts with no role and would turn a validate handoff back into a build one.
- D11 The one go-ahead of a change names starting and archiving its sessions next to push and PR; `sdd-propose` asks for it in those words and records it in the Notes, and the steps start a session without a card and archive only under such a go-ahead. Rejected: starting and archiving on the rotation line alone because the app starts a session without asking only when the user asked for it, and archives only a session the user agreed to archive.

## Risks

- This branch is cut from `rotation-phase-boundary` (PR millerscout/qrtx#240, open). It edits the same lines and skill text → #240 merges first; this branch is then rebased onto `main`, and its PR is opened only after that.
- The app's tool names or its archive rules change → the steps are one block of text in `src/core/handoff.go`, and every step has a refusal path that ends with the session open and the user holding the prompt.
- The app may treat the start as not asked for by the user and show a card instead of starting the session → the block says to give the user the prompt and launch lines when the session could not be started, and not to archive.
- Whether the app archives a session that has uncommitted files in a plain folder is not known from its tool text → task 1.1 tries it before any code is written and stops for the user when it is refused.
- A desktop app version that does not set `CLAUDE_CODE_ENTRYPOINT` → the command prints what it prints today, and the agent gives the user the prompt.
- An installed skill older than the binary still says "do not start one yourself" while the command lists steps → `qrtx update` installs both together; until then the agent gives the user the prompt, as today.

PRs: one for the change

Deploy: n/a (one binary with its skills embedded; `qrtx update` installs both, and no other process reads the new output)

Rollback: n/a (nothing persists: `handoff.md` keeps its format, and reinstalling the earlier release restores the earlier text)

## Observed

- `src/core/handoff.go:78` builds the one prompt (`/sdd-apply <slug>`); `src/core/handoff.go:232` builds the launch lines: an Orca line when its CLI is found and `cd <worktree> && claude '<prompt>'` when `claude` is on `PATH`. `WriteHandoff` (`src/core/handoff.go:87`) has two callers: the command (`src/core/cli/cli.go:534`) and the compaction hook (`src/core/cli/compact.go:37`), which prints no launch lines.
- `src/core/cli/cli.go:510` parses `--change`, `--session` and `--json` and rejects anything else; `src/core/cli/cli.go:541` prints "wrote …", the prompt, one line per launch entry, or "No agent CLI found on this machine: paste it into a new session."
- `src/core/rotation.go:205` (ceiling) and `src/core/rotation.go:220` (phase) end with "give the user the prompt it prints for a fresh session, and stop"; `src/core/rotation.go:203` is the line without a picked change. `src/core/cli/rotation.go`, `src/core/cli/rotate.go` and `src/core/cli/compact.go` only carry those lines and need no edit.
- `src/core/skills/sdd-apply/SKILL.md:41` ends "The user starts the fresh session; do not start one yourself."; `src/core/skills/sdd-archive/SKILL.md:16` tells the user to start the next change in a new session; `src/core/skills/sdd-propose/SKILL.md:109` ends by suggesting `/sdd-apply`. `src/core/skills/skills_test.go:85` (`TestSkillsMentionHandoff`) pins "The user starts the fresh session", and `src/core/skills/skills_test.go:65` forbids host words in skills.
- `docs/sync.md:53` to `docs/sync.md:62` hold the table and the example lines with "give the user the prompt"; `docs/sync.md:94` says "It starts nothing; you open the session."; `README.md:65` is the `qrtx change handoff` row.
- In a session of the desktop app (version 19.9903.1) on 2026-12-21, `env` showed `CLAUDE_CODE_ENTRYPOINT=claude-desktop`.
- The app's own text for its tools, read on 2026-12-21 and not exercised: `mcp__ccd_session_mgmt__archive_session` takes `session_id` `self` ("the conversation ends after this tool result"), cleans up the session's worktree by default, archives its side sessions that share its worktree or have finished, refuses while such a side session is working, refuses a session that holds unsaved changes, is pinned or is open on screen without the user's approval, and asks the user to approve each call outside auto and bypass modes. `mcp__ccd_session_mgmt__detach_session` moves a session this session started to top level so it is not archived with it, and refuses a side session that shares another session's worktree. `mcp__ccd_session__start_session` starts a session in the same folder with `use_worktree` false, or in another folder with `cwd`.
- `qrtx change list` on this branch shows a second active change (`docs-page-ux`), so `PickChange` without `--change` fails here; the handoff prompts name the slug.

## Assumptions

- The app behaves as its tool text says. Only task 1.1 exercises it.
- "Unsaved changes" in the archive tool's text means changes in a worktree the app would remove, not uncommitted files in a plain folder. Task 1.1 checks it.
- `CLAUDE_CODE_ENTRYPOINT` is `claude-desktop` only in sessions of the desktop app.
- The user's go-ahead for a change covers starting its build and validate sessions (Rule 7 names "starting the implementation session") and, when it says so, archiving the sessions that hand off (D11).
- The validate session is the last of a change and holds its PR, so it is not archived by this change.

## Non-goals

- Archiving the old session when it works in a worktree the app made for it (D5). It stays open; the acceptance bullet on archiving says so.
- Archiving the validate session after the PR. The app has its own setting for archiving a session when its PR closes.
- Starting sessions from hooks, or on hosts other than the Claude desktop app (Orca keeps its launch line).
- Role handoffs for one-task changes and for terminal sessions (D7).
- Changing when the rotation lines appear.

## Deferred

- Let `PickChange` match a branch that contains the slug (the app names branches `<prefix>/<slug>-<suffix>`), so rotation lines name the change when several are active.
- The ceiling line of a session with no picked change still asks the user for a fresh session; starting it in the app needs a prompt that is not a handoff.

## Tasks

### Phase handoff command
{: id="phase-01" status="accepted" file="phases/01-handoff-command.md"}

### Phase skills
{: id="phase-02" status="accepted" file="phases/02-skills.md"}

### Phase docs
{: id="phase-03" status="accepted" file="phases/03-docs.md"}

## Validate

- [ ] V1.1 `go test ./src/core/cli -run 'TestChangeHandoff' -count=1` covers S1,S2,S3,S4,S5,S10
- [ ] V1.2 `go test ./src/core/cli -run 'TestRotationAdvice|TestRotationPhase|TestRotateHook' -count=1` covers S6
- [ ] V2.1 `go test ./src/core/skills -run 'TestSkillsMentionHandoff|TestSkillsByRole|TestSkillsHaveFrontmatterAndNoHostNames' -count=1` covers S7,S8,S9,S10,S13,S14

## Constitution

- C1 Rule 1 → this plan is written with `/sdd-propose` and passes `qrtx change finish-propose` before any code changes; the build uses `/sdd-apply` and `/sdd-archive`.
- C2 Rule 2 → the plan stays uncommitted on this branch until the code is ready; plan, code and archive go in one PR (the `PRs:` line), opened after #240 merges (Risks).
- C3 Rule 3 → V1.1, V1.2 and V2.1 each name a `-run` filter in one package.
- C4 Rule 4 → the tasks edit files with the Edit tool; each `verify:` is its own command, never chained to an edit.
- C5 Rule 6 → task 1.1 archives the two scratch sessions it starts and removes its scratch project; D4 adds no worktree.
- C6 Rule 7 → one go-ahead covers scope, the build and validate sessions, push and PR; D9 has the planning session write `accepted` and record the go-ahead in the Notes so the later sessions do not ask again.
- C7 Rule 9 → the validate session runs `qrtx change sync-base` after the archive commit when `pr_sync` is set (D8 keeps step 8 of `sdd-archive` with it).

## Review

- R1 S1,Q1 the start call needs more than a folder and a prompt (who asked, a fresh context, a background), and at a rotation line nobody asked → S1 and task 1.3 name them; D11 ties the start without a card to a go-ahead that named the sessions.
- R2 D3,Q6 the app archives only a session the user agreed to archive and may ask for approval → D11: the go-ahead names archiving; S10 covers a denied or unanswered approval.
- R3 D5 in a worktree the app made, neither the move nor the archive works, so the three sessions stay open → D5 kept, named in Acceptance and Non-goals; the validate session tells the user that archiving the first session removes all; put to the user with the go-ahead.
- R4 S11 task 3.2 ran in an app worktree and task 1.1 before the command existed, so nothing proved the plain-folder handoff through the command → task 3.2 runs in a scratch plain folder with the built binary.
- R5 S11 a session that archives itself cannot record the result → in tasks 1.1 and 3.2 a scratch session hands off and the build session records what happened.
- R6 S6,D6 a validate session at the ceiling would hand off with the build prompt → S8 and task 2.2: that session adds `--role validate`.
- R7 S6,Q4 "the way its output says" could make an agent without the new skill run the terminal line itself → S6 and task 1.4: start it when the output lists steps, otherwise give the user the prompt.
- R8 S9,D7 the skills run the handoff on every host to learn whether steps exist, and its output says to start a session → S9: with no steps listed the rest of the output is ignored; the `handoff.md` it leaves is removed by the archive.
- R9 D8 step 4 and the fixes after a failed check belonged to neither session → D8 says the build session does steps 1 to 4 and the validate session ticks the Validate lines and fixes failures.
- R10 S8 a user who runs `/sdd-apply` in the planning session got no build session → S14 and task 2.2.
- R11 D5,S10 the app continues a session when one it started ends a turn → S10 and task 1.3: a session continued after its handoff does no work.
- R12 D1 the host-word test forbids only a few names → task 2.2: `TestSkillsByRole` asserts the skills hold no `mcp__` and no "desktop".
- R13 S6 no test quotes the earlier ending of the lines → not a conflict because only new assertions are needed; task 1.4 says so.
- R14 S3 `Contains` checks do not prove "byte for byte", and `t.Setenv` cannot unset → task 1.2 compares one whole output and unsets the variable with a restore.
- R15 RB hint uncited-writer on `sdd/changes` → not a conflict because the change adds no file there and `handoff.md` keeps its format (D10); the other code reading it is the removal at archive.

## Gaps

- G1 Scenarios the next session claims the keys the old one still holds while it is alive → applied: S13 and task 2.4 release the claims before the steps.
- G2 Deferred the ceiling line without a picked change still asks the user for a fresh session inside the app → deferred: Deferred, second bullet.
- G3 Tasks `sdd-archive` still tells the user to start the next change in a new session, which stays true for the validate session → none: no edit to that skill.
- G4 Risks the change depends on PR 240 and its lines → none: already the first risk, with the rebase.
