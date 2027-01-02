```change
name: cleanup-ignore-setting
status: complete
packages: []
issues: ["kaneo:ruabo0lpye4hh56pujbs16z6"]
```

## Why

`qrtx change cleanup` refuses a merged worktree that holds any ignored file, build output included. The way out is the `cleanup_ignore` key of `.sdd.yaml`, but `qrtx config` rejects that key and the refusal does not mention it. In a Rust project with `/target` ignored, every workspace with a build is refused and nothing says why that can be changed.

The approach: make the key one of the `qrtx config` options, written as a whole list, and have the refusal name it.

## User request

{: id="user-request"}
"add both": add `cleanup_ignore` to the Ygara project (done by hand, outside this change), and plan the qrtx fix: `qrtx config` accepts `cleanup_ignore`, and the cleanup refusal names the setting.

Tracker: `kaneo:ruabo0lpye4hh56pujbs16z6` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/ruabo0lpye4hh56pujbs16z6)

## Acceptance

- A1 `qrtx config set cleanup_ignore target/,dist/` writes the list to `.sdd.yaml`, `config get` and `config` show it, and `config unset` removes it.
- A2 A cleanup refused because of ignored files says that `cleanup_ignore` exists, how to set it and that listed files are deleted.
- A3 No file that cleanup refused to delete before is deleted unless the user lists its path.

## Requirements

- Q1 `qrtx config` SHALL get, set and unset `cleanup_ignore`, `set` replacing the whole list.
- Q2 `set` SHALL refuse a value that cleanup could never match, and SHALL leave `.sdd.yaml` unchanged when it cannot edit it safely.
- Q3 A cleanup refusal that includes an ignored file SHALL name the setting.
- Q4 `qrtx init` SHALL NOT ask for `cleanup_ignore`, and cleanup SHALL delete no more than it did before for the same `.sdd.yaml`.

## Scenarios

- S1 (Q1) WHEN `qrtx config set cleanup_ignore target/,dist/` runs in a project without the key THEN `.sdd.yaml` gains the line `cleanup_ignore: [target/, dist/]`, every other line is unchanged, and `config get cleanup_ignore` prints `target/,dist/`.
- S2 (Q1) WHEN the key holds a one-line list and `config set cleanup_ignore build/` runs THEN the list is `[build/]`, and `config unset cleanup_ignore` then removes the line.
- S3 (Q2) WHEN the value holds an empty entry, `.`, an absolute path, a `..` part, a path that is not clean (`./target/`, `a//b`, `a/./b`) or a character outside letters, digits, `.`, `_`, `+`, `-` and `/` THEN `set` exits non-zero, names what is allowed and writes nothing.
- S4 (Q2) WHEN the key is written as a multi-line list THEN `config get` prints its entries, and `set` and `unset` exit non-zero saying to change it by hand, leaving the file as it was.
- S5 (Q2) WHEN a list in the file holds an entry cleanup would skip or could never match THEN `config` and `config get` show only the other entries and say that some entries are ignored, not that the default applies.
- S6 (Q3) WHEN `change cleanup` refuses a worktree that holds an ignored file THEN the refusal names `cleanup_ignore`, the checkout whose `.sdd.yaml` is read, the `config set` command and that it writes the whole list, that a multi-line list is edited by hand, that listed files are deleted without asking, and that an agent asks the user before adding a path.
- S7 (Q3) WHEN `change cleanup` refuses for untracked or changed files only THEN the refusal does not mention `cleanup_ignore`.
- S8 (Q4) WHEN `qrtx init` runs on a terminal, as a wizard or with line questions, and the key is unset THEN no question about it is asked and the file gains no such key.
- S9 (Q4) WHEN the key is unset and a merged worktree holds `target/` THEN cleanup still refuses it.

## Decisions

- D1 `set` takes a comma-separated list and replaces the whole value (the user chose it). Rejected: `add` and `remove` subcommands, because no other key has them.
- D2 The value is written as a one-line flow list; only that shape is rewritten, as the other options are edited only on their key's line. Rejected: rewriting a block list, because the editor changes single lines.
- D3 The refusal shows the command with a placeholder, not the refused paths. Rejected: printing a ready command with the paths, because `.env` is ignored too and a pasted command would delete it.
- D4 `init` does not ask for the key; `config edit` offers it as a typed value. Rejected: a setup question, because a wrong answer deletes files and a new project has nothing to list.
- D5 The rule for an honoured entry is one function used by cleanup and by `config`. Rejected: a second copy in the config code, because the two would drift.
- D6 A partly skipped list keeps `invalid: ignored` in JSON, with its own wording in `config` and `config get`. Rejected: a new `invalid` value, because JSON consumers know `ignored` and `refused`.

## Risks

- `set` replaces the list, so a user can drop entries → the refusal and the help text say it writes the whole list.
- An agent may run cleanup (the sdd-archive and handoff skill text tell it to) and could widen what it deletes → the refusal says to ask the user before adding a path, and `config set` is not added to the install allowlist. This is an instruction, not an enforced gate.
- An older qrtx reads the one-line list already → the key and its type do not change.
- PRs: one for the change.

Deploy: n/a (one binary; the file shape is the one the current reader already parses).

Rollback: n/a (revert the release; a written list stays valid for the older reader).

## Observed

- `src/core/repoconfig.go` has `CleanupIgnore []string` under the key `cleanup_ignore`.
- `src/core/config_options.go` `ConfigOptions` does not list it, and `FindConfigOption` answers `unknown key`. `onKeyLine` and `sameBut` accept only a scalar value. `optionRows` treats an option with no `Values` and no `Typed` as a model id or a share.
- `qrtx config get cleanup_ignore` (v0.11.124) printed `qrtx: unknown key "cleanup_ignore"; qrtx config takes pr_mode, ...`.
- `src/core/change_cleanup.go` `worktreeLosses` marks ignored paths ` (ignored)` and `cleanupIgnored` skips an entry that is empty, absolute, `.` or holds `..`. Two callers report the loss: the plan (`holds work that would be lost`) and the check repeated before removal. It reads the config of `p.root`.
- `src/core/cli/config.go` `describeSource` and `get` say the default applies when a value is `ignored`. `src/core/cli/cli.go` `initUsage` says the wizard lists each unset option. `src/core/handoff.go` and the skill references tell an agent to run `change cleanup`.
- `src/core/cli/wizard.go` `askOptions` and `src/core/cli/setup.go` `askConfigOptions` ask every unset option. `src/core/cli/cli.go` `configUsage` lists the keys by name.
- `docs/config.md` has a `cleanup_ignore` row; `docs/sync.md` states the refusal.
- `origin/main` is ahead of this checkout by release commits; `git diff --stat HEAD origin/main` on the three core files above printed nothing.

## Assumptions

- Paths with spaces or YAML punctuation are rare enough to be edited by hand.

## Non-goals

- No default list and no detection of build folders.
- No `add` or `remove` subcommand.
- No change to what counts as work that would be lost.

## Deferred

- None.

## Tasks

### Phase The setting is a config option
{: id="phase-01" status="accepted" file="phases/01-option.md"}

### Phase The refusal names the setting
{: id="phase-02" status="accepted" file="phases/02-refusal.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'ConfigOption'` covers S1,S2,S3,S4,S5
- [x] V1.2 `go test ./src/core/cli -run 'ConfigCommands|InitAsksUnsetConfigOptions|Wizard'` covers S1,S2,S5,S8
- [x] V1.3 `go test ./src/core -run 'ChangeCleanup(Ignore|PlanRefuses|Run|OrcaFallback)'` covers S6,S7,S9

## Constitution

- C1 Rule 1 → planned here with `/sdd-propose`.
- C2 Rule 2 → plan, code and archive in one PR.
- C3 Rule 3 → every Validate line has a `-run` filter.
- C4 Rule 4 → edits use the Edit tool.
- C5 Rule 6 → tests use temporary folders.
- C6 Rule 7 → one go-ahead naming push, PR and the `millerscout` account.
- C7 Rule 9 → `qrtx change sync-base` before the PR.

## Review

- R1 K2,A3,S6 agents also run cleanup → K2 corrected; the hint says to ask the user first (S6).
- R2 S5 the existing wording would say the default applies → S5, D6, task 1.3.
- R3 Q2,S3,D5 unclean paths pass the skip rule and never match → S3 and task 1.1 require a clean path; an empty `null` entry is skipped.
- R4 V1.3,S6 the re-check before removal was not run → `Run` added to V1.3 and task 2.1.
- R5 task 2.2 check passed on one file → one `grep -q` per file.
- R6 D4,S8 `initUsage` and the no-terminal count included the key → task 1.3.
- R7 K1,S6 "writes the whole list" was required nowhere → S6 and task 1.3.
- R8 A2,S6,D2 `set` fails on a multi-line list → the hint says to edit it by hand (S6).
- R9 `skills_refresh.go` → not a conflict because it builds a folder path; its option loop takes only `AskOnRefresh` options, which this key does not set.
- R10 `update.go` → not a conflict because it reads no config option.
- R11 `docs_workflow.go` → not a conflict because it resolves docs source paths.
- R12 `projects.go` → not a conflict because it reads the skills version stamp.
- R13 `cli.go` skills line → not a conflict because it is about installing skills.
- R14 `wizard.go` skills summary → not a conflict because an option that is not asked adds no line.
- R15 `scripts/rotationbench/main.go` change paths → not a conflict because it reads transcripts.
- R16 `scripts/telemetrybench/smoke.go` → not a conflict because it makes a temporary project.
- R17 `change.go` → not a conflict because the change layout is unchanged.
- R18 `compact.go` → not a conflict because it builds handoff paths.
- R19 `evidence.go` → not a conflict because `evidence_max_bytes` is unchanged.
- R20 `rotate.go` → not a conflict because it matches edited paths to a slug.
- R21 `tracker.go` → not a conflict because it prints a folder.
- R22 `workspace.go` → not a conflict because it is `workspace move` help.
- R23 `scripts/buildbench/main.go` → not a conflict because `CLAUDE_CONFIG_DIR` locates transcripts.
- R24 `scripts/editguardcount/main.go` → not a conflict because it locates transcripts.
- R25 `scripts/rotationbench/main.go` config folder → not a conflict because it locates transcripts.
- R26 `scripts/telemetrybench/guard.go` → not a conflict because it locates `settings.json`, not `.sdd.yaml`.
- R27 `install.go` → not a conflict because the allowlist has no `config set`.
- R28 `peername.go` → not a conflict because it locates session files.

## Gaps

- G1 Tasks `qrtx init --set cleanup_ignore=…` reaches the same writer and has no test of its own → none: it calls `SetConfigValue`, tested by task 1.2.
- G2 Tasks phase 2's hint names a command that phase 1 creates → none: the phases run in order and ship in one PR.
- G3 Scope letting plan mode run `config get` without a prompt is nearby → deferred: card `kaneo:g5fag3ntsaiekla96etqpj4m` already holds it.
