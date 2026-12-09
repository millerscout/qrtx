```change
name: self-update-refresh
status: complete
packages: []
issues: ["kaneo:jymde0rx4rd5p9fkip2m6dg2"]
```

## Why

`qrtx self-update` replaces the binary and stops. The sdd skills copied into a project (`.claude/skills/sdd-*/SKILL.md`) and the `.sdd.yaml` options stay as they were, so a project runs new qrtx with old skill text and never learns that a new option exists. `qrtx init` cannot fix that: it keeps any skill that differs from the bundle, and an old untouched copy differs too. The approach is a stamp that records what qrtx wrote, so a refresh can tell an old copy from an edit, and a prompt that asks once for each option the file does not set.

## User request

"In self-update it should update the files on already existing, then ask the configuration to the user for the new options." After `qrtx self-update` (`src/core/self_update.go`) the skills already installed in the project are brought to the new bundle, and the user is asked about each new `.sdd.yaml` option. The pieces: `skills.Refresh` and the stamp file (`src/core/skills/refresh.go`), the option registry (`src/core/config_options.go`), `qrtx skills refresh` (`src/core/cli/skills_refresh.go`) and a stale-skills note printed by `Maintain` (`src/core/cli/plugin.go`).

## Acceptance

- After a foreground `qrtx self-update`, whether it installed a release or was already current, the skills installed in the current project are the new bundle's, except any the user edited, which are kept and reported.
- On a terminal the user is asked about each option `.sdd.yaml` does not set (today `pr_mode`); the answer is appended as one line and the rest of the file is byte-for-byte unchanged. An option is asked once.
- Without a terminal, or in a background update (`--auto`, `--quiet`), nothing is asked and `.sdd.yaml` is not written.
- A project whose skills are from another qrtx version sees one `note:` line suggesting `qrtx skills refresh` until it runs.

## Requirements

- Q1 `skills refresh` SHALL replace an installed skill only when it equals what qrtx last wrote (the stamp hash) or the user agrees to replace an unstamped one, and SHALL keep every other skill.
- Q2 `skills refresh` SHALL never create a skill that is not installed and SHALL never write through a symlinked skill.
- Q3 The stamp SHALL be written by `skills install`, `init` and `skills refresh`, and SHALL record the qrtx version and, per skill, either the hash of the file as written or the value `kept` (the user declined to replace it); `refresh` keeps a skill whose value is `kept` or whose file no longer matches its hash.
- Q4 `skills refresh` SHALL ask about each missing option only on a terminal without `--no-prompt`, SHALL write the answer without touching other bytes, and SHALL list the missing options otherwise.
- Q5 `self-update` SHALL run `skills refresh` with the new binary after an update and with the current one when already up to date, and SHALL NOT run it with `--check`, `--quiet` or `--auto`.
- Q6 A qrtx command SHALL print one stale-skills note when the stamp is missing or names another version, and SHALL stop after a refresh.
- Q7 A user who declines to replace an unstamped skill SHALL NOT be asked about it again.

## Scenarios

- S1 (Q1) WHEN a skill file matches its stamp hash and the bundle has changed THEN `skills refresh` prints `updated <path>` and the file equals the bundle.
- S2 (Q1) WHEN a skill file differs from its stamp hash THEN `skills refresh` prints `skipped <path> (local edits; kept)` and the file is unchanged.
- S3 (Q2) WHEN `.claude/skills/sdd-archive` is a symlink, a real skill directory's `SKILL.md` is a symlink, and `sdd-apply` is absent THEN `refresh` writes nothing through the link, creates no `sdd-apply`, and reports the symlink as not written through.
- S4 (Q1) WHEN a skill has no stamp entry and differs from the bundle, on a terminal, and the user answers `y` THEN it is replaced; with no terminal it is kept and `refresh` prints `skipped <path> (local edits; kept)`.
- S5 (Q3) WHEN `skills install` or `init` finishes THEN `.claude/skills/.qrtx-skills.json` holds the version and one hash per installed skill.
- S6 (Q4) WHEN `.sdd.yaml` has comments and lacks `pr_mode`, on a terminal, and the user answers `phase` THEN the file is the old bytes (plus a newline first when it did not end with one) followed by `pr_mode: phase\n`, and a second `refresh` asks nothing.
- S7 (Q4) WHEN there is no terminal, or `--no-prompt`, or EOF on the answer, or `.sdd.yaml` has a flow-style top level or more than one YAML document THEN `.sdd.yaml` is not written and the missing option is named in the output (for the last two, with `add pr_mode: change by hand`). A `.sdd.yaml` of only comments is empty, not malformed, and a trailing `...` gets the key before it.
- S8 (Q5) WHEN `self-update` runs in the foreground, with an update or without THEN `skills refresh` runs once with the binary that is now installed; WHEN it runs with `--check`, `--quiet` or `--auto` THEN it does not run.
- S12 (Q5) WHEN `skills refresh` exits non-zero during `self-update` THEN `self-update` prints `skills refresh failed` with `run: qrtx skills refresh` and still exits 0, because the binary was already replaced.
- S9 (Q6) WHEN the stamp is missing or its version is not the running one THEN a command other than `skills`, `init`, `plugin`, `sync`, `self-update`, `auto` and `help` prints the note on stderr, and prints none after `skills refresh`.
- S10 (Q7) WHEN the user answers `n` for an unstamped skill THEN the next `skills refresh` keeps it without asking; WHEN the input ends with no answer THEN nothing is recorded and the next run asks again.
- S11 (Q1) WHEN `skills refresh` runs in a directory with no installed sdd skill THEN it prints `no sdd skills installed` and writes no file.

## Decisions

- D1 The new binary does the refresh: `self-update` runs `<exe> skills refresh` after the swap. Rejected: refreshing in-process, because the running process still holds the old bundle and the old option list.
- D2 A stamp file with a hash per skill tells an old copy from an edit. Rejected: comparing with the current bundle only (`InstallKeep`), because it treats every old copy as an edit and updates nothing.
- D3 A skill with no stamp entry is replaced only after a yes on a terminal, and a no is stored as `kept`. Rejected: replacing it, because it may hold local rules (qrtx-product's route section); and asking on every run, because it never ends.
- D4 `skills refresh` acts on the current project only (`RepoRoot()`) and only where sdd skills already exist. Rejected: a registry of projects, because `self-update` is not tied to a repository and a registry would write into directories nobody pointed at.
- D5 Background runs (`--auto`, `--quiet`, the spawned update child) never refresh or ask. `Maintain` runs before the user's own foreground commands, never in the background child, and prints the stale-skills note there; the `auto` command is excluded from it only because it manages the update mode. Rejected: refreshing from `--auto`, because it would write into whatever directory the background process started in and could prompt with no user.
- D6 An answered option is appended as `key: value` text. Rejected: decoding and re-encoding `.sdd.yaml`, because it loses comments and the plugin `config` maps.
- D7 The answer is written even when it is the default, so a present key means the user was asked. Rejected: writing only non-default answers, because the prompt would repeat.
- D8 A symlinked skill is skipped with its own message. Rejected: the `skills install --force` hint, because `install` refuses a symlink.

## Risks

- A user answers `y` for an unstamped skill and loses local rules → the question names the path and defaults to No; qrtx-product is called out in the docs.
- Appending to `.sdd.yaml` lands inside a multi-document file or after `...` → `MissingConfigOptions` requires a single-mapping document and refuses otherwise.
- The first upgrade into this release is done by an older binary that does not refresh → the stale-skills note (Q6) tells the user to run `skills refresh`.
- The foreground refresh runs in a directory that is not the project → it finds no installed skills (S11) and does nothing.
- A user on background auto-update never refreshes → Q6's note is the only prompt; no write is done for them.

PRs: one for the change

Deploy: release qrtx with `skills refresh` and the stamp. Existing projects have no stamp: the first `refresh` there asks per differing skill, and the stale-skills note points them at it. An older qrtx ignores the stamp file and `pr_mode`.

Rollback: delete `.claude/skills/.qrtx-skills.json`; skills and `.sdd.yaml` already written stay valid for an older qrtx.

## Observed

- `src/core/skills/skills.go`: `Install` errors on a differing file without `--force`; `InstallKeep` reports a differing file `skipped`. Neither can tell an old copy from an edit.
- `src/core/skills/refresh.go`: `RecordStamp`, `StampVersion`, `Installed` and `Refresh(dir, version, ask)`; the `kept` mark makes a declined skill skipped silently; a symlinked skill dir is `skipped`; an absent skill is never created.
- `src/core/config_options.go`: `ConfigOptions` (today `pr_mode`), `MissingConfigOptions` (top-level keys, via `yaml.Node`) and `SetConfigOption` (append, validate, atomic rename).
- `src/core/cli/skills_refresh.go`: `runSkillsRefresh` (prompt only when `isTerminal()` and not `--no-prompt`) and `staleSkillsNote`; `src/core/cli/cli.go` routes `skills refresh` and writes the stamp after `skills install`; `src/core/cli/setup.go` does the same after `init`.
- `src/core/self_update.go`: `runSkillsRefresh` (stdin attached to the terminal) runs after the swap and on the up-to-date path, and is skipped when `opts.Quiet` or `opts.Chain`; `--check` returns before either. `src/core/cli/plugin.go` `Maintain` prints the stale-skills note except for `skills` and `init`.
- `go test -short ./src/core/...` passed after the change (core, cli, skills, tracker and wiki packages); `scripts/changelog-collect.sh --check` exited 0.
- `qrtx-product`'s `sdd-apply` skill has a local `qrtx change route` section and `Aurora`'s skill dirs are symlinks; both are why an overwrite is wrong.

## Assumptions

- Users run `qrtx self-update` from inside the project they want refreshed.
- A hash stamp is enough to detect an edit; a user who edits a skill and restores the exact bytes is not distinguishable, and that is fine.

## Non-goals

- Refreshing every project on the machine.
- Refreshing from a background update.
- Updating hooks in `.claude/settings*.json`.
- Asking about options that already have a key.

## Tasks

- [x] 1.1 Add a test for S5 (the stamp is written by `src/core/cli/cli.go` and `src/core/cli/setup.go`, with the version from `src/core/plugin_install.go`): `skills install` and `init` write the stamp with version and hashes, in `src/core/cli/skills_refresh_test.go`; verify: `go test ./src/core/cli -run 'SkillsRefresh|StampWritten' -count=1`, covers S5
- [x] 1.2 Check S1 to S4, S10 and S11 against `src/core/skills/refresh.go`, `src/core/cli/skills_refresh.go`, `src/core/skills/refresh_test.go` and `src/core/cli/skills_refresh_test.go`, adding any scenario that has no test; verify: `go test ./src/core/skills ./src/core/cli -run 'Refresh' -count=1`, covers S1,S2,S3,S4,S10,S11
- [x] 1.3 Check S6 and S7 against `src/core/config_options.go`, `src/core/config_options_test.go` and `src/core/cli/skills_refresh_test.go`; verify: `go test ./src/core ./src/core/cli -run 'ConfigOption|SkillsRefresh' -count=1`, covers S6,S7
- [x] 1.4 Check S8 and S9 against `src/core/self_update.go`, `src/core/cli/self_update.go`, `src/core/cli/plugin.go`, `src/core/self_update_test.go` and `staleSkillsNote`'s test, and add a test for S12 in `src/core/self_update_test.go`; verify: `go test ./src/core ./src/core/cli -run 'SelfUpdateRefreshesSkills|SelfUpdateRefreshFails|StaleSkillsNote' -count=1`, covers S8,S9,S12
- [x] 1.5 Check `docs/config.md` and `changelog.d/self-update-refresh.md` describe the stamp, the prompt and the note; verify: `scripts/changelog-collect.sh --check`

## Validate

- [x] V1.1 `go test ./src/core/skills -run 'Refresh' -count=1`, covers S1,S2,S3,S4,S10
- [x] V1.2 `go test ./src/core -run 'ConfigOption|SelfUpdateRefreshesSkills|SelfUpdateRefreshFails' -count=1`, covers S6,S7,S8,S12
- [x] V1.3 `go test ./src/core/cli -run 'SkillsRefresh|StaleSkillsNote|StampWritten' -count=1`, covers S5,S9,S11

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before the code is committed.
- C2 Rule 2: plan, code and archive in one PR → one PR with the plan, the code in the worktree and the archive; the `PRs:` line says one for the change.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use `-run` filters on one to two packages.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → tasks 1.1 and 1.2 add tests with the Edit tool and run them in a separate command.
- C5 Rule 5: Long test runs go in the background → the `src/core` and `src/core/cli` packages take over a minute together, so the full-package run is started in the background.
- C6 Rule 7: One go-ahead per change between plan and PR → one go-ahead covers apply, push and the PR.

## Review

- R1 S9 D5 K5 the note is excluded for the `auto` command while D5 and K5 say the background path prints it → changed D5: `Maintain` runs before the user's own foreground commands, not in the background child, and `auto` is excluded only because it manages the mode; no change to S9.
- R2 S6 A2 `SetConfigOption` adds a newline first when the file lacks one, so the bytes are not old-plus-line → changed S6 to say so.
- R3 D3 Q3 S5 `kept` is stored in the stamp but Q3 said only hashes → changed Q3 to allow the value `kept` and say how `refresh` reads it.
- R4 A1 D3 S4 an unstamped skill kept with no terminal had no output line → changed S4 to name `skipped <path> (local edits; kept)`.
- R5 `src/core/docs_workflow.go:132` `.claude/skills` → not a conflict because `ResolveWorkflowSources` only calls `os.Stat` on the path and writes neither a skill nor the stamp.
- R6 `src/core/cli/cli.go:30` init usage text → not a conflict because it says init installs the skills and describes neither stamp nor refresh; the `skills` usage line already lists `refresh`.
- R7 `src/core/cli/setup.go:784` `InstallKeep` in init → not a conflict because task 1.1 and Q3 make init write the stamp after it; D2 rejects `InstallKeep` only as the comparison rule for refresh.
- R8 D6 the `sdd/changes` path group (`src/core/change.go:18`, `src/core/diffcheck.go:16`, `src/core/doc.go:2` and others) → not a conflict because they read change directories and never `.claude/skills`, the stamp or `.sdd.yaml`.
- R9 `scripts/telemetrybench/guard.go:16` `CLAUDE_CONFIG_DIR` → not a conflict because it concerns a telemetry bench's Claude config directory and the plan does not use that variable.
