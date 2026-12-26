```change
name: init-and-config-options
status: complete
packages: []
issues: ["kaneo:hypbksmt13yq4n3r3x3irj8e"]
```

## Why

The `.sdd.yaml` options that shape a project (PR split, handoff between sessions, rotation limits, phase subtasks) can only be set by editing the file by hand, from a list that lives in `docs/config.md`. `qrtx init` says nothing about them and no command shows or changes them. The fix is one registry of settable options that `qrtx init` asks about, a new `qrtx config` command reads and writes, and `skills refresh` keeps using for its two questions.

## User request

{: id="user-request"}
"we need to add the options in the init and change with config", after asking how to configure a repo's phases, handoff and so on with the qrtx CLI. Asked how `qrtx init` should take the options, the user chose "Ask + flags": in a terminal init asks about each unset option (Enter keeps the default), flags set them without asking, and with no terminal it asks nothing.

Tracker: `kaneo:hypbksmt13yq4n3r3x3irj8e`

## Acceptance

- In a terminal, `qrtx init` asks about each settable option the project has not set; Enter keeps the default; a second run asks only about what is still unset.
- `qrtx init --set key=value` sets an option without asking; without a terminal init asks nothing.
- `qrtx config` lists every settable option with its value and where it comes from, and `get`, `set` and `unset` read, change and remove one, keeping the rest of `.sdd.yaml`.
- A wrong key or value is refused with the allowed values, and nothing is written.
- `qrtx skills refresh` and `qrtx update` ask only what they asked before.

## Requirements

- Q1 `qrtx config` SHALL show each settable option with its effective value, its default and whether `.sdd.yaml` sets it.
- Q2 `qrtx config set` SHALL write one option, adding or replacing it, and keep every other key and comment.
- Q3 `qrtx config` SHALL refuse an unknown key, an invalid value or a file it cannot edit safely, and write nothing.
- Q4 `qrtx config unset` SHALL remove an option so that the default applies again.
- Q5 `qrtx init` SHALL ask, on a terminal only, about each settable option that is not set.
- Q6 `qrtx init --set key=value` SHALL set options without asking and leave the folder untouched when one is invalid.
- Q7 `qrtx skills refresh` and `qrtx update` SHALL keep asking only about `pr_mode` and `pr_sync`.

## Scenarios

- S1 (Q1) WHEN `qrtx config list` runs in a project whose `.sdd.yaml` sets `pr_mode: phase` THEN it prints every settable key, `pr_mode` as `phase` from the file and the others with their defaults marked as defaults; `--json` prints the same fields as an array, and bare `qrtx config` prints the list.
- S2 (Q1) WHEN the file holds a value the running binary ignores (`session_rotate_at: lots`, `handoff_in_app: "true"`) THEN `list` shows it as invalid with the default that applies; WHEN it holds one the binary refuses (`pr_mode: x`, and the same for `pr_sync`, `diff_check`, `tracker.mirror`) THEN `list` shows it as invalid and refused, exits 0 and names no default as applied; WHEN it holds one the binary accepts although `set` would not write it (`handoff_in_app: yes`, `session_rotate_at: false`) THEN it is shown as valid with its meaning.
- S14 (Q1) WHEN `get pr_mode` runs THEN it prints only the effective value on one line; `list --json` items have exactly `key`, `value`, `default`, `source` and `invalid`.
- S3 (Q2) WHEN `set pr_mode phase` runs on a file with comments, blank lines and a `tracker:` block holding `applied` THEN only the `pr_mode` line differs, its trailing comment stays, and a missing key is appended as one line, creating the file when there is none.
- S4 (Q2) WHEN `set tracker.mirror phases` runs with a block-style `tracker:` block, or with none THEN only `mirror` under `tracker` is added or replaced, `applied` is unchanged and no tracker plugin starts.
- S5 (Q2) WHEN `set handoff_in_app true` then `qrtx change handoff` loads the config THEN the toggle reads on, because the value is written unquoted.
- S6 (Q3) WHEN the key is unknown or belongs to `tracker setup` (`tracker.backend`), or the value is wrong (`pr_mode per-phase`, `session_rotate_at -5`, `handoff_model "a b"`) THEN exit is non-zero, the message names the allowed keys or values (`tracker setup` for tracker keys) and the file is byte-identical.
- S7 (Q3) WHEN `.sdd.yaml` is not valid YAML, is flow-style, holds more than one document, holds the key as a list or map or multi-line scalar, has `tracker:` written as `{...}` (for `tracker.mirror`), or links outside the project THEN `set` and `unset` refuse and write nothing.
- S8 (Q4) WHEN `unset session_rotate_at` runs THEN that line is removed and `list` shows the default again; unsetting a key that is not set exits 0 and changes nothing; removing `tracker.mirror` leaves no empty `tracker:` key.
- S9 (Q5) WHEN `qrtx init` runs on a terminal and the user answers some questions and presses Enter on others THEN answered keys are written, Enter writes the default for `pr_mode` and `pr_sync` and writes nothing for the rest, and a wrong answer is asked again once, then left unset with a note.
- S10 (Q5) WHEN init runs again THEN it asks only about keys still unset; WHEN input ends it stops asking and exits 0; WHEN there is no terminal, including stdin from `/dev/null`, it asks nothing and prints one line naming `qrtx config`.
- S15 (Q5) WHEN plain `init` runs and `.sdd.yaml` cannot be edited (invalid, flow-style, several documents) THEN it asks nothing, prints one line saying why, and otherwise exits as it does today.
- S11 (Q6) WHEN `init --set pr_mode=phase --set handoff_in_app=true --tracker file` runs THEN both are written after the tracker block, neither value is read as a tracker argument, and a `--set` for an already set key replaces it.
- S12 (Q6) WHEN any `--set` is malformed or invalid, or `.sdd.yaml` cannot be edited THEN init exits non-zero before planning the tracker setup, asking anything or writing anything; WHEN the tracker setup fails later THEN no `--set` value is written and the error says so.
- S13 (Q7) WHEN `skills refresh` or `update` runs in a project with no options set THEN only `pr_mode` and `pr_sync` are asked or listed.

## Decisions

- D1 One registry in `src/core/config_options.go` lists each settable key with its values, validator, default text, question and an `AskOnRefresh` mark set only on `pr_mode` and `pr_sync`. Rejected: adding entries to `ConfigOptions` unmarked because `skills refresh` and `update --all` would ask every existing project nine new questions.
- D2 Settable keys: `pr_mode`, `pr_sync`, `diff_check`, `edit_guard`, `handoff_in_app`, `handoff_model`, `session_rotate_at`, `session_rotate_at_phase`, `tracker.mirror`. Rejected: every `.sdd.yaml` key because lists, maps and tracker connection keys need their own input shape, and `tracker setup` owns the connection.
- D3 The command is `qrtx config list [--json] | get <key> | set <key> <value> | unset <key>`, bare meaning `list`. Rejected: changing values by re-running `init` because the user asked to change them with `config`.
- D4 Init takes `--set key=value`, repeatable. Rejected: one flag per key because nine flags add to the tracker flags `init` already takes, and `--config` is taken by plugin trackers.
- D5 Writes edit the key's own line: replace, append or delete it, never re-encode the document. Rejected: `writeYAMLDoc` and `SetTrackerConfig` because they reformat the file, rewrite `tracker.applied` and may start the plugin.
- D6 Enter in init writes the default for `pr_mode` and `pr_sync` (as `skills refresh` does, so it does not ask again) and nothing for the others. Rejected: writing every default because the rotation defaults follow the learned compaction point and would be frozen.
- D7 A `--set` flag replaces a set value; prompts cover only unset keys. Rejected: prompting for set keys too because re-running init to refresh skills would re-ask the whole list. A key left unset with Enter is asked again on the next run, as the user's choice says unset options are asked; rejected: remembering the skip because it needs new stored state.
- D9 Init asks only when `isTerminal` holds and stdin is not the null device (`os.SameFile` with `os.DevNull`). Rejected: a new terminal library because this one check covers the case.
- D10 `list` judges a file value with the same resolvers the commands use, and `set` alone applies the stricter allowed values. Rejected: one validator for both because it would call working values invalid.
- D8 `tracker.mirror phases` is accepted on any backend. Rejected: checking the backend for `parent` because it starts the plugin, and the mirror already warns without failing the command.

## Risks

- A line edit misreads an unusual YAML shape → after editing, the result is parsed, the set key must read back as the same scalar (a `handoff_model` that YAML would read as a list or map is refused) and every other key must equal the old document; otherwise nothing is written.
- Existing scripted terminal tests of `init` now meet new questions → EOF stops asking; those tests are run in task 2.2.
- An agent can run `qrtx config set` → it is not added to the `permissions.allow` list `install` writes.

PRs: one for the change

Deploy: n/a (the keys and their format already exist; an older qrtx reads them as before)

Rollback: n/a (nothing persists beyond ordinary edits to `.sdd.yaml`; revert the commit)

## Observed

- `src/core/config_options.go` `ConfigOptions` has `pr_mode` and `pr_sync`; `MissingConfigOptions` feeds `refreshProject`; `SetConfigOption` only appends and refuses a key already set; it writes through a fixed `.tmp` path.
- `src/core/cli/skills_refresh.go` `refreshProject` asks each missing option; `skills refresh` and `update` both go through it.
- `src/core/cli/setup.go` `runInit` plans the tracker setup before writing anything, then skills, constitution, merge driver, then `applySetup`; it asks no option questions. `isTerminal` tests only for a character device.
- `src/core/cli/tracker.go` `positionals` treats the word after an unknown `--flag` as a positional, so `--set` pairs must be removed from the args given to `planSetup`.
- `src/core/repoconfig.go` reads `handoff_in_app` as off when quoted, rotation values through `rotateSetting` (anything invalid gives the default share) and `handoff_model` through `HandoffModelID`.
- `src/core/tracker_config.go` accepts `tracker.mirror` `change` or `phases`; `src/core/diffcheck.go` accepts `warn`, `fail`, `off`; `src/core/cli/sync.go` `runEditGuard` treats only `off` as off.
- `src/core/tracker_setup.go` `writeYAMLDoc` re-encodes the whole document.
- `src/core/cli/cli.go` `dispatch`, `topUsage` and `subUsage` have no `config` entry.
- `src/core/cli/cli.go` `initUsage` is the help text of `init`; `README.md` has the command table; release notes are fragments in `changelog.d/`, so this change adds `changelog.d/init-and-config-options.md`.
- `src/core/cli/setup.go` `promptEOF` reports that the last `ask` hit the end of input.
- `docs/config.md` lists the `.sdd.yaml` keys and has a "Files `qrtx` writes" section naming who writes `.sdd.yaml`.
- `ConfigOption` has no `AskOnRefresh` field yet; the change adds it. Temp files come from `os.CreateTemp`, which the change uses in place of the fixed `.tmp` name.

## Assumptions

- "change with config" means a `qrtx config` command; the user confirmed this reading together with the init choice.
- The key list of D2 covers "phases, handoff and so on".

## Non-goals

- No change to what any option does, or to `tracker setup`.
- No `qrtx config` for `validate_allow`, `verify_packages`, `constitution`, `quick_check`, `evidence_max_bytes`, `workspace`, `sync`, `docs` or other `tracker.*` keys; they stay hand-edited.
- No user-wide config; every value is per repository.

## Deferred

- `qrtx config` for the free-text and list keys (`quick_check`, `validate_allow`, `evidence_max_bytes`, `tracker.comments`).

## Tasks

### Phase qrtx config command
{: id="phase-01" status="accepted" file="phases/01-config-command.md"}

### Phase Options in qrtx init
{: id="phase-02" status="accepted" file="phases/02-init-options.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'ConfigOption|RepoConfig' -count=1` passes; covers S2,S3,S4,S5,S6,S7,S8
- [x] V1.2 `go test ./src/core/cli -run 'Config|Init|SkillsRefresh|Update|Help' -count=1` passes; covers S1,S9,S10,S11,S12,S13,S14,S15

## Constitution

- C1 Rule 1 → planned with /sdd-propose, built with /sdd-apply, archived with /sdd-archive.
- C2 Rule 2 → plan, code and archive go in one PR (`PRs: one for the change`).
- C3 Rule 3 → V1.1 and V1.2 name one package each with a `-run` filter.
- C4 Rule 4 → every edit uses the Edit or Write tool; tests run as their own calls.
- C5 Rule 5 → the cli test run of V1.2 goes in the background when it passes a minute.
- C6 Rule 6 → the worktree `../qrtx-init-config` is removed once the PR is merged.
- C7 Rule 7 → one go-ahead, naming push and PR, before implementation.
- C8 Rule 9 → `qrtx change sync-base` runs after the archive when this repo sets `pr_sync`; it is unset today.

## Review

- R1 S10 `/dev/null` passes `isTerminal` → D9 and S10 cover it.
- R2 S2 some bad values are refused, not defaulted → S2 says how `list` shows them.
- R3 S2 D1 the resolvers accept more than `set` writes → D10 and S2.
- R4 D5 a written value could read back as a list → the Risks read-back check covers the set key.
- R5 S4 S7 flow `tracker:` block → S7 refuses it.
- R6 S12 validation order and a failed tracker setup → S12.
- R7 S9 S10 plain init on an uneditable file → S15.
- R8 D6 D7 skipped keys are asked again → D7 keeps it and says why.
- R9 C3 Validate lines not shown to the reviewer → not a conflict because nothing contradicts them.
- R10 `src/core/cli/update.go:162` → not a conflict because it touches no options.
- R11 `src/core/docs_workflow.go:132` → not a conflict because it resolves skill paths only.
- R12 `src/core/projects.go:137` → not a conflict because it reads the skills stamp only.
- R13 `src/core/cli/cli.go:31` → not a conflict because task 2.2 updates `initUsage`.
- R14 `src/core/cli/setup.go:838` → not a conflict because validation now precedes it (S12).
- R15 `scripts/telemetrybench/claude.go:22` → not a conflict because it scrubs bench environment only.
- R16 `src/core/cli/telemetry.go:242` → not a conflict because it writes the env file, not `.sdd.yaml`.
- R17 `scripts/rotationbench/main.go:12` → not a conflict because it is a comment.
- R18 `scripts/telemetrybench/smoke.go:188` → not a conflict because it builds a throwaway project.
- R19 `src/core/change.go:18` → not a conflict because it is a path constant.
- R20 `src/core/cli/compact.go:78` → not a conflict because it builds a reminder.
- R21 `src/core/cli/evidence.go:16` → not a conflict because `evidence_max_bytes` is not a D2 key.
- R22 `src/core/cli/rotate.go:38` → not a conflict because it is a path test.
- R23 `src/core/doc.go:2` → not a conflict because it is package documentation.
- R24 `src/core/docs_bdd.go:253` → not a conflict because it reads change manifests only.
- R25 `scripts/editguardcount/main.go:48` → not a conflict because it does not read `.sdd.yaml`.
- R26 `scripts/rotationbench/main.go:38` → not a conflict because it is usage text.
- R27 `scripts/telemetrybench/guard.go:16` → not a conflict because it locates `settings.json`.
- R28 `src/core/cli/install.go:17` → not a conflict because `config set` is not added to `permissions.allow`.

## Gaps

- G1 Scenarios `get` output and the `--json` fields were unspecified → applied: S14.
- G2 Scenarios `set` with no `.sdd.yaml` was unspecified → applied: S3.
- G3 Non-goals `docs/sync.md` also names these keys → none: it describes behaviour, which does not change.
