```change
name: one-update-command
status: complete
packages: []
issues: ["kaneo:n2h6yc8b6ok0jp6loxgp17j7"]
```

## Why

After a qrtx release the user runs four commands: `qrtx self-update` for the binary, `qrtx plugin update` for the plugins, `qrtx skills refresh` or `qrtx update` for the project, and `qrtx install` for the global Claude Code part, which is the only way a new hook arrives. `qrtx update` already exists but leaves out the binary and the global install. One command should do all of it, and `self-update` should go so there is one name to remember.

## User request

{: id="user-request"}
"we should also make like update does update everythin`and remove the self-update command to use update as well". The user then accepted this reading: `qrtx update` updates the binary, the global install, the project skills and the plugins in one run; a bare `qrtx update` covers the current project and `--all` covers every remembered project; outside a project it is not a failure; `qrtx self-update` is removed and prints a pointer to `qrtx update`; the background auto-update keeps its behaviour under the new command name; `qrtx plugin update`, `qrtx skills refresh` and `qrtx install` stay.

Tracker: `kaneo:n2h6yc8b6ok0jp6loxgp17j7`

## Acceptance

- One `qrtx update` after a release installs the new binary, refreshes the global install (skills, hooks, permissions, note), refreshes the current project and updates the plugins, and prints one result line per step.
- After that run `qrtx install --check` reports nothing missing on a machine that was fully installed before.
- A machine that ran `qrtx remove`, never ran `qrtx install`, or holds only some parts keeps its config dir exactly as it was.
- A step that cannot run (a build that is not a release, Go missing, the binary outside the `go install` directory) is skipped with its reason and the other steps still run.
- `qrtx self-update` exits non-zero with `self-update was removed; run: qrtx update`, and no usage text or doc names it as a command to run.
- The once-a-day background check and the `auto on` install behave as before, and the notice says `run: qrtx update`.

## Requirements

- Q1 `qrtx update` SHALL update the binary, the global install, the projects and the plugins in one run, in that order, with one result line per step.
- Q2 A step that is skipped or fails SHALL not stop the later steps; the run SHALL exit non-zero when a step failed and zero when steps were only skipped.
- Q3 When the binary was replaced, the remaining steps SHALL run in the new binary.
- Q4 The global install step SHALL only refresh a complete install, and SHALL leave every other config dir untouched.
- Q5 `qrtx self-update` SHALL be removed with a pointer, and the background auto-update SHALL keep its behaviour under `qrtx update`.
- Q6 The flags `--check`, `--dry-run`, `--no-binary`, `--no-install` and `--no-plugins` SHALL each limit the run to what they name.

## Scenarios

- S1 (Q1) WHEN `qrtx update` runs in a project, a newer release exists and the global install is complete THEN stdout holds, in this order, a line for qrtx (`updated <old> -> <new>`), one for the global install, one for the project and one for the plugins, and the exit status is 0.
- S2 (Q3) WHEN the binary was replaced THEN the old process starts the new binary with `update --no-binary` and the caller's other arguments on the caller's terminal, runs none of the later steps itself, and exits non-zero exactly when the new binary did; `--check` and `--auto` never hand over.
- S3 (Q3) WHEN the running binary is already the latest release THEN the line reads `qrtx <version> is up to date`, no other binary is started, and the later steps run in the same process.
- S4 (Q2) WHEN the binary cannot be updated because the build is not a release, `go` is not on PATH, the binary is outside the `go install` directory, the running binary or that directory cannot be found, there is no state directory, or another update holds the lock THEN one line reads `qrtx: not updated, <reason>`, the later steps run, and the exit status is 0.
- S5 (Q2) WHEN the release lookup or the install fails (an unwritable install directory included) THEN one line reads `qrtx: failed: <error>`, the old binary is still in place, the later steps run in this process, and the exit status is non-zero.
- S6 (Q4) WHEN the config dir holds a complete install with five of the six sync hooks and `plan_writes` set THEN after `qrtx update` it holds six, `plan_writes` is still set and every hook of another tool is unchanged; a second run reports the global install as unchanged.
- S7 (Q4) WHEN the config dir has no qrtx manifest, a manifest marked opted out, or a manifest whose parts are not all four THEN every file under the config dir is byte-identical after `qrtx update`, and one line says the global install was left alone and names `qrtx install`.
- S8 (Q1) WHEN a bare `qrtx update` runs in a directory with no project sdd skills THEN one line says there is nothing to refresh there and the exit status is 0; WHEN that directory is named as an argument THEN it is a failure, as before; WHEN a bare `qrtx update` runs in the directory whose `.claude/skills` is the global skills directory (the home directory) THEN the project step skips it with a reason, asks nothing, writes no `.sdd.yaml` there and does not remember it.
- S9 (Q1) WHEN other remembered projects are behind and `--all` was not passed THEN one line gives their number and names `qrtx update --all`.
- S10 (Q6) WHEN `--dry-run` is passed THEN the binary, the config dir and every project are unchanged, no other binary is started, and each step prints what it would do.
- S11 (Q6) WHEN `--no-binary`, `--no-install` or `--no-plugins` is passed THEN that step prints nothing and does nothing; WHEN `--check` is passed THEN only the release lookup runs and prints `qrtx <v> is available (you have <v>)` or `is up to date`; WHEN `--check` or `--auto` is combined with a directory, `--all`, `--list` or `--dry-run` THEN the command exits non-zero naming the conflict.
- S12 (Q5) WHEN `qrtx self-update` runs with any arguments THEN it exits non-zero with `self-update was removed; run: qrtx update`, and `qrtx help` does not list `self-update`.
- S13 (Q5) WHEN the mode is `notify` and the daily check is due THEN the background child is `update --check --quiet`; WHEN the mode is `on` THEN it is `update --auto --quiet`, which installs the binary, runs `plugin update --quiet` with the new binary, prints nothing, and writes to no project and no config dir.
- S14 (Q5) WHEN a newer release is known in `notify` mode THEN the notice ends with `run: qrtx update`.
- S15 (Q2) WHEN the global install step fails because `settings.json` is not valid JSON THEN its line says it failed, the project and plugin steps still run, and the exit status is non-zero.
- S16 (Q1) WHEN `qrtx update` runs on a machine with five of six sync hooks THEN no "run qrtx install" notice is printed before the steps.

## Decisions

- D1 A bare `qrtx update` covers the current project; `--all` covers every remembered one. Rejected: all projects by default, because that writes uncommitted changes into other repositories without being asked.
- D2 After a binary replace the old process hands the rest to the new binary (`update --no-binary`). Rejected: carrying on in the old process, because it embeds the old skills and the old hook list.
- D3 The global install step runs only on a complete install (manifest says installed, not opted out, all four parts). Rejected: always installing, because it would undo `qrtx remove`; and refreshing only the parts a partial install holds, because `InstallClaude` writes all parts and a per-part install is a separate change.
- D4 "Cannot update the binary" is a skip, marked by `ErrNotUpdatable`. Rejected: failing as `self-update` did, because a development build or a binary installed another way still needs the other three steps.
- D5 `self-update` is removed and answers with one pointer line. Rejected: an alias that still works, because the user asked for one command; and the plain unknown-command error, because a pointer costs one line.
- D6 `--check`, `--auto` and `--quiet` move to `update`; `--auto` still does the binary and the plugins only. Rejected: letting the background run refresh a project or the config dir, because it runs unattended in whatever directory a command started in.
- D7 `SelfUpdate` in `src/core/self_update.go` only updates the binary and reports the result; the skills refresh and the count of projects behind move to the `update` command. Rejected: keeping the chain in `src/core`, because the order of the steps belongs to one place.
- D8 A bare `qrtx update` in a directory with no project skills is not a failure. Rejected: failing as before, because the command is now the one to run after a release from anywhere, and the global install covers such projects.
- D9 `--dry-run` does the release lookup and records it like `--check`, and writes nothing else. Rejected: skipping the lookup, because the dry run could not say whether a newer release exists.
- D11 `SelfUpdate` prints nothing in a run that is not `--check`; it returns the result and a one-line error, and `update` prints the step line. Rejected: keeping its own progress lines, because S5 promises one line and the prefix would double.
- D12 The skip reasons of D4 also cover a missing state directory, a binary or install directory that cannot be found, and a lock held by another update; an unwritable install directory stays a failure. Rejected: failing on a held lock, because a background `--auto` run would make a foreground `qrtx update` fail for no fault of the user.
- D13 The global install step skips with a reason when this binary is a temporary build (`isTempBuild`), as `qrtx install` refuses one. Rejected: failing, because a development build would then never get a clean `qrtx update`.
- D14 The implicit current directory is skipped when its skills directory is the global one. Rejected: treating the home directory as a project, because the project step would then ask the `.sdd.yaml` questions and write that file into the home directory.
- D10 `plugin update`, `skills refresh` and `install` stay as commands. Rejected: folding them into flags of `update`, because the user asked to remove only `self-update`.

## Risks

- The new binary cannot be started for the hand-over → the line says so and names `qrtx update --no-binary`, and the exit status is non-zero; the binary itself is already updated and smoke-tested by `smokeBinary`.
- `qrtx update` now writes under the config dir → it is the same code as `qrtx install` with its backup, only on a complete install (D3), and `--no-install` skips it.
- The release lookup needs the network, so `qrtx update` offline now reports one failed step → the other steps still run (S5), and `--no-binary` skips the lookup.
- A script or habit still calls `qrtx self-update` → it gets the pointer and a non-zero status; the changelog lists the removal and `docs/kaneo-sso.md` is updated.
- An older binary still prints `run: qrtx self-update` until it is replaced → that command exists in the older binary, so the hint stays true for it.
- On Windows the running exe was renamed aside → the hand-over starts the binary by the path `SelfUpdate` reports, which is the new file.

PRs: one for the change

Deploy: n/a (one binary; an older binary's `self-update` keeps working until it is replaced, and the commands it then calls in the new binary, `skills refresh` and `plugin update --quiet`, still exist).

Rollback: n/a (revert the commit; the only files written are the ones `qrtx install` and `qrtx update` already write).

## Observed

- `src/core/cli/update.go`: `runUpdate` parses `--all`, `--list`, `--dry-run`, `--no-prompt`, `--no-plugins` and directories, calls `refreshProject` per target, then `updatePlugins` once; a target whose result is `NoSkills` prints `no sdd skills installed; run: qrtx init` and counts as failed when it was explicit, and the implicit current directory is added as explicit. `updatePlugins` and `runningVersion` are variables tests replace. `updateUsage` holds the usage text.
- `src/core/self_update.go`: `SelfUpdate(w, opts)` returns only an error; `SelfUpdateOpts` has `Check`, `Quiet` and `Chain`; it fails with `self-update: …` when the build is not a release, `go` is missing, or the binary is not in the `go install` directory; after an install or when up to date it calls `runSkillsRefresh` and `countBehind` in a foreground run, and `runPluginUpdate` with `Chain`. `CoreMaintenance` spawns `self-update --check --quiet` or `self-update --auto --quiet` and builds the notice `run: qrtx self-update`. `smokeBinary` runs the new binary with `help` before the replace.
- `src/core/cli/self_update.go`: `runSelfUpdate` and `selfUpdateUsage`. `src/core/cli/cli.go`: `topUsage` and the help map name `self-update`, and `Run` dispatches it.
- `src/core/cli/plugin.go`: `Maintain` calls `maintainHeal`, then `skipMaintenance`, which lists `self-update` and `update`. `src/core/cli/install.go`: `maintainHeal` skips only `install`, `remove` and help, so it can print the "run qrtx install" notice before `update`; `runInstall` reads `--plan-writes`, refuses a temporary build through `isTempBuild`, calls `ensureHookShim`, `hookCommand` and `install.InstallClaude`, and prints with `printItems`; `installEnv` builds the `install.Env`.
- `src/core/install/install.go`: `InstallClaude` always records all four parts (`allParts`, unexported); `ToolState` has `Installed`, `OptedOut`, `PlanWrites` and `Parts`; `ReadManifest` reads the manifest; `CheckClaude` is what `qrtx install --check` runs. `src/core/install/heal.go`: a missing hook on an otherwise complete install is only reported.
- `src/core/projects.go`: `ProjectsBehind` counts remembered projects behind a version. `src/core/cli/skills_refresh.go`: `refreshProject`, `rememberProject`, and the result field `NoSkills`.
- Tests that exist: `TestUpdateDryRun`, `TestUpdateRejectsBadInput`, `TestUpdateNoMaintenance`, `TestUpdatePluginsOnce`, `TestUpdateContinuesAfterFailure` in `src/core/cli/update_test.go`; `TestSelfUpdateReplacesBinary`, `TestSelfUpdateUpToDate`, `TestSelfUpdateRefusesOtherDirectory`, `TestSelfUpdateChainsPluginUpdate`, `TestSelfUpdateRefreshesSkills`, `TestSelfUpdateBehind`, `TestSelfUpdateRefreshFails` in `src/core/self_update_test.go`; `TestSelfUpdateAutoNotice`, `TestSelfUpdateAutoCheckThrottle`, `TestSelfUpdateAutoOnStartsInstall` in `src/core/self_update_auto_test.go`; `TestSelfUpdateCommandArgs` and `TestMaintainStartsNothingForDevBuild` in `src/core/cli/auto_test.go`; `src/core/cli/plugin_test.go` lists `self-update` among the commands that start no maintenance; `src/core/docs_kaneo_sso_test.go` expects the text `qrtx self-update` in `docs/kaneo-sso.md`.
- Docs that name `self-update`: `README.md` (command table), `docs/plugins.md` (the update section and the `auto` modes), `docs/config.md` (the `qrtx update` section), `docs/kaneo-sso.md`. `docs/install.md` describes `qrtx install`. `changelog.d/README.md`: one fragment per change, checked by `scripts/changelog-collect.sh --check`.
- `SelfUpdate` prints its own progress through `say`, builds failures whose text holds a second line (`run by hand: …`), removes its staging directory on return and releases its lock on return; the new binary is at the path of the running one. `src/qrtx/main.go` exits 1 on any error from the command.
- `src/core/cli/main_test.go`: `TestMain` isolates `QRTX_PLUGIN_DIR` and the projects file but not `CLAUDE_CONFIG_DIR`, so a test of `update` that reached the global step would write to the developer's real config dir; `TestUpdateDryRun` and the other `TestUpdate` tests do not replace the binary step, which would go to the network.
- `RepoRoot` returns the working directory when there is no project marker; in the home directory `.claude/skills` is the global skills directory, so `refreshProject` would treat it as a project, ask the `.sdd.yaml` questions and remember it.
- `src/qrtx-kit/credentials.go` returns an error text that tells the user to run `qrtx self-update`; `docs/config.md` also names it in the section on refreshing skills; `TestDocsKaneoSSO` in `src/core/docs_kaneo_sso_test.go` requires the literal `qrtx self-update`. The case list in `skipMaintenance` holds `self-update`. Heal's adopted installs list the four parts in another order than `allParts`. `InstallClaude` keeps a global skill the user edited and writes nothing with `DryRun`.
- Process commands the tasks name: `go build ./...`, `go build -o`, `go vet ./...`, `qrtx change finish-apply --change one-update-command`, `/sdd-archive one-update-command`, `qrtx change sync-base`, `gh auth switch -u millerscout` (the account `millerscout` owns the repository; the branch is `one-update`), the environment variables `CLAUDE_CONFIG_DIR` and `QRTX_PLUGIN_DIR`, and changelog headings such as `### Changed` and `### Removed`.
- Names this change adds (none exist yet): `SelfUpdateResult`, `ErrNotUpdatable`, `ToolState.HoldsAll`, `installGlobal`, the variables `updateBinary` and `handOver`, the flags `--no-binary`, `--no-install`, `--check`, `--auto` and `--quiet` on `update`, the tests `TestSelfUpdateResult`, `TestUpdateBinaryStep`, `TestUpdateHandsOver`, `TestUpdateGlobalInstall`, `TestToolStateHoldsAll`, `TestUpdateOutsideProject`, `TestUpdateHomeDirectory`, `TestUpdateBehindLine`, `TestUpdateCheckAndAuto`, `TestUpdateNoHealNotice`, `TestSelfUpdateRemoved`, and the file `changelog.d/one-update-command.md`.
- By hand (task 3.3), binary built from this branch (`v0.11.49+dirty`) into a temporary directory, with `CLAUDE_CONFIG_DIR`, `QRTX_PLUGIN_DIR`, `QRTX_PROJECTS_FILE` and `QRTX_TELEMETRY_DIR` inside it, `QRTX_NO_UPDATE_CHECK` and `QRTX_NO_SELF_HEAL` set; the directory was removed afterwards:
  1. `update --dry-run` in the worktree, exit 0: `qrtx: not updated, this qrtx is a build that is not a release (v0.11.49+dirty), so there is nothing to compare; install a release with: go install github.com/millerscout/qrtx/src/qrtx@latest`, `global install: left alone, <tmp>/claude does not hold a complete qrtx install; run: qrtx install`, `<worktree>: no sdd skills installed here, nothing to refresh; run: qrtx init`, `plugins: not updated, this qrtx is a build that is not a release (v0.11.49+dirty)`.
  2. After `install --plan-writes` and removing the `SessionEnd` hook from `settings.json` (five of six), `update --no-binary --no-plugins`, exit 0: `global install: updated hooks (<tmp>/claude)`, `global install: Claude Code sessions started from now on load the new hooks`, then the project line. Afterwards `install --check` exits 0 with `hooks, 6 of 6`; a second run prints `global install: unchanged (<tmp>/claude)`.
  3. `update --no-binary --no-plugins` on a config dir with only a `settings.json`, exit 0: `global install: left alone, <tmp>/claude2 does not hold a complete qrtx install; run: qrtx install`; the file hashes of the config dir are identical before and after.
  4. `self-update --check`, exit 1: `qrtx: self-update was removed; run: qrtx update`.
  5. `update --no-binary --no-plugins` in an empty directory that is not a project, exit 0: the global line as in 3, then `<dir>: no sdd skills installed here, nothing to refresh; run: qrtx init`; the directory stays empty.

## Assumptions

- The user accepted the reading in **User request**, including the current project as the default and the pointer line for `self-update`.
- The apply runs in another session on Sonnet, in the worktree `/Users/aurora/projects/mimile/qrtx-one-update` on branch `one-update`.
- The installed binary of the machine is not replaced during the work; the binary step is tested with the fakes `src/core/self_update_test.go` already has.

## Non-goals

- Refreshing every remembered project by default.
- Refreshing a partial global install part by part.
- Removing or renaming `plugin update`, `skills refresh`, `install` or `auto`.
- A package-manager or download-based binary update; the binary step stays `go install`.

## Deferred

- `update-partial-install`: let `qrtx update` refresh only the parts a partial global install holds.
- `heal-notice-names-update`: let the daily self-heal notice name `qrtx update` beside `qrtx install`.

## Tasks

### Phase binary-step
{: id="phase-01" status="accepted" file="phases/01-binary-step.md"}

### Phase update-command
{: id="phase-02" status="accepted" file="phases/02-update-command.md"}

### Phase remove-self-update
{: id="phase-03" status="accepted" file="phases/03-remove-self-update.md"}

## Validate

- [ ] V1.1 `go test ./src/core -run 'TestSelfUpdate' -count=1` covers S13,S14
- [ ] V1.2 `go test ./src/core/cli -run 'TestUpdate' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S15,S16
- [ ] V1.3 `go test ./src/core/cli -run 'TestSelfUpdateRemoved|TestMaintain' -count=1` covers S12
- [ ] V1.4 `go test ./src/core/install -run 'TestToolStateHoldsAll' -count=1` covers S7

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, written with `/sdd-propose` and passed through `finish-propose` before any code changes; task 3.5 applies and archives it.
- C2 Rule 2: plan, code and archive in one PR → the plan stays uncommitted until the code is ready; task 3.6 pushes the plan, the code and the archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.4 each name tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool, ticks with `qrtx change tick`, and runs its verify command as its own call.
- C5 Rule 5: Long test runs go in the background → task 3.4 runs the whole suite in the background.
- C6 Rule 6: Leave no empty or useless folders → task 3.3 removes its temporary directory; the worktree `qrtx-one-update` is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → the user's acceptance of the plan covers the three phases, the push and the PR; every roadmap line reads `accepted`.
- C8 Rule 9: Sync the base before the PR → task 3.6 runs `qrtx change sync-base` before the push.

## Review

- R1 S4,S5,D4 `SelfUpdate` has more cannot-update returns than the three named (no state directory, binary or install directory not found, lock held), which would have counted as failures → applied: D12 and S4 make them skips; an unwritable install directory stays a failure in S5.
- R2 Q3,S2 the staging path is removed when `SelfUpdate` returns, so it cannot be the hand-over target → applied: task 1.1 has the result report the path of the running binary, which is the new file.
- R3 S1,S3,S5 `SelfUpdate` prints its own lines and its failure text has two lines and a prefix → applied: D11; task 1.2 makes it return a one-line error and print nothing outside `--check`.
- R4 S2,D2 `src/qrtx/main.go` exits 1 on any error, so the new binary's exact status cannot pass through → applied: S2 promises non-zero exactly when the new binary was non-zero.
- R5 S2,S13 `--auto` runs the plugins through `Chain`, and a hand-over would run them twice → applied: S2 says `--check` and `--auto` never hand over; task 2.5 repeats it.
- R6 S12,D5 the case list in `skipMaintenance` holds `self-update` and task 3.1 named only its comment → applied: task 3.1 keeps it in the list so the pointer line gets no notice.
- R7 Q5,S12 `TestDocsKaneoSSO` requires the literal `qrtx self-update` → applied: task 3.2 changes that assertion with the doc.
- R8 Q5,S12 `src/qrtx-kit/credentials.go` tells users to run `qrtx self-update` → applied: task 3.1 changes that text and any test that pins it.
- R9 Q5 `docs/config.md` names `self-update` in the section on refreshing skills too → applied: task 3.2 names that section.
- R10 Q4,S7 `runInstall` refuses a temporary build, and the plan did not say what the global step does then → applied: D13 makes it a skip with a reason; task 2.3 tests it.
- R11 Q4,S6 `TestMain` does not isolate the config dir, so `update` tests would install into the developer's real one → applied: task 2.1 sets `CLAUDE_CONFIG_DIR` to a temporary directory in `TestMain`, before any step exists.
- R12 Q6,S10 the existing `TestUpdate` tests would reach the network through the binary step → applied: task 2.1 makes `TestMain` replace `updateBinary` with a fake for every test.
- R13 D8,S8 in the home directory the project step would refresh the global skills, ask the `.sdd.yaml` questions and write there → applied: D14, S8 and `TestUpdateHomeDirectory` in task 2.4.
- R14 D3,S7 an install heal has not adopted yet has no manifest and is left alone → not a conflict because S7 names the no-manifest case and its line names `qrtx install`, which adopts it.
- R15 D3 adopted installs list the four parts in another order → applied: task 2.3 says `HoldsAll` compares as a set.
- R16 A3,S7 hint omitempty-vs-presence on `parts` → not a conflict because an empty list means all parts (`has` in `src/core/install/install.go`), and S7 compares bytes, not the field.
- R17 Observed the packet's "other code" list (skill installers, `sdd/changes` readers, the telemetry bench, the `CLAUDE_CONFIG_DIR` usage text) → not a conflict because none of them is on an update path; the one that mattered, `.claude/skills` in the home directory, is R13.

## Gaps

- G1 Acceptance the first run after this release still needs `qrtx self-update`, because the installed binary's `update` has no binary step → applied: task 3.2 says so in the changelog.
- G2 Tasks a hook added by `qrtx update` only loads in Claude Code sessions started afterwards → applied: task 2.3 prints one line saying so when the hooks changed.
- G3 Deferred a partial global install never gets a new hook from `update` → deferred: `update-partial-install` in Deferred; the daily notice still names `qrtx install`.
- G4 Scenarios whether `--no-prompt` and the other flags reach the new binary after a hand-over → none: S2 passes the caller's other arguments unchanged and task 2.1 tests it.
