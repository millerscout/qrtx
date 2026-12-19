```change
name: edit-tool-guard
status: complete
packages: []
issues: ["kaneo:bbptq1e44hyxt4l44zm8jquw"]
```

## Why

Agents often edit files with `sed -i` and python heredocs instead of the Edit tool. A scripted replace can change nothing without saying so, the user sees no diff, and a command that edits and then runs a test hides which step was slow. The rule against it lives only in this repository's constitution, so other projects that use qrtx do not get it: 59% of edits in leadhype sessions are scripted against 11% here. qrtx can carry the rule to every project in three places: the skills say it, a `tick` command removes the commonest reason to reach for `sed`, and a hook reminds the agent after a scripted edit without blocking it.

## User request

{: id="user-request"}
"a new problem that i`ve noticed is its not using the edit tool, sometimes it uses sed, why?" After the measurement: "ok so this is better than script right? we should make qrtx help agents with that rule if that`s better". Asked how strongly qrtx should push, the user chose "Skills + tick + warn hook": the `sdd-propose` skill states the rule, a new `qrtx change tick` command replaces `sed` for checkboxes, and `qrtx install` adds a hook on Bash that lets the command run and tells the agent to use the Edit tool next time. It blocks nothing.

Tracker: `kaneo:bbptq1e44hyxt4l44zm8jquw`

## Acceptance

- `qrtx change tick --change <slug> 1.2 V1.1` marks those task and Validate lines `- [x]` in `change.sdd.md` and the phase files, and `--undo` unmarks them.
- The `sdd-propose` skill tells the agent to write plan files with the Write or Edit tool and to run `finish-propose` as its own call; the `sdd-apply` skill tells it to tick tasks with `qrtx change tick`.
- After `qrtx install`, a Bash command that edits a file with `sed -i`, `perl -pi` or a heredoc still runs, and the agent then receives one reminder naming the Edit tool and `qrtx change tick`.
- A Bash command that edits nothing (`sed -n`, `grep`, a test run) gets no reminder, and neither does any command outside a qrtx project or in a project whose `.sdd.yaml` sets `edit_guard: off`.
- `qrtx install --check` reports the reminder hook as missing on a machine installed before this change, `qrtx install` adds it, and `qrtx remove` takes it out.

## Requirements

- Q1 `qrtx change tick` SHALL mark and unmark task and Validate lines by id, and change nothing else in the files.
- Q2 `qrtx change tick` SHALL refuse an id the change does not have, and change no file when it refuses.
- Q3 The skills SHALL state the rule: Write or Edit for plan files, `finish-propose` as its own call, `qrtx change tick` for checkboxes.
- Q4 The reminder hook SHALL add its reminder after a scripted edit and never stop, fail or slow a command noticeably.
- Q5 The reminder hook SHALL stay silent for commands that edit no project file, outside a qrtx project, and when the project switches it off.
- Q6 `qrtx install`, `install --check` and `qrtx remove` SHALL handle the reminder hook as they handle the sync hooks, and keep every other hook.

## Scenarios

- S1 (Q1) WHEN `qrtx change tick --change demo 1.2 V1.1` runs on a change whose task 1.2 is in a phase file and whose V1.1 is in `change.sdd.md` THEN both lines read `- [x]`, every other byte of both files is unchanged, and stdout names the two ids.
- S2 (Q1) WHEN an id is already ticked THEN the command says so for that id, ticks the others and exits 0; WHEN `--undo` is passed THEN the named lines read `- [ ]`.
- S3 (Q2) WHEN one of the ids does not exist THEN the command exits non-zero, names the unknown id and the open ids, and no file is changed; WHEN an id matches more than one line THEN it exits non-zero, names every file that holds it, and no file is changed; WHEN the roadmap names a phase file that is missing THEN it exits non-zero naming that file.
- S13 (Q1) WHEN `change.sdd.md` has a `- [ ]` line outside the Tasks and Validate sections (a `## Wiki` checkbox, or one inside a fenced block) THEN `tick` never changes it.
- S4 (Q2) WHEN no id or no `--change` is passed, or the slug has no change THEN the command exits non-zero with the usage or the missing slug.
- S5 (Q3) WHEN the skill texts are read THEN `sdd-propose` says to write plan files with the Write or Edit tool, never a shell heredoc or `sed`, and to run `finish-propose` as its own call; `sdd-apply` says to tick with `qrtx change tick`.
- S6 (Q4) WHEN the hook receives a PostToolUse event for a Bash command `sed -i '' 's/a/b/' src/x.go` inside a qrtx project THEN it exits 0 and prints one JSON object whose `hookSpecificOutput` has `hookEventName` `PostToolUse` and an `additionalContext` naming the Edit tool.
- S7 (Q4) WHEN the command ticks a checkbox with `sed -i` THEN the reminder also names `qrtx change tick`.
- S8 (Q4) WHEN the hook input is empty, is not JSON or names another tool THEN the hook prints nothing and exits 0.
- S9 (Q5) WHEN the command is `sed -n 1,5p x.go`, `grep -rn foo src`, `go test ./...` or a heredoc that writes only under a temporary directory THEN the hook prints nothing.
- S10 (Q5) WHEN the hook's cwd is outside a qrtx project, or the project's `.sdd.yaml` sets `edit_guard: off` THEN the hook prints nothing.
- S11 (Q6) WHEN `qrtx install` runs on a settings file that has the five sync hooks and other hooks THEN the file gains one PostToolUse entry with matcher `Bash` for the reminder, and every other entry is unchanged; a second run changes nothing.
- S12 (Q6) WHEN `qrtx remove` runs THEN the reminder entry is gone and the other tools' hooks remain; WHEN `qrtx install --check` runs on a settings file with the five older hooks THEN it reports `5 of 6 sync hooks`.

## Decisions

- D1 The hook runs on PostToolUse with matcher `Bash` and answers with `hookSpecificOutput.additionalContext`. Rejected: PreToolUse, because the docs do not say whether a PreToolUse answer without a permission decision leaves the normal permission flow alone, and the reminder is about the next edit, not this one.
- D2 The hook is synchronous. Rejected: `async: true` like the heartbeat hook, because the docs do not say that an async hook's output reaches the model.
- D3 qrtx decides what a scripted edit is, in Go. Rejected: the hook's `if` field with permission-rule patterns, because `hookSpec` has no such field, the patterns cannot tell `sed -i` on a temporary file from one on a source file, and a Go table is tested.
- D4 The hook is a `sync` subcommand listed in `syncHooks`. Rejected: a new top-level `hook` command with its own install list, because install, check and remove already walk `syncHooks`, and `hookSilent` already keeps hooks quiet outside a project.
- D5 The reminder is advice only and repeats on every scripted edit. Rejected: blocking, because the user chose a warning; and once per session, because the hook keeps no state and one short line per offence is the point.
- D6 `tick` takes ids and edits only the checkbox. Rejected: letting `finish-apply` tick tasks itself, because a tick is the agent's claim that the task's own check passed.
- D7 The off switch is `edit_guard: off` in `.sdd.yaml`. Rejected: an environment variable, because the choice belongs to the project and travels with it.
- D8 An upgraded machine with five hooks counts as partly installed, so the existing once-a-day notice says to run `qrtx install` until the user does. Rejected: hiding the notice for this hook, because the notice is how an upgraded machine learns the hook exists, and one `qrtx install` ends it.
- D9 `tick` reads the Tasks and Validate sections of `change.sdd.md` and the phase files the roadmap names (`parseRoadmap`), skipping fenced blocks. Rejected: every checkbox in the change folder, because `TickWikiTask` owns the `## Wiki` checkboxes; and globbing `phases/*.md` as `readChangeText` does, because a file the roadmap does not name is not part of the plan.
- D10 `sync edit-guard` is dispatched right after `readHook`, before `RepoRoot` and `ResolveSession`, and is not recorded by telemetry. Rejected: the normal `runSync` path, because it runs git twice on every Bash call.

## Risks

- The hook adds a process start to every Bash call → it is dispatched before any repository or git lookup and returns when the tool is not Bash or the command has none of the trigger words (D10); task 3.5 times that path against `qrtx version`.
- A false reminder on a legitimate script (a generated file, a mass rename) → it is advice, it names no error, and the project can switch it off.
- A scripted edit the table does not know goes unreminded → accepted; the table covers the forms counted in the transcripts, and Non-goals says so.
- Machines installed earlier lack the hook → `qrtx install --check` reports it, the daily notice names `qrtx install` (D8), and the changelog says to run it.
- A project whose skill file was edited by hand keeps the old skill text → the changelog names `qrtx skills refresh`; the hook and `tick` do not depend on the skill.
- The Claude Code hook contract changes → the output shape lives in one function with one test, and a hook that prints something unreadable is a non-blocking error by the docs.

PRs: one for the change

Deploy: n/a (one binary; the settings entry is added by `qrtx install` after the upgrade, and an older binary called with `sync edit-guard` only prints the sync usage error, which a hook treats as non-blocking).

Rollback: n/a (revert the commit and run `qrtx remove` or `qrtx install`; nothing else persists).

## Observed

- Transcripts since 2026-12-05: leadhype sessions made 4,363 Edit or Write calls and 6,378 scripted edits (59%); qrtx sessions 6,449 and 797 (11%). Of all scripted edits, 7,633 of 14,366 were chained with a `qrtx` or test command; 550 `sed -i` calls and 192 python heredocs only ticked checkboxes.
- `src/core/skills/sdd-apply/SKILL.md` has the lines "Edit files with the Edit tool, not with scripted find-and-replace heredocs" and says to mark a line `- [x]`; it names no command for that. `src/core/skills/sdd-propose/SKILL.md` does not mention the Edit tool; step 6 says to write `change.sdd.md` and the phase files whole, in one message.
- `src/core/skills/hooks.go`: `syncHooks` lists five `hookSpec` entries (`event`, `matcher`, `args`, `async`); `MergeSyncHooks`, `RemoveHooks` and `HasSyncHooks` walk that list, and `HasSyncHooks` wants `len(syncHooks)` entries.
- `src/core/cli/sync.go`: `readHook` parses `session_id`, `cwd` and `hook_event_name` from stdin into `hookInput`; `hookSilent` returns true outside a qrtx project for `heartbeat`, `begin`, `end` and `inbox`; `runSync` dispatches the subcommands and `syncUsage` lists them.
- `src/core/defer.go`: `DeferQuestion` reads the change's task lines and writes one back; `src/core/roadmap.go` has `expandPhaseFiles`; `src/core/propose_phases.go` has `taskID` and `isTaskNumber`; `src/core/change_validation.go` has `sddCheckboxRE`.
- `src/core/cli/cli.go`: `runChange` dispatches `new`, `list`, `defer` and the rest, and `changeUsage` lists them. `src/core/repoconfig.go`: `LoadRepoConfig` reads `.sdd.yaml` into `RepoConfig`. `src/core/verify.go`: `IsProject` and `InProject`.
- Claude Code hooks reference (https://code.claude.com/docs/en/hooks.md), read on 2026-12-19: a PostToolUse hook receives `tool_name` and `tool_input` (`tool_input.command` for Bash) on stdin; exit 0 with `{"hookSpecificOutput":{"hookEventName":"PostToolUse","additionalContext":"…"}}` adds the text to the model's context beside the tool result; matcher `Bash` is an exact match; any exit code other than 0 and 2 is a non-blocking error. Not stated there: whether an async hook's output reaches the model.
- Tests that exist: `TestHooksInstall`, `TestHooksInstallKeepsSddHooks`, `TestRemoveHooks`, `TestRemoveHooksOnlyQrtx`, `TestHasSyncHooks` in `src/core/skills/skills_test.go`; `TestHooksGlobal`, `TestSyncHookOutsideProject` in `src/core/cli/hooks_global_test.go`; `TestSkillApplyAgentHabits`, `TestSkillProposeFast` in `src/core/skills/skills_test.go`.
- `README.md` describes `qrtx install` as "skills, sync hooks and a plan-with-qrtx note"; `docs/install.md` has the details. `changelog.d/README.md`: one fragment per change, checked by `scripts/changelog-collect.sh --check`.
- `runSync` in `src/core/cli/sync.go` calls `RepoRoot`, changes to the hook's cwd and calls `ResolveSession` (two git calls) before it dispatches; `hookSilent` is checked in between and names only four subcommands. The heartbeat hook is async, so its time says nothing about a synchronous hook.
- `HasSyncHooks` is true as soon as any qrtx sync hook is present; `CountSyncHooks` in `src/core/skills/hooks.go` counts them per entry, and `src/core/install/heal.go` prints `5 of 6 sync hooks` style notices at most once a day. `MergeSyncHooks` puts an entry with another matcher in its own group.
- Tests that pin five hooks: `src/core/install/heal_test.go` (`hooksOf == 5`, `3 of 5 sync hooks`), `src/core/install/heal_shim_test.go` (`of 5`), and `src/core/cli/install_test.go`, whose pattern `qrtx sync \w+ --hook` does not match a hyphen. `hookCommands` in `src/core/cli/hooks_global_test.go` lists the hook commands that `TestSyncHookOutsideProject` runs. `CheckClaude` is in `src/core/install/install.go`.
- `src/core/roadmap.go`: `parseRoadmap` gives each phase's file; `expandPhaseFiles` skips a missing file. `src/core/docs_queue.go`: `TickWikiTask` ticks `## Wiki` checkboxes and skips fenced blocks; no other code ticks a task, and the sync watcher reports a tick it sees. `isTaskNumber` accepts `V1.1`. Nothing rejects a task id used twice.
- `LoadRepoConfig` reads `.sdd.yaml` with yaml struct tags and ignores unknown keys; `docs/config.md` lists every key in a table; `src/core/config_options.go` is a list of refresh questions that `edit_guard` does not join. `src/core/cli/telemetry.go` records only the subcommands it lists.
- Process commands the tasks name: `go vet ./...`, `go build -o`, `qrtx change finish-apply --change edit-tool-guard`, `/sdd-archive edit-tool-guard`, `qrtx change sync-base`, `gh auth switch -u millerscout` (the account `millerscout` owns the repository; the branch is `edit-guard`), and a changelog fragment starts with a heading such as `### Added`.
- Task 3.5 measured with a binary built into a temporary directory (removed afterwards). Hit, `sed -i '' 's/a/b/' src/x.go` in this repository: `{"hookSpecificOutput":{"additionalContext":"qrtx: that command edited a file by script (sed -i, perl -pi, a python or shell heredoc). Use the Edit tool (or Write for a new file) instead, so the diff is visible, and run tests, commits and pushes as their own calls.","hookEventName":"PostToolUse"}}`. Miss, `sed -n 1,5p x.go`: no output. Time for 20 runs: `sync edit-guard --hook` on the miss 0.257 s (about 13 ms each), `qrtx version` 0.271 s (about 14 ms each), so the miss path costs no more than starting the binary.
- Names this change adds (none exist yet): `TickTasks`, `scriptedEdit`, `editGuardReminder`, the subcommands `tick` and `edit-guard`, the config key `edit_guard` with the field `RepoConfig.EditGuard`, the tests `TestChangeTick`, `TestChangeTickCLI`, `TestScriptedEdit`, `TestEditGuardHook`, `TestHooksEditGuard`, `TestCheckEditGuard`, `TestSkillEditRule`, and the file `changelog.d/edit-tool-guard.md`.

## Assumptions

- The agent reads the reminder on its next request, as the hooks reference says of `additionalContext`; whether it then changes its habit is measured after the release, not promised.
- `qrtx install` on an upgraded machine adds the missing entry through `MergeSyncHooks` without touching the five that are there.
- The apply runs in another session on Sonnet, in the worktree `/Users/aurora/projects/mimile/qrtx-edit-guard` on branch `edit-guard`.

## Non-goals

- Blocking a scripted edit.
- Catching every way a shell can write a file; the table covers `sed -i`, `perl -pi`, python heredocs and `cat` or `tee` heredocs.
- Changing another project's constitution or the user's global `CLAUDE.md`.
- Hosts other than Claude Code.

## Deferred

- `change-set-status`: commands for the `status:` line and for `review` to `accepted`, which agents also change with `sed`.
- `edit-guard-check`: after the release, count scripted edits in leadhype sessions again and compare with 59%.
- `install-note-edit-rule`: put the rule in the note `qrtx install` writes for Claude Code.

## Tasks

### Phase tick
{: id="phase-01" status="accepted" file="phases/01-tick.md"}

### Phase skills
{: id="phase-02" status="accepted" file="phases/02-skills.md"}

### Phase reminder-hook
{: id="phase-03" status="accepted" file="phases/03-reminder-hook.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TestChangeTick' -count=1` covers S1,S2,S3,S13
- [x] V1.2 `go test ./src/core/cli -run 'TestChangeTickCLI|TestEditGuardHook|TestScriptedEdit|TestSyncHookOutsideProject' -count=1` covers S4,S6,S7,S8,S9,S10
- [x] V1.3 `go test ./src/core/skills -run 'TestSkillEditRule|TestHooksEditGuard|TestHooksInstall|TestRemoveHooks|TestHasSyncHooks' -count=1` covers S5,S11,S12
- [x] V1.4 `go test ./src/core/install -run 'TestCheckEditGuard|TestHeal' -count=1` covers S12

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, written with `/sdd-propose` and passed through `finish-propose` before any code changes; task 3.7 applies and archives it.
- C2 Rule 2: plan, code and archive in one PR → the plan stays uncommitted until the code is ready; task 3.8 pushes the plan, the code and the archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.4 each name tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its verify command as its own call; this change carries the same rule to other projects.
- C5 Rule 5: Long test runs go in the background → task 3.6 runs the whole suite in the background.
- C6 Rule 6: Leave no empty or useless folders → the worktree `qrtx-edit-guard` is removed after the merge; no other folder is created.
- C7 Rule 7: One go-ahead per change between plan and PR → the user's acceptance of the plan covers the three phases, the push and the PR; every roadmap line reads `accepted`.
- C8 Rule 9: Sync the base before the PR → task 3.8 runs `qrtx change sync-base` before the push.

## Review

- R1 S11,S12 `HasSyncHooks` is true with any one sync hook, so "false before, true after" could not hold on a file with five → applied: task 3.4 asserts with `CountSyncHooks` (5 of 6, then 6 of 6), and S12 names the `5 of 6 sync hooks` report.
- R2 Q4,D2 `runSync` looks up the repository and runs git twice before it dispatches, so the hook was not cheap on every Bash call → applied: D10 dispatches `edit-guard` right after `readHook`; task 3.2 says so.
- R3 S10,D4 `hookSilent` names only four subcommands, so `edit-guard` was not silent outside a project → applied: task 3.2 adds it to that list, and to `hookCommands` so `TestSyncHookOutsideProject` runs it.
- R4 S12 no Validate line ran the `install --check` code in `src/core/install` → applied: `TestCheckEditGuard` in task 3.4 and V1.4.
- R5 Q6,S11 tests in `src/core/install/heal_test.go`, `src/core/install/heal_shim_test.go` and `src/core/cli/install_test.go` pin five hooks, and the last one's pattern would pass by accident → applied: task 3.4 names them and the pattern.
- R6 Q6,D7 an upgraded machine gets the once-a-day "run qrtx install" notice until the hook is installed → applied: D8 accepts it as the way the machine learns of the hook.
- R7 Q1,Q2 a task id used on two lines made a tick ambiguous → applied: S3 and task 1.1 refuse it and name every file.
- R8 Q1,Q2 `expandPhaseFiles` skips a missing phase file and cannot map a line to its file → applied: D9 uses `parseRoadmap`, and S3 makes a missing file an error.
- R9 Q1,S1 `change.sdd.md` also holds `## Wiki` checkboxes that `TickWikiTask` owns → applied: D9 and S13 limit `tick` to the Tasks and Validate sections and skip fenced blocks.
- R10 Q3,S5 a skill file edited by hand is not refreshed automatically → applied: a Risks line, and task 3.5 keeps `qrtx skills refresh` in the changelog.
- R11 Q4 the heartbeat hook is async, so it was the wrong baseline for the hook's cost → applied: the risk and task 3.5 time the miss path against `qrtx version`.
- R12 Q6,D7 `docs/config.md` lists every `.sdd.yaml` key and was not in a task → applied: task 3.5 adds the `edit_guard` row.
- R13 C6 task 3.5 built into a scratch directory without removing it → applied: task 3.5 uses a temporary directory and removes it.
- R14 C7 task 3.8 switches the `gh` account, which the user is normally asked about each time → not a conflict because the plan the user accepted names the switch to `millerscout` and back as part of the one go-ahead.
- R15 Observed the packet's "other code" list (telemetry bench, `sdd/changes` readers, skill installers) → not a conflict because none of them writes task checkboxes or the hooks list; `readChangeText` globbing phase files is answered by D9.

## Gaps

- G1 Tasks telemetry would not record `sync edit-guard` unless listed, and listing it would log every Bash call → applied: D10 says it is not recorded.
- G2 Deferred the note that `qrtx install` writes for Claude Code could carry the rule to sessions that never run a skill → deferred: `install-note-edit-rule` in Deferred.
- G3 Acceptance whether agents then script fewer edits cannot be checked before the release → deferred: `edit-guard-check` in Deferred; the Acceptance bullets promise only what the commands and the hook do.
- G4 Tasks the plan-mode allow list of `qrtx install` does not need `tick` → none: `tick` writes files and belongs to apply, which runs outside plan mode.
