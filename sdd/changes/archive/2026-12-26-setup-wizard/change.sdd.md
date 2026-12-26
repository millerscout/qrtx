```change
name: setup-wizard
status: complete
packages: []
issues: ["kaneo:tw2tdqf1v08njc2q65d7godo"]
```

## Why

Setup in qrtx is a chain of typed line prompts: a value must be spelled out, a mistake cannot be undone without starting over, and nothing shows what will be written. The fix is one small arrow-key widget used by `qrtx init`, a new `qrtx config edit` and `qrtx tracker setup`, with the line prompts kept wherever the terminal cannot do arrows.

## User request

{: id="user-request"}
"yes, make it a real wizard with arrow-key choices", after being told `init` asks plain line questions and that a real wizard would have arrow-key choices and a summary to confirm. Asked where it should appear (up and down to choose, Enter to accept, go back a step, summary to confirm before writing, line prompts as fallback), the user chose "Also tracker setup": init, config, and the tracker backend and project pickers.

Tracker: `kaneo:tw2tdqf1v08njc2q65d7godo`

## Acceptance

- On a capable terminal `qrtx init` is a wizard: choices move with up and down, Enter accepts, left goes back, and a summary is confirmed before anything in the repository is written.
- `qrtx config edit` reopens the wizard over every option with the current value marked, and writes only what changed.
- `qrtx tracker setup` offers the backend as a list when none is given, and its projects, boards, migration choices and confirmations are arrow-key lists.
- Ctrl-C or cancel at a question leaves the terminal usable and the repository untouched; an error while writing names what was already written.
- Scripts, pipes, flags and unsupported terminals behave as they do today.

## Requirements

- Q1 The wizard SHALL run only when stdin and stdout are real terminals that can move the cursor.
- Q2 A choice list SHALL be driven by the arrow keys and Enter, scroll when long and filter when asked to.
- Q3 `qrtx init` SHALL collect every answer, show a summary and write only after it is confirmed.
- Q4 `qrtx config edit` SHALL change options through the same wizard and write only changed keys.
- Q5 `qrtx tracker setup` SHALL use the lists for backend, project or board, migration and confirmations, and keep flags as the way to skip a step.
- Q6 Cancel, Ctrl-C, an error or a signal SHALL restore the terminal, and cancel, Ctrl-C or a signal at a question SHALL leave the repository untouched.
- Q7 Runs that are not capable terminals SHALL keep the current prompts, output and exit codes.

## Scenarios

- S1 (Q1) WHEN stdin and stdout are terminals and `TERM` is not `dumb` THEN init shows arrow-key lists; WHEN either is piped, `TERM` is `dumb`, `QRTX_PLAIN=1` is set or the system is Windows THEN it uses the line prompts.
- S2 (Q2) WHEN up, down and Enter are pressed THEN the highlighted row moves (stopping at the ends) and is chosen; a list longer than the screen scrolls, a row wider than the terminal is cut, and control characters in remote names are not printed.
- S3 (Q2) WHEN letters are typed in a project or board list THEN it narrows to the rows holding every word, Backspace widens it again, no match says so, and a "type the id by hand" row stays reachable; on a capable terminal this MODIFIES kaneo-project-picker/S1, MODIFIES kaneo-project-picker/S2, MODIFIES kaneo-project-picker/S3, MODIFIES kaneo-project-picker/S4, MODIFIES planka-board-picker/S1 and MODIFIES planka-board-picker/S2.
- S4 (Q3) WHEN left is pressed on a later step THEN the previous step returns with its answer highlighted; on the first step it does nothing.
- S5 (Q3) WHEN the last step is answered THEN a summary lists the tracker choice and each option to be written, with Write, Back and Cancel; only Write creates skills, constitution, merge driver, tracker block or options MODIFIES init-and-config-options/S9.
- S6 (Q3) WHEN init runs without `--tracker` in a project with no tracker block THEN the first step is the backend list with "keep the file backend" highlighted; WHEN a block exists THEN "keep current" is highlighted and Enter changes nothing about it.
- S7 (Q3) WHEN an option step is answered with the highlighted default THEN `pr_mode` and `pr_sync` are written and the others are left unset; a rotation limit offers default, off and a typed number, and `handoff_model` offers default, inherit, off and a typed id, refusing a bad value on the same step.
- S8 (Q4) WHEN `config edit` runs THEN each key shows its current value marked, "use default" unsets it, unchanged keys keep their bytes and all changes are written in one file replacement; WHEN the terminal is not capable THEN it exits non-zero naming `qrtx config set`.
- S9 (Q5) WHEN `tracker setup` runs with no backend on a capable terminal THEN the backend list opens; WHEN it is not capable THEN today's usage error is printed.
- S10 (Q5) WHEN a flag already answers a step THEN that step is skipped; WHEN left is pressed inside tracker setup THEN the previous question returns and nothing was written.
- S11 (Q5) WHEN a migration is asked THEN `keep` is highlighted (and "open only" for the scope), and every former y/N confirmation highlights No and every former Y/n highlights Yes; credential steps show references only, never a secret value.
- S12 (Q6) WHEN Esc on an otherwise empty read, Ctrl-C or Cancel is used THEN qrtx exits non-zero saying nothing was written, and the terminal echoes again; the same after an error while asking, SIGTERM or SIGQUIT.
- S13 (Q6) WHEN a wizard step leads to a plugin call or a token command THEN the terminal is already back in its normal mode.
- S14 (Q7) WHEN the existing scripted tests of init, setup, pickers and refresh run THEN they pass unchanged.
- S15 (Q3) WHEN flags and `--set` answer every step THEN those steps are skipped and no summary is shown; the summary appears only if the wizard asked at least one question.
- S16 (Q3) WHEN keys are given with `--set` THEN they get no step but appear in the summary, and the option steps cover only the unset keys.
- S17 (Q3) WHEN `.sdd.yaml` cannot be edited THEN no option step is asked and a note says why.
- S18 (Q5) WHEN a credential binding has to be written THEN it is asked as its own step, default No, before the first write; declining a binding that a copy needs leaves everything untouched.

## Decisions

- D1 A small widget of our own on `golang.org/x/term`. Rejected: a full TUI library (bubbletea, huh) because it adds many modules for one list and one text field.
- D2 The widget is a key decoder, a state machine, a renderer and a thin raw-mode adapter; tests feed keys to the first two. Rejected: testing only through a terminal because it cannot run in CI.
- D3 Raw mode lasts one question. Rejected: holding it for the whole wizard because plugin calls and token commands print and read between questions.
- D4 A separate capability check, not `isTerminal`, and only when `promptIn` is the real stdin, so scripted tests keep the line path. Rejected: changing `isTerminal` because every prompt test stubs it.
- D5 Left goes back and Esc or Ctrl-C cancels; in a text field left goes back only when the field is empty. Rejected: letters as commands because lists filter on letters.
- D6 Back drops the last answer from a log and plans again, replaying the log, so answers with no flag (a declined resume, a typed id) are kept too; the place list is cached by URL and credential source. Rejected: passing earlier answers as flags because some answers have none. Rejected: rewriting `planSetup` as a step machine because it is straight-line code that writes nothing.
- D7 The credential write confirmation stays its own step, default No, asked in the wizard after the summary and before the first write. Rejected: folding it into the summary because it names a file outside the repository and `--yes` already governs it. Rejected: asking inside `applySetup` because files are already written by then.
- D8 The lists change at the primitives (`need`, `pickPlace` and one confirm and choose helper) rather than per backend. Rejected: a second copy of each backend's flow.
- D9 Windows keeps the line prompts. Rejected: enabling console escape modes because it cannot be tried on this machine.
- D10 An error while the wizard's plan is applied lists what was already written. Rejected: rolling back or reordering the setup writes because the tracker check reads the block and the binding it has just written.

## Risks

- A crash in raw mode leaves a broken terminal → raw mode is restored by defer, on panic and on SIGTERM and SIGHUP, and lasts one question.
- A buffered reader swallows typed-ahead bytes meant for the next prompt → the widget and `ask` read through the same `promptReader`.
- The new dependency moves the `go` directive or `x/sys` → the task checks `go.mod` after adding it and picks an older `x/term` if so.
- Unit tests do not prove raw mode works → one Validate line drives a built binary in a real pseudo-terminal.

PRs: one for the change

Deploy: n/a (no data format changes; prompts only)

Rollback: n/a (nothing persists beyond ordinary writes; revert the commit)

## Observed

- `src/core/cli/setup.go` `ask` reads lines from `promptReader` over `promptIn`; `need` calls it only when `isTerminal`; `isTerminal` tests stdin only.
- `src/core/cli/setup.go` `planSetup` takes the backend from the first positional and reads flags; it writes no repository or credential file.
- `src/core/cli/setup.go` `decideMigration` asks "Resume that copy? [Y/n]", loops on "Move the issues", and asks the scope with `open` as default.
- `src/core/cli/setup.go` `bindCredentials` and `bindOIDC`, `src/core/cli/setup_google.go` `bindGoogleIAP` and `src/core/cli/login.go` `bindLogin` ask `[y/N]`; `applySetup` writes the tracker block before them.
- `src/core/cli/setup_picker.go` `pickPlace` is the numbered list with filter; `src/core/cli/setup_places.go` `pickFromSource` calls it and falls back to a typed id.
- `src/core/cli/secret.go` `hiddenLine` turns echo off with `stty`.
- `src/core/cli/setup.go` `askConfigOptions` asks after the other init steps; `src/core/config_options.go` `planSet` edits one key and `ConfigOption.Check` validates it.
- `src/core/cli/setup.go` `runInit` is the init command; `docs/config.md` documents the options and `docs/providers.md` documents `tracker setup`; `README.md` has the command table and `changelog.d/setup-wizard.md` is this change's release note. `QRTX_PLAIN=1` is new and is documented there. A `GOOS=windows` build of `src/core/cli` must keep compiling.
- `src/core/cli/tracker.go` `valueFlags` lists the flags that take a value and lacks the OIDC and login ones; `src/core/cli/cli.go` holds `initUsage` and `configUsage`; `src/core/cli/config.go` `runConfig` has no `edit`.
- The change adds `src/core/cli/widget.go`, `src/core/cli/widget_test.go`, `src/core/cli/widget_term.go`, `src/core/cli/widget_windows.go`, `src/core/cli/wizard.go` and `src/core/cli/wizard_test.go`, extends `src/core/config_values_test.go`, and updates `go.sum`.
- `go.mod` has `golang.org/x/sys` v0.37.0 indirect and no `golang.org/x/term`; its `go` line is `go 1.24.0`.
- `sdd/changes/archive/2026-12-17-kaneo-project-picker/change.sdd.md` D4 rejected an arrow-key picker because the user then chose a numbered list; the user has now asked for arrow keys.

## Assumptions

- "Also tracker setup" covers choosing the backend inside `init` as well as in `tracker setup`.
- A summary covers the repository writes; the credential confirmation after it is acceptable.

## Non-goals

- No arrow keys in `skills refresh`, `update` or `docs gen`.
- No arrow keys on Windows.
- No colour themes, mouse or full-screen mode.
- Hidden secret entry stays as it is.

## Deferred

- Arrow keys on Windows.

## Tasks

### Phase Arrow-key widget
{: id="phase-01" status="accepted" file="phases/01-widget.md"}

### Phase Wizard for init and config
{: id="phase-02" status="accepted" file="phases/02-wizard.md"}

### Phase Tracker setup lists
{: id="phase-03" status="accepted" file="phases/03-tracker.md"}

## Validate

- [ ] V1.1 `go test ./src/core/cli -run 'Widget|Wizard' -count=1` passes; covers S1,S2,S3,S4,S5,S6,S7,S9,S10,S11,S12,S13,S15,S16,S17,S18
- [ ] V1.2 `go test ./src/core -run 'ConfigOption' -count=1` passes; covers S8
- [ ] V1.3 `go test ./src/core/cli -run 'Config|Init|Setup|SkillsRefresh|Picker|Help' -count=1` passes; covers S8,S14
- [x] V1.4 manual: in a real pseudo-terminal the built binary runs `init` and `config edit`, moves with arrows, goes back, cancels with Ctrl-C and leaves echo on; covers S1,S12

## Constitution

- C1 Rule 1 → planned with /sdd-propose, built with /sdd-apply, archived with /sdd-archive.
- C2 Rule 2 → plan, code and archive go together on `init-config-options`, into the open PR millerscout/qrtx#245 that carries `init-and-config-options` (the user asked for one PR).
- C3 Rule 3 → V1.1 to V1.3 each name one package with a `-run` filter; V1.4 is a manual check.
- C4 Rule 4 → every edit uses the Edit or Write tool; tests run as their own calls.
- C5 Rule 5 → the cli test run of V1.3 goes in the background.
- C6 Rule 7 → one go-ahead, naming push and PR, before implementation.
- C7 Rule 8 → S11: credential steps show references only, and the answer log replayed by D6 holds references, never a key.
- C8 Rule 6 → the scratch binaries and folders of the pseudo-terminal check are removed.

## Review

- R1 S5,S18,D7 the credential [y/N] is asked inside applySetup after writes → the wizard asks it before the first write, still its own step, default No; D7 changed.
- R2 S5,S10,S15 flags that answer a step and a summary with nothing asked were unspecified → such steps are skipped and the summary appears only if a question was asked; S15.
- R3 S5,S7,S16,S17 keys given with --set and an uneditable .sdd.yaml were unspecified → --set keys get no step but are in the summary, steps cover unset keys, an uneditable file gives a note and no option steps; S16, S17.
- R4 S3 an arrow list has no way to type an id and more picker scenarios change → a "type the id by hand" row, and S3 MODIFIES the other affected picker scenarios.
- R5 D6 replay through flags loses answers that have no flag and a stale place list → replay an answer log and cache the places by URL and credential source; D6 changed.
- R6 S9 `valueFlags` lacks the OIDC and login flags, so their values read as a backend → add them.
- R7 C3 V1.4 is a manual check, not a `-run` line → C3 reworded.
- R8 C2 one or two PRs → none: resolved as one PR, C2 is already right.
- R9 S13 the hidden secret prompt is not reached from a wizard step → dropped from S13.
- R10 Q3 `initUsage` still describes line questions → it describes the wizard.
- R11 S9 the backend list was not enumerated → file, github, jira, planka, kaneo; other plugins stay `tracker setup <name>`.
- R12 S4,D5 left in a text field would lose typed text → it goes back only when the field is empty.
- R13 C8 Rule 6 had no Constitution line → added C8.

## Gaps

- G1 S4 a dropped answer must come back highlighted even when its step has no flag → applied: D6 keeps dropped answers as defaults.
- G2 S7 `tracker.mirror` written before the tracker block would be overwritten by it → applied: options are written after `applySetup`, in one replacement.
- G3 S10 callers replace a prompt error with "missing --token-env or --token-command" → applied: the wizard remembers Back and Cancel itself, so they pass through.
- G4 S5 options are not written when the tracker step fails after Write → none: the error says so, as for `--set` today.
- G5 S12 cancel while a plan is applied → none: no question is asked once writing starts.
