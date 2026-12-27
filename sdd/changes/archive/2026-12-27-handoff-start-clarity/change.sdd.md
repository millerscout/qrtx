```change
name: handoff-start-clarity
status: complete
packages: []
issues: ["kaneo:owjk4tm5ufy2bvbth9far877"]
```

## Why

A qrtx session in another project told its user "I used subagents, not full qrtx sessions, because this session has no way to start separate sessions." Nothing in `qrtx change handoff --delegate` or the skills told it why no session could be started, or what to change. The command prints only the prompt and launch lines when it has no steps, and the skills define "cannot start a session" as "the output lists no steps" and say to carry on or stop. An agent never learns that `handoff_in_app` is off, that it is outside Orca, or that the Orca CLI is missing, and the child rule makes an Orca-started session believe it may start nothing even though Orca relays no reports to a parent.

The change makes the command say why it printed no steps and how to fix it, makes the skills require running the command and reading all of its output before concluding anything, asks a go-ahead to run the printed Orca launch line when only the toggle is off, and tells an Orca session that it is the root for starting sessions.

## User request

{: id="user-request"}
Make `qrtx change handoff --delegate` and the sdd-apply and sdd-propose skills help an agent start a session. When handoff prints no start steps it says why, in the output and in `--json`, and names the fix. The skills say never to conclude a session cannot be started before running `qrtx change handoff --delegate` and reading its whole output, to report the printed reason, to ask the go-ahead and run the printed Orca launch line where only the toggle is off, and to say in one line why when falling back to subagents. An Orca-started session has no reachable parent, so the Orca steps say it is the root for starting sessions and the child rule carves out Orca. docs/sync.md and docs/orca.md are updated.

Started from qrtx change `handoff-start-clarity`.

Tracker: `kaneo:owjk4tm5ufy2bvbth9far877` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/owjk4tm5ufy2bvbth9far877)

## Acceptance

- Run where `handoff_in_app` is off, `qrtx change handoff` prints a `No start steps:` line that says the toggle is off and names `qrtx config set handoff_in_app true`; `--json` has a `no_steps` string with the same text.
- The same line names each other cause: the session is not inside Orca or the desktop app (`ORCA_AGENT_SESSION_ID` unset), the Orca CLI was not found (with where it looked), and an unreadable `.sdd.yaml`. A folder with no worktree is not a cause: `gitToplevel` falls back to the project root (`src/core/sync.go:463`), so that case cannot occur.
- When steps are printed, no `No start steps:` line and no `no_steps` key appear.
- The Orca steps from `--delegate` say this session is the root for starting sessions, and that the child rule does not apply because Orca relays no reports.
- The sdd-apply and sdd-propose skill text tells an agent to run the command and read its whole output before saying a session cannot be started, to quote the `No start steps:` reason, to ask once and run the printed Orca launch line where only the toggle is off, and to say in one line why when it uses subagents instead.
- docs/sync.md and docs/orca.md describe the reason line and the Orca root rule.

## Requirements

- Q1 `qrtx change handoff` SHALL print and return the reason it listed no start steps, with the fix, whenever `App` is nil.
- Q2 `qrtx change handoff` SHALL leave the output unchanged when start steps are listed.
- Q3 The Orca steps SHALL say that the session is the root for starting sessions.
- Q4 The sdd-apply and sdd-propose skills SHALL require running `qrtx change handoff --delegate` and reading its whole output before concluding that a session cannot be started.
- Q5 The skills SHALL send an agent to the printed Orca launch line, behind one question to the user, where only the toggle is off.
- Q6 `--json` consumers SHALL keep every existing key and value.

## Scenarios

- S1 (Q1) WHEN `handoff_in_app` is not set THEN stdout holds `No start steps:` naming `handoff_in_app` and `qrtx config set handoff_in_app true`, and `--json` has the same text under `no_steps`.
- S2 (Q1) WHEN the toggle is on, `ORCA_AGENT_SESSION_ID` is unset and the entrypoint is not `claude-desktop` THEN the reason says the session is not inside Orca or the desktop app.
- S3 (Q1) WHEN the toggle is on, the Orca session id is set and no Orca CLI is found THEN the reason says the Orca CLI was not found and lists where it looked.
- S4 (Q1) WHEN `handoff_in_app` is off, the output of a handoff with no steps MODIFIES root-starts-phases/S10 (output without steps pinned byte for byte) and handoff-toggle/S1 THEN it is that output plus the reason line and the `no_steps` key, and nothing else differs.
- S5 (Q1) WHEN `.sdd.yaml` cannot be read THEN the reason names the read error and says the config reads as off.
- S6 (Q2) WHEN steps are listed (Orca, or the desktop app) THEN there is no `No start steps:` line and `--json` has no `no_steps` key.
- S7 (Q3) WHEN the toggle is on inside Orca, with or without `--delegate`, THEN the printed steps include the line that this session is the root for starting sessions and that Orca relays no reports.
- S8 (Q6) WHEN `--json` runs with steps listed THEN `slug`, `path`, `prompt`, `launch`, `model` and `app` are as before.
- S9 (Q4) WHEN the skill files are read THEN sdd-apply and sdd-propose each contain the rule to run the command and read its whole output first, and the one-line reason when using subagents.
- S10 (Q5) WHEN the skill files are read THEN they say that where only the toggle is off and an Orca launch line is printed, the agent asks once and runs that line on a yes.

## Decisions

- D1 The reason is a single `no_steps` string on `Handoff`, set where `App` stays nil, and printed as `No start steps: <reason>`. Rejected: a structured code plus text because no consumer needs a code and an agent reads the text.
- D2 The reason says what to change only for causes the user owns (toggle, Orca CLI path). Rejected: a generic "see docs" because the fix is one command.
- D3 The root line goes in the Orca steps for every handoff, not only `--delegate`. Rejected: `--delegate` only, because a rotation handoff in Orca has the same missing parent. The existing delegate-only line at `src/core/handoff.go:701` is replaced by it.
- D4 The Orca launch line is run only after one question to the user where the toggle is off. Rejected: running it unasked because starting a session spends usage and `handoff_in_app` is the user's opt-in (Rule 7: the go-ahead covers it once asked).
- D5 The skills' child rule carves out Orca: an Orca-started session has no reachable parent, so it counts as the root for starting sessions. Rejected: a new env or flag because the printed steps already say it.
- D6 The desktop app steps and child rule stay as they are. Rejected: adding a reason line for the desktop app too because it already lists steps whenever the toggle is on, and only the toggle-off case there is covered by Q1.

## Risks

- A reason that names the wrong cause misleads the agent → the causes are checked in the same order as the code gates and each has a test.
- An Orca session that starts sessions on its own spends usage → it only does so by the printed steps or after one question where the toggle is off.
- The `no_steps` key is new in `--json` → consumers ignore unknown keys; existing keys are untouched (S8).

PRs: one for the change

Deploy: n/a (a new field and text in a CLI that nothing persists; run `qrtx update` so the binary and the installed skills agree)

Rollback: n/a (nothing persists; revert the commit)

## Observed

- `src/core/handoff.go:490-503` sets `App` only when `handoff_in_app` is on and the entrypoint or Orca session id matches, and the Orca CLI and worktree are present; every other case leaves `App` nil with no reason.
- `src/core/cli/cli.go:577-596` prints the lead "start a fresh session with this prompt" and the launch lines when `App` is nil.
- `src/core/handoff.go:701-703` appends "this handoff has no parent" only for `--delegate`.
- `src/core/skills/sdd-apply/SKILL.md:46,48,52` and `src/core/skills/sdd-propose/SKILL.md:93,113` say to carry on or hand the user the prompt when no steps are listed, and define a child as any session another session started (`:50`).
- `docs/sync.md:106` says Orca relays no reports to a parent.
- `.claude/skills/sdd-apply/SKILL.md` is identical to `src/core/skills/sdd-apply/SKILL.md` (`diff -q`, no output); the installed copy is written by `qrtx install`.
- `findOrcaCLI` returns the places it looked (`src/core/orca_cli.go:22-38`).

## Assumptions

- The other project's session had `handoff_in_app` off or an older qrtx; this was not checked there.
- `handoff_in_app: true` is set in this repository (`qrtx config get handoff_in_app` prints `true`).
- Skill text edits are packaged by `src/core/skills` and tested by `src/core/install/install_test.go`.

## Non-goals

- No change to the desktop app steps or its child rule.
- `qrtx change handoff` still starts nothing.
- No relay of reports between Orca sessions.
- No new config key.

## Deferred

- None.

## Tasks

- [x] 1.1 Add `NoSteps` (`json:"no_steps,omitempty"`) to `Handoff` in `src/core/handoff.go` and set it in `WriteHandoffRole` for each cause in the gate order: unreadable config, toggle off, not Orca or desktop, no Orca CLI (with where it looked), and add `src/core/cli/handoff_nosteps_test.go`. verify: `go test ./src/core/cli -run '^TestHandoffNoSteps$' -count=1`
- [x] 1.2 Print `No start steps: <reason>` in `src/core/cli/cli.go` when `NoSteps` is set, before the launch lines, and update the tests in `src/core/cli/handoff_test.go` that pin the no-steps output. verify: `go test ./src/core/cli -run 'Handoff' -count=1`
- [x] 1.3 In `handoffOrcaSteps` (`src/core/handoff.go`), replace the delegate-only line with the root line for every Orca handoff. verify: `go test ./src/core/cli -run '^TestHandoffOrcaRoot$' -count=1`
- [x] 1.4 Edit `src/core/skills/sdd-apply/SKILL.md` and `src/core/skills/sdd-propose/SKILL.md`: run the command first, quote the reason, ask once and run the Orca launch line where only the toggle is off, one line why when a helper agent stands in, Orca carve-out of the child rule, and add `src/core/skills/startsession_test.go`. verify: `go test ./src/core/skills -count=1`
- [x] 1.5 Update `docs/sync.md`, `docs/orca.md` and `CHANGELOG.md`. verify: `go test ./src/core -run 'OrcaDocs|ProseBand' -count=1`

## Validate

- [x] V1.1 `go test ./src/core/cli -run '^TestHandoffNoSteps$' -count=1` covers S1,S2,S3,S5,S6,S8
- [x] V1.2 `go test ./src/core/cli -run 'Handoff' -count=1` covers S4
- [x] V1.3 `go test ./src/core/cli -run '^TestHandoffOrcaRoot$' -count=1` covers S7
- [x] V1.4 `go test ./src/core/skills -run '^TestSkillsStartSession$' -count=1` covers S9,S10

## Constitution

- C1 Rule 1 → planned here with `/sdd-propose` before any code.
- C2 Rule 2 → plan, code and archive land in one PR (`PRs: one for the change`).
- C3 Rule 3 → every Validate line is a `-run` filter or one package.
- C4 Rule 4 → edits go through the Edit tool and are not chained with tests or git.
- C5 Rule 7 → D4 asks one question before the Orca launch line runs; the plan's go-ahead covers push and PR.

## Review

- R1 A4,D3 A4 says the root line is for `--delegate` while D3 puts it in every Orca handoff → A4 narrowed by D3: the line is in every Orca handoff, so `--delegate` has it too (S7 checks both).
- R2 S2,D6 S2 names only a non-desktop entrypoint, but the desktop entrypoint with the toggle on always has steps → not a conflict because S2 requires the entrypoint not to be `claude-desktop`.
- R3 Q5,D4 The Orca launch line is printed only when the Orca CLI is found, so a session with the toggle off and no CLI has no line to run → not a conflict because S3 gives the reason and the skill (S10) applies only where a line is printed.

## Gaps

- G1 Tasks The skill copies in `.claude/skills` are written by `qrtx install`, and the task list edits only `src/core/skills` → applied: 1.4 verify runs the install test, and the Summary tells the user to run `qrtx update`.
- G2 Scenarios No scenario covers a handoff run by the hook after a compaction, which writes `handoff.md` and prints no steps → deferred: out of scope, that path prints no start steps by design.
