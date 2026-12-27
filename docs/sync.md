# Sync: several sessions, one repository

When several agent sessions work in one repository (Claude Code sessions, worktrees, terminals), `qrtx sync` lets them see each other:

- **Sessions and leases:** a session lives as long as its lease. A lease lasts one hour (`sync.lease`). Every heartbeat, `begin` and claim (new or repeated) extends it; releasing a claim does not. When every session has been idle past its lease, sync closes on its own: claims are released, pending tracker writes are flushed, and the daemon exits. The next heartbeat or claim opens it again.
- **Claims:** a claim says "I'm working on this", for an issue (`github:12`) or a task (`dark-mode/2.1`). A second session's claim fails and names who holds it, with their worktree and branch. Claims are advisory and local to this machine; other machines see work as taken through the tracker's assignee and "started" status.
- **Inbox:** each session sees what the others did since its last look: claims, releases, expired claims, tasks checked off in any worktree (no commit needed), and remote tracker changes.

## Quick start (Claude Code)

```bash
qrtx skills install --hooks          # writes .claude/settings.local.json (--shared: settings.json)
qrtx skills install --hooks --global # writes ~/.claude/settings.json: every session on this machine
```

With `--global`, the hooks go into the user-wide settings (`$CLAUDE_CONFIG_DIR/settings.json` when that is set). It installs hooks only: no skills are copied and nothing under the current project changes. A re-run reports `unchanged`. It refuses to run from a temporary build (`go run`) when `qrtx` is not on `PATH`, because the hooks would point at a deleted file; install qrtx first. Hooks that still call the old `sdd` binary with the same arguments are replaced. If the current project's `.claude/settings.json` or `.claude/settings.local.json` still runs sync hooks of its own, the install prints a `note:` naming the file. Remove those entries by hand so each hook runs once.

**Windows: no console windows.** The Claude Code desktop app has no console, so a console program it starts opens a window each time, and `PostToolUse` fires on every tool call. On Windows, `qrtx install`, `qrtx skills install --hooks [--global]` and `qrtx telemetry enable` therefore build a small launcher, `qrtx-hook.exe`, with `go build` into the plugin directory (`$QRTX_PLUGIN_DIR`, else the `plugins` folder of qrtx's config directory) and write the hook commands to call it. The launcher starts qrtx with a hidden console and passes stdin, stdout and the exit code through. Existing plain `qrtx` hooks are rewritten to it in place, so each event still runs once. The sync daemon, and the helpers qrtx starts in the background, run with a hidden console too, so the `git` calls they make open no window. Only the commands above build the launcher, so after updating qrtx run `qrtx install` once to get it; if the build fails (no Go on `PATH`), the install says so and keeps the plain `qrtx` hooks, which still open a window per call.

**Only in qrtx projects.** The hook commands (`sync heartbeat|begin|end|inbox|compact|rotate --hook`) act only when the session's folder is in a qrtx project: its root (the nearest folder with `.sdd.yaml`, `go.mod` or `.git`) holds `sdd/changes/`, `sdd/constitution.md` or `.sdd.yaml`. Anywhere else (your home folder, a scratch folder, a plain git repository or Go module) they exit 0, print nothing and create no state. `$QRTX_REPO` does not change that: the session's own folder must still be in a project. `qrtx init` or `qrtx change new` makes a repository a project. Commands run without `--hook` work anywhere, as before.

The hooks:

| Event | Command | Why |
|---|---|---|
| `SessionStart` | `qrtx sync begin --hook` | Registers the session, and exports `QRTX_SESSION` (through `$CLAUDE_ENV_FILE`) so the agent's own `qrtx` commands use the same session id. After a compaction it also rewrites `handoff.md` |
| `UserPromptSubmit` | `qrtx sync heartbeat --hook --quiet` | Keeps the lease alive while you work |
| `UserPromptSubmit` | `qrtx sync inbox --hook --brief` | Puts what the other sessions did into the prompt's context (10 lines at most; the rest stay unread for the next one). It then lists pending constitution proposals (`qrtx constitution propose`), at most three, once an hour, outside that cap |
| `PostToolUse` (async) | `qrtx sync heartbeat --hook --quiet` | Keeps the lease alive during long agent runs, without delaying any tool |
| `PostToolUse` (`Bash`) | `qrtx sync edit-guard --hook` | Reminds the agent to use the Edit tool after a scripted edit, and gives the rotation line due after a `qrtx change tick` |
| `PostToolUse` (`Edit\|Write`) | `qrtx sync rotate --hook` | Gives the rotation line due right after an edit of a file of the project (see Session rotation) |
| `PreCompact` | `qrtx sync compact --hook` | Writes `handoff.md` and tells the summary what to keep; never blocks the compaction |
| `SessionEnd` | `qrtx sync end --hook` | Releases the session's claims at once; lease expiry still covers a crash |

The bundled skills claim and release work for you: `/sdd-apply` claims tasks and linked issues, `/sdd-propose` claims an issue it starts from, and `/sdd-archive` releases the change's claims. Where sync has never run, `claim` prints `sync not enabled; claim skipped` and does nothing.

Other agents, scripts or people call the same commands with `--session <id>` or `QRTX_SESSION=<id>`.

Without either, the session is named after the worktree and the calling process (`<worktree>:<pid>`), so its claims belong to nobody you can name. `heartbeat`, `begin`, `end`, `claim` and `inbox` then warn on stderr (`warning: no session id; …`; never with `--hook`), and `sync status` marks the session `(unattributed)` (`"unattributed": true` with `--json`).

## Session rotation

A long session sends its whole history with every request, so the same change costs more tokens the longer one session works on it. A change already keeps its state on disk (plan, phases, ticked tasks), so a fresh session needs only a short note to continue.

The point of a handoff is the compaction: when Claude Code compacts a conversation it replaces it with a summary, and what was decided but never written down can be lost or made up afterwards. So the limits are not fixed numbers. They follow the **compaction point**, the context size at which Claude Code compacts the model of the session, and the handoff is written before it.

**The compaction point.** It is learned from the size Claude Code reports for a finished automatic compaction: `preTokens` of the `compact_boundary` entry it writes to the transcript. When `sync begin --hook` runs on `SessionStart` with the source `compact`, it leaves a mark for the session. The next `sync inbox --hook`, `sync rotate --hook` or `change tick` reads the transcript backwards, at most 32 MiB, for the newest boundary and the last request of the main conversation before it, and records the size for that request's model, in `compact-limits.json` in the state folder (see Files). It records nothing when the boundary came 50 minutes or more after that request, because Claude Code then compacts a session for being idle, not for being large, and that says nothing about the size limit. It also records nothing for a manual `/compact`, for a size of 0 or the model `<synthetic>`, when no boundary or no request before it is found, and with `session_rotate_at: off`. The mark then goes; it stays only when another process held the file's lock, so that the next hook records the size.

The `PreCompact` hook takes no size: Claude Code also runs it when it prepares a summary ahead of time, well below the limit. The entries of `compact-limits.json` are keyed by the boundary's time and size, so one compaction is stored once, however many hooks or copied transcripts repeat it. Five are kept per model. The point is the median of the sizes that lie within 25% of the newest, so a changed window (a different `/autocompact` setting, a 1M model) is followed after one compaction. Until a size is recorded for the model the point is 367000, the documented default for a 1M-context model. Sizes that earlier versions stored in `compact-points.json` are not read, and that file is removed when the first new size is written. The files are plain: delete `compact-limits.json` to start again.

**The lines.** The `sync inbox --hook` command reads the end of the session's transcript (the hook input names it), takes the context size of the latest request (its input, cache-read and cache-creation tokens) and compares it with the point of that request's model. At most one line is added to the prompt's context, in the order ceiling, phase, prepare:

| Line | When | What the agent is told |
|---|---|---|
| **Prepare** | A session on a change reaches 55% of the point (`session_rotate_at_phase`), below the ceiling, and no phase line is due. Once per session, and once more after each compaction | Run `qrtx change handoff`, write the Notes, keep them current, and carry on |
| **Phase** | A change with two or more phases has a fully ticked phase and an open one with no ticked task, and the context is between 55% and the ceiling. Once per number of finished phases | Do not start the next phase: run `qrtx change handoff`, fill the Notes, follow the steps the command's output lists, otherwise hand the user the prompt it prints, and stop |
| **Ceiling** | Any session, with or without a change or phases, reaches 85% of the point (`session_rotate_at`). It comes back at each further half of the ceiling | Finish the task in hand, run `qrtx change handoff`, follow the steps the output lists, otherwise hand the user the prompt it prints, and stop. Outside a change it asks for a commit and a fresh session |

The phase and ceiling rows and the first two lines below show the wording with `handoff_in_app: true` (described under `qrtx change handoff` below). Without it the two lines end "give the user the prompt it prints for a fresh session, and stop." in place of "follow the steps its output lists, otherwise give the user the prompt it prints, and stop."

```
qrtx: this session's context is about 315k tokens (86% of the 367k where Claude Code compacts the conversation). Finish the task in hand, run `qrtx change handoff --change <slug>`, fill the Notes of the handoff.md it writes, follow the steps its output lists, otherwise give the user the prompt it prints, and stop. Do it now: the handoff comes before the conversation is compacted.
```

```
qrtx: this session's context is about 210k tokens (57% of the 367k where Claude Code compacts the conversation). Phase "Phase limits" is finished. Do not start the next phase: run `qrtx change handoff --change <slug>`, fill the Notes of the handoff.md it writes, follow the steps its output lists, otherwise give the user the prompt it prints, and stop.
```

```
qrtx: this session's context is about 205k tokens (56% of the 367k where Claude Code compacts the conversation). Prepare the handoff now: run `qrtx change handoff --change <slug>`, fill the Notes of the handoff.md it writes with what the plan does not hold, keep them current as you decide things, and carry on with the task.
```

A session on a change is not asked to stop below the ceiling unless a phase was just finished; outside a change there is no line below the ceiling. A phase finished before the context reached 55% is remembered without a line, so it is not advised in the middle of the next phase's first task. The shares are estimates from one machine's sessions (below); `session_rotate_at` and `session_rotate_at_phase` in `.sdd.yaml` override them. A value from 1 to 100, such as `78` or `78%`, is that share of the compaction point, a larger number is a token count, and `off` silences the lines (see [config.md](config.md)).

**In the middle of a turn.** A long `/sdd-apply` turn can reach the compaction with no prompt in between, so two hooks give the due line as hook context during the turn: `sync rotate --hook` on `PostToolUse` for `Edit` and `Write` of any file of the project, except under `sdd/changes/archive/` or under the folder of a change other than the session's (below), and the existing `sync edit-guard --hook` when a Bash command holds `change tick`. Both print nothing for every other call, and for a call made by an agent inside the session, so that the line stays for the main conversation.

**Which change the hooks name.** The lines above and the two compaction hooks name the change this session claims (`qrtx sync claim`), so that a session is never told to hand off work it did not do. The newest claim that stands for a change counts, held or released: a task key `<slug>/<task id>`, or an issue ref that the change links under `issues:`. The change is looked up in the project root the claim was made in; when that is not the hook's root, the lines print `cd <root> && qrtx change handoff --change <slug>` and name files in full. A claimed change that is no longer active there (archived, or its worktree removed) leaves only the change named like the branch. A session with no claim gets the change named like the branch, else the only active change, unless an archive folder of the same slug is in that checkout or another live session claims it. A session whose only claim is a card that no change links gets the branch's change or none. A ref is compared as written first, so most hooks ask no tracker plugin; where one is needed, all the plugin runs of one hook end after 2 seconds (a hook waits at most about 3), and a plugin that fails or gives no answer means the card may be of any change, so none is guessed. A hook also never finds or creates the project of a `trackers.yaml` rule: until a command has stored it, the answer is unknown. When none applies, only the ceiling line is given, without a change, and no `handoff.md` is written. `qrtx change handoff` run by hand is not affected.

**After a compaction.** `sync compact --hook` also writes `handoff.md` as `qrtx change handoff` does (keeping the Notes) when the session's change can be named (below), and prints instructions that the summary keep the change, the task in hand and every decision made outside the plan. It never blocks a compaction. Then `sync begin --hook` on `SessionStart` with the source `compact` rewrites `handoff.md` again, because the summary may have been prepared well before the conversation was swapped for it, and prints one line, `qrtx: this conversation was compacted`, that tells the agent to read `handoff.md` and the open phase file again and not to take task state from the summary, and clears the session's marker so the prepare line can come again. When the file cannot be rewritten, the line also says that its facts may be out of date. A `handoff.md` that exists and cannot be read is never replaced, by either hook or by `qrtx change handoff`, which fails.

All of it works in every front-end that runs Claude Code with these hooks (terminal, desktop app, IDE extensions, Orca). It is silent with `session_rotate_at: off`, when the transcript, the plan or `.sdd.yaml` cannot be read, with `--json`, and outside a qrtx project. `qrtx update` and `qrtx install` add the two new hooks (`sync rotate --hook`, `sync compact --hook`) to a settings file that lacks them; sessions that are already open keep their old hook list until they restart, and still get the lines at prompts and after `qrtx change tick`.

**Where the shares come from.** `go run ./scripts/rotationbench` replays the transcripts of a machine through the earlier rule (a stop line at 100k, then every 50k) and the new one, with the same decision code as the hooks. On 2026-12-20, with `go run ./scripts/rotationbench --match mimile --since 2026-12-01` (qrtx work on one machine, 82 sessions and 56 automatic compactions; phase lines are not replayed):

| Rule | Stop lines | Prepare lines | Sessions without a line | Compactions with a handoff asked beforehand |
|---|---|---|---|---|
| Earlier (100k, then every 50k) | 312 | 0 | 16 | 56 of 56 |
| New (point 367000, prepare at 55%, stop at 85%) | 39 | 75 | 37 | 53 of 56 |

The new rule asks to stop about an eighth as often and still asks for a handoff (a prepare or a stop line) before 53 of the 56 compactions; the sessions without a line are the short ones. The 85% and 55% come from measuring compactions: of 100 automatic ones, 43 came between 340k and 380k, and 50 between 201k and 340k, of which 49 followed a gap of more than 55 minutes. 85% leaves about 55k (some 35 requests) to finish a task and write the handoff, and 55% is where the idle compactions start. Rerun the script after a few weeks of sessions under the new rule and adjust the shares. The cost of the hooks, from `go test ./src/core/cli -run '^$' -bench BenchmarkRotation -benchtime 20x` on 2026-12-20 (Apple M1 Max, a transcript with a 512 KiB tail):

| Benchmark | Time per call |
|---|---|
| `BenchmarkRotationPrompt` (the check at a prompt) | 45 ms |
| `BenchmarkRotationTick` (after an edit of a file of the project; 2026-12-26) | 107 ms |
| `BenchmarkRotationTickSkip` (after an edit the hook leaves alone, here an archived change; 2026-12-26) | 19 ms |

`qrtx change handoff [--change <slug>] [--session <id>] [--role build|validate] [--delegate] [--json]` writes `sdd/changes/<slug>/handoff.md`: the open tasks, the branch, commit and worktree, the uncommitted files, and a `## Notes` section. qrtx regenerates the facts on each run and keeps the Notes text, which the agent writes: what was decided or tried outside the plan, what failed, the next step. It lists at most 10 open tasks of 120 characters and 10 uncommitted files, each list ending with how many were left out, and warns on stderr when the Notes run past 20 non-blank lines (it never cuts them). Without `--change` it takes the active change named like the branch, else the only active change.

The command prints a prompt for the fresh session, and a ready launch line for each agent CLI it finds: the Orca CLI (`orca` on `PATH`, `orca-ide` on Linux, or the app bundle on macOS) and `claude`. The command itself starts nothing (only the opt-in [chain](#the-chain-in-orca) starts sessions). `--role` picks the prompt: `build` (the default) continues with `/sdd-apply`; `validate` says the tasks are built and asks for `qrtx change finish-apply`, then `/sdd-archive`. Any other role is an error that names both.

**The in-app steps are a toggle, off by default.** Set `handoff_in_app: true` in `.sdd.yaml` to turn them on; unset, `false` or any other value than `true`, `yes` or `on` keeps them off. Off, the command prints the prompt and the launch lines whatever the host, `--json` has no `app` key, and the phase and ceiling lines end "give the user the prompt it prints for a fresh session, and stop". `--role` works either way. On, what follows holds.

**When there are no steps, the command says why.** Whenever it lists no steps it prints `No start steps: <reason>` before the launch lines, and `--json` has the same text under `no_steps` (the key is absent when steps are listed). The reasons, in the order the command checks them: the config could not be read (it reads as off); `handoff_in_app` is off, with the fix `qrtx config set handoff_in_app true`; the session is not inside Orca (`ORCA_AGENT_SESSION_ID` unset) or the Claude desktop app; the Orca CLI was not found, with where it looked. An agent that is told to start a session says that reason in one line, and does not conclude that no session can be started before it has run `qrtx change handoff --delegate` and read all of its output. Where only the toggle is off and an Orca launch line is printed, the skills ask the user once and run that line on a yes.

Inside the Claude desktop app (`CLAUDE_CODE_ENTRYPOINT=claude-desktop`), with `handoff_in_app: true`, the output also holds the steps the agent follows. They begin with the rules of a child (below). The rest starts the session in this checkout and not in a new worktree: start it with the prompt, move it to top level, then archive its own session, only after both earlier steps worked. With `--json` they are the `app` object (`host`, `folder`, `steps`); outside the app there is no `app` key and the launch lines are all there is. The launch lines then follow under a line saying they are for when the session could not be started. `/sdd-apply` reads `handoff.md` first when it exists, and `qrtx change archive` removes it and says to start the next change in a new session.

**Inside Orca.** With `handoff_in_app: true`, `ORCA_AGENT_SESSION_ID` set (Orca sets it in the sessions it runs), the Orca CLI found and an entrypoint other than `claude-desktop` (the desktop steps win when both are present), the output holds Orca steps instead: run `orca agent launch --agent claude --worktree path:<folder> --surface chat [--model <id> [--effort <level>]] --prompt <prompt> --json`, read `result.outcome.kind` and `result.outcome.sessionId` from the answer, and when the kind is `structured` (Orca's name for a chat) name it with `orca chat rename --session <sessionId> --name "<slug> · build"` (`· validate` for `--role validate`); a `terminal` kind, any other kind and a missing `sessionId` skip the rename with one line saying why, because the rename takes a chat session id and without `--session` it renames the current chat. Orca has no way to close or archive a session, so the starting session stays open and says so, and `--delegate` prints the same steps because Orca relays no reports to a parent. Every Orca handoff, with or without `--delegate`, ends with a line saying that this session is the root for starting sessions: with no parent to report to, the rule that a child starts none does not apply, to the new session or to this one. A refused or failed step stops the rest. For `--role validate` a last step links the worktree once the PR is open: `orca worktree set --worktree path:<folder> --pr <number> --display-name <slug> --comment "change <slug>: <card url>"`; it never runs `orca reference add`. Without the toggle, the Orca session variable or the CLI, the output is the prompt and the launch lines, as before, except that the Orca launch line now pins `--surface chat`. `qrtx` prints these steps and runs nothing itself.

**The chain in Orca.** `handoff_chain: on` (default `off`; only a plain `on` counts) is for a build handoff in Orca: instead of the launch and rename steps, the printed steps tell the agent to run `qrtx change chain --change <slug>` as a background command and to say its last line when it ends. The command, which the agent runs and qrtx never runs by itself, does the rest: it starts the build session in this checkout as a chat (the same `orca agent launch` flags as above) and names it `<slug> · build`; it waits by polling `orca agent list --worktree path:<folder>` every 15 seconds and the task counts of the change (`orca agent wait` cannot do this: it waits for the turn of an `agent send`, at most 600 seconds, and a launch returns no request id); and once every task is ticked and no other session has been `working` in the checkout for 3 minutes it writes the validate handoff, starts the validate session with the validate prompt, names it `<slug> · validate` and prints `chain: done`. Orca's `done` state is not the signal, because it only means a turn ended. The wait watches the checkout and not one session, so a build that hands over to a successor session within the quiet time carries on, and it leaves out the caller's own `ORCA_AGENT_SESSION_ID`.

It stops, starts no validate session and exits non-zero when a session is `blocked` or `waiting` (it names its title), when the checkout stays quiet with tasks open (the line says how many), when `orca agent list` fails 3 polls in a row, when the build session archived the change itself (a change without phases, or with `handoff_in_app` off, is built and archived by one session, so there is nothing to validate and the record is removed), or after the time limit (6 hours; `--timeout <minutes>`; `--quiet <seconds>` changes the quiet time). A stop keeps `chain-<slug>.json` in the state folder (the git common dir's `sdd/` folder, shared by every worktree, never committed); `qrtx change chain --change <slug> --resume` goes on from it at once and without a second build session, which is also the way back when the background command was killed. A record touched in the last 90 seconds by a watcher that has not stopped refuses a second watcher, and two first runs started together cannot both launch, because the record is created exclusively; an older one refuses a run without `--resume`; a record whose launch answer was never read refuses `--resume` too, because the launch may have happened, so check `orca agent list` and delete the file. The record goes when the validate session started and when `qrtx change archive` runs. The command closes, archives and sleeps no session. The chain ends once validate has started: waiting for it and linking its PR is not done. A successor that starts after the quiet time, a terminal agent Orca does not list, and a caller that is a terminal agent after `/clear` are not seen. With the key off, or when `qrtx change chain` finds no Orca CLI, it refuses or prints the prompt and the `claude` line and starts nothing. `qrtx install` does not allow the command without a prompt, because it starts agents that spend usage.

**The effort of the started session.** `handoff_effort` (`low`, `medium`, `high`, `xhigh`, `max`; default `off`) adds `--effort <level>` to the `claude` and `orca` launch lines and to the Orca steps, and only when a model is named, because Orca refuses an effort without one.

**The model of the started session.** `change handoff` names a model for the session it starts, whatever the role and whether or not `handoff_in_app` is on: `claude-sonnet-5-6` unless `handoff_model` in `.sdd.yaml` says another id. The in-app start step then reads "context fresh, model <id>, prompt …", the launch lines carry `--model <id>` before the prompt, the text output has a `Model: <id>` line and `--json` has a `model` key. `handoff_model: off` (or `inherit`) brings back the output without any model, so the started session takes the model of the starting one. A value that is not one plain model id, or a config that cannot be read, keeps the default. The id goes stale when a newer Sonnet ships: change the key. `handoff.md` never holds the model.

**Sessions by role.** For a change with phases, inside the desktop app, the work goes to several sessions, each starting from the plan and `handoff.md`. The root, normally the planning session (`/sdd-propose`), is the only one that starts sessions: one build session for each phase (`/sdd-apply`, steps 1 to 4), then a validate session, which runs the critic, `finish-apply`, `/sdd-archive`, the base sync, push and PR. A session that another session started to build or validate the change is a child: it starts, moves and archives none, does its one phase (or the validation), and reports to the root in its last message, which starts with `PHASE DONE: <slug> <phase>`, `CONTEXT FULL: <slug> <next task>`, `BUILT: <slug>` or the PR link. The root checks `qrtx change status`, `git status --short` and the `verify:` commands of the tasks ticked since the last report, tells the user, and only then starts the next session, at most one at a time. A phase that fails the check goes back to the session that built it. Where the go-ahead named archiving, the root archives a phase session once its report passed the check and the next session has started (a card alone does not count), a session replaced for a full context included. It never archives one that failed the check, is working or waits for input. A session left open because it was working or waiting, because the start only showed a card, or because the app will not archive it yet (open on screen, say) is tried again at the next report; one whose archive you deny or do not answer stays open and is not asked about again. The app asks you to approve each archive outside its auto and bypass permission modes. A build session that no other session started hands off to the validate session itself. Where the command lists no steps, and for a change without phases, one session does it all as before. The go-ahead names starting a session for each phase and one for validation, and archiving each child that hands back (and a session replaced for a full context), next to push and PR; without it the start shows the user a card and nothing is archived.

**Handing the PR back.** The handoffs by which the root starts a build or validate session pass `--delegate`. Its steps keep the root open as the new session's parent: the new session is not moved to top level, so the app still relays its reports, and its background names the parent. The child checks the parent is open (and asks the user when it is not), ends with its report (the PR link and what is left, once the PR is open), and archives nothing. The root then follows CI, lands the card, and, when the go-ahead named archiving, archives each child still open (the one that handed back the PR among them) except one whose archive you denied or left unanswered, and any that failed its check, is working or waits for input. After updating qrtx, run `qrtx update` so the binary and the installed skills agree.

**When the old session stays open.** This is about handoffs without `--delegate`, those made for a full context by a session that nobody started for the change (a child reports to the root instead, and a root with a child still working waits for its report). A root that replaces itself tells the new session that it is the root. The session that hands off is archived only after its successor started and was moved to top level. It stays open, with the reason in one line, when the app refuses a step, when the user denies or does not answer the archive approval, and when the app refuses the move to top level, as it does for a session that works in a worktree the app made for it: there the new session shares the worktree, and archiving the first would remove the folder. Those sessions go when the user archives the first one, and the validate session says so after it opens the PR.

What a session was last advised (the ceiling step, the number of finished phases, whether the prepare line was given) is one small file per session in qrtx's state folder (the git common dir's `sdd`, or `.sdd` outside git), removed when the session ends or after seven days.

## Commands

| Command | What it does |
|---|---|
| `qrtx sync heartbeat [--session id] [--hook] [--quiet]` | Extends the session's lease. A repeat within `min(60s, lease/4)` only checks a marker file. It starts the daemon when none runs, and replaces one from an older release. It never fails the caller. |
| `qrtx sync begin` / `end [--hook]` | Starts the session (and writes `QRTX_SESSION` to `$CLAUDE_ENV_FILE`), or ends it and releases its claims |
| `qrtx sync claim <key> [--release]` | Claims (or releases) an issue ref or `<slug>/<task id>`. Fails, naming the holder, when another live session holds it. A release leaves the lease as it is. |
| `qrtx sync inbox [--json] [--brief] [--hook]` | Shows the other sessions' events since your last look. Task ticks in your own worktree are left out unless another live session shares it. With `--brief`, 10 at most; the rest stay unread. |
| `qrtx sync watch [--json]` | Streams new events |
| `qrtx sync status [--json]` | Shows the daemon (its version and program; `unknown` for one from an older release), sessions and their leases, claims, the outbox size, and the last remote poll. The daemon and the outbox size are reported even where sync never ran. |
| `qrtx sync stop` | Stops the daemon (it flushes pending tracker writes first) |

## Cleanup after a merge

`qrtx change cleanup <slug> [--branch <name>] [--dry-run]` lands the change's card, releases the claims on its tasks and issues, and removes its worktree and local branch. Run it from the main checkout once the pull request has merged and the sessions that worked in the worktree have ended their turns. `--branch` names the branch when it is not named like the slug; `--dry-run` prints the checks and the steps and changes nothing but the fetched ref.

When Orca lists the worktree, it is removed with `orca worktree rm --run-hooks`, never forced, and an agent that Orca shows at work there stops the cleanup; otherwise `git worktree remove` does it and a `check:` line says why. See [Remove the workspace after the merge](orca.md#remove-the-workspace-after-the-merge).

Every check is made before the first write. It refuses, removing nothing, when the worktree has uncommitted or untracked files, ignored files outside `.sdd/` and `.qrtx/` (files such as `.DS_Store` count), changes hidden from `git status`, is locked or rebasing, or is listed by git while its folder is missing (moved, or on a disk that is not mounted: bring it back, run `git worktree repair`, or `git worktree prune` if it is deleted for good); when the branch is a symbolic ref, holds work that the merge does not (a last commit that changes nothing in the merge counts, as it may take merged work out again), or not the change's archive; when the merge cannot be proven (the fetch failed, the archive is not on origin's default branch, git is older than 2.38); when another session was active in the worktree in the last 15 minutes; or when it runs inside the worktree. A squash, merge-commit or rebase merge is recognised; a rebase merge whose conflicts had to be resolved is refused, as its result cannot be replayed from the branch. There is no `--force`: `git worktree remove --force` and `git branch -D` exist for someone who means it.

A branch checked out in the main checkout, and the default branch, are kept. The remote branch is left alone and named, and the deleted branch's `branch.<name>` settings are removed. A card that an active change in any worktree of the project links is left open. If git fails partway through removing the worktree, the folder left behind is named: delete it by hand, as git no longer lists it. A card that cannot be sent stays queued under the main checkout, where a later `qrtx tracker` command sends it. Claims of another live session are kept. A step that fails is reported and the exit code is 1; running the command again does what is left. The branch is deleted only at the commit that was checked, and that commit is printed, so `git branch <name> <commit>` restores it.

## The daemon

`heartbeat`, `begin` and `claim` start a small background process (`qrtx sync serve`) when none runs. There is one per git repository, and it serves every worktree and monorepo subproject. While any lease is live, it:

- expires leases every `sync.tick` (5s) and releases their claims;
- sends each repository root's pending tracker writes (the outbox), so they don't wait for your next `qrtx tracker` command;
- watches the task checkboxes of `sdd/changes/*` in every worktree (`phases/*.md` when a change has them, else `change.sdd.md`) and reports each one that flips, the ticks of one file in task order. The event names the project inside the worktree where the file changed;
- polls each root's remote tracker every `sync.interval` (2m), and reports issues that changed.

A daemon that was killed is seen as gone at once, and the next heartbeat (outside the debounce window) or claim starts another.

The daemon keeps the state directory it resolved at start, so removing the worktree it was started from does not move its state or end service to the other worktrees. It skips a root that no longer exists as a directory and never creates one, and qrtx creates no `.sdd` folder under a path that is not an existing directory.

You do not have to stop the daemon after an update or a settings change:

- **A replaced qrtx.** The daemon watches the program it was started from. When that file is replaced (`qrtx update`, `update --auto`, `go install`) by one that runs `help`, the daemon hands over to a new process, after the background step that is running: about 15 seconds with the default settings. Sessions, claims and the outbox stay. A missing, half-written or broken file leaves the old daemon serving.
- **A daemon from an older release** cannot replace itself. The first heartbeat (outside its debounce window) or claim of the new qrtx in a repository asks it to leave and starts a new one, once per repository.
- **Settings.** `sync.tick`, `sync.interval` and the `tracker:` block are read again while the daemon runs. When worktrees set different ticks, the smallest wins.
- **What still needs `qrtx sync stop`:** a changed environment (`PATH`, `QRTX_*`, token variables), since a new daemon inherits the old one's, and a changed login that is still cached.

Two different qrtx binaries used on one repository do not stop each other's daemon: the first one serves until its sessions end or its own file is replaced. A daemon started by a host that embeds qrtx under another program does not watch it.

When no lease is live, it flushes the outbox once more and exits. With `CI` set, `--no-daemon` or `QRTX_NO_DAEMON=1`, no daemon is started; everything except the timer-driven parts still works, and expired leases are still treated as expired.

```yaml
# .sdd.yaml
sync:
  lease: 1h
  tick: 5s
  interval: 2m
```

## Files

Everything lives in the shared state directory: `<git common dir>/sdd/` (all worktrees share it), or `.sdd/` outside git. Nothing is committed.

qrtx asks git where the repository is once for each root and remembers the answer while the process runs. A running daemon notices at once a repository that was created, removed or replaced anywhere between the root and the top of the file system, and within 30 seconds a git setting that leaves no trace there, such as a change of ownership or of `core.worktree`. A refusal or failure of git is never remembered. With `GIT_DIR`, `GIT_COMMON_DIR`, `GIT_WORK_TREE`, `GIT_CEILING_DIRECTORIES` or `GIT_DISCOVERY_ACROSS_FILESYSTEM` set, even to an empty value, git is asked every time.

| File | Contents |
|---|---|
| `state.json` | Sessions, claims, inbox cursors, the remote and watch snapshots |
| `constitution-proposals.json` | Proposed constitution rules and their decisions (own lock; deleting `state.json` does not touch it) |
| `events.jsonl` | The event log, trimmed to the newest 5000 events (or 7 days) when the daemon starts |
| `daemon.json`, `daemon.lock`, `daemon.guard` | The running daemon: `daemon.json` holds its pid, start time, root, version and program |
| `daemon.replaced` | The last request to an older daemon to leave; a new daemon removes it, as does `sync stop` |
| `stop` | A request to the daemon to exit |
| `sync.log` | The daemon's log, rotated at 1 MB |
| `hb-*` | Heartbeat markers for the debounce |
| `compact-limits.json`, `compact-limits.lock` | The sizes of the last automatic compactions, each with its time, five per model (own lock; delete `compact-limits.json` to forget them) |
| `rotation-*` | One marker per session: what the rotation lines already advised (removed when the session ends or after seven days); `rotation-*-compacted` says a compaction's size is still to be recorded (removed once it is, or after seven days) |

Claims that early builds wrote under per-worktree keys are moved to the current format the next time the state is loaded for writing. Claims that turn out to be the same one are merged; one that loses to another session, or whose folder is gone, expires with a `claim_expired` event.

To turn sync off: remove the hooks from `.claude/settings.local.json` (or `~/.claude/settings.json` after a `--global` install), run `qrtx sync stop`, and delete those files.
