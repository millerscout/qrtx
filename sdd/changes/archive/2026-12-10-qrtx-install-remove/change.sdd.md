```change
name: qrtx-install-remove
status: complete
packages: []
```

## Why

On a fresh machine `go install` gives the `qrtx` binary and nothing else: the sdd skills come from a per-project `qrtx init`, the sync hooks from `qrtx skills install --hooks --global`, and nothing tells the agent to plan with qrtx. Claude Code then ignores qrtx. There is also no way back: no command removes the hooks or skills, so a user edits `settings.json` by hand. Two top-level commands, `qrtx install` and `qrtx remove`, close both gaps. Running `qrtx install` again repairs a broken setup, and the hooks call a heal entry so a reset settings file fixes itself.

## User request

"i have installed qrtx on another machine, using claude code it doesn't automatically uses qrtx to plan and its skills or hook ... why and how configure", then "lets plan a way to setup that automatically in a command and add/remove so it's easy", "more generic so the user may install on whenever he has like openspec does", "enable commands to run in plan mode when makes sense", "it should self-heal and configure when something broke", and "may we just have like qrtx install/remove, it seems simpler".

## Acceptance

- On a machine with only the `qrtx` binary, `qrtx install` leaves Claude Code with the three sdd skills, the sync hooks and the plan-with-qrtx instruction, and a new Claude Code session lists `/sdd-propose`.
- `qrtx remove` takes every one of those and the read-only permission entries back out, including from a machine installed before this change, and leaves every other hook, permission and setting in `settings.json` exactly as it was.
- Running `qrtx install` twice changes nothing the second time; running it after something broke restores it.
- In Claude Code plan mode, the read-only qrtx commands run without a prompt and the ones that write still prompt.
- Skills older than the binary are repaired at the next session start without the user running a command, and one line says so. A reset `settings.json` or a hook whose binary is gone is reported by the next qrtx command with one line saying to run `qrtx install` (the hooks that would repair it are the ones that broke). A single skill, hook or block the user deleted by hand is only reported, with the command that restores it.

## Requirements

- Q1 `qrtx install` SHALL install the three embedded skills globally, merge the sync hooks into the user-wide Claude Code settings, add the instruction block to `CLAUDE.md`, and add the read-only `permissions.allow` entries, writing a backup of every file it changes first (the backup belongs to `install` and `remove`, not to the existing `skills install` path).
- Q2 `qrtx install` SHALL be idempotent: a second run on a healthy install writes no file.
- Q3 `qrtx remove` SHALL remove only what qrtx owns (sync hook commands, the marker block, the three embedded skill names, the exact `permissions.allow` entries it added), with or without a manifest, and SHALL record an opt-out so heal never reinstalls it.
- Q4 Every write to `settings.json` SHALL keep all keys and entries it does not own, keep the file mode, follow a symlink instead of replacing it, and abort without writing when the file changed since it was read or is not valid JSON.
- Q5 `qrtx install --check` SHALL change nothing, report each item per tool, and exit non-zero when any is broken.
- Q6 Heal SHALL repair clear breakage (skills older than this binary at a surviving `sync begin --hook`; a dead binary path in a hook or a settings file that lost every qrtx hook when `qrtx install --heal` runs) and only report it from any other command, only notify for a single item removed by hand, never reinstall after `qrtx remove`, and write nothing on a healthy install.
- Q7 Heal SHALL run from a trigger that is not only the hook in `settings.json`, and SHALL adopt an existing install that has no manifest.
- Q8 The read-only command set that `permissions.allow` names SHALL hold only commands, with the flags the prefix lets through, that change nothing, and the sdd-propose skill SHALL tell the agent which `qrtx` commands it may run in plan mode.
- Q9 The instruction block SHALL tell the agent to use `/sdd-propose` only inside a qrtx project.
- Q10 The existing `qrtx init`, `qrtx skills install` and their flags SHALL behave as today.

## Scenarios

- S1 (Q1) WHEN `qrtx install --tools claude` runs with an empty `CLAUDE_CONFIG_DIR` THEN the directory holds `skills/sdd-propose`, `skills/sdd-apply` and `skills/sdd-archive`, the five sync hooks in `settings.json`, the marker block in `CLAUDE.md`, and `<file>.qrtx-bak-<time>` copies of any file that existed before.
- S2 (Q2) WHEN `qrtx install` runs twice THEN the second run prints `unchanged` for every item and no file's modification time changes.
- S3 (Q3) WHEN `qrtx remove` runs on a `settings.json` that holds the qrtx hooks, the Orca hooks and a `model` key, and there is no manifest THEN only the qrtx hooks are gone, `jq -S` shows the rest equal to before, and empty hook groups are pruned.
- S18 (Q3) WHEN the settings hold `sdd sync begin --hook` or `"/x/sdd" sync heartbeat --hook --quiet` beside the qrtx hooks and `qrtx remove` runs THEN the two `sdd` hooks are still there.
- S4 (Q3) WHEN a user skill named `sdd-notes` sits beside the embedded ones and `qrtx remove` runs THEN `sdd-notes` is still there.
- S5 (Q4) WHEN `settings.json` is a symlink to another file THEN install and remove edit the target and the link is still a link, with the target's mode unchanged.
- S6 (Q4) WHEN `settings.json` is not valid JSON, or another process rewrites it between read and write THEN nothing is written, the exit is non-zero and the message names the file.
- S7 (Q5) WHEN `qrtx install --check` runs on a healthy install THEN it exits 0 and writes nothing; after one hook is deleted it exits non-zero and names the hook.
- S8 (Q6) WHEN a hook command points at a qrtx path that no longer exists, or the skills are older than the binary, or `settings.json` was reset THEN `qrtx install --heal` repairs it, prints one line, and a second heal writes nothing; at a surviving `sync begin --hook` the stale skills are repaired the same way.
- S9 (Q6) WHEN one skill directory was deleted by hand THEN heal prints how to restore it and does not recreate it.
- S10 (Q6) WHEN `qrtx remove` ran and a session starts THEN heal restores nothing.
- S11 (Q7) WHEN `settings.json` has been reset and the heal hook went with it, THEN any other qrtx command run later prints one line telling the user to run `qrtx install` (at most once a day, from qrtx's own state dir, writing nothing under the config dir), and `qrtx install` or `qrtx install --heal --hook` repairs it.
- S17 (Q8) WHEN the install is broken and an allowlisted command such as `qrtx change list` runs in plan mode THEN no file under the config dir changes; the update check follows the user's own `qrtx auto` setting and `install` does not change it.
- S12 (Q7) WHEN an install made before this change has no manifest THEN heal writes one from what it finds and `qrtx remove` still removes everything.
- S13 (Q8) WHEN the permission entries are installed THEN `settings.json` allows exactly the read-only prefixes (`change list`, `change status`, `change review-packet`, `constitution show`, `sync status`, `skills list`, `install --check`), and no entry for `change new`, `change finish-propose`, `sync inbox`, `sync claim` or `change propose-context`; with `--plan-writes` it also allows `change new`.
- S14 (Q9) WHEN the agent works in a repo without `sdd/changes`, `sdd/constitution.md` or `.sdd.yaml` THEN the block does not tell it to scaffold a change there.
- S15 (Q10) WHEN `qrtx init` and `qrtx skills install --hooks --shared` run after this change THEN their output lines and the settings JSON they produce are as before, and they write no backup file.
- S16 (Q6) WHEN two of the five sync hooks are missing THEN heal only reports them, and WHEN all five are missing THEN heal restores them.

## Decisions

- D1 The surface is `qrtx install` and `qrtx remove` only; status is `install --check`, repair is running `install` again, and refresh is the same. Rejected: `setup add|remove|status|update|doctor|heal`, because the user asked for two commands and the extra verbs overlap with `skills refresh`, `qrtx update` and `auto`.
- D2 `install` calls `skills.Install`, `skills.InstallHooks` and `installGlobalHooks` rather than copying them. Rejected: a second implementation, because the two would drift. `qrtx init` stays the per-project command.
- D3 Skills go to `<config dir>/skills`, hooks to `<config dir>/settings.json`, both through `claudeConfigDir()`. Rejected: per-project skills, because the global instruction block would then point at skills a repo does not have.
- D4 `remove` works from ownership rules (`isSyncCommand`, so only hooks that run `qrtx`; legacy `sdd sync` hooks are not ours and stay, as `TestHooksInstallKeepsSddHooks` and `HasSyncHooks` already treat them; the marker block, the three names in `skills.Names`, the entries the manifest or the permission set names), and the manifest only narrows. Rejected: manifest-only removal, because existing installs have no manifest.
- D5 Repair runs from `qrtx install`, `qrtx install --heal --hook` and the surviving `sync begin --hook`; any other qrtx command (rate limited like `auto notify`) only prints one line saying to run `qrtx install`. Rejected: a heal hook only in `settings.json`, because a reset file removes it; and repair from any command, because an allowlisted read-only command in plan mode would then write the settings file.
- D14 `install` leaves the user's `qrtx auto` setting alone, so with `qrtx auto on` an allowed command can still trigger a background update; this is the user's own choice and is named in Risks. Rejected: wrapping allowed commands to set `QRTX_NO_UPDATE_CHECK=1`, because a permission rule cannot set environment (it needed the hook D8 no longer uses).
- D6 Heal repairs clear breakage (every sync hook gone, stale skills, a dead binary path) and only reports a partial loss, such as one to four of the five hooks, one skill or the block (user choice). Rejected: always repair, because it undoes deliberate deletions; and notify only, because the user asked for self-healing.
- D7 Settings are read and written as a generic JSON map, so keys are sorted and everything else is kept; the file is backed up, mode preserved, the symlink target edited, and the content hash compared before the rename. Rejected: an order-preserving editor, because the checks in S3 compare with `jq -S` and the order has no meaning to Claude Code.
- D8 Plan mode is handled by the sdd-propose skill text first, which already lists the safe and writer commands, plus narrow `permissions.allow` prefixes added by `install`; the set leaves out `sync inbox` (it consumes events) and `change propose-context` (a prefix cannot exclude `--refresh-graph`). Rejected: a PreToolUse hook, because the plan-mode test showed it fires and can allow a command but is not what gates plan mode, which the model decides from the skill text, so the hook adds a script and a settings entry for little; and no permission entries at all, because allowed commands may still prompt in interactive plan mode.
- D9 `qrtx change new` is allowed in plan mode only with `qrtx install --plan-writes`. Rejected: on by default, because it writes under `sdd/changes/`.
- D10 Heal runs regardless of the working directory, unlike the other hook-mode commands that stay silent outside a qrtx project. Rejected: silent outside a project, because the settings file it repairs is global.
- D12 The safe settings writer lives in a leaf package `src/core/settingsfile`, which both `skills` and `install` import. Rejected: putting it in `install`, because `skills` would then import `install` while `install` imports `skills`, an import cycle. `InstallHooks` keeps its signature and output and gains mode, symlink and hash checks but no backup; only `install` and `remove` ask for a backup.
- D13 Stale-skill detection reuses `skills/refresh.go` and `cli/skills_refresh.go` (`qrtx skills refresh`, which works per project) for the byte comparison against the embedded skills, and applies it to `<config dir>/skills`. Rejected: a second comparison, because the two would disagree about what stale means.
- D11 Tool support is an adapter per tool (`detect`, `install`, `remove`, `check`); Phase 1 ships `claude`. Rejected: Claude-only code paths, because Cursor and OpenCode are next.

## Risks

- A repair loop or a write race with Orca, which also edits `settings.json` → hash check before rename, a lock (`lock_unix.go`), one attempt per session and per interval.
- A permission prefix lets a flag through that writes → each entry is checked against the command's source before it is listed, `change propose-context` stays out, and S13 asserts the exact set.
- With `qrtx auto on`, an allowed read-only command can start a background update → it is the user's own setting; the docs say so.
- Project copies of the skills (`.claude/skills` in repos) shadow or disagree with the global ones → `--check` reports them; whether Claude Code prefers one is verified in a real session before Phase 1 ends.
- If the `qrtx` binary is gone, no hook can run → `qrtx install --check` by hand reports it; this change cannot repair that case.
- Repairs take effect in the next session, not the current one → the heal line says so.

Deploy: ship the binary with `install` and `remove` first; users run `qrtx install` once, which adds the heal hook. Older binaries ignore the manifest and the heal entry, so a machine with an old qrtx keeps working with its existing hooks.

Rollback: `qrtx remove` takes out everything `install` added, and the `<file>.qrtx-bak-<time>` files restore the previous `settings.json` and `CLAUDE.md`; the change itself reverts as one PR.

## Observed

- This checkout is `v0.11.15-2-gd965002` while `origin/main` and the installed binary are `v0.11.40`. In `~/go/pkg/mod/github.com/millerscout/qrtx@v0.11.40/src/core`, `skills/hooks.go` is identical to this checkout's, and `skills/refresh.go` plus `cli/skills_refresh.go` (`skills refresh [--no-prompt]`) exist there but not here. The code below was read here; apply starts by rebasing onto `origin/main` and re-reading the touched files.
- `src/core/cli/setup.go:749` calls `skills.InstallKeep(<root>/.claude/skills)`, the per-project copy that `qrtx init` writes; `scripts/telemetrybench/guard.go:16` reads `CLAUDE_CONFIG_DIR` to guard the real config in benchmarks.
- `src/core/skills/hooks.go`: `InstallHooks(path, qrtxCmd)` merges five hooks (`syncHooks`), is idempotent (`hasCommand`), re-marshals from `map[string]any` with `json.MarshalIndent`, writes `path+".tmp"` with mode 0644 and renames it; `isSyncCommand` matches the bare, absolute-path and quoted forms; `HasSyncHooks` reads the same. No remove exists.
- `src/core/cli/cli.go`: `runSkills` handles `list` and `install`; `--global` requires `--hooks` and copies no skills; `installGlobalHooks` writes `<claudeConfigDir>/settings.json` and prints a note when a project settings file also runs sync hooks; `claudeConfigDir()` uses `$CLAUDE_CONFIG_DIR` else `~/.claude`; `hookCommand()` returns `qrtx` when on PATH, else an absolute path; `same()`/`canonical()` compare paths through symlinks.
- Ran in a throwaway `HOME`: `qrtx skills install --hooks --global` twice gave `updated` then `unchanged`, and the file was valid JSON with sorted keys. The project-scope note named the real `~/.claude/settings.json` because the shell was in `~`.
- `src/core/cli/sync.go` `inbox`: only the `--brief` output is cut short, "what it leaves out stays unread for the next inbox"; the call consumes events (`qrtx.InboxLimit`).
- `src/core/cli/auto.go` and `qrtx auto status`: modes `notify` (default), `on`, `off`; `QRTX_NO_UPDATE_CHECK=1` stops the daily check.
- `src/core/cli/telemetry.go` `recorded` lists the stored commands by subcommand; a command absent from it is simply not recorded.
- `qrtx --help` top-level commands today: verify-ast, graph, sync-from-code, mutate, change, skills, constitution, domain, tracker, docs, evidence, plugin, self-update, update, auto, init, sync, telemetry. `install` and `remove` are free; `tracker setup` and `plugin install` exist.
- `~/.claude/settings.json` on the author's machine is 62963 bytes, a regular file, with many Orca hooks and no `permissions` key.
- `sdd/constitution.md` holds Rules 1 to 6.
- Names the tasks use, existing: `skills.Install`, `skills.InstallHooks`, `skills.HasSyncHooks`, `skills.Names`, `installGlobalHooks`, `claudeConfigDir`, `hookCommand`, `same`, `canonical`, `runSkills`. New, added by this change: package `src/core/install`, package `src/core/settingsfile`, `runInstall`, `runRemove`, `RemoveHooks`, `changelog.d/qrtx-install-remove.md`, `docs/install.md`.

- Plan-mode test, 2026-12-10, `claude -p "<one command>" --permission-mode plan` in a throwaway project whose `settings.local.json` held a logging PreToolUse hook that allowed only `qrtx constitution show`: the hook fired for every Bash call and saw the full text the model typed, with additions such as `2>&1`, `;` and `| head`; `qrtx constitution show` was allowed by the hook and ran; `qrtx change list` and `qrtx sync status`, which the hook passed on, also ran; `qrtx change new y`, `qrtx sync inbox` and `qrtx verify-ast` were not run, the model declining them itself because plan mode allows only read-only actions and it could not tell they were. A headless run cannot show a permission prompt.

## Assumptions

- Claude Code reads skills from `<config dir>/skills` and settings from `<config dir>/settings.json` on macOS and Linux; the other machine is one of those (user answer).
- A `permissions.allow` prefix stops the prompt for that command in an interactive plan-mode session; not testable headlessly (a headless run never prompts), so the user confirms it once after Phase 2.
- Hooks and skills load at session start, so a repair shows in the next session.

## Non-goals

- Cursor and OpenCode adapters (the interface is here; the adapters are a later slug).
- Windows support beyond what the existing hook code already does.
- Repairing a missing `qrtx` binary.
- Changing `qrtx init`, `tracker setup` or `plugin install`.

## Deferred

- `qrtx-install-cursor-opencode`: the Cursor and OpenCode adapters, with file layouts taken from `openspec init --tools claude,cursor,opencode`.

## Tasks

### Phase 1 Install and remove for Claude accepted

- [x] 1.0 Rebase this branch onto `origin/main` (v0.11.40) and re-read `src/core/skills/hooks.go`, `cli/cli.go` `runSkills` and the skills refresh code before editing anything; verify: `git log --oneline -1 origin/main` is an ancestor of HEAD and `qrtx skills refresh --help` exists in the built binary
- [x] 1.1 Add `RemoveHooks(path)` to `src/core/skills/hooks.go` using `isSyncCommand` only (legacy `sdd` hooks stay), pruning empty groups; verify: `go test ./src/core/skills -run TestRemoveHooks`; covers S3,S18
- [x] 1.2 Add the safe settings writer in the leaf package `src/core/settingsfile` (`settingsfile.go`: optional capped backup, mode kept, symlink target, hash check, invalid JSON refused) and switch `InstallHooks` and `RemoveHooks` in `src/core/skills/hooks.go` to it without a backup; verify: `go test ./src/core/settingsfile -run TestSettingsWrite` and `go test ./src/core/skills -run TestHooksInstall`; covers S5,S6,S15
- [x] 1.3 Add the Claude adapter in `src/core/install/install.go` and `runInstall`/`runRemove` in `src/core/cli/install.go`, dispatched from `src/core/cli/cli.go` (skills by name, hooks, marker block, manifest, opt-out, `--dry-run`, `--check`); verify: `go test ./src/core/cli -run TestInstallRemove`; covers S1,S2,S3,S4,S7,S15
- [x] 1.4 Chores: help text, a changelog fragment for this change (the `changelog.d` folder) and the docs page `docs/install.md` for the two commands; verify: `go test ./src/core/cli -run TestHelp`

### Phase 2 Plan-mode permissions accepted

- [x] 2.0 Run plan-mode sessions in a throwaway project with a logging PreToolUse hook and record what runs; verify: manual: the observations are in this change's Observed (done, and D8 was changed on them with the user's ok); covers S13
- [x] 2.1 Add the read-only `permissions.allow` prefixes to `src/core/install/install.go` (install, remove, check; `--plan-writes` adds `change new`, parsed in `src/core/cli/install.go`); verify: `go test ./src/core/install -run TestPlanModeSet`; covers S13,S17
- [x] 2.2 Extend the existing **Plan mode** paragraph in `src/core/skills/sdd-propose/SKILL.md` (it already lists the safe and writer commands) with `install --check`, build the `permissions.allow` set from that same list minus `propose-context` and `verify-ast`, and make the instruction block project-conditional, with its test strings in `src/core/skills/skills_test.go`; verify: `go test ./src/core/skills -run TestSkillProposePlanMode`; covers S14

### Phase 3 Self-heal accepted

- [x] 3.1 Add `Assess` and `Heal` in `src/core/install/heal.go` (repair only what D6 lists, a ten-minute repair limit, a daily notice, a healthy run writes nothing), `install --heal [--hook]` and `maintainHeal` in `src/core/cli/install.go`, called from `Maintain` in `src/core/cli/plugin.go` so the surviving `sync begin --hook` repairs and any other command prints one line; verify: `go test ./src/core/cli -run TestHeal` and `go test ./src/core/install -run TestHeal`; covers S8,S9,S10,S11,S16
- [x] 3.2 Adopt an install with no manifest in `Heal`; verify: `go test ./src/core/install -run TestAdopt`; covers S12

## Validate

- [x] V1.1 `go test ./src/core/skills -run 'TestRemoveHooks|TestSkillProposePlanMode'`; covers S3,S14,S18
- [x] V1.2 `go test ./src/core/settingsfile -run TestSettingsWrite` and `go test ./src/core/install -run 'TestPlanModeSet|TestAdopt|TestHeal'`; covers S5,S6,S8,S9,S10,S12,S13,S16,S17
- [x] V1.3 `go test ./src/core/cli -run 'TestInstall|TestRemoveWithoutManifest|TestHeal'`; covers S1,S2,S4,S7,S8,S9,S10,S11,S15,S16
- [x] V1.4 manual: `qrtx install` was run on the real config, `qrtx install --check` reports every part ok, and a fresh `claude -p` session outside any project lists `sdd-propose`; every automated test ran in a temp `CLAUDE_CONFIG_DIR` and `QRTX_PLUGIN_DIR`

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan is `sdd/changes/qrtx-install-remove/`, passed through `qrtx change finish-propose` before any code changes.
- C2 Rule 2 (plan, code and archive in one PR) → the plan stays uncommitted until the code is ready, and apply ends with `/sdd-archive qrtx-install-remove` on the same branch.
- C3 Rule 3 (Validate lines are targeted) → V1.1 to V1.3 use `-run` filters on named packages; no full-suite line.
- C4 Rule 4 (Edit tool, no chaining) → apply edits with Edit or Write and runs each command separately.
- C5 Rule 5 (long tests in the background) → the `src/core/cli` runs go in the background.
- C7 Rule 7 (one go-ahead per change) → the user accepted all three phases once; a changed Decision (D4 here) was put to the user before editing, and any further change to a Decision stops and asks again.
- C9 Rule 9 (sync the base before the PR) → before the PR is opened, apply runs `qrtx change sync-base` and rebases on the default branch; task 1.0 already moved this branch to v0.11.40.
- C6 Rule 6 (leave no empty or useless folders) → tests use `t.TempDir()`, and manual runs use a throwaway config dir that apply removes when done.

## Review

- R1 A5,D6,S9 A5 promised a hand-deleted skill directory is repaired, while D6 and S9 only report it → A5 narrowed to stale skills, a reset file and a dead binary path; hand deletions are reported.
- R2 Q6,D6,S9 "a settings file that lost every qrtx hook" is repaired but one lost hook is reported, and nothing said where the line falls → D6 and S16: all five hooks missing is repaired, one to four is reported.
- R3 Q1,Q3,A2,Q8,D8,S13 the text said "permission entries" while D8 rejected `permissions.allow` for a PreToolUse hook → Q1, Q3, Q8, A2 and S13 now name the plan-mode hook.
- R4 task 1.2,D2 `skills` would call a writer in `install` while `install` imports `skills`, an import cycle → D12: the writer is the leaf package `src/core/settingsfile`.
- R5 Q10,S15,task 1.2 giving `InstallHooks` the backup would change what `skills install --hooks` writes → D12: no backup on that path; S15 now asserts no backup file and unchanged output.
- R6 D13,Observed the plan called stale-skill detection new work, but `skills refresh` already exists in v0.11.40 and the checkout is at v0.11.15-2 → D13 reuses `skills/refresh.go`; task 1.0 rebases onto `origin/main` first.
- R7 hint uncited-writer `src/core/cli/setup.go:749` writes `<root>/.claude/skills` through `InstallKeep`, the per-project copy beside the global one; `scripts/telemetrybench/guard.go` reads `CLAUDE_CONFIG_DIR` → not a conflict with D7: neither writes the global settings file or the global skills directory, and the shadowing risk is already K3 with task 2.3.
- R8 A4,M2 plan mode honouring a PreToolUse allow is unverified → stays an assumption, checked by task 2.0 before 2.1 builds the hook.
- R14 A5,S8,S11,D5 the plan promised a reset settings file or a dead binary path is repaired without a command, but the hooks that run the repair are the ones that broke, and any other command only reports (D5) → A5, Q6, S8 and S11 narrowed with the user's ok: stale skills repair at session start; a reset file or a dead binary is reported and `qrtx install` fixes it; D5 unchanged.
- R15 Q6,S9 an adopted install (hooks only, from `skills install --hooks --global`) would be reported daily for skills, block and rules it never had, and `skillStates` called an edited skill stale after an upgrade (a second comparison against D13) → the manifest records `Parts` and heal reports only those; stale now comes from `skills.RefreshWith` in dry-run, so an edited skill is kept by remove and ignored by heal; `install --check` does not fail on an edit.
- R16 S17,Q8 a notice-only run wrote the manifest and a stamp into the config dir → adoption happens only on repair, and the rate-limit stamp lives in qrtx's own state dir (`QRTX_PLUGIN_DIR`), tested by comparing file times under the config dir.
- R17 critic F1,F2,S6,Q4 install wrote skills before finding an invalid settings.json, and a settings value of the wrong type (`hooks` a list, `allow` a string) was replaced → `preflight` checks settings.json and CLAUDE.md before any write and refuses with the file named (`TestInstallRefusesBadSettingsBeforeWriting`).
- R18 critic F3,Q6,S8 `sync begin --hook` repaired a reset file, which A5 had narrowed to stale skills → `HealMode`: a session start uses `HealSkills`, only `install --heal` uses `HealAll` (`TestHealSkillsModeRepairsOnlySkills`).
- R19 critic F4,Q3 a CLAUDE.md with one qrtx marker got a second block and remove deleted the user's text after it → install, remove and `--check` refuse markers that do not pair up (`TestUnbalancedBlockIsRefused`).
- R20 critic F5,Q3,A2 remove with no manifest left the read-only rules → with no manifest it takes out the exact rules qrtx writes, and a rule of the user's that is word for word one of them goes too; with a manifest only the rules it lists (`TestRemoveWithoutManifestDropsReadOnlyRules`).
- R21 critic F6,A5 `sync status` and other non-hook `sync` commands never got the notice because they were skipped with the plugin check → heal has its own skip (hook, JSON, help) in `maintainHeal`.
- R22 critic F7,A2 install creates a settings file and CLAUDE.md where there were none, and remove leaves `{}` and an empty CLAUDE.md → not changed: A2 promises every other entry stays exactly as it was, which holds, and deleting a file the user may have opened since is a worse surprise than an empty one.
- R23 critic F8,S1 the backups are `<file>.qrtx-bak-<time>`, not `*.bak` → S1 and Rollback say so.
- R9 Q8,D5,S11,S17 any qrtx command was a heal trigger that could write the settings file, which breaks "allowed commands change nothing" in plan mode, and `qrtx auto on` could install a binary from any command → D5 narrowed repair to `install`, `--heal --hook` and `sync begin --hook`; D14 and S17 make plan-mode commands skip heal and the update check.
- R11 D4,Q3,S3 after rebasing onto v0.11.40, `TestHooksInstallKeepsSddHooks` and `HasSyncHooks` show legacy `sdd` hooks are deliberately kept, so removing them would contradict main → D4 narrowed to qrtx-owned hooks and S18 added; the user approved the amendment.
- R12 task 2.2,Observed `sdd-propose` already carries a Plan mode paragraph listing safe and writer commands (`TestSkillProposePlanMode`) → task 2.2 extends it and the hook's allowlist is built from the same list.
- R13 D8,D14,Q8,S13,S17,task 2.1 the plan-mode test showed a hook is not what gates plan mode, and a permission rule cannot set `QRTX_NO_UPDATE_CHECK` → D8 now uses skill text plus `permissions.allow` prefixes with the user's ok; D14 no longer promises to block updates and Risks name `qrtx auto on`; S13 asserts the exact entries; the interactive no-prompt effect is an assumption the user confirms once.
- R10 D13,Observed `git fetch origin` then `git ls-tree origin/main sdd/changes/` shows only `docs-page-ux` active, with no overlap; `git grep` on origin/main finds no top-level `install`, `remove` or heal, only `skills install`, `plugin install` and `tracker add|remove` → not a conflict; `skills refresh` and `qrtx update` work per project, so D13 reuses their comparison for the global directory.
