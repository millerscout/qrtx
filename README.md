# qrtx

Spec-driven development for coding agents. Before an agent writes code, `qrtx` has it write a plan you can review: what you asked for, how you'll check it, the cases that can fail, the decisions made, and the tasks. A command-line tool checks that the plan is complete and consistent. Apply then works through the tasks, and archive files the finished change and records its promises next to the code.

```
sdd/changes/<slug>/change.sdd.md      the plan for one change
sdd/changes/<slug>/phases/*.md        task lists, one per phase
<package>/contract.sdd.md             optional: a package's exported API and promised behaviour
```

The tool is qrtx. The files, the `.sdd.yaml` config and the `sdd-*` skills keep the `sdd` name, because they belong to the method (spec-driven development), not to the tool.

## Quick start

```bash
go install github.com/millerscout/qrtx/src/qrtx@latest
qrtx install                 # once per machine: skills, sync hooks and a plan-with-qrtx note for Claude Code
cd your-project
qrtx init                    # skills, a starter sdd/constitution.md, the issues merge driver
```

`qrtx install` makes Claude Code use qrtx in every project on the machine; run it again to repair, `qrtx install --check` to see what is missing, and `qrtx remove` to take it all out again. See [docs/install.md](docs/install.md). To use qrtx with [Orca](https://orca.dev) worktrees and multi-repo task folders, see [docs/orca.md](docs/orca.md).

`qrtx init` is safe to re-run. On a terminal it is a [wizard](docs/config.md#the-wizard): arrow-key choices and a summary to confirm before anything is written. Add `--tracker github --repo owner/name --token-command "gh auth token"` (or `--tracker jira …`) to connect a tracker as well. For a board that follows a change from To Do through In Progress and In Review to Done, use Kaneo: see [Kaneo](docs/providers.md#kaneo) and its [board flow](docs/providers.md#board-flow-to-do--in-progress--in-review--done). To use Kaneo behind Google SSO with no key on anyone's machine, see [docs/kaneo-sso.md](docs/kaneo-sso.md). The default stays the `file` backend, which needs no server.

Then, in Claude Code (or any agent that reads `.claude/skills`):

```
/sdd-propose add a dark-mode toggle to the settings page
/sdd-apply dark-mode-toggle
/sdd-archive dark-mode-toggle
```

You can also use the CLI on its own:

```bash
qrtx change new dark-mode-toggle        # scaffold the manifest
qrtx change propose-context --change dark-mode-toggle
qrtx change verify --change dark-mode-toggle
qrtx change review-packet --change dark-mode-toggle
qrtx change finish-propose --change dark-mode-toggle
```

See [`examples/tic-tac-toe`](examples/tic-tac-toe) for a complete planned change.

## How it works

1. **Propose** (`/sdd-propose`). The agent writes the user request, acceptance checks, requirements (`Q1 … SHALL …`), scenarios (`S1 (Q1) WHEN … THEN …`), decisions with rejected alternatives, risks, deploy and rollback notes, and tasks that cite the scenarios they cover. `qrtx change review-packet` produces a summary for a second reader, and `finish-propose` refuses an uncovered scenario, an unanswered review hint or a leftover template line.
   If the project has a constitution, the plan also says under `## Constitution` how it meets each rule it touches, and `finish-propose` checks that every line names a real rule.
2. **Apply** (`/sdd-apply`). The agent implements accepted phases in order and checks off each task when its test passes. `finish-apply` checks scenario coverage, compares the files git shows as changed with the files the tasks name ([`diff_check`](docs/config.md#diff_check)), checks contract drift and runs the `Validate` commands.
3. **Archive** (`/sdd-archive`). The change moves to `sdd/changes/archive/`, and its requirements and scenarios are appended to the `## Behaviour` section of each touched package's contract. The next proposal for that package sees those promises.

## Commands

| Command | What it does |
|---|---|
| `qrtx change new <slug>` | Create `sdd/changes/<slug>/change.sdd.md` from the template |
| `qrtx change list` / `status --change <slug>` | Active changes; task progress and open phase as JSON |
| `qrtx change propose-context --change <slug> [--json]` | Overlapping changes, related code, package graph, earlier promises |
| `qrtx change verify` / `score --change <slug>` | Check the manifest; score how complete the spec is |
| `qrtx change review-packet --change <slug> [--json] [--out]` | Claims, cited code and mechanical hints for a second reader; `--out` writes them to a file and prints the path |
| `qrtx change critic-packet --change <slug> [--json] [--out]` | Promised behaviour (Acceptance, Requirements, Scenarios) and the diff, without the author's decisions, assumptions or risks, for an independent critic of the finished change |
| `qrtx change finish-propose` / `finish-apply --change <slug>` | The gates at the end of propose and apply |
| `qrtx change run-validate --change <slug>` | Run unchecked `Validate` commands (allowlisted) |
| `qrtx change handoff [--change <slug>] [--role build\|validate] [--delegate] [--json]` | Write `handoff.md` for the session that continues a change, and print the prompt that starts it ([session rotation](docs/sync.md#session-rotation)); with `handoff_in_app: true` in `.sdd.yaml` (default off), inside the Claude desktop app it also prints the steps the agent follows there (only the root of a change starts sessions, a child reports to it); the started session gets `claude-sonnet-5-6` unless `handoff_model` in `.sdd.yaml` names another id (`off` for none) |
| `qrtx change archive <slug> [--run-validate] [--quick-check]` | Archive a complete change |
| `qrtx change lint-active` | Check every active change |
| `qrtx graph` | Write `.sdd-graph.json`: import edges between packages that have contracts |
| `qrtx verify-ast [--package <dir>]` | Compare `contract.sdd.md` exports with the Go code |
| `qrtx sync-from-code [--package <dir>] [--drifted-only]` | Rewrite contract exports from the code |
| `qrtx install` / `remove` | Wire qrtx into Claude Code for the whole machine (skills, sync hooks including a reminder to use the Edit tool after a scripted edit, a plan-with-qrtx note) and take it out again; `install --check`, `--dry-run` and `--heal` described in [docs/install.md](docs/install.md) |
| `qrtx skills list` / `install [--dir <dir>] [--force]` | Show each bundled skill's state (`ok`, `missing`, `stale`, `edited` or `linked`) in the project's `.claude/skills`, or the global folder when the project has none; install them |
| `qrtx constitution show [--json]` / `init [--force]` | List the project's rules; write a starter `sdd/constitution.md` |
| `qrtx constitution propose "<title>" --evidence "<text>"` / `list [--pending] [--json]` / `edit <id> [--title] [--body] [--evidence]` / `accept <id> --answer "<reply>"` / `reject <id> --why "<reason>"` | Queue a proposed rule (kept in `constitution-proposals.json` in the shared state directory); only an accept with the user's answer writes it as the next rule |
| `qrtx init [--set key=value] [--tracker <backend> …]` | Set up a repository or folder: skills, constitution, merge driver, tracker, and the `.sdd.yaml` options |
| `qrtx config [list \| get \| set \| unset \| edit]` | Show and change the `.sdd.yaml` options, `edit` with arrow keys ([how](docs/config.md#qrtx-config-and-qrtx-init)) |
| `qrtx plugin install <name>` / `list` / `update` / `auto on\|off` | Install the first-party tracker and wiki plugins with `go install` at this qrtx's version, list them, refresh outdated ones; see [docs/plugins.md](docs/plugins.md) |
| `qrtx update [<dir>...] [--all] [--check] [--dry-run] [--no-binary] [--no-install] [--no-plugins]` / `auto notify\|on\|off\|status` | The one command after a release: installs the latest qrtx over this binary (needs Go; only for a binary in the `go install` directory), refreshes a complete global Claude Code install, the current project's skills (`--all`: every remembered project) and the plugins, one line per step. `auto` sets one mode for qrtx and plugins: `notify` (default) checks daily and prints a notice, `on` also installs in the background, `off` stops it; see [docs/config.md](docs/config.md#updating-every-project-qrtx-update) and [docs/plugins.md](docs/plugins.md) |
| `qrtx tracker setup github\|jira [flags]` | Configure a tracker and bind its credentials |
| `qrtx tracker add` / `list` / `get` / `close` | The project backlog: `sdd/issues.jsonl` by default, or any tracker plugin. `add --priority N` sets a priority; `list` orders by it and marks blocked issues |
| `qrtx tracker move <ref>... --to <status>` | Set cards to a board status (`planned`, `"In Review"`) or a category (`backlog`, `unstarted`, `started`, `completed`, `canceled`); see [moving a card by hand](docs/providers.md#board-flow-to-do--in-progress--in-review--done) |
| `qrtx tracker link <a> blocks\|relates\|duplicates <b>` / `unlink` / `priority <ref> <0-4>` | Record the order between issues and their priority, on any backend |
| `qrtx tracker start <ref> <slug> [--force] [--take]` | Turn an issue into a change and link them both ways; refuses an issue an open issue blocks or someone else holds, unless `--force` (leaves the assignee) or `--take` (assigns you); assigns you to a free issue when [your id is set](docs/providers.md#who-you-are-assignees) |
| `qrtx tracker assign <ref> [--take]`, `unassign <ref> [--force]` | Set or clear the assignee at once |
| `qrtx tracker parent <ref> <parent-ref>\|--none` | Make an issue a subtask of another (`file` and Kaneo); `add --parent` creates one |
| `qrtx tracker from-deferred --change <slug>` | Put a change's `## Deferred` work in the backlog |
| `qrtx tracker mirror --change <slug>` | With `tracker.mirror: phases`, bring a change's phase subtasks up to date ([how](docs/tracker-protocol.md#phase-subtasks)) |
| `qrtx workspace import-orca [<dir>] [--out <file>] [--force]` | Print the member repositories of an Orca multi-repo task folder (its `.orca-task-folder.json`) as a portable YAML list: name, path, kind and remote, with no absolute path and no credential; read-only ([docs/orca.md](docs/orca.md#list-the-repositories-of-a-task-folder)) |
| `qrtx workspace automations [--recipe <name>] [--apply] [--yes]` | Print the `orca automations create` line for three read-only chores (weekly update check, hourly tracker outbox report, weekday backlog report) in the project's main checkout; `--apply` creates the ones Orca lacks after a yes ([docs/orca.md](docs/orca.md#schedule-chores-with-orca-automations)) |
| `qrtx workspace start <slug> [--request <text>] [--dry-run]` | Run by you: start a Claude agent in [Orca](https://orca.dev) on a change, in the checkout that holds it or in a new workspace on branch `<slug>`; refuses when it sees another writer ([docs/orca.md](docs/orca.md#start-a-change-with-qrtx-workspace-start)) |
| `qrtx sync heartbeat` / `claim` / `inbox` / `status` | Several sessions in one repo: leases, claims, and an inbox of what the others did ([docs/sync.md](docs/sync.md)) |
| `qrtx tracker outbox` / `check` / `init` | Pending tracker writes; plugin conformance check; register the `issues.jsonl` merge driver |

## Backlog and issue trackers

Work that is not a change yet lives in a tracker:

```bash
qrtx tracker init                         # once per clone: registers the issues.jsonl merge driver
qrtx tracker add "Dark-mode toggle"       # added file:sdd-k3f9qa
qrtx tracker start file:sdd-k3f9qa dark-mode
```

- **Default backend:** the built-in `file` backend, `sdd/issues.jsonl`, with one JSON issue per line. It is committed with your code, and branches merge cleanly.
- **This repository:** its own backlog is a local Kaneo (`.sdd.yaml` points at `http://localhost:5173`; the old `sdd/issues.jsonl` stays as `tracker.previous`, so `file:sdd-…` refs still resolve). A clone without that Kaneo and a `credentials.yaml` binding can still plan, verify and archive changes; only `qrtx tracker` commands fail, with an `auth` message that names `qrtx tracker setup`. Rebase onto main before adding backlog items, or they land in the old file.
- **Other backends:** GitHub and Jira have first-party plugins (`qrtx tracker setup github|jira`, see [docs/providers.md](docs/providers.md)). Anything else works through any `qrtx-tracker-<name>` on `PATH` that speaks [the tracker protocol](docs/tracker-protocol.md). Tokens live in your user-level credentials file, bound to a host and an allow-list of repos or projects, never in `.sdd.yaml`; [docs/secrets.md](docs/secrets.md) says where each kind of credential belongs (keychain, `token_command`, a mounted file).
- **Links:** a change links its issues under `issues:`, and archiving it marks them completed. Each issue records the repo, project and change that worked on it.

## Several sessions at once

Run `qrtx skills install --hooks` once per clone. Claude Code sessions then keep a one-hour lease while they work, claim the tasks and issues they pick up, and see in each prompt what the other sessions claimed, checked off or changed in the tracker. A small daemon handles the timers and exits when every session is idle. See [docs/sync.md](docs/sync.md).

## Configuration

An optional `.sdd.yaml` at the repository root:

```yaml
validate_allow:            # extra command prefixes run-validate may execute
  - scripts/check.sh
quick_check: make test     # run by `change archive --quick-check`
evidence_max_bytes: 2097152  # size cap of a screenshot attached with `evidence attach`
verify_packages:           # default packages for verify-ast and sync-from-code
  - internal/store
constitution:              # rule files plans must comply with (default: sdd/constitution.md)
  - docs/RULES.md
```

`QRTX_REPO` overrides the repository root (otherwise the nearest `go.mod`, or the working directory). See [docs/config.md](docs/config.md).

## Languages and builds

Manifests work in any project. Contracts, drift checks and the graph read Go code. With cgo enabled (the default when a C compiler is present), the review packet also finds definitions in TypeScript, JavaScript, Python, Rust and Swift via tree-sitter. `CGO_ENABLED=0 go install …` builds a pure-Go binary that indexes Go only.

## Embedding

`qrtx` is also a Go library. A host can plug in a code index, project context (open issues, known fixes) and LLM classifiers; see [docs/embedding.md](docs/embedding.md). Only the APIs listed in the package doc are stable before v1.

## License

Apache-2.0. See [LICENSE](LICENSE).
