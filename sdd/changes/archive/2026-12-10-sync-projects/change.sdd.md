```change
name: sync-projects
status: complete
packages: []
issues: ["kaneo:vyt564pf6w4g902sq3wyv4f4"]
```

## Why

After a qrtx release, each project still holds old copies of the sdd skills, an unset `.sdd.yaml` option list and an older plugin. `self-update` refreshes only the project it is run in, and only in the foreground; background updates, `--quiet` and `--check` never refresh; plugins need a separate `qrtx plugin update`; a symlinked skill is skipped even when it points inside the same project; and nothing covers many projects. The user has several projects (`qrtx-product`, `qrtx-board`, `Aurora`) and had to preview and patch each by hand after v0.11.34.

The approach is one command, `qrtx update`, that brings a project, a list of paths, or every project qrtx remembers fully up to date: skills, config options, plugins, with one report of what changed and what was kept. The remembered list is a user-level file that `init`, `skills install`, `skills refresh` and `update` add to.

## User request

{: id="user-request"}
"Would be nice to have a way to sync the new updates that occurred on qrtx on the last sessions so they got updated." Asked of qrtx after the user rolled `pr_mode` and the skills refresh out by hand to three projects. The user chose the remembered-list scope ("Remembered list") when asked.

Tracker: `kaneo:vyt564pf6w4g902sq3wyv4f4`

## Acceptance

- `qrtx update` in a project brings its installed sdd skills to the running qrtx's bundle (except ones the user edited, which are kept and named), asks about each unset `.sdd.yaml` option on a terminal, and prints one line per project: `<path>: updated N, unchanged N, kept N, options set N, unset N`.
- `qrtx update --all` does the same for every project qrtx remembers, then updates the installed plugins once, and one failing project does not stop the others.
- `qrtx update <dir>...` updates the named projects and remembers them.
- A skill whose `SKILL.md` resolves, through a directory link or a file link, to a regular file inside the same project is updated there; one that resolves outside the project, or nowhere, is skipped and says so.
- After a foreground `self-update`, a line says how many other remembered projects are behind the installed qrtx and names `qrtx update --all`.
- `qrtx update --dry-run` shows what each project would get and writes nothing.
- Nothing is written into a project from a background update, from `--check`, or from a plain qrtx command, and no command commits or pushes in any project.

## Requirements

- Q1 `qrtx update` SHALL, for each project it covers, run the same skills refresh and config-option steps that `skills refresh` runs, and SHALL print one summary line per project.
- Q2 `update --all` SHALL cover every remembered project that still exists, SHALL report a remembered path that no longer exists as `gone` and drop it from the list, and SHALL continue after a project that fails and exit non-zero at the end.
- Q3 `update` SHALL update the installed plugins once after the projects, SHALL skip that step with a stated reason when this qrtx is not a release build, and SHALL accept `--no-plugins`.
- Q4 The remembered list SHALL be one user-level file, written atomically, added to only by `init`, `skills install`, `skills refresh` and `update` (so a foreground `self-update` adds the current project through its `skills refresh`), SHALL never be written by a plain command, by `Maintain`, by `--auto`, `--quiet` or `--check`, and SHALL be left untouched, with a note and without failing the command, when it is not valid JSON.
- Q5 `skills refresh` SHALL resolve each `<skill>/SKILL.md` with symlinks followed, SHALL write it when the resolved path is a regular file under the project root (itself resolved), whether the directory or the file is the link, and SHALL skip, naming the target, a skill that resolves outside the root or nowhere (a dangling link). A file that cannot be written is an error for that project, not a skip.
- Q6 Foreground `self-update` SHALL print one line naming how many other remembered projects are behind the qrtx now installed, on the up-to-date path and after an install, and SHALL NOT refresh them. A project is behind when its stamp version is empty or lower than that version.
- Q7 `update` SHALL write only inside each project's skills directory (skill files and the stamp), its `.sdd.yaml`, the remembered list and the plugin directory, and SHALL NOT run git. `Refresh` SHALL rewrite the stamp only when its content changes.
- Q8 `update --list` SHALL print each remembered project with its stamp version and `behind` or `current`, without writing anything.
- Q9 `update` SHALL NOT trigger `Maintain`'s stale-skills note or its background checks, because it is the command that clears them.
- Q10 `update --dry-run` SHALL print, per project, what `update` would do (`would update`, `would keep`, `would set option`) and the plugin step it would run, SHALL NOT prompt, and SHALL write no file, including the remembered list and the stamp.
- Q11 `update` SHALL skip a project whose skills directory resolves outside the project root, naming it, and SHALL remember a linked git worktree like any other project.
- Q12 A project is `behind` only when the running qrtx is a release build; a build that is not a release SHALL count none as behind and SHALL print no Q6 line.

## Scenarios

- S1 (Q1) WHEN `update --no-prompt` runs in a project whose skills match their stamp, the bundle has changed and `pr_mode` is unset THEN the line reads `<path>: updated 3, unchanged 0, kept 0, options set 0, unset 2` (one per missing option), and the skill files equal the bundle.
- S2 (Q1,Q7) WHEN a project's skills already equal the bundle, its stamp already names this version and no option is missing THEN its line reads `<path>: updated 0, unchanged 3, kept 0, options set 0, unset 0` and no skill file, stamp or `.sdd.yaml` has a new modification time; WHEN the stamp names an older version THEN only the stamp is rewritten.
- S3 (Q1) WHEN a skill was edited (hash differs from its stamp) THEN it counts as `kept`, its path is named under the line, and the file is unchanged.
- S4 (Q2) WHEN the list holds A, B (deleted from disk) and C THEN `update --all` updates A and C, prints `B: gone (removed from the list)`, and the list no longer holds B.
- S5 (Q2,Q5) WHEN project A has a stale, stamp-matching `SKILL.md` that is read-only (mode 0444; the test is skipped when run as root) THEN B and C are still updated, A's line names the write error, and the exit code is non-zero.
- S6 (Q3) WHEN `update --all` has finished the projects THEN `plugin update` ran once, not once per project, and `--no-plugins` skips it; WHEN the build is not a release THEN the plugin line says why and the exit code is unaffected.
- S7 (Q4) WHEN `init`, `skills install`, `skills refresh` or `update` runs in a project, or a foreground `self-update` runs its refresh there, THEN its root is in the list exactly once; WHEN `qrtx change list`, `Maintain`, `self-update --auto`, `--quiet` or `--check` runs THEN the list file is not created or modified. Tests point `QRTX_PROJECTS_FILE` at a temp file.
- S8 (Q4) WHEN the list file is missing THEN `update --all` prints `no remembered projects` and exits 0; WHEN it holds invalid JSON THEN `update --all` prints that it was ignored, leaves the file as it was, and exits non-zero; WHEN a writer command (`init`, `skills install`, `skills refresh`, `update <dir>`) meets that file THEN it prints a note, leaves the file as it was, and does not fail.
- S9 (Q5) WHEN `.claude/skills/sdd-apply` is a symlink to `.agents/skills/sdd-apply` inside the project, or only its `SKILL.md` is a link to a file inside the project THEN that file is updated and the stamp holds its hash; WHEN the link resolves outside the project THEN the line reads `skipped <path> (symlink to <target>, outside the project)`; WHEN it is dangling THEN the line reads `skipped <path> (dangling symlink)`; nothing is written outside the project in either case.
- S10 (Q6) WHEN a foreground `self-update` ends, after an install or when already current, and two other remembered projects are behind the installed version THEN one line reads `2 other projects have older sdd skills; run: qrtx update --all`; WHEN `--quiet`, `--auto` or `--check` ran THEN no line is printed; WHEN a project's stamp is newer than the installed version THEN it is not counted.
- S11 (Q7) WHEN `update` has changed files in a project that is a git repository THEN its git history and index are unchanged and the summary ends with `changed files are uncommitted; review with git status`.
- S12 (Q8) WHEN `update --list` runs THEN each project prints `<path> <stamp version> behind|current` (an empty stamp is `behind`, a newer one `current`) and no file is modified.
- S14 (Q9) WHEN `qrtx update` runs in a project whose stamp is older THEN stderr carries no stale-skills note and no background `self-update` or `plugin update` is spawned.
- S15 (Q10) WHEN `update --all --dry-run` runs with one stale project, one with an edited skill and one missing `pr_mode` THEN the output holds `would update`, `would keep` and `would set option pr_mode` lines, no prompt is shown, and no skill file, stamp, `.sdd.yaml`, list file or plugin changes (compared by content hash before and after).
- S16 (Q11) WHEN `.claude/skills` is a symlink to a directory outside the project THEN the project line reads `skipped (skills directory resolves outside the project)` and nothing is written outside; WHEN the project is a linked git worktree (its `.git` is a file) THEN `update <dir>` there updates it and the list gains it, once.
- S17 (Q12) WHEN the running qrtx reports a version that is not a release (a dev build) THEN `update --list` shows each project as `current` and foreground `self-update` prints no count line.
- S13 (Q1) WHEN `update <dir>` names a directory that is not a project root with installed sdd skills THEN it prints `<dir>: no sdd skills installed; run: qrtx init`, does not add it to the list, and exits non-zero; a flag it does not know exits non-zero before any project is touched.

## Decisions

- D1 One new command `qrtx update`, with `skills refresh` kept as the single-project step it calls. Rejected: adding `--all` to `skills refresh` because plugins are not skills and the command name would lie; extending `self-update` because it replaces the binary and must stay safe to run unattended.
- D2 The covered projects come from a user-level remembered list that `init`, `skills install`, `skills refresh` and `update` add to. Rejected: only the current directory plus paths, because the user asked to sync recent updates into projects without naming each (answered in this plan's question); scanning the disk for projects, because it reads directories nobody pointed at. This MODIFIES self-update-refresh/D4, which rejected a registry because `self-update` is not tied to a repository; the registry is now read only by `update` and `self-update`'s one-line count, and written only by the four commands in Q4.
- D3 The list is a JSON file at `<config>/qrtx/projects.json` (same `XDG_CONFIG_HOME` rule as `PluginInstallDir`, found by its own `ProjectsFile()` helper, with `QRTX_PROJECTS_FILE` overriding it so tests never touch the real list), written by temp file and rename. It is not derived from `PluginInstallDir()`, which returns `QRTX_PLUGIN_DIR` verbatim when that is set. Rejected: a lock file, because a lost write only means a project is re-added by the next of the four commands; a database, because a list of paths needs none.
- D4 A skill is written through a link only when `SKILL.md` resolves (`EvalSymlinks`, against the resolved project root) to a regular file under that root; the skip line for other links changes from `a symlink; not written through` to the S9 wording. This MODIFIES self-update-refresh/Q2 and S3 (never write through a symlink): the old rule also skipped links that stay inside the project, which is the `Aurora` layout. Rejected: writing through any link, because a link into a shared directory would edit other projects' skills.
- D5 Prompts happen per project on a terminal, in the same words as `skills refresh`, and `--no-prompt` lists what is waiting. Rejected: one answer applied to all projects, because projects differ (`qrtx-product` keeps its own route section).
- D6 Background runs still never write into projects. The only background-adjacent addition is the foreground count line (Q6), read from the list and the stamps. Rejected: refreshing registered projects from `--auto`, because it would edit working trees nobody opened, and a stamp hash does not prove the tree is clean.
- D7 `update` never runs git and never commits. Rejected: opening a PR per project, because it is each project's decision whether its skills go through a PR; this keeps Rule 2 and each project's `pr_mode` with that project.
- D9 `--dry-run` is its own flag, apart from `--no-prompt` (which still updates skills but asks nothing and writes no config). Rejected: reusing `--no-prompt` as the preview, because it already writes skills; the preview matches `mise upgrade --dry-run` and `uca --dry-run`, where preview and no-prompt are separate.
- D10 Linked git worktrees are remembered like any project, and a deleted one is pruned as `gone`. This replaces the first draft of D10, which skipped them; apply found that the user's own projects (`qrtx-board`, `qrtx-product`, `Aurora`) are all linked worktrees, so skipping them left `update --all` empty, and the user chose to remember them. Rejected: skipping worktrees, because it defeats the remembered list for the user; remembering the main checkout instead (read from the `.git` file), because it would update a checkout the user does not work in and leave the worktrees as they were.
- D11 A kept (edited) skill stays kept and is named; the user is not offered a merge. Rejected: a three-way merge like `copier update`, because the stamp holds a hash and not the old bundle text, so there is no base to merge from; it is Deferred.
- D8 "New since last sync" is the stamp's version (already written by `RecordStamp`), compared with the running version; `update --list` and the Q6 line read it. Rejected: a separate sync-time record, because the stamp already says which qrtx wrote the skills and a second record could disagree with it.

## Risks

- The list grows with throwaway worktrees → a deleted one is pruned as `gone` by `update --all`, and `update --list` shows what is there.
- A remembered project is a worktree that was deleted and recreated, or moved → `gone` entries are dropped (S4); a moved project is re-added by the next `init`, `skills install`, `skills refresh` or `update` in it.
- Writing through an in-project symlink edits a file another tool treats as source → only files under the project root, and the summary names the target path.
- Two `update` runs write the list at once → atomic rename; at worst one entry is missing until re-added (D3).
- `update --all` prompts many times → `--no-prompt` lists and writes nothing; prompts are the same short question as `skills refresh`.
- A plugin update fails after the projects succeeded → plugin failure is its own line and exit status, and the project results stand.
- A very long list makes `--all` slow → each project is a few file reads; no network except the plugin step.

PRs: one for the change

Deploy: release qrtx with `update` and the list. Existing projects are not in the list until one of the four commands runs there, so the user runs `qrtx update <dir>` once for each existing project; a qrtx without this change ignores the list file.

Rollback: delete `<config>/qrtx/projects.json`; skills and `.sdd.yaml` already written stay valid for an older qrtx, and the symlink write-through leaves ordinary files.

## Observed

- `src/core/skills/refresh.go`: `Refresh(dir, version, ask)` skips a symlinked skill dir and a symlinked `SKILL.md`, never creates an absent skill, and writes the stamp; `RecordStamp`, `StampVersion` and `Installed` exist.
- `src/core/cli/skills_refresh.go`: `runSkillsRefresh` calls `qrtx.RepoRoot()` (current directory) and holds the whole skills-then-options flow, so it cannot take a path yet; `staleSkillsNote` reads the stamp version.
- `src/core/config_options.go`: `ConfigOptions` now lists `pr_mode` and `pr_sync`; `MissingConfigOptions(repoRoot)`, `ConfigAppendable` and `SetConfigOption` already take a root.
- `src/core/plugin_install.go`: `PluginInstallDir` resolves `QRTX_PLUGIN_DIR`, then `XDG_CONFIG_HOME`, then `~/.config`, with `qrtx/plugins`; `UpdatePlugins(name, w)` errors on a non-release build.
- `src/core/cli/plugin.go`: `Maintain` prints the stale-skills note and runs before foreground commands; `skipMaintenance` excludes `plugin`, `sync`, `self-update`, `auto` and help.
- `src/core/self_update.go`: the foreground `refreshSkills` runs `runSkillsRefresh` and is skipped for `opts.Quiet || opts.Chain`.
- Run on this machine with qrtx v0.11.36: `qrtx skills refresh --no-prompt` in `qrtx-board` printed `no sdd skills installed`, in `qrtx-product` skipped three skills as `local edits; kept` and listed `pr_mode` and `pr_sync` as unset, and in `Aurora` skipped three skills as `a symlink; not written through`. That is the manual work this plan removes.
- Already done? No command takes a project path, no list of projects exists, and no code writes through a symlink.

## Assumptions

- The user's projects are git repositories with `.claude/skills` as the skills directory that `Installed` checks; a symlink under it points into the same repository.
- Running `update` writes into other working trees only because the user runs it; the summary reminds them to review and commit.

## Non-goals

- Refreshing from a background update, `--check` or a plain command.
- Committing, pushing or opening PRs in the updated projects.
- Updating hooks in `.claude/settings*.json`.
- Finding projects by scanning the disk.
- Summarising release notes per project (the version gap is shown).
- Skills kept somewhere other than `.claude/skills` (a real `.agents/skills` with no `.claude/skills` link): `Installed` looks only there today.

## Deferred

- A `--diff` that shows how a kept skill differs from the bundle, and a three-way merge for it (what `copier update` and `cruft update` do). Needs the old bundle text, so the stamp would have to keep it or the bundle history. Slug: `skills-merge`.
- A `update --check` that exits non-zero when any project is behind, for CI or a shell prompt (`cruft check`, `mise upgrade --dry-run-code`). Slug: `update-check`.
- Per-skill filters (`--only`, `--skip`, as `uca` has). Slug: `update-filters`.

## Tasks

- [x] 1.1 Add `src/core/projects.go` with `ProjectsFile` (honours `QRTX_PROJECTS_FILE`), `RememberProject`, `Projects` and `ForgetProject` (atomic write; an invalid file is left alone and reported) and `src/core/projects_test.go`, with the config-directory rule shared through `qrtxConfigDir` in `src/core/plugin_install.go`, and `QRTX_PROJECTS_FILE` set in the test mains `src/core/propose_score_test.go`, `src/core/cli/main_test.go` and `src/core/e2e/harness_test.go` so no test touches the real list; verify: `go test ./src/core -run 'Projects' -count=1`, covers S7,S8
- [x] 1.2 In `src/core/skills/refresh.go` resolve each skill file with `EvalSymlinks` against the resolved root, write when it is a regular file under it, skip with the S9 wording otherwise, and write the stamp only when its content changes; change the label in `src/core/cli/skills_refresh.go`; update `src/core/skills/refresh_test.go`; verify: `go test ./src/core/skills -run 'Refresh' -count=1`, covers S2,S9
- [x] 1.3 Split `runSkillsRefresh` in `src/core/cli/skills_refresh.go` into `refreshProject(root, mode, w)` (mode: prompt, no-prompt or dry-run) that returns a per-project result, skips a project whose skills directory resolves outside the root, and keep `skills refresh` calling it for the current project; add a dry-run mode to `skills.Refresh` that reports and writes nothing; verify: `go test ./src/core/cli ./src/core/skills -run 'SkillsRefresh|RefreshDry' -count=1`, covers S2,S3,S15,S16
- [x] 1.4 Add `src/core/cli/update.go` and route `update` in `src/core/cli/cli.go` (`<dir>...`, `--all`, `--list`, `--no-prompt`, `--no-plugins`, `--dry-run`); summary lines, `gone` entries dropped, continue after a failure, plugin update once, a non-release build counting none as behind, and a linked worktree remembered; `src/core/cli/update_test.go`; verify: `go test ./src/core/cli -run 'Update' -count=1`, covers S1,S4,S5,S6,S11,S12,S13,S15,S16,S17
- [x] 1.5 Call `RememberProject` after `init` (`src/core/cli/setup.go`), `skills install` and `skills refresh` (`src/core/cli/cli.go`); add `update` to `skipMaintenance` and to the stale-note exemption in `src/core/cli/plugin.go`; verify: `go test ./src/core/cli -run 'UpdateRemembers|UpdateNoMaintenance' -count=1`, covers S7,S14
- [x] 1.6 In `src/core/self_update.go` print the Q6 line on both the up-to-date and the installed path, comparing stamps with the installed version (`latest` after an install, `cur` otherwise) and never under `Quiet`, `Chain` or `--check` (stubbed lookup in tests); verify: `go test ./src/core -run 'SelfUpdateBehind' -count=1`, covers S10
- [x] 1.7 Document `update` and the list in `docs/config.md`, add the `update` usage line to `src/core/cli/cli.go`'s usage text and `changelog.d/sync-projects.md`; verify: the `changelog` CI job's fragment check exits 0
- [x] 1.8 Run the full `-short` suite in the background and confirm `go run ./src/qrtx update --list` runs; verify: `go test -short ./src/core/... -count=1`

## Validate

- [x] V1.1 `go test ./src/core -run 'Projects|SelfUpdateBehind' -count=1`, covers S7,S8,S10
- [x] V1.2 `go test ./src/core/skills -run 'Refresh' -count=1`, covers S2,S9
- [x] V1.3 `go test ./src/core/cli -run 'Update|SkillsRefresh' -count=1`, covers S1,S2,S3,S4,S5,S6,S7,S11,S12,S13,S14,S15,S16,S17

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before the code is committed.
- C2 Rule 2: plan, code and archive in one PR → one PR with the plan, the code and the archive; the `PRs:` line says one for the change, and D7 leaves other projects' PR choices with them.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use `-run` filters on one package each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → each task edits with the Edit tool and runs its verify command separately.
- C5 Rule 5: Long test runs go in the background → task 1.8 runs the full package suite in the background.
- C6 Rule 7: One go-ahead per change between plan and PR → one go-ahead covers apply, push and the PR.
- C7 Rule 9: Sync the base before the PR → the worktree branch is rebased on `origin/main` before the PR is opened (`pr_sync` is the repo's setting for it).

## Review

- R1 Q5 D4 S9 the rule named only a regular-file target while S9 used a directory link, and macOS `/tmp` is itself a link → Q5 and D4 now resolve `SKILL.md` against the resolved root, for a directory or a file link, and change the skip label.
- R2 Q7 S2 `Refresh` always rewrote the stamp, so "no file written" was false and the stamp was missing from Q7 → Q7 lists the stamp and says it is rewritten only when its content changes; S2 says an older stamp is the only write; task 1.2 does it.
- R3 S5 a read-only directory does not stop an in-place write → S5 uses a read-only `SKILL.md` and says the test is skipped as root.
- R4 Q5 "a directory it cannot write" had no code → dropped; Q5 says an unwritable file is a project error.
- R5 Q9 S14 `update` was not in `skipMaintenance`, so `Maintain` would print the stale note and spawn background checks → added Q9, S14 and task 1.5.
- R6 Q4 S7 a foreground `self-update` adds the project through its `skills refresh` → Q4 and S7 say so and keep `--auto`, `--quiet` and `--check` out.
- R7 Q6 S10 the count line sat only on the refresh path and compared with the old binary's version after an install → Q6, S10 and task 1.6 use the installed version on both paths and define behind.
- R8 A1 S1 S2 the summary lacked unchanged and unset counts, and S1 needed a terminal → one line format with all counts, S1 under `--no-prompt`.
- R9 S8 Q4 an invalid list met by a writer command was uncovered → S8 now says the writer notes it, leaves the file and succeeds.
- R10 `XDG_CONFIG_HOME` hint (docs_workflow.go, tracker_identity.go, qrtx-kit/credentials.go, qrtx-telemetry/store.go) → not a conflict because they only test for `.claude/skills/<name>` or write their own files; D3 changed to name the list through its own helper with a `QRTX_PROJECTS_FILE` override, since `PluginInstallDir()` returns `QRTX_PLUGIN_DIR` verbatim.
- R12 Q10 D9 no preview existed and `--no-prompt` writes skills → added `--dry-run` (Q10, S15, D9) after comparing `mise upgrade --dry-run` and `uca --dry-run`.
- R13 Q5 Q11 S16 the review flagged that a symlinked `.claude/skills` itself would send the stamp outside the project → Q11 and S16 skip such a project.
- R14 Q4 D10 S16 the first draft skipped linked worktrees to keep the list short, but the user's own projects are linked worktrees, so `update --all` would never cover them → Q11, S16 and D10 now remember worktrees (the user chose this when asked), and `gone` pruning keeps the list from filling with deleted ones.
- R15 Q6 Q12 S17 `behind` compares versions, and a dev build has no release version to compare → Q12 counts none behind for a non-release build.
- R16 D11 Deferred `copier update` and `cruft update` merge three ways; the stamp holds only a hash, so there is no base text → kept skills stay kept, and `skills-merge` is Deferred.
- R11 S12 S13 "behind" had no rule for an empty or newer stamp, and a dangling link counts as installed → Q6 and S12 define behind; S9 reports a dangling link as skipped.
