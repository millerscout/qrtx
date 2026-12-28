# qrtx in Orca

[Orca](https://orca.dev) runs coding agents in isolated git worktrees. This page says how this repository sets itself up inside Orca, how to organise several repositories as one Orca project, and where qrtx works and does not work there. It was checked against Orca 1.4.304 and Orca's docs pages "orca.yaml & .worktreeinclude", "Worktrees" and "Multi-repo projects & task folders".

## Put the Orca CLI on `PATH`

The Orca CLI is not on `PATH` after you install the app. Add its folder to your shell profile:

```bash
export PATH="$PATH:/Applications/Orca.app/Contents/Resources/bin"
```

Open a new shell and run `orca status`. In Orca 1.4.304 per-command help such as `orca agent launch --help` works for every command qrtx calls, and it is the fuller source: the top-level `orca --help` has no usage line for `agent list`, `chat rename` or `automations`, and it leaves `--surface` off `agent launch` and `worktree create`. (Run each as separate words; a shell that passes `"agent launch"` as one argument gets `Unknown command`.) `go test ./src/core -run TestOrcaCLIContract` reads both and fails, naming the command and the flag, when a flag qrtx passes is in neither; it asks for help only and is skipped when no Orca CLI is found.

## What this repository's `orca.yaml` does

The `orca.yaml` at the repository root has two scripts:

| Script | When | What |
|---|---|---|
| `scripts.setup` | A new worktree of this repository is made | Stops with a message when `go` is not on `PATH`, then runs `go mod download` and `go build -o bin/qrtx ./src/qrtx` |
| `scripts.archive` | A workspace is removed with hooks on | Deletes `bin/`, and prints `qrtx: uncommitted plan file will be lost: <path>` for each uncommitted file under `sdd/changes/` |

Setup builds `bin/qrtx` inside the worktree and installs nothing, so the `qrtx` on your `PATH` (the one your hooks and other sessions use) is never replaced by a feature branch's build. Use `./bin/qrtx` to try the worktree's own CLI. Setup does fill Go's shared module and build caches, as any Go build does.

The archive script warns and always exits 0: Orca runs hooks with `set -e`, and a failing script would block the removal. A plan stays uncommitted until its code is ready (constitution Rule 2), so removing a workspace deletes it; the warning is your last chance to commit or copy it.

### Where Orca reads each script from

- **Setup** is read from the new worktree's `orca.yaml`. A branch cut before `orca.yaml` reached its base has no setup script; build by hand there with `go build -o bin/qrtx ./src/qrtx`.
- **Archive** is read from the **primary checkout**, the folder registered in Orca, and runs with the worktree as its working directory. A primary checkout that is behind main, or on a branch without `orca.yaml`, runs no archive script, and nothing breaks. Update the primary checkout once the work in it is safe.
- The archive script runs only when the removal enables hooks: `orca worktree rm --worktree <selector> --run-hooks`. Without `--run-hooks` the plan is lost without a warning. `qrtx change cleanup` passes it: see [Remove the workspace after the merge](#remove-the-workspace-after-the-merge).
- Do not count on an approval prompt for these scripts. From the CLI, `orca worktree create --setup run` (Orca 1.4.304) ran setup from the base branch without asking.
- Orca rejects the whole file on a duplicate key. A test (`TestOrcaYAML`) keeps the file strict.

Setup is promised only for a workspace of a project that holds this repository on its own (a git project). Orca's pages say that the setup and archive scripts of a folder project run in the shared project folder; they do not say that a member repository's own `scripts.setup` runs inside a multi-repo task. That case is unverified here: make one task after the first merge and look for `bin/qrtx` in the member.

## Add the project when you set it up

`qrtx init` offers to add the repository to Orca. When `orca status` reports `ready` and Orca does not list the main checkout, it asks `Add <main checkout> to Orca? [y/N]` (in the setup wizard, a Yes/No step that the summary then shows). Only a yes writes to Orca: it adds the main checkout, also when you run `init` in a linked worktree, and makes checkouts made outside Orca show in its sidebar. Without a terminal it prints the `orca repo add` command instead.

`init` says nothing about Orca when the project is listed, the CLI is missing, Orca is not ready or does not answer a question within 5 seconds, or the project root is not the top level of a git repository. It never opens Orca, and it does not remember a no. A failed add is a warning, and `init` still succeeds. For a folder of several repositories, see [below](#organise-several-repositories-as-one-project).

## Start a change with `qrtx workspace start`

```bash
qrtx workspace start <slug> [--request <text>] [--dry-run]
```

One command opens Orca, adds the repository to it on first use, and starts a Claude agent on change `<slug>`. **You run it yourself.** qrtx never runs it from a hook, from `qrtx change handoff` or from another command, and it is not among the commands `qrtx install` allows without a prompt.

Run it from a checkout whose project root is the repository root. It picks where the agent starts, in this order:

| What the command finds | What it does |
|---|---|
| A checkout on branch `<slug>` | Starts the agent there. It refuses when that checkout lacks the plan and another one holds it uncommitted |
| One checkout with uncommitted files under `sdd/changes/<slug>/` | Starts the agent there. Two or more: refuses and names them |
| No plan on the default branch, and one checkout that holds it | Starts the agent there. Two or more: refuses and names them |
| Nothing of the above, and no branch `<slug>` | Makes an Orca workspace on branch `<slug>`, cut from the default branch, with `orca.yaml` setup run, and starts the agent in it |
| Nothing of the above, but a local or origin branch `<slug>` | Refuses and prints the `git worktree add` line that gives the branch a checkout |
| The change archived | Refuses |

Starting in an existing checkout does not run setup. When Orca names a new workspace's branch something else, the command says so and prints the `git branch -m` line; the agent is already running there.

The agent always starts as a chat: both Orca calls carry `--surface chat`, so your own Orca setting (chat or terminal) does not decide it, and no terminal tab is opened for the agent. This needs an Orca CLI that has the flag (Orca 1.4.304 does); an older one refuses the start and nothing is launched twice. When Orca cannot open a chat and falls back to a terminal, the start still succeeds and prints `Orca opened it in a terminal, not a chat`. A new workspace also shows a terminal tab for the `orca.yaml` setup script; that tab belongs to the script, not to the agent.

The prompt follows the state of the change: `/sdd-propose <slug>` (with your `--request` text) when there is no plan, continue the plan while it is `planning` or `applying`, validate and archive when it is `complete`. While planning, the agent uses your own model; when building or validating, `handoff_model`.

The command refuses when another live session claims a task or a linked issue of the change, and, in an existing checkout, when Orca lists an agent there as working, blocked or waiting. It cannot see a writer that holds no claim and that Orca does not list; it warns about other live qrtx sessions in the chosen checkout. It never repeats a launch. After a failure, run `orca agent list` before you run it again. Two runs close together can start two agents, because a new agent is not listed until it reports.

`--dry-run` prints the target, the prompt and the Orca commands, and calls nothing.

### Agent permissions

The command passes no permission flag, so the agent gets what Orca's settings give it. Orca's documentation says it may start Claude with `--dangerously-skip-permissions` by default (not verified here). Check **Settings → Agents** before you use the command.

## Organise several repositories as one project

The folder that holds your repositories (for example `~/projects/acme`, which is not itself a git repository) can be one Orca multi-repo project:

1. In the Orca app choose **Add project** and select the parent folder. Orca scans it for nested git repositories and makes a multi-repo project anchored to that folder. To pick up a repository cloned later, open **Project Settings → Repositories & folders** and re-scan.
2. Create a workspace in that project and pick the repositories it needs. Orca makes a **task folder** (for example `~/orca/workspaces/<task>/`) with one worktree per selected repository, all on the same branch, and links the parent folder's root files and dot entries (`.claude`, `.sdd`) into it. A `.orca-task-folder.json` in the task folder lists the members.
3. Agents and terminals open at the task root, so one session sees every repository of the task.

Membership changes apply to new tasks only. Before you delete a task, commit or stash in each member: deletion removes the task's worktrees and links.

## Hand off to a fresh session inside Orca

When a session's context fills up, `qrtx change handoff` writes `handoff.md` and prints the prompt for the next session. Set `handoff_in_app: true` in `.sdd.yaml` and, inside an Orca session, it also prints steps the agent follows: start the next session in the same checkout as a chat, name it `<slug> · build` (Orca answers a chat with `outcome.kind` `structured`, and the name goes to `--session` with that answer's `outcome.sessionId`; a `terminal` outcome is not renamed), and leave the old session open, because Orca cannot close one. The steps are printed text: qrtx starts, renames and links nothing itself. `handoff_effort` adds a reasoning effort next to `handoff_model`. The details and the `--role validate` step that links the worktree to its PR are in [sync.md](sync.md#session-rotation). Without the toggle you still get the printed `orca agent launch` line, now pinned to a chat, and a `No start steps:` line that says why there are no steps (toggle off, `ORCA_AGENT_SESSION_ID` unset, Orca CLI not found) and, for the toggle, the fix `qrtx config set handoff_in_app true`. Orca relays no reports between sessions, so the steps also say that the session is the root for starting sessions: the child rule of the skills does not apply inside Orca.

To also have the validate session started for you, set `handoff_chain: on`. A build handoff then tells the agent to run `qrtx change chain --change <slug>` in the background; the command starts and names the build session, waits until the tasks are done and no other session is at work, and starts and names the validate session. It polls `orca agent list` because `orca agent wait` only follows the turn of an `agent send`. It never closes a session. See [sync.md](sync.md#the-chain-in-orca) for what stops it and how `--resume` goes on.

## Orchestrate sessions

A `qrtx-orchestrator` chat in Orca can look across the changes of a project and start their sessions for you. It is off by default: `qrtx config set orchestrator on` turns it on, and until then every `qrtx orchestrate` command refuses. `qrtx install` writes the agent file (`~/.claude/agents/qrtx-orchestrator.md`) whether or not the key is on.

```bash
qrtx orchestrate start                    # you run it: opens the chat on the main checkout
qrtx orchestrate status [--json]          # changes, holders, Orca agents, level, every launch
qrtx orchestrate level auto --cap 3       # or: level ask, level stop
qrtx orchestrate launch <slug> --role build|validate [--approved] [--forget]
qrtx orchestrate wait [--change <slug>] [--timeout <seconds>]
```

**Start.** `start [--level ask|auto] [--cap N]` starts a Claude chat with `orca agent launch`, with the model and effort of `handoff_model` and `handoff_effort`, and a prompt that says to read the agent file and follow it. `orca agent launch` cannot pass `claude --agent`, so the file's tool list does not bind that chat: what keeps it in bounds is the file's rules and that `launch` checks level, cap and duplicates. Run `start` yourself. It is your consent to the launches of the run, up to the cap in `auto`; nothing runs it from a hook, and `qrtx install` allows none of `start`, `launch` and `level` without a prompt, as with `workspace start`. With no Orca CLI, or Orca not ready, it prints the `claude --agent qrtx-orchestrator` line and starts nothing.

**Level.** `ask` (the default) puts every launch to you first. `auto --cap N` starts up to N launches without asking, counted from that call, so calling it again starts the count over. `stop` refuses every launch. The next `launch` reads the level, so it changes while the orchestrator runs.

**Launch.** It starts the session of one change in the checkout that holds it, names the chat `<slug> · <role>`, and records it. The change must exist in the checkout that holds it: `launch` starts the session there and does not copy an untracked `sdd/` anywhere. It refuses a second launch of the same change and role, a change that another live session claims or that has an agent at work in its checkout, and a change that no checkout holds (run `qrtx workspace start <slug>` for that one). In `ask` level it exits 3 and calls nothing unless `--approved` is given. `--approved` is the caller's word that you said yes: qrtx cannot prove it. When Orca's answer cannot be read, the record stays as `unknown`, because the session may have started; check `orca agent list`, then `--forget` removes the record. A refused launch shows in `status` with its reason: `stopped`, `cap`, `duplicate`, `unknown`, `claimed`, `busy`, `needs-approval`, `no-orca`, or `not-startable` (no launch can be made for the change as it is, for example because no checkout holds it). At the `ask` level `status` shows no cap, which is expected: only `auto` has one.

**Wait.** It prints the next task tick or merged card that the [sync daemon](sync.md#the-daemon) logged, as one JSON line, or `timeout` (600 seconds by default, at most 1800). It reads the event log and never calls Orca. It does not see a session that is blocked or waiting; `status` does, when it asks Orca for the agent list.

The run (level, count, launch records) is `orchestrate-run.json` in the state folder, shared by every worktree, so a new orchestrator chat goes on with it. Nothing closes a session.

**What was checked.** The flags `launch` and `start` pass to `orca agent launch` come from the builder `qrtx change chain` uses, and the tests run them against a fake Orca CLI. Run once by hand on Orca 1.4.304 (2026-12-27), in a throwaway project with a development build: `start` opened the chat, and the prompted chat behaved as the agent. It ran `status` and asked before launching; a yes started `hello · build` and a no started nothing; `auto` with a cap of 1 and then `level stop` were obeyed at once, and a launch was then refused as `stopped`. Not checked there: a `validate` launch, and `wait` over a long run.

## Where qrtx works in a task folder

qrtx treats the nearest folder holding `.sdd.yaml`, `go.mod` or `.git` as the repository root, and a root is a qrtx project when it holds `sdd/changes`, `sdd/constitution.md` or `.sdd.yaml`. A task root has none of those, so it is **not a qrtx project**, and the qrtx hooks (`qrtx sync … --hook`) are silent there: no inbox lines, no session-rotation line, no state. Run these from the task root to see it:

```bash
qrtx change list          # prints nothing on stdout, exits 0
qrtx sync inbox --hook    # prints nothing, exits 0
```

`qrtx change list` can still print a one-line `note:` on stderr about out-of-date skills when the task root links a `.claude` folder; stdout stays empty.

From a member worktree (`cd <task root>/<repository>`) the same commands work as in any checkout. So run `qrtx change`, `/sdd-propose` and `/sdd-apply` from inside a member repository. Making a session that opens at the task root work as a qrtx project is a separate change, `orca-task-root-hooks`.

## List the repositories of a task folder

An Orca task folder keeps a `.orca-task-folder.json` that lists its member repositories with absolute paths, inodes and ids that belong to one machine. To get a list you can keep and share, run, from the task folder or any folder below it:

```bash
qrtx workspace import-orca                     # prints the list
qrtx workspace import-orca --out repos.yaml    # writes it (--force replaces an existing file)
```

```yaml
repos:
  - name: Aurora
    path: Aurora
    kind: git
    remote: https://github.com/example/aurora.git
```

Each entry has the member's name, its path inside the task folder, its kind (`git` or a plain folder) and the `origin` of its source repository, with any user name or token removed from the URL. The list holds no absolute path, id, inode or branch, so it means the same on another machine. A member whose source repository is gone, has no `origin`, or has a local-path `origin` is listed with `remote: ""` and a `warning:` line on stderr. A member's `checkoutPath` that no longer exists is normal (Orca's file can hold stale entries) and does not matter, because the remote is read from the source repository.

The command only reads. It refuses an `--out` inside the task folder or a member repository, so it cannot add a file to a repository's `git status`, and it does not overwrite a file without `--force`. Nothing in qrtx reads the list yet.

## Schedule chores with Orca automations

`qrtx workspace automations` prints the `orca automations create` line for three chores, and changes nothing. Each automation runs a Claude agent in the project's main checkout (the first worktree, also when you run the command from a linked one), with the model and effort of `handoff_model` and `handoff_effort`. Orca refuses `--model` and `--effort` on a project automation, so they go to Claude as `--extra-agent-args="--model <id> --effort <level>"`; with the model `off` or `inherit` the flag is left out.

| Recipe | Runs | What the agent does |
| --- | --- | --- |
| `update` | weekly | `qrtx update --check`, and reports whether a newer qrtx exists |
| `outbox` | hourly | `qrtx tracker outbox`, and reports what is pending |
| `backlog` | weekdays | `qrtx tracker next --count 3`, and reports the next ready issues |

Every prompt says to report only: the agent edits nothing and closes nothing. One effect is not the agent's: like every `qrtx tracker` command except `outbox`, `qrtx tracker next` first retries the writes your sessions already queued, so the `backlog` run can send those, and adds none. Pick one with `--recipe <name>`. Each name is `qrtx <recipe> <project>`.

`--apply` creates the ones Orca does not list yet, after a yes on a terminal or with `--yes`, and says `created` or `exists` for each; a second run creates nothing. It stops without creating anything when Orca cannot be reached or its list cannot be read. Remove one with `orca automations remove`. An automation runs an agent session on a schedule and costs tokens each time, which is why qrtx never creates one by itself and never runs this command from a hook: you run it yourself. Without the Orca CLI the print form still prints the lines, naming it `orca`, with a note on stderr.

## Remove the workspace after the merge

```bash
qrtx change cleanup <slug> [--dry-run]
```

Run it yourself from the main checkout once the pull request has merged. It makes [every check of a cleanup](sync.md#cleanup-after-a-merge) first, and then removes the worktree one of two ways. `--dry-run` says which.

| What Orca says | How the worktree is removed |
|---|---|
| It lists the worktree | `orca worktree rm --run-hooks`: the workspace leaves the sidebar and the archive script runs |
| The CLI is missing, Orca does not answer, does not list the worktree or lists it as the main one | `git worktree remove`, and a `check:` line says why Orca was not used |

- With Orca listing the worktree, an agent that Orca shows `working`, `blocked` or `waiting` there stops the cleanup, and so does an agent list that cannot be read.
- qrtx never passes `--force` or `--allow-failed-archive-hook`. When Orca's removal fails and git still lists the worktree, the branch is kept and git is not asked to remove it: fix what Orca says and run the command again. When Orca finishes the removal after qrtx gave up, that next run removes a folder that holds only qrtx state and names one that holds anything else; the path is kept until then in the branch's git settings (`branch.<name>.qrtxremoving`).
- The branch is still qrtx's to delete, and the line that restores it is printed.
- The archive script runs only through the Orca way. Neither auto-land nor any hook removes a workspace.
- qrtx does not open Orca for a cleanup.

Checked on Orca 1.4.304: `worktree rm --run-hooks` removes a clean workspace, refuses one with an untracked file and leaves the branch. Assumed and not checked: Orca closes the chats and terminals open in the workspace, and the archive script runs.

## See also

[Install](install.md) wires qrtx's skills and hooks into Claude Code. [Sync](sync.md) describes the hooks and says where they act.
