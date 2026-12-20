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

**Only in qrtx projects.** The hook commands (`sync heartbeat|begin|end|inbox --hook`) act only when the session's folder is in a qrtx project: its root (the nearest folder with `.sdd.yaml`, `go.mod` or `.git`) holds `sdd/changes/`, `sdd/constitution.md` or `.sdd.yaml`. Anywhere else (your home folder, a scratch folder, a plain git repository or Go module) they exit 0, print nothing and create no state. `$QRTX_REPO` does not change that: the session's own folder must still be in a project. `qrtx init` or `qrtx change new` makes a repository a project. Commands run without `--hook` work anywhere, as before.

The hooks:

| Event | Command | Why |
|---|---|---|
| `SessionStart` | `qrtx sync begin --hook` | Registers the session, and exports `QRTX_SESSION` (through `$CLAUDE_ENV_FILE`) so the agent's own `qrtx` commands use the same session id |
| `UserPromptSubmit` | `qrtx sync heartbeat --hook --quiet` | Keeps the lease alive while you work |
| `UserPromptSubmit` | `qrtx sync inbox --hook --brief` | Puts what the other sessions did into the prompt's context (10 lines at most; the rest stay unread for the next one). It then lists pending constitution proposals (`qrtx constitution propose`), at most three, once an hour, outside that cap |
| `PostToolUse` (async) | `qrtx sync heartbeat --hook --quiet` | Keeps the lease alive during long agent runs, without delaying any tool |
| `SessionEnd` | `qrtx sync end --hook` | Releases the session's claims at once; lease expiry still covers a crash |

The bundled skills claim and release work for you: `/sdd-apply` claims tasks and linked issues, `/sdd-propose` claims an issue it starts from, and `/sdd-archive` releases the change's claims. Where sync has never run, `claim` prints `sync not enabled; claim skipped` and does nothing.

Other agents, scripts or people call the same commands with `--session <id>` or `QRTX_SESSION=<id>`.

Without either, the session is named after the worktree and the calling process (`<worktree>:<pid>`), so its claims belong to nobody you can name. `heartbeat`, `begin`, `end`, `claim` and `inbox` then warn on stderr (`warning: no session id; …`; never with `--hook`), and `sync status` marks the session `(unattributed)` (`"unattributed": true` with `--json`).

## Session rotation

A long session sends its whole history with every request, so the same change costs more tokens the longer one session works on it. A change already keeps its state on disk (plan, phases, ticked tasks), so a fresh session needs only a short note to continue.

The `sync inbox --hook` command reads the end of the session's transcript (the hook input names it) and takes the context size of the latest request: its input, cache-read and cache-creation tokens. When that reaches `session_rotate_at` (default `100000`, see [config.md](config.md)), it adds one line to the prompt's context:

```
qrtx: this session's context is about 138k tokens (limit 100k). Finish the task in hand, run `qrtx change handoff --change <slug>`, fill the Notes of the handoff.md it writes, give the user the prompt it prints for a fresh session, and stop.
```

The line comes back at each further half of the limit (150k, 200k, …) and again after the context fell below the limit and grew past it. It works in every front-end that runs Claude Code with these hooks (terminal, desktop app, IDE extensions, Orca). It is silent with `session_rotate_at: off`, when the transcript cannot be read, with `--json`, and outside a qrtx project. When no change can be picked, the line asks only for a commit and a fresh session.

`qrtx change handoff [--change <slug>] [--session <id>] [--json]` writes `sdd/changes/<slug>/handoff.md`: the open tasks, the branch, commit and worktree, the uncommitted files, and a `## Notes` section. qrtx regenerates the facts on each run and keeps the Notes text, which the agent writes: what was decided or tried outside the plan, what failed, the next step. Without `--change` it takes the active change named like the branch, else the only active change.

The command prints a prompt for the fresh session, and a ready launch line for each agent CLI it finds: the Orca CLI (`orca` on `PATH`, `orca-ide` on Linux, or the app bundle on macOS) and `claude`. It starts nothing; you open the session. `/sdd-apply` reads `handoff.md` first when it exists, and `qrtx change archive` removes it and says to start the next change in a new session.

The step a session was last advised at is one small file per session in qrtx's state folder (the git common dir's `sdd`, or `.sdd` outside git), removed when the session ends or after seven days.

## Commands

| Command | What it does |
|---|---|
| `qrtx sync heartbeat [--session id] [--hook] [--quiet]` | Extends the session's lease. A repeat within `min(60s, lease/4)` only checks a marker file. It starts the daemon when none runs. It never fails the caller. |
| `qrtx sync begin` / `end [--hook]` | Starts the session (and writes `QRTX_SESSION` to `$CLAUDE_ENV_FILE`), or ends it and releases its claims |
| `qrtx sync claim <key> [--release]` | Claims (or releases) an issue ref or `<slug>/<task id>`. Fails, naming the holder, when another live session holds it. A release leaves the lease as it is. |
| `qrtx sync inbox [--json] [--brief] [--hook]` | Shows the other sessions' events since your last look. Task ticks in your own worktree are left out unless another live session shares it. With `--brief`, 10 at most; the rest stay unread. |
| `qrtx sync watch [--json]` | Streams new events |
| `qrtx sync status [--json]` | Shows the daemon, sessions and their leases, claims, the outbox size, and the last remote poll. The daemon and the outbox size are reported even where sync never ran. |
| `qrtx sync stop` | Stops the daemon (it flushes pending tracker writes first) |

## The daemon

`heartbeat`, `begin` and `claim` start a small background process (`qrtx sync serve`) when none runs. There is one per git repository, and it serves every worktree and monorepo subproject. While any lease is live, it:

- expires leases every `sync.tick` (5s) and releases their claims;
- sends each repository root's pending tracker writes (the outbox), so they don't wait for your next `qrtx tracker` command;
- watches the task checkboxes of `sdd/changes/*` in every worktree (`phases/*.md` when a change has them, else `change.sdd.md`) and reports each one that flips, the ticks of one file in task order. The event names the project inside the worktree where the file changed;
- polls each root's remote tracker every `sync.interval` (2m), and reports issues that changed.

A daemon that was killed is seen as gone at once, and the next heartbeat (outside the debounce window) or claim starts another.

The daemon keeps the state directory it resolved at start, so removing the worktree it was started from does not move its state or end service to the other worktrees. It skips a root that no longer exists as a directory and never creates one, and qrtx creates no `.sdd` folder under a path that is not an existing directory. Daemons started by an older binary keep the old behaviour (they recreate the removed folder): run `qrtx sync stop` once after upgrading, and the next heartbeat starts a new one.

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

| File | Contents |
|---|---|
| `state.json` | Sessions, claims, inbox cursors, the remote and watch snapshots |
| `constitution-proposals.json` | Proposed constitution rules and their decisions (own lock; deleting `state.json` does not touch it) |
| `events.jsonl` | The event log, trimmed to the newest 5000 events (or 7 days) when the daemon starts |
| `daemon.json`, `daemon.lock` | The running daemon |
| `sync.log` | The daemon's log, rotated at 1 MB |
| `hb-*` | Heartbeat markers for the debounce |

Claims that early builds wrote under per-worktree keys are moved to the current format the next time the state is loaded for writing. Claims that turn out to be the same one are merged; one that loses to another session, or whose folder is gone, expires with a `claim_expired` event.

To turn sync off: remove the hooks from `.claude/settings.local.json` (or `~/.claude/settings.json` after a `--global` install), run `qrtx sync stop`, and delete those files.
