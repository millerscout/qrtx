```change
name: orca-native-handoff
status: complete
packages: []
issues: ["kaneo:tbyupodk8vxefqcxo17t2obk", "kaneo:luwaijrcvzftxnxpijq6ul0u", "kaneo:et9jvh9d9jz5g88b6zhu6wdr"]
```

## Why

Inside Orca, `qrtx change handoff` only prints a launch line: the agent that hits the context ceiling hands the user a command to paste. The Claude desktop app gets more: with `handoff_in_app: true` the agent starts the next session itself. Orca runs the same Claude Code hooks, so the rotation lines already fire there, but the last step is still manual. The change gives Orca the same self-start steps behind the same toggle, pins the launch to a chat and an optional effort, and links the finished change to its Orca worktree (PR number, a comment with the card). Everything degrades to today's printed line when Orca is absent.

## User request

{: id="user-request"}
orca-native-handoff: run the handoff in Orca (agent launch, chat rename) when ORCA_AGENT_SESSION_ID is set. In Orca (CLAUDE_CODE_ENTRYPOINT=orca) change handoff only prints a launch line; the self-start steps exist only for the Claude desktop app (src/core/handoff.go:207). Emit steps that run orca agent launch and orca chat rename '<slug> · build'. Orca has no agent close, so the old session stays open and the output says so. Must degrade to the printed line.

Also in this change (child cards): pin `--surface chat` and add `--effort` to the Orca launch line (`kaneo:luwaijrcvzftxnxpijq6ul0u`), and set the Orca worktree's PR, comment and display name from the change and its card (`kaneo:et9jvh9d9jz5g88b6zhu6wdr`).

The user chose: reuse the `handoff_in_app` toggle (off by default) for the Orca steps, no new switch.

Tracker: `kaneo:tbyupodk8vxefqcxo17t2obk` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/tbyupodk8vxefqcxo17t2obk)

## Acceptance

- With `handoff_in_app: true` inside Orca, `qrtx change handoff` prints steps by which the agent starts the next session in the same worktree as a chat, names it `<slug> · build` (or `· validate`), and says the old session stays open.
- With the toggle off, or outside Orca, or with no Orca CLI, the output is what it is today, except that the Orca launch line pins a chat.
- A session started from the launch line or the steps runs on the configured model and, when set, effort.
- The validate session's steps end with the Orca worktree carrying the PR number, the change slug as its name and the card in its comment.
- Nothing in qrtx starts, renames or links anything itself: the command prints, the agent runs.

## Requirements

- Q1 `change handoff` SHALL print Orca self-start steps when `handoff_in_app` is on, `ORCA_AGENT_SESSION_ID` is set, the Orca CLI is found and the entrypoint is not `claude-desktop`.
- Q2 `change handoff` SHALL print what it prints today, apart from the `--surface chat` on the Orca launch line, when any of those three is missing, and for the desktop app.
- Q3 The Orca launch line and steps SHALL pin `--surface chat` and carry `--effort` only when `handoff_effort` is set and a model is named.
- Q4 The validate role's Orca steps SHALL set the worktree's PR, display name and comment after the PR exists.
- Q5 A refused or failed step SHALL stop the sequence with one line, and never archive or retry.

## Scenarios

- S1 (Q1) WHEN `handoff_in_app: true`, `ORCA_AGENT_SESSION_ID=x`, `CLAUDE_CODE_ENTRYPOINT` is not `claude-desktop` and an Orca CLI is found THEN the text output and the `--json` `app` object have `host` `orca` and steps that run `orca agent launch --agent claude --worktree path:<folder> --surface chat --model <id> --prompt <prompt> --json`, then `orca chat rename --session <id from that output> --name "<slug> · build"`.
- S2 (Q2) WHEN `handoff_in_app` is unset inside Orca THEN there is no `app` key and no step; the `launch` lines are the only Orca output.
- S3 (Q2) WHEN `ORCA_AGENT_SESSION_ID` is set but no Orca CLI is found THEN there is no `app` object and the only launch line is `claude`.
- S4 (Q1) WHEN the Orca steps are printed THEN none runs an archive or close, and one line says Orca has no way to close a session so this one stays open.
- S5 (Q3) WHEN `handoff_effort: high` and a model is named THEN the Orca and `claude` launch lines carry `--effort high`; WHEN `handoff_effort` is unset, or `handoff_model` is `off`, THEN neither line has `--effort`.
- S6 (Q4) WHEN the role is `validate` THEN the Orca steps end with `orca worktree set --worktree path:<folder> --pr <number> --display-name <slug> --comment "change <slug>: <card url>"`, to run once the PR is open, and no step runs `orca reference add`.
- S7 (Q5) WHEN a step is refused or its command exits non-zero THEN the text says to name the step and the reason in one line, not retry, not run the later steps, and give the user the prompt and launch lines.
- S8 (Q2) WHEN `CLAUDE_CODE_ENTRYPOINT=claude-desktop`, whether or not `ORCA_AGENT_SESSION_ID` is set, THEN the `app` object and its steps are byte-identical to before this change, and only the Orca launch line differs, by `--surface chat`.
- S9 (Q1) WHEN the launch outcome is a terminal and not a chat THEN the step says to skip the rename, because `orca chat rename` takes a chat session id.

## Decisions

- D1 Reuse `handoff_in_app` for Orca. Rejected: a `handoff_orca` key, because the user chose one toggle and a second key splits the same promise.
- D2 qrtx only prints the steps; the agent runs the commands. Rejected: qrtx running `orca agent launch`, because `change handoff` starts nothing today (docs/sync.md) and a hook-time launch would surprise.
- D3 Detect Orca by `ORCA_AGENT_SESSION_ID`, and require the Orca CLI the launch lines already look up. Rejected: `CLAUDE_CODE_ENTRYPOINT=orca` alone, because it says nothing about the CLI being present.
- D4 Pin `--surface chat` on the Orca line. Rejected: leaving the user's Chat or CLI setting in charge, because the rename step needs a chat session id.
- D5 `handoff_effort` is a new node key beside `handoff_model`, unset by default. Rejected: a fixed effort, because a fixed effort would change cost for every project.
- D6 Link the worktree with `--pr`, `--display-name` and `--comment` only. Rejected: `orca reference add <card url>`, because Orca documents full URLs for the review and issue providers it knows and a Kaneo URL is not shown to be accepted.
- D7 The old session is left open and the output says so. Rejected: closing it through `orca terminal close`, because that closes terminals, not chats, and could close the wrong tab.

- D8 When both the desktop entrypoint and `ORCA_AGENT_SESSION_ID` are present the desktop steps win, so `app.host` has one value. Rejected: preferring Orca, because the desktop path is the one already promised byte for byte (S8).

## Risks

- A wrong `--session` renames another chat → the step reads the id from the launch output and never relies on the current chat.
- Orca renames a flag → a test reads `orca agent-context --json` and checks the flags used here, skipped when no CLI is found.
- The branch is 44 commits behind `origin/main`, where config options are registered in `src/core/config_options.go` → cut the working branch from `origin/main` first.
- PRs: one for the change.

Deploy: n/a (the command prints text; no data or process is involved).

Rollback: n/a (nothing persists; revert the commit, or unset `handoff_in_app`).

## Observed

- Rebased on `origin/main` v0.11.84 when applying: the lookup is `findOrcaCLI()` in `src/core/orca_cli.go`, `handoffLaunch` is at `src/core/handoff.go:594`, the desktop steps (`handoffAppSteps`, `handoffDelegateSteps`) carry a root and child protocol that Orca has no way to relay, so the Orca steps are the replacement flow only and `--delegate` prints the same steps; `docs/orca.md` exists and is where the Orca docs go; `qrtx workspace start` (`src/core/orca_start.go`) is a separate, user-run command that this change does not touch.
- `src/core/handoff.go:65` `handoffHostDesktop = "claude-desktop"`; `:207` builds the `app` block only when `cfg.HandoffInAppOn()` and the entrypoint is the desktop app.
- `src/core/handoff.go:311-345` `handoffLaunch(worktree, prompt, model)` looks up `orca` (`orca-ide` on Linux, the macOS bundle path) and prints `orca agent launch --agent claude --worktree path:… --model … --prompt … --focus`; no `--surface`, no `--effort`.
- `orca agent launch --help` (run on this machine, Orca 1.4.304): flags `--surface chat|terminal`, `--effort <level>` ("--effort requires --model"), `--json`, `--focus`.
- `orca agent-context --json`, entry `chat rename`: "`--session` takes the chat session id `orca agent launch` prints. Run inside a chat, it defaults to that chat."
- `orca worktree set --help`: flags `--pr`, `--comment`, `--display-name`.
- `orca reference add --help`: "Bare keys resolve Jira issues … Other providers require full URLs." Kaneo is not listed.
- `env` in this session: `ORCA_AGENT_SESSION_ID`, `CLAUDE_CODE_ENTRYPOINT=orca`, `ORCA_CLI_COMMAND=/Applications/Orca.app/Contents/Resources/bin/orca`.
- `src/core/repoconfig.go:64-70` `HandoffInApp` and `HandoffModel` are `yaml.Node` fields so that no value fails the load.
- `agent` list in this session has no way to close a chat: `orca agent --help` lists launch, installed, models, list, show, read, send, wait, hooks.
- Tests: `src/core/cli/handoff_test.go` (`TestChangeHandoff`, `TestChangeHandoffModel`), `src/core/cli/rotation_test.go` (`TestRotationHandoffInApp`).
- `docs/sync.md:96` documents the Orca launch line; `docs/config.md:22` is the `handoff_model` row.

## Assumptions

- `orca agent launch --json` prints the new session's id; the step tells the agent to read it from the output, and S9 covers a terminal outcome. Not run here, because running it starts a real session.
- The Orca CLI path is the one `handoffLaunch` already finds.
- The comment text with the card URL is free text in Orca.

## Non-goals

- Closing or archiving the old Orca session.
- `orca reference add`, and any Orca project or repo registration (see `orca-projects-repos`).
- Parallel phases (see `orca-parallel-fanout`).
- Changing the desktop-app steps.

## Deferred

- None.

## Tasks

- [x] 1.1 `src/core/repoconfig.go`: add `HandoffEffort yaml.Node` and `(RepoConfig).HandoffEffortValue() string` (empty when unset or any non-word value); register the key where config options are listed (`src/core/config_options.go`) and in the key list of the `config` usage (`src/core/cli/cli.go`); the wizard asks one more question, so the key counts in `src/core/cli/wizard_test.go` and `src/core/cli/wizard_global_test.go` go up by one. covers S5. verify: `go test ./src/core/ -run TestRepoConfigHandoffEffort -count=1`
- [x] 1.2 `src/core/handoff.go`: use `findOrcaCLI()` (the existing Orca CLI helper; it already looks up `orca`, `orca-ide` on Linux and the macOS bundle; written after this plan was first drafted) and make no new lookup; add `--surface chat` and `--effort` to `handoffLaunch`; add `handoffOrcaSteps` and set `h.App` with host `orca` when the toggle is on, `ORCA_AGENT_SESSION_ID` is set and `orcaCLI()` finds the CLI; keep the desktop branch as it is. covers S1,S2,S3,S4,S5,S7,S8,S9. verify: `go test ./src/core/cli/ -run 'TestChangeHandoffOrca|TestChangeHandoff$' -count=1`
- [x] 1.3 `src/core/handoff.go`: for the validate role the Orca steps end with the `orca worktree set` line of S6. covers S6. verify: `go test ./src/core/cli/ -run TestChangeHandoffOrcaValidate -count=1`
- [x] 1.4 `src/core/cli/handoff_test.go`: `TestChangeHandoffOrcaDrift`, which runs `orca agent-context --json` when a CLI is found and checks the flags these lines use; skipped otherwise. covers S1. verify: `go test ./src/core/cli/ -run TestChangeHandoffOrcaDrift -count=1 -v`
- [x] 1.5 Docs: `docs/orca.md` and `docs/sync.md` (Orca steps, effort, the old session stays open), `docs/config.md` (`handoff_effort` row), `changelog.d/orca-native-handoff.md`. verify: the changelog check script with `--check`, and `grep -c handoff_effort docs/config.md docs/sync.md`

## Validate

- [x] V1.1 `go test ./src/core/ -run TestRepoConfigHandoffEffort -count=1` covers S5
- [x] V1.2 `go test ./src/core/cli/ -run 'TestChangeHandoffOrca' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S9
- [x] V1.3 `go test ./src/core/cli/ -run 'TestChangeHandoff$|TestRotationHandoffInApp' -count=1` covers S8
- [x] V1.4 manual: inside Orca with `handoff_in_app: true`, run `qrtx change handoff` and read the steps, without running them, in the `orca` and `claude-desktop` entrypoints covers S1,S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, finished with `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 name one test pattern each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → tasks are edited one file at a time and verified in separate calls.
- C5 Rule 7: One go-ahead per change between plan and PR → one go-ahead after this plan.
- C6 Rule 9: Sync the base before the PR → the working branch is cut from `origin/main` and synced before the PR.
- C7 Rule 5: Long test runs go in the background → the drift test of task 1.4 runs one short CLI call; any longer run goes in the background.

## Review

- R1 S1,S8,Q1 `App` is set only for the desktop entrypoint (`src/core/handoff.go:43`, `:207`) and S8 keeps it byte-identical, so both env vars set gave two hosts → D8 makes the desktop steps win; Q1, S1 and S8 say so.
- R2 K2 Rule 5 had no C claim for the drift test → C7 added.
- R3 K3 config options registered in `src/core/config_options.go` on `origin/main` → not a conflict because the reader confirmed `handoff_in_app` and `handoff_model` are there.

## Gaps

- G1 Acceptance the second bullet says the output is "what it is today" → applied: Q2, S8 and Acceptance already carve out the `--surface chat` change.
- G2 Oversights the rotation lines and skills say "follow what the command prints", so no skill change is needed → none: not verified against the skill text here; task 1.5 runs `TestSkillsHandoffToggle`, which fails if a skill names a host.
- G3 Improvements tasks 1.2 and 1.3 touch one file and are large → none: both stay in `handoff.go` and each has its own test.
- G4 Opportunities `orca-projects-repos` and `orca-automations` need `orcaCLI()` → applied: task 1.2 creates it in `src/core/orca.go`.
