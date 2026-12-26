```change
name: update-partial-install
status: complete
packages: []
issues: ["kaneo:jmm2vfjpiujbx5h85ft56mxb"]
```

## Why

`qrtx update` treats the global Claude Code install as all or nothing. When `qrtx-install.json` records a complete install it rewrites all four parts, and silently puts back whatever was missing. Any other state gets the same line: `global install: left alone, <dir> does not hold a complete qrtx install; run: qrtx install`. That covers a hooks-only machine, a skills-only machine, an install whose manifest was lost while every file is still there, and an older adopted install that lists only some parts. The line does not say what is missing or what `qrtx install` would add. It also never refreshes the global skills that such an install holds, while the project step of the same run says those skills "apply". So after a release they stay old with no word, and `qrtx install --check` reports them stale.

The approach: update reads what is on disk, with the same per-item check `qrtx install --check` runs. A complete install, recorded or found whole on disk, is refreshed and checked as today, and update now says what it restored. A partial install never gains a part. Update refreshes the untouched stale skills it holds, and prints one line naming the parts held, each missing part or item, and the exact command (`qrtx install`) that adds them. The plugin step gets the same treatment: a plugin recorded in `plugins.json` whose binary is gone is named with `qrtx plugin install <name>`.

## User request

{: id="user-request"}
Decide how `qrtx update` should behave when the global install under `~/.claude` (skills, manifest, hooks in `settings.json`, permissions, the CLAUDE.md block, plugins) is only partly present, for example some skills or hooks missing. Today it updates what is there; it should detect the partial state and either finish the install or say exactly what to run. Start from the update flow in `src/core/cli/update.go` (including `globalSkillsDir()`), the install check behind `qrtx install --check` (`src/core/install/install.go`, `CheckClaude`), and `src/core/cli/skills_refresh.go`. Reproduce a partial install in a temp `CLAUDE_CONFIG_DIR`/HOME, never in the real `~/.claude`. Plan only; the user gives the go-ahead to implement, push and open a PR.

Tracker: `kaneo:jmm2vfjpiujbx5h85ft56mxb`

## Acceptance

- On a config dir whose manifest records a complete install but where some skills, hooks, permission rules or the CLAUDE.md block were removed, `qrtx update` restores them as today. It also prints `global install: restored <item>[, <item>...]`, naming each item that was missing, and `qrtx install --check` exits 0 afterwards.
- On a config dir where every part is whole on disk but the manifest is missing or lists fewer than four parts, `qrtx update` refreshes it as a complete install and records all four parts. A second run reads `global install: unchanged, checked (<dir>)`.
- On a partial install (hooks only, skills only, or any mix short of all four parts), `qrtx update` adds no part and no item. It prints one line that names the parts held, each missing part or item, and `run: qrtx install`. It exits 0.
- On such a partial install, global skills that are untouched copies of an older bundle (their hash matches the `.qrtx-skills.json` entry) are refreshed by `qrtx update`, and `qrtx install --check` no longer lists them as stale. Edited and linked skills are kept.
- A config dir with no qrtx in it, or one taken out with `qrtx remove`, is left byte for byte as it was. Each gets its own line naming `qrtx install`. `--dry-run` writes nothing in any of these cases and says what a real run would do.
- When `plugins.json` records a plugin whose binary is gone, the plugin step of `qrtx update` names it with `run: qrtx plugin install <name>` and does not fail.

## Requirements

- Q1 The global install step SHALL keep refreshing and checking an install whose manifest holds all four parts, and SHALL name each item it restored that was missing before the refresh.
- Q2 An install that is not opted out, whose four parts are all whole on disk, and whose manifest is missing or lists fewer parts, SHALL be refreshed and checked as a complete install, and the manifest SHALL then record all four parts.
- Q3 A partial install SHALL NOT gain a part or an item it lacks. The step SHALL print one line naming the parts held, each missing part or item, and `run: qrtx install`.
- Q4 On a partial install the step SHALL refresh each held global skill that is an untouched copy of an older bundle, and SHALL keep edited and linked skills.
- Q5 An opted-out config dir, and one with no qrtx part at all, SHALL stay byte-identical, and the step SHALL print a line for each that names `qrtx install`.
- Q6 `--dry-run` SHALL write nothing under the config dir in any branch and SHALL say what a real run would do. A partial, empty or opted-out state SHALL exit 0. A failed write SHALL fail the global step only, and the later steps SHALL still run.
- Q7 The plugin step SHALL name each catalog plugin that `plugins.json` records but whose binary is missing, with `run: qrtx plugin install <name>`, and SHALL NOT fail for it.
- Q8 On a complete, healthy install the output and the files SHALL be the same as before this change.

## Scenarios

- S1 (Q1) WHEN the manifest holds all four parts, `skills/sdd-archive` is deleted and every sync hook is stripped from `settings.json` THEN `qrtx update --no-binary --no-plugins --no-prompt` prints `global install: updated skills, hooks, checked (<dir>)` followed by `global install: restored skill sdd-archive, 6 of 6 sync hooks`, and `qrtx install --check` exits 0.
- S2 (Q2) MODIFIES one-update-command/S7 WHEN every part is whole on disk and `qrtx-install.json` is missing THEN `qrtx update` prints `global install: no manifest held all four parts; recording the install found in <dir>` and `global install: updated manifest, checked (<dir>)`, `qrtx-install.json` lists all four parts, and a second run prints `global install: unchanged, checked (<dir>)`.
- S3 (Q2) MODIFIES update-runs-install-check/S4 WHEN every part is whole on disk, the manifest lists only `hooks` and `skills`, and `plan_writes` is set THEN update refreshes and checks it as in S2, the manifest then lists all four parts, and `plan_writes` is still set.
- S4 (Q3) WHEN the config dir holds only what `qrtx skills install --hooks --global` writes THEN every file under it is byte-identical after `qrtx update`, the exit status is 0, and the line reads `global install: partial in <dir>: has hooks; missing CLAUDE.md block, permission rules, skills; run: qrtx install`.
- S5 (Q3) WHEN the manifest lists `hooks` and `skills` and `skills/sdd-archive` is deleted THEN `sdd-archive` is not recreated, and the partial line lists `skill sdd-archive` among the missing items.
- S6 (Q4) WHEN the manifest lists `hooks` and `skills`, the CLAUDE.md block is absent, and `skills/sdd-apply` is an untouched copy of an older bundle (its hash matches the `.qrtx-skills.json` entry) THEN after `qrtx update` `sdd-apply` equals the bundled skill, the partial line ends its held list with `refreshed skill sdd-apply`, `settings.json`, `CLAUDE.md` and `qrtx-install.json` are byte-identical, and `qrtx install --check` lists `sdd-apply` as `ok`.
- S7 (Q4) WHEN the config dir holds only the three skills (no manifest, no hooks), one stale (its stamp entry matches its hash) and one edited (no matching hash) THEN the stale one is refreshed, the edited one is byte-identical, and no `settings.json`, `CLAUDE.md` or manifest is created.
- S8 (Q5) MODIFIES one-update-command/S7 WHEN qrtx was taken out with `qrtx remove` THEN every file is byte-identical and the line reads `global install: left alone, qrtx was removed from <dir> with qrtx remove; run: qrtx install to add it back`.
- S9 (Q5) WHEN the config dir has only another tool's `settings.json` and no qrtx part THEN every file is byte-identical, the exit status is 0, and the line reads `global install: none in <dir>; run: qrtx install`.
- S10 (Q6) WHEN `qrtx update --dry-run` runs on the states of S1, S2, S4 and S6 THEN every file under the config dir is byte-identical, S1 and S2 print `would update` lines, S2 prints `would record the install found in <dir>`, and S6 prints `would refresh skill sdd-apply` in the partial line.
- S11 (Q6) WHEN the partial refresh of S6 cannot write `skills/sdd-apply/SKILL.md` (the file is mode 0444, test skipped when run as root) THEN the line reads `global install: failed: <error>`, the project and plugin steps still run, and the exit status is non-zero.
- S12 (Q7) WHEN `plugins.json` records `tracker-kaneo` at `v0.11.50` and `qrtx-tracker-kaneo` is not in the plugin directory, on a release build THEN `qrtx plugin update` prints `tracker-kaneo: recorded at v0.11.50 but <path> is gone; run: qrtx plugin install tracker-kaneo`, exits 0, and updates the other outdated plugins as before. `qrtx plugin update --quiet` prints nothing.
- S13 (Q8) WHEN the install is complete and current THEN `qrtx update` prints exactly `global install: unchanged, checked (<dir>)` for the step, with no `restored`, `partial` or `recording` line, and no file under the config dir changes.

## Decisions

- D1 For a partial install, update tells and does not finish. It finishes only when the manifest records a complete install (as today) or every part is whole on disk (D2). Rejected: finishing every partial install with `InstallClaude`, because it would add parts the user never chose or took out. A hooks-only machine from `skills install --hooks --global` would gain skills, a CLAUDE.md block and permission rules. qrtx already refuses this elsewhere: heal's `Assess` (`src/core/install/heal.go`) never reports a part an install never had, `TestAdoptedHooksOnlyInstallIsNotNagged` pins it, and one-update-command D3 refused it because it "would undo `qrtx remove`". Rejected: keeping the generic `left alone` line, because the user cannot tell what is missing or what the command adds.
- D2 An install with all four parts whole on disk is adopted: update refreshes it with `installGlobal`, which records all four parts, then runs the check. "Whole" uses the check's items. Each skill is `ok`, `stale`, `edited` or `linked`. Hooks have the full count. No permission rule is missing. The block is `ok`. `PlanWrites` comes from the manifest when there is one. With no manifest it is true when `settings.json` already allows `Bash(qrtx change new:*)`, and adoption records that value, so a plan-writes install is checked against its full rule list. Rejected: leaving it alone (one-update-command S7, update-runs-install-check S4), because nothing is missing but the record, and the refresh writes nothing the user lacks except the manifest. one-update-command D3 left per-part behaviour to "a separate change"; this is that change.
- D3 The partial refresh touches skills only, through a new `install.RefreshHeld` that calls `skills.RefreshWith` with no `Ask`. RefreshWith skips a missing skill directory and keeps a copy with no matching hash. A copy without a stamp entry is `edited` and kept, as with `skills refresh`. `RefreshHeld` does a dry `RefreshWith` first and runs the real one only when a skill would update, so the stamp is written only when a skill was refreshed. Rejected: `installSkills`, because its `skills.InstallKeep` creates missing skills (against Q3). Rejected: refreshing hook commands too, because `MergeSyncHooks` would add the missing hooks, and a hook that runs a deleted binary is heal's repair (`Heal` with `ReplaceHooks`).
- D4 A partial, empty or opted-out state exits 0. Rejected: non-zero, because a hooks-only or skills-only setup is a deliberate choice, scripts run `update --no-prompt` after every release, and `qrtx install --check` is the strict gate.
- D5 The restored items go on a second line after the existing `global install: updated …, checked (<dir>)` line. They are computed from the check's items before the refresh: each item that was `missing` (skill name, `<want-have> of <want> sync hooks`, `<n> permission rules`, `CLAUDE.md block`). Rejected: rewording the first line, because `TestUpdateGlobalInstall` and `TestUpdateInstallCheck` read it and it is the step's output contract.
- D6 The on-disk survey is a new `install.Inventory(env)` built on `CheckClaude`'s items, so update and `install --check` agree item by item. Rejected: `install.Assess`, because for a manifest install it reports the recorded `Parts`, not what is on disk, and it folds stale skills and hand removals into one list.
- D7 The partial skills refresh also runs on a temporary build, because skill files carry no binary path. The complete and adopt branches keep `refusesTempBuild`, because they write hook commands. Rejected: skipping the whole step on a temporary build, because the stale skills would stay old for no reason.
- D8 The plugin case is a line inside `qrtx.UpdatePlugins`, which reads `plugins.json` itself with `readPluginManifest(dir)` once per run (today only `ListPlugins` reads it, and it discards the records): a catalog plugin with a record and no file. It is not a failure and gets no reinstall. Rejected: reinstalling it, because the user may have deleted it on purpose and a reinstall builds from the network. Rejected: adding a field to `PluginInfo`, because `plugin list --json` prints that struct and its contract would change. Rejected: dropping the record, because that loses the pinned version.
- D9 The partial line has a fixed shape: `global install: partial in <dir>: has <parts>[; refreshed skill <name>[, …]]; missing <items>; run: qrtx install`. Parts and items are listed in `allParts` order (block, hooks, permissions, skills). The `has` list uses the part names `block`, `hooks`, `permissions` and `skills`. A missing part is named as a whole (`skills`, `CLAUDE.md block`, `permission rules`, `sync hooks`). A held part with gaps is named by item (`skill sdd-archive`, `2 of 6 sync hooks`, `3 permission rules`). Rejected: one line per item, because the step promises one result line (`updateUsage`).

## Risks

- A CLAUDE.md whose qrtx markers do not pair up counts as `broken`, so the install is partial, and the `qrtx install` the line names then fails its preflight → the partial line names `CLAUDE.md block (markers do not pair up)` for that case, the same note `install --check` shows, so the user knows what to fix first.
- Adoption (D2) turns a deliberate "all four by hand, no manifest" setup into a managed one → the manifest only records what is already there, and the line says that update recorded the install. `qrtx remove` still takes out the hooks, skills and block. It keeps the permission rules found at adoption, because `syncAllow` claims no rule that was already there (`AllowAdded` stays empty), so remove never deletes a rule the user may have written.
- The hooks-only line now appears on every `qrtx update` for users who chose hooks only → one line, exit 0, no write. This is the "say exactly what to run" the request asks for. Heal's notice stays silent for that case (`TestAdoptedHooksOnlyInstallIsNotNagged` is unchanged).
- A user who deleted a plugin binary on purpose gets the D8 line on every `qrtx update` and `plugin update`, and qrtx has no `plugin remove` to drop the record → accepted for this change: one line, exit 0. Deleting the entry from `plugins.json` silences it, and the docs sentence of task 2.2 says so.
- A partial refresh racing another qrtx writing the same skills → `RefreshWith` writes each file whole and the stamp last, the same as `qrtx skills refresh` and heal's `HealSkills` path today.

Deploy: one binary. `qrtx-install.json` keeps its format, and an older qrtx reads a manifest that lists all four parts as before. Users get it with `qrtx update`, whose hand-over runs the new step.

Rollback: revert the PR. A manifest written by adoption (D2) is the same file `qrtx install` writes, and an older qrtx treats it as a complete install. Skills refreshed by the partial path are the bundled ones, with the stamp `skills refresh` writes.

PRs: one for the change

## Observed

- Reproduced in throwaway homes with the worktree build (`go build -o <scratchpad>/bin/qrtx ./src/qrtx`, v0.11.57), with `HOME`, `CLAUDE_CONFIG_DIR`, `XDG_CONFIG_HOME` and `QRTX_PLUGIN_DIR` set to a fresh temp dir and `QRTX_NO_SELF_HEAL=1`. Every update command was `qrtx update --no-binary --no-plugins --no-prompt`. Scripts: `scratchpad/repro.sh`, `scratchpad/repro2.sh`.
  - A: complete install, `skills/sdd-archive` deleted, `hooks` key removed. `qrtx install --check` → `missing …/sdd-archive/SKILL.md (skills)`, `missing …/settings.json (hooks, 0 of 6)`, `[exit 1]`. Update → `global install: updated skills, hooks, checked (<dir>)`, `[exit 0]`, and `install --check` is then all `ok`, `[exit 0]`. It finishes the install but never says that it put back what was missing.
  - B: complete install, CLAUDE.md emptied, `permissions` removed. Update → `global install: updated permissions, block, checked (<dir>)`, `[exit 0]`.
  - C: only `qrtx skills install --hooks --global` (writes `settings.json` only, no manifest). Update → `global install: left alone, <dir> does not hold a complete qrtx install; run: qrtx install`, `[exit 0]`. `install --check` → three skills `missing`, hooks `ok (6 of 6)`, permissions `missing`, block `missing`, `[exit 1]`.
  - D: complete install, then `qrtx-install.json` deleted (every other file whole). Update → the same `left alone` line, `[exit 0]`.
  - E: complete install, manifest parts set to `["hooks","skills"]`, every file whole. Update, from the home dir and from a project with no project skills → `left alone`, then `<proj>: no project sdd skills; the global ones in <dir>/skills apply, nothing to refresh here`, `[exit 0]`.
  - G: as E, plus `sdd-apply` made a stamped older copy. `install --check` → `stale …/sdd-apply/SKILL.md (skills)`, `[exit 1]`. Update → `left alone`, and the project line says the global skills "apply". `install --check` afterwards → still `stale`, `[exit 1]`.
  - H: skills only (manifest, settings.json and CLAUDE.md deleted), `sdd-apply` stale. Update → `left alone`. `qrtx install --heal` → prints nothing, `[exit 0]`: `Assess` returns healthy when there is no manifest and no hook, so nothing refreshes these skills.
  - P: `plugins.json` records `tracker-kaneo` at `v0.11.50` and no binary is present. `qrtx plugin list` → `tracker-kaneo    not installed`, `[exit 0]`. `UpdatePlugins` skips a row that is not installed without a line (`src/core/plugin_install.go`, `case !r.Installed:` prints only for a named plugin).
- `src/core/cli/update.go` `updateGlobal`: `install.ReadManifest`, then `!state.HoldsAll()` → the `left alone` line and `return false`. Otherwise `refusesTempBuild`, `installGlobal` and `checkInstall` (= `install.CheckClaude`). `globalSkillsDir()` only reports `skills.Installed(<cfg>/skills)`. The project step uses it to say the global skills apply (`update.go`, `res.NoSkills` case), and `skills_refresh.go` `runSkillsRefresh` does the same.
- `src/core/install/install.go`: `HoldsAll` needs `Installed`, not `OptedOut`, and all of `allParts` = block, hooks, permissions, skills. `InstallClaude` always records `Parts: allParts`. `installSkills` calls `skills.InstallKeep` (creates missing skills), then `RefreshWith`. `skillStates` classifies each skill as ok, missing, stale, edited or linked from a dry `RefreshWith`. `CheckClaude` returns per-item states: skills by name, hooks `have of want`, permissions with the missing rules, block ok, missing or broken.
- `src/core/skills/refresh.go` `RefreshWith`: it `continue`s on a missing skill directory. It replaces a file only when the stamp hash matches (an untouched older copy). Otherwise it keeps the file as `local edits` when `Ask` is nil. It ends with `writeStamp` unless it is a dry run.
- `src/core/install/heal.go`: `Assess` adopts a no-manifest install that has hooks, and never reports a part the install never had. `Heal` with `HealSkills` refreshes stale skills only when the install is known (a manifest, or hooks).
- Archived promises this change modifies: `sdd/changes/archive/2026-12-19-one-update-command/change.sdd.md` S7 (no manifest, opted out, or not all four parts → byte-identical, a `left alone` line) and D3. `sdd/changes/archive/2026-12-19-update-runs-install-check/change.sdd.md` S4 (no check runs for a missing or partial manifest). The tests that pin them: `TestUpdateGlobalInstall` `leave(...)` cases in `src/core/cli/update_test.go` ("no manifest" and "some parts" both have every file whole, so under D2 they become adoption cases; "opted out" stays left alone) and `TestUpdateInstallCheck`.
- `src/core/plugin_install.go`: `ListPlugins` marks a row installed only when `qrtx-<name>` is a regular file in `PluginInstallDir()`. `UpdatePlugins` skips rows that are not installed. `plugin update --quiet` passes `io.Discard` (`src/core/cli/plugin.go`). `PluginInfo` is printed by `plugin list --json`.
- `docs/config.md` line 77 describes step 2 as "left byte for byte as it is" for the non-complete cases. `updateUsage` in `update.go` says "only on a complete install".

## Assumptions

- The parent session asked this session to decide between finishing the install and telling the user. The plan picks the split in D1 and D2: finish when the install is complete in the manifest or whole on disk, otherwise tell, refresh only held skills, and never add a part. The user confirms it with the go-ahead.
- Plugins live under the qrtx config dir (`PluginInstallDir()`), not under `~/.claude`. They are covered here because the request lists them, through the plugin step of `qrtx update`.
- `--dry-run` never prints the restored line (S1), because nothing is restored. It prints the `would update` line, as today.

## Non-goals

- Restoring a part, or an item of a held part, on a partial install. `qrtx install` does that, and the line names it.
- Repairing hook commands that point at a deleted binary. Heal's `ReplaceHooks` path does that.
- Changing `qrtx install --check`, heal's notice, or `plugin list` output.
- Reinstalling a plugin whose binary is gone.

## Deferred

- None.

## Tasks

### Phase global-install
{: id="phase-01" status="accepted" file="phases/01-global-install.md"}

### Phase plugins
{: id="phase-02" status="accepted" file="phases/02-plugins.md"}

## Validate

- [ ] V1.1 `go test ./src/core/install -run 'TestInventory|TestRefreshHeld' -count=1` covers S4,S5,S6,S7
- [ ] V1.2 `go test ./src/core/cli -run 'TestUpdatePartialInstall|TestUpdateGlobalInstall|TestUpdateInstallCheck|TestUpdateDryRun|TestUpdateBinaryStep' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S13
- [ ] V1.3 `go test ./src/core -run 'TestPluginUpdateNamesMissingBinary|TestPluginListUpdate' -count=1` covers S12

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, then `/sdd-apply` and `/sdd-archive` (task 2.3).
- C2 Rule 2: plan, code and archive in one PR → task 2.3 archives on the same branch before the push. `PRs: one for the change`.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 use `-run` filters on one package each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with Edit or Write, and its `verify:` runs as its own command.
- C5 Rule 5: Long test runs go in the background → the targeted runs are short. Any `./src/core/...` run in task 2.3 goes in the background.
- C6 Rule 6: Leave no empty or useless folders → the scratchpad `home.*` dirs from the repro are removed when this session ends. The worktree `qrtx-update-partial-install` stays until the PR is opened, then task 2.3 lists `git worktree list` for removal after merge.
- C7 Rule 7: One go-ahead per change between plan and PR → the plan stops here and asks once for implement, push and PR. Both phases stay `review` until that go-ahead.
- C8 Rule 9: Sync the base before the PR → task 2.3 runs `qrtx change sync-base` before the commit.

## Review

- R1 D2,A2,S2 with no manifest `CheckClaude` checks permissions against a want list without `Bash(qrtx change new:*)`, so whole-on-disk and the adopted `plan_writes` were undefined → changed D2: with no manifest, PlanWrites is inferred from that rule being present in `settings.json` and recorded on adoption.
- R2 D2,K2 adoption through `InstallClaude` claims no permission rule that was already there (`syncAllow`), so `qrtx remove` after adoption keeps those rules → changed the K2 risk: remove keeps the adopted permission rules, and never deletes a rule the user may have written.
- R3 S7,A4,Q4,D3 a copy with no stamp entry is `edited` (`skillStates`, `RefreshWith` with nil `Ask`), so an unstamped "stale" copy is not refreshed → changed S7 (the stale copy has a matching stamp entry), A4 and D3 (only a matching stamp entry counts; an unstamped copy is kept, as with `skills refresh`).
- R4 D3,S7 a non-dry `RefreshWith` writes the stamp even when nothing changed (new version or missing file) → changed D3: `RefreshHeld` runs a dry pass first and writes only when a skill would update.
- R5 S11 a read-only directory does not stop rewriting an existing writable `SKILL.md` → changed S11: the file is mode 0444, and the test is skipped as root.
- R6 D8,2.2 `UpdatePlugins` reads no manifest, and `ListPlugins` discards the records → changed D8 and task 2.2: `UpdatePlugins` calls `readPluginManifest(dir)` once per run, and `PluginInfo` is unchanged.
- R7 1.3,V1.2 the last block of `TestUpdateInstallCheck` removes the manifest from a complete install and expects `left alone`, which is adoption under D2 → changed task 1.3: that block becomes an adoption check.
- R8 1.3,V1.2,S9 `TestUpdateDryRun` and `TestUpdateBinaryStep` run with an empty config dir and assert `left alone`, which S9 changes to `none in` → changed task 1.3 and V1.2: both assert the new line and run under V1.2.
- R9 hint uncited-writer (`QRTX_PLUGIN_DIR`, `XDG_CONFIG_HOME`; `self_update.go`, `tracker_identity.go`, `qrtx-kit/credentials.go`, `qrtx-telemetry/store.go`, the `.claude/skills` sites) → not a conflict because the new code only reads `plugins.json` and never writes it. `self_update` writes `core-state.json`/`auto.json` in step 1, the XDG readers touch credentials and telemetry only, and the `.claude/skills` sites are project paths this plan does not change.

## Gaps

- G1 Tasks `docs/install.md:23` also says update "leaves any other config dir alone", and no task named it → applied: task 1.5 updates it.
- G2 Tasks `docs/plugins.md:29` describes `plugin update` and would not mention the new line → applied: task 2.2 adds one sentence.
- G3 Tasks task 1.3 covers 12 scenarios in one test, which is hard to read when it fails → applied: one `t.Run` subtest per scenario.
- G4 Opportunities `runSkillsRefresh` at home already says the global skills are refreshed by `qrtx update`, which was false for a partial install and becomes true with Q4 → none: no wording change needed.
- G6 Scenarios S4's missing list was not in D9's `allParts` order, and D9 did not name the `has` list → applied: S4 reordered, and D9 names the part names. A Risks line was also added for a plugin removed on purpose (no `plugin remove` exists).
- G5 Scenarios the no-manifest adoption path (S2) on a temporary build keeps `refusesTempBuild` (D7), same as the complete path today → none: covered by the existing temporary-build case in `TestUpdateGlobalInstall`.
