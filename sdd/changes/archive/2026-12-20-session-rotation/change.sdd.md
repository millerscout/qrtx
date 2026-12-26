```change
name: session-rotation
status: complete
packages: []
issues: ["kaneo:sxh4rx9hcqkv15zz5iaynif4"]
```

## Why

Long agent sessions carry their whole history into every request, so the same change costs more tokens the longer one session works on it. On the author's machine the two largest transcripts are about 72 MB each. qrtx already keeps a change's state on disk (plan, phases, ticked tasks), so a fresh session needs only a short note on top of that to continue. This change makes qrtx notice when a session has grown past a limit, tell the agent to write that note into the change folder, and print how to open a fresh session from it. It works in every front-end that runs Claude Code (terminal, Claude desktop app, IDE extensions, Orca), because it uses the hooks qrtx already installs.

## User request

{: id="user-request"}
Integrate qrtx better with Orca (https://orca.dev). The user's goal, in their words: "use the projects to better have the repositories, control over sessions so after a while we consolidate archive and open a new session so we improve token usage".

This change covers the session part: after a while a session is consolidated into a short handoff, archived, and a new session is opened from that handoff, so less context is carried and fewer tokens are used. Organising the repositories as Orca projects is not in this change.

Follow-up from the user while planning: "lets check if we may do that as well to other ides claude and so on". So the rotation must not depend on Orca.

Answer to the planning question (2026-12-20): rotate mid-change past a token threshold and at archive; qrtx advises and prints the command, the user starts the new session.

Started from qrtx change `session-rotation`.

Tracker: `kaneo:sxh4rx9hcqkv15zz5iaynif4` (http://localhost:5173/dashboard/workspace/Z0qy5G6a2TR5idns1vpSGElLQhc6vSkT/project/ku3moxj5q9g4xqo5dxavg9zn/task/sxh4rx9hcqkv15zz5iaynif4)
## Acceptance

- In a Claude Code session on a qrtx project, in the terminal, the Claude desktop app, an IDE extension or Orca, the agent is told to hand off when the conversation's context passes the limit, and again as it keeps growing, and the message names the command to run.
- `qrtx change handoff` writes `sdd/changes/<slug>/handoff.md` (open tasks, branch and commit, uncommitted files, a Notes section the agent fills) and prints a seed prompt, plus a ready launch line for Orca and for `claude` when each is found on the machine.
- A fresh session started from that prompt continues the change: `/sdd-apply` reads `handoff.md` first.
- Archiving a change removes its `handoff.md` and says to start the next change in a new session.
- `session_rotate_at: off` in `.sdd.yaml` silences the advice; nothing else about the hooks changes.

## Requirements

- Q1 The `sync inbox --hook` output SHALL carry one rotation line when the context of the conversation's latest request is at or above `session_rotate_at`.
- Q2 The rotation line SHALL NOT appear below the limit, when the setting is off, outside a qrtx project, in `--json` mode or when the transcript or `.sdd.yaml` cannot be read, SHALL NOT repeat before the context reaches the next step (the limit, then each further half of the limit: 100k, 150k, 200k), and SHALL never fail or delay the hook.
- Q3 `qrtx change handoff` SHALL write `handoff.md` in the change folder with the change's open tasks, the branch, commit and worktree, the uncommitted files and a `## Notes` section.
- Q4 A second `qrtx change handoff` SHALL keep the Notes text and SHALL replace the file atomically.
- Q5 `qrtx change handoff` SHALL print a seed prompt and one launch line per host CLI it finds, and SHALL start no session itself.
- Q6 `qrtx change handoff` SHALL pick the change from `--change`, else the active change named like the branch, else the only active change, and SHALL fail without writing when none applies.
- Q7 `qrtx change archive` SHALL remove `handoff.md`, and the bundled skills SHALL tell the agent when to write a handoff and to read one first.
- Q8 Every other line of the `sync inbox --hook` output, and its exit code, SHALL stay as they are today.

## Scenarios

- S1 (Q1) WHEN the hook input names a transcript whose last main-conversation assistant entry has `input_tokens` 2, `cache_creation_input_tokens` 4793 and `cache_read_input_tokens` 133137, the limit is 100000 and the branch is named like an active change THEN the hook output ends with one line that gives the size as `138k`, the limit as `100k` and the command `qrtx change handoff --change <that slug>`.
- S2 (Q2,Q8) WHEN the same transcript totals 80000 THEN the output is byte for byte what it is today.
- S3 (Q2) WHEN the line was printed at 138k and the next prompt arrives at 140k THEN no rotation line; WHEN a later prompt arrives at 151k THEN the line is printed again.
- S4 (Q2) WHEN the context falls below the limit after the line was printed (the user compacted) and later passes it again THEN the line is printed again.
- S5 (Q2,Q8) WHEN the hook input has no `transcript_path`, the file is missing or unreadable, its last 512 KiB hold no usage entry, or that entry is not valid JSON THEN no rotation line, exit 0, and the rest of the output is unchanged; WHEN the inbox runs with `--hook --json` THEN stdout is the same JSON as today.
- S6 (Q2) WHEN the last entries of the transcript are sidechain (subagent) entries with a larger usage than the last main-conversation entry THEN the main-conversation entry decides.
- S7 (Q2) WHEN `.sdd.yaml` has `session_rotate_at: off` or `0` THEN no rotation line at any size; WHEN the key is unset, negative, a word, a list or a map THEN the limit is 100000 and every other qrtx command still loads `.sdd.yaml`; WHEN `.sdd.yaml` cannot be loaded at all THEN no rotation line.
- S8 (Q1) WHEN the limit is passed and no active change can be picked (none, or several and none named like the branch) THEN the line gives the size and tells the agent to commit and ask the user for a fresh session, and names no handoff command.
- S9 (Q2) WHEN two sessions work in one worktree THEN each is advised by its own size, and `sync end --hook` removes only its own marker; a marker older than 7 days is removed the next time any marker is written; WHEN the marker cannot be written THEN the line is still printed; WHEN the session id holds `/`, `:` or `..` THEN the marker is still one file inside the state folder; and after any of these `git status --short` in the worktree shows no new file.
- S10 (Q3) WHEN a change has five tasks with two ticked, the branch is `b`, and one tracked file is modified THEN `handoff.md` holds the slug, the date, the session id, `b`, the short commit, the worktree path, the three open task lines, the modified file and an empty `## Notes` section; `handoff.md` itself is never in the list of uncommitted files; WHEN the tasks sit in `change.sdd.md` (no `phases` folder) THEN the open tasks are listed the same way; WHEN HEAD is detached THEN the branch reads `(detached)`.
- S11 (Q4) WHEN the agent wrote text under `## Notes` and the command runs again after another task is ticked THEN the Notes text is kept byte for byte and the open tasks list has two lines; WHEN the write fails midway THEN the earlier `handoff.md` is still whole; WHEN an existing `handoff.md` has no `## Notes` heading (written by hand) THEN its whole text is kept under `## Notes`.
- S12 (Q5) WHEN an `orca` CLI is found (on `PATH`, or on macOS at `/Applications/Orca.app/Contents/Resources/bin/orca`) and `claude` is on `PATH` THEN stdout has the file path, the seed prompt (which names `sdd/changes/<slug>/handoff.md` and `/sdd-apply <slug>`), one `orca agent launch` line using the found path and one `claude` line; WHEN neither is found THEN stdout has the path, the prompt and "paste it into a new session"; in both cases no process is started.
- S13 (Q5) WHEN `--json` is passed THEN stdout is one object with `path`, `prompt` and `launch` (a list of `host` and `command`, empty when no CLI is found).
- S14 (Q6) WHEN no `--change` is given and the branch is named like an active change THEN that change is used; WHEN one change is active THEN it is used; WHEN several are active and none is named like the branch, or `--change` names an unknown or archived slug THEN the command lists the active slugs on stderr, exits non-zero and writes nothing.
- S15 (Q7) WHEN a change with a `handoff.md` is archived THEN the archived folder has no `handoff.md` and stdout says to start the next change in a new session; WHEN it has none THEN the archive is as today plus that line; WHEN the archive is refused (unticked tasks, status not complete) THEN `handoff.md` is still in the change folder and the line is not printed.
- S16 (Q7) WHEN the bundled skills are installed THEN `sdd-apply` says to read `handoff.md` first when it exists and to run `qrtx change handoff` when the rotation line appears, and `sdd-archive` says to start the next change in a new session.

## Decisions

- D1 Measure the session from the tail of its Claude transcript, whose path the hook input gives. Rejected: `qrtx telemetry report --session` because telemetry is off on the author's machine, needs `telemetry enable` on every machine, and reports a session's total, not the size of its context now.
- D2 The size is the context of the latest request: `input_tokens` + `cache_read_input_tokens` + `cache_creation_input_tokens` of the last main-conversation assistant entry. Rejected: transcript file size or summed tokens because a compacted session has a large file and a small context, and it is the context that every further request pays for.
- D3 Print the line from the existing `sync inbox --hook` (`UserPromptSubmit`), whose stdout already reaches the model. Rejected: a new hook entry because every machine would have to run `qrtx install` again, and it edits `~/.claude/settings.json`, which Orca also writes.
- D4 qrtx advises and prints; it never starts a session. Rejected: running the Orca CLI from the hook or from `handoff` because the user chose advice, and an agent session would start without the user asking.
- D5 The output is the same on every host: the seed prompt always, plus a launch line for each CLI found. Rejected: detecting the host from the environment because no marker is verified for the desktop app, IDE extensions or Orca, and the prompt alone works in all of them.
- D6 `handoff.md` lives in the change folder; qrtx writes the facts and the agent writes Notes. Rejected: a summary written by a model call from qrtx because it spends tokens to save tokens; and the agent's memory directory because it is not tied to the change or its worktree.
- D7 Archive deletes `handoff.md`. Rejected: archiving it with the change because it is a working note; the plan and the contract are the record.
- D8 The "already advised at" marker is one file per session in qrtx's state folder (`<git common dir>/sdd` inside git, `<root>/.sdd` outside), named `rotation-` plus a hash of the session id as `markerPath` does, reached through a new exported helper in `src/core`. Rejected: the sync store because sync can be disabled while the hooks still run; a file in the worktree's `.sdd` because inside git it would show in `git status`; the raw session id in the name because it can hold `/`, `:` or `..`.
- D9 The limit is the `.sdd.yaml` key `session_rotate_at`, a token count, default 100000, `off` or `0` to disable. The field is a `yaml.Node` parsed by a resolver, so no value of the key can make `.sdd.yaml` fail to load. Rejected: an `int` or `string` field because `off`, a list or a map would then fail `LoadRepoConfig` for every command; an entry in `ConfigOptions` because that table holds keys with a fixed list of values and asks about them on refresh.
- D11 `handoff.md` is a working file: qrtx neither commits nor ignores it. When the agent commits it with work in progress, archive still removes it in the same pull request. Rejected: adding it to the project's `.gitignore` because qrtx would edit a file of the user's project for a note that archive deletes anyway.
- D12 Archive removes `handoff.md` from the archived folder after the move succeeds, inside `ArchiveChange`, and the CLI prints the new-session line right after `ArchiveChange` returns. Rejected: removing it in the CLI before the move because `ArchiveChange` can still refuse, and the handoff would be lost for a change that stays active.
- D13 The repeat rule is fixed steps: the limit, then every further half of it. Rejected: "half the limit above the last advice" because the first advice can land well above the limit, and the next one would then come later than 1.5 times the limit.
- D10 Change picking order is `--change`, the active change named like the branch, the only active change. Rejected: "the only active change" alone because `main` carries an active plan (`docs-page-ux`), so a worktree usually shows two.

## Risks

- Claude Code changes the transcript format → the reader finds no usage entry and stays silent (S5); the test fixture is cut from a real transcript so a format change shows as a failing manual check in task 2.4, not as a broken hook.
- The hook runs on every prompt and transcripts reach 72 MB → it reads at most the last 512 KiB and does no work when the setting is off.
- The installed Orca (1.4.304) may not take the flags its docs (1.4.315) show → task 1.1 reads `orca agent launch --help` first; when `--prompt` or `--agent` is missing the work stops and the user is asked, since S12 would change.
- A front-end may not send `transcript_path` → the line never appears there (S5) and nothing else breaks; task 2.4 checks terminal, desktop app and Orca by hand.
- The agent ignores the line → it is advice; it comes back at the next step (S3, D13).
- An older qrtx in another worktree reads a `.sdd.yaml` that has the new key → `LoadRepoConfig` decodes with a non-strict `yaml.Unmarshal`, so the key is ignored.
- `finish-apply` warns that ticked tasks name `handoff.md`, which the diff does not change → expected: the file is created at run time, and the warning is not a failure.

Deploy: the binary only. The hook command in `~/.claude/settings.json` does not change (D3), so `qrtx update` is enough and no install step runs. The new skill text reaches a machine with `qrtx skills refresh`; until then the rotation line still works, because it names the command itself. An older binary keeps working: it prints no rotation line and has no `handoff` subcommand.

Rollback: revert the commit and install the previous binary; delete the `rotation-*` files in the state folder and any `handoff.md` by hand, both are plain files nothing else reads.

PRs: one for the change

## Observed

- `src/core/skills/hooks.go` installs six hooks (`SessionStart`, `UserPromptSubmit` twice, `PostToolUse` twice, `SessionEnd`), all `qrtx sync …`. None measures the session or reacts to its size. Nothing in `src/core/skills` or `src/core/install` targets another agent (no `.codex`, `.cursor`, `.gemini`), so the hooks exist for Claude Code only.
- `src/core/cli/sync.go`: `hookInput` reads `session_id`, `cwd` and `hook_event_name` from the hook's stdin and has no `transcript_path`; `readHook` caps the input at 1 MiB; `hookSilent` keeps `heartbeat`, `begin`, `end`, `inbox` and `edit-guard` silent outside a qrtx project; the `inbox` case prints plain text lines to stdout in hook mode and returns `soft(err)` on failure.
- `src/core/cli/cli.go`: `runChange` holds the `change` subcommands (`new`, `list`, `status`, `tick`, `defer`, `archive`, …); there is no `handoff`.
- `src/core/repoconfig.go` holds the `.sdd.yaml` fields, among them `EditGuard string \`yaml:"edit_guard"\``; `docs/config.md:18` documents it in a table row. `src/core/config_options.go` lists only keys with fixed values (`pr_mode`, `pr_sync`).
- `src/qrtx-telemetry/session.go` and `report.go` sum tokens and cost per session; `qrtx telemetry status` on the author's machine on 2026-12-20 printed `enabled:  no` and `last events: 2026-12-12T12:57:28Z`.
- A Claude transcript line on this machine (2026-12-20) carries `"usage":{"input_tokens":2,"cache_creation_input_tokens":4793,"cache_read_input_tokens":133137,"output_tokens":1126,…}` and every entry has `"isSidechain":false` or `true`.
- `src/core/tracker_state.go`: `trackerStateDir` (unexported) returns `<git common dir>/sdd` inside git and `<repoRoot>/.sdd` outside; `/Users/aurora/projects/mimile/.sdd` is the outside-git case. `src/core/sync_nostray_test.go` holds the rule that no `.sdd` appears in a git work tree. `markerPath` in `src/core/sync.go` names a per-session file by a hash of the session id; the id falls back to `$QRTX_SESSION` or `<worktree>:<parent pid>`.
- `src/core/repoconfig.go`: `LoadRepoConfig` decodes with a non-strict `yaml.Unmarshal`, so unknown keys are ignored and a value of the wrong type fails the load for every command.
- `src/core/change.go`: `ArchiveChange` refuses a change whose status is not `complete` or that has unticked tasks, then moves the folder with `os.Rename`; `ChangeProgress(root, slug).Items` lists tasks with their done state for phased and unphased changes; `ListChanges` lists the active ones. `gitBranch` in `src/core/tracker_lifecycle.go` is empty on a detached HEAD.
- `src/core/cli/sync.go`: in the `inbox` case `--hook --json` returns JSON before any text is printed; `sync end` calls `EndSession`.
- `src/core/skills/skills_test.go` and `src/core/docs_workflow_test.go` pin no hash or size of a `SKILL.md`, but forbid some words in `sdd-apply` (among them `subagent`, `routing`, `--model`) and require five phrases in `sdd-archive`.
- `docs/sync.md:28` documents the inbox hook; `README.md` has the command table.
- `qrtx change list` on `origin/main` (b70c67e) shows `docs-page-ux` as active, so a worktree with its own change has two active changes.
- The bundled skills are `src/core/skills/sdd-apply/SKILL.md`, `sdd-archive/SKILL.md` and `sdd-propose/SKILL.md`, checked by `src/core/skills/skills_test.go`.
- No `orca.yaml` in the repository root; no code calls the Orca CLI. Orca appears only as another writer of `~/.claude/settings.json` (`src/core/settingsfile/settingsfile.go`, `src/core/cli/install_test.go`).
- Orca 1.4.304 is installed; its CLI is `/Applications/Orca.app/Contents/Resources/bin/orca` and is not on `PATH` (`which orca` → not found).
- `/Applications/Orca.app/Contents/Resources/bin/orca agent launch --help` (1.4.304, run 2026-12-20) prints `Usage: orca agent launch --agent <id> [--worktree <selector>] [--prompt <text>] [--model <id>] [--effort <level>] [--surface chat|terminal] [--focus] [--retry-launch <operationId>] [--json]`; `--worktree` takes `path:<path>` and defaults to the workspace containing the current directory.
- Manual check, 2026-12-20 (task 2.4): the terminal `claude` 2.1.345 sent a `UserPromptSubmit` hook input with the keys `cwd`, `hook_event_name`, `permission_mode`, `prompt`, `prompt_id`, `session_id`, `transcript_path`. Its login had expired, so no reply was written and the line could not be seen live there. The built binary, given a hook input that names the transcript of a running Claude desktop app session (3.2 MB) in a scratch project with `session_rotate_at: 1000`, printed `qrtx: this session's context is about 275k tokens (limit 1k). Commit your work and ask the user to continue in a fresh session.` once, printed nothing on the second run, and `sync end --hook` removed the marker. No Orca session was run.
- The transcript fixtures in `src/core/cli/testdata/rotation/` have the keys of a real transcript line and invented content, so no conversation text is committed.
- Orca docs read on 2026-12-20 (reported, not run): `orca agent launch --agent <a> --prompt "…" --json` starts a session with a prompt; usage tracking shows plan-limit percentage, not per-session tokens; no documented consolidate-and-restart flow.
- `~/.claude/projects/-Users-aurora-projects-mimile` holds 93 transcripts, 847 MB; the two largest are about 72 MB each.

## Assumptions

- Claude Code sends `transcript_path` in the `UserPromptSubmit` hook input in every front-end. Not yet seen in a captured input; task 2.4 checks it.
- "Other IDEs, Claude and so on" means every front-end that runs Claude Code. Agents that are not Claude Code get no automatic advice because qrtx installs no hooks for them; they can still run `qrtx change handoff` by hand.
- The user's answer stands: threshold and archive, qrtx advises, the user starts the session.
- 100000 tokens is a reasonable default limit; the user can change it per project.

## Non-goals

- Starting, stopping or archiving a session from qrtx.
- Advice in a session started outside a qrtx project, such as a parent folder that holds several repositories: the hooks are silent there today and stay silent.
- Automatic advice for agents other than Claude Code.
- An `orca.yaml`, Orca projects, or putting the Orca CLI on `PATH`.
- Seeing the line live inside the Claude desktop app, an IDE extension and an Orca session: task 2.4 confirmed the hook input in the terminal and the reading of a desktop app transcript, not a live prompt in each front-end.
- Any change to telemetry, and any summary written by a model call from qrtx.

## Deferred

- `orca-project-setup`: the repositories as an Orca multi-repo project, an `orca.yaml` with setup and archive scripts, the Orca CLI on `PATH`, and the `import-orca` step the `workspace-constitution-hub` change left out.
- `rotation-other-agents`: the rotation line for agents that are not Claude Code, once qrtx installs hooks for one.
- `rotation-auto-launch`: qrtx opening the fresh session itself, if advice proves too easy to ignore.

## Tasks

### Phase handoff
{: id="phase-01" status="accepted" file="phases/01-handoff.md"}

### Phase advice
{: id="phase-02" status="accepted" file="phases/02-advice.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'TestChangeHandoff' -count=1` covers S10,S11,S12,S13,S14
- [x] V1.2 `go test ./src/core/cli -run 'TestArchiveDropsHandoff' -count=1` covers S15
- [x] V1.3 `go test ./src/core/skills -run 'TestSkillsMentionHandoff' -count=1` covers S16
- [x] V2.1 `go test ./src/core/cli -run 'TestRotationAdvice' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9
- [x] V2.2 `go test ./src/core -run 'TestRepoConfigSessionRotateAt' -count=1` covers S7

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan passes `finish-propose` before any code changes.
- C2 Rule 2: plan, code and archive in one PR → task 2.6 commits the plan, code and archive together; nothing is pushed before that.
- C3 Rule 3: Validate lines are targeted → every Validate line names tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its verify command as its own call.
- C5 Rule 5: Long test runs go in the background → the verify commands run named tests in one package and take seconds.
- C6 Rule 6: Leave no empty or useless folders → the worktree `qrtx-session-rotation` is removed after the merge; D7 and S9 keep `handoff.md` and the markers from piling up.
- C7 Rule 7: One go-ahead per change between plan and PR → the user is asked once for the plan, the push and the PR; both phases stay `review` until then.
- C8 Rule 9: Sync the base before the PR → task 2.6 runs `qrtx change sync-base` before the push.

## Review

- R1 D8 S9 inside git qrtx state lives in `<git common dir>/sdd`, and a `.sdd` file in the worktree would show in `git status` and break the no-stray rule → D8 moves the marker to the state folder through an exported helper; S9 checks `git status`; task 2.3 names `src/core/tracker_state.go`.
- R2 D8 S9 the session id is not safe as a file name (`<worktree>:<pid>`, or a crafted id) → D8 names the marker by hash like `markerPath`; S9 and task 2.1 cover an id with `/`, `:` and `..`.
- R3 Q2 S3 "a further half of the limit" (188k) contradicted S3 (151k) → D13 and Q2 use fixed steps; S3 stands.
- R4 D9 S7 an `int` or `string` field would fail `LoadRepoConfig` on `off`, a list or a map → D9 uses a `yaml.Node` and a resolver; S7 adds the list, the map and the unloadable file.
- R5 task 2.2 `-run 'TestRepoConfig'` matched no test in `./src/core` and could not fail → task 2.2 adds `TestRepoConfigSessionRotateAt`; V2.2 runs it.
- R6 C2 C8 named task 2.5 for the commit → both name 2.6.
- R7 task 2.6 `ArchiveChange` refuses while a task is unticked, and 2.6 is the task that archives → 2.6 ticks itself after `finish-apply` and before the archive.
- R8 task 1.4 S15 D7 removing `handoff.md` before the move loses it when the archive is refused, and a line at the end of the CLI case is skipped by an early return → D12; S15 adds the refused archive; task 1.4 names `src/core/change.go`.
- R9 S12 task 1.2 the fixed macOS path finds the real Orca, so "neither is found" cannot be tested on the author's machine → task 1.3 makes the path a package variable the test overrides.
- R10 Q3 task 1.3 reading only phase files misses a change without phases → task 1.3 uses `ChangeProgress`, `ListChanges` and `gitBranch`; S10 adds the unphased change and the detached HEAD.
- R11 S10 S11 D6 `handoff.md` would list itself as uncommitted from the second run → S10 leaves it out; D11 says how it relates to git.
- R12 Q8 task 2.3 a text line in `--hook --json` mode would break the JSON → Q2 and S5 exclude `--json`; task 2.3 prints only in text hook mode.
- R13 S16 Deploy the edited skills reach a machine only through a skills refresh → the Deploy line says so, and the seed prompt names `handoff.md` and `/sdd-apply` itself (S12).
- R14 task 1.5 the skill tests forbid some words in `sdd-apply` and require phrases in `sdd-archive` → task 1.5 names the constraint.
- R15 Acceptance "told once" contradicted S3 and S4 → the bullet says "and again as it keeps growing".
- R16 tasks 1.4, 1.5 `finish-apply` warns that ticked tasks name `handoff.md`, which the diff does not change → not a conflict because it is a warning; a risk line records it.
- R17 task 2.5 the hooks page is `docs/sync.md`, and the README command table had no row → task 2.5 names both.
- R18 hint `CLAUDE_ENV_FILE` in `scripts/telemetrybench/claude.go:22` and `src/core/cli/telemetry.go:242` → not a conflict because they only pass `QRTX_SESSION` on, which is how `change handoff` learns the session id.
- R19 hint `.claude/skills` in `src/core/cli/setup.go:838`, `src/core/cli/skills_refresh.go:52`, `src/core/cli/update.go:159`, `src/core/docs_workflow.go:132`, `src/core/projects.go:137` → not a conflict beyond R13: installed copies lag the binary, and nothing there pins skill text.
- R20 hint `sdd/changes` in `scripts/telemetrybench/smoke.go:188`, `src/core/change.go:18`, `src/core/cli/evidence.go:16`, `src/core/cli/tracker.go:481`, `src/core/diffcheck.go:16`, `src/core/doc.go:2`, `src/core/docs_bdd.go:253`, `src/core/docs_handspec.go:12` → not a conflict because each reader opens named files only, and diffcheck skips `sdd/`, so an extra `handoff.md` is neither an error nor plan content.
- R21 hint `CLAUDE_CONFIG_DIR` in `scripts/editguardcount/main.go:48`, `scripts/telemetrybench/guard.go:16`, `src/core/cli/install.go:17` → not a conflict because D1 takes the transcript path from the hook input and never derives it from the config dir.
- R22 hint `QRTX_SESSION` in `src/core/cli/sync.go:386` and `src/core/cli/telemetry.go:245` → not a conflict because the first only warns when no session id is known and the second exports the id; with no id the marker is named by the hash of the fallback id (D8), so the advice still works.

## Gaps

- G1 Scenarios an existing `handoff.md` written by hand has no `## Notes` heading → applied: S11 keeps its whole text under Notes.
- G2 Scenarios the Orca bundle path exists only on macOS → applied: S12 says so; elsewhere only `PATH` is searched.
- G3 Risks the new skill text is not on a machine until its skills are refreshed → applied: the Deploy line names `qrtx skills refresh`.
- G4 Non-goals the author's largest sessions were started in a parent folder that is not a qrtx project, where the hooks are silent → deferred: `orca-project-setup` in Deferred, so sessions start inside a workspace.
- G5 Acceptance a fresh session started without the seed prompt does not read `handoff.md` unless `/sdd-apply` runs → none: the skill reads it first, and a `SessionStart` reminder would add a second message for the same file.
- G6 Tasks the README command table and `docs/sync.md` were not named → applied: task 2.5.
