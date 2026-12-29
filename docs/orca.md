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

When a session's context fills up, `qrtx change handoff` writes `handoff.md` and prints the prompt for the next session. Set `handoff_in_app: true` in `.sdd.yaml` and, inside an Orca session, it also prints steps the agent follows: start the next session in the same checkout as a chat, name it `<slug> · build` (Orca answers a chat with `outcome.kind` `structured`, and the name goes to `--session` with that answer's `outcome.sessionId`; a `terminal` outcome is not renamed), and, without `--delegate`, close the old session with `qrtx orca close-self --handed-off` as `handoff_close` says (the chain keeps the chat that ran it open): `always` (the default) closes it, `ask` only when the go-ahead named archiving, `never` leaves it open (see [Closing finished chats](#closing-finished-chats)). The steps are printed text: qrtx starts, renames and links nothing itself. `handoff_effort` adds a reasoning effort next to `handoff_model`. The details and the `--role validate` step that links the worktree to its PR are in [sync.md](sync.md#session-rotation). Without the toggle you still get the printed `orca agent launch` line, now pinned to a chat, and a `No start steps:` line that says why there are no steps (toggle off, `ORCA_AGENT_SESSION_ID` unset, Orca CLI not found) and, for the toggle, the fix `qrtx config set handoff_in_app true`. That is a handoff without `--delegate`: the new session takes over as the root, which only you close. See [The chat that stays as the root](#the-chat-that-stays-as-the-root) for `--delegate`.

To also have the validate session started for you, set `handoff_chain: on`. A build handoff then tells the agent to run `qrtx change chain --change <slug>` in the background; the command starts and names the build session, waits until the tasks are done and no other session is at work, and starts and names the validate session. It polls `orca agent list` because `orca agent wait` only follows the turn of an `agent send`. See [sync.md](sync.md#the-chain-in-orca) for what stops it and how `--resume` goes on.

### A busy folder gets a workspace of its own

A build handoff starts in the planning chat's folder. So that two changes do not share a branch and its files, `qrtx change handoff --change <slug> --delegate` first looks for other work there, for the first build of a change only:

- an agent that Orca lists as `working`, `blocked` or `waiting` (this chat and idle chats do not count);
- a live claim of another session, made in this folder, for another change;
- another active change whose `handoff.md` names this folder as its build folder;
- a branch other than the default one and `<slug>` with commits that are not merged (a squash or rebase merge counts as merged).

Uncommitted files alone do not make a folder busy. When `orca agent list` fails, a warning says so and the other three signals decide.

A free folder builds as before. A busy one starts nothing: the steps run `qrtx workspace move <slug>` and then the handoff again from the new folder.

```bash
qrtx workspace move <slug>
```

The move makes an Orca workspace on branch `<slug>` from the default branch, with the `orca.yaml` setup and no agent, and moves `sdd/changes/<slug>/` there, byte for byte. Nothing else is touched, and a line says when `.sdd.yaml` differs between the two folders. It changes nothing when git already tracks a file of the change here, when a build is under way, or when branch `<slug>` exists, here or on origin, and no workspace on it can be reused. A build counts as under way when `handoff.md` names a build folder, when another session claims the change, or on either of two signs: a session, yours included, holds a live claim on one of its tasks (`<slug>/<task>`), or a file its tasks name (with an extension qrtx knows, `nodiff` tasks left out) has uncommitted changes here, or commits here that the default branch does not have. Files inside a submodule or a nested repository are not looked at. The line names them and the way on for other work in such a file (stash only those files, first unstage a staged deletion, resolve a conflict, or merge the commits); then run the move again. Only one move of a change runs at a time, and it looks for these signs again after the workspace is made and before the plan is copied. After a failure the plan is whole in the old folder, the line names any workspace left behind, and running the move again reuses it. When the change cannot move, the steps say why; `change handoff --delegate --here` builds in the folder anyway.

From then on the root runs its checks and later handoffs in the change's folder, and the chain starts its sessions there. `qrtx change cleanup <slug>`, run from the main checkout after the merge, removes the workspace. Ignored build output would stop it: list it under `cleanup_ignore` in `.sdd.yaml` (see [config.md](config.md)).

Planning creates and switches no branch: `/sdd-propose` stays in your folder.

### The chat that stays as the root

A `--delegate` handoff (the one a root uses to start a build or validate session, unless it is a chain build) keeps the starting chat open. Its launch prompt tells the new session that it is a child, names the root's `orca_session_id:` (from `ORCA_AGENT_SESSION_ID`) and holds the `orca agent send` line for its report. The child does its work, runs the handoff, releases its claims and sends one report: `PHASE DONE`, `CONTEXT FULL`, `BUILT` or the PR link on the first line and its own session ID on the next. It stays open. The root checks the report (`qrtx change status`, `git status --short`, the `verify:` commands), sends what failed back to the same chat, or, once that chat is no longer working, releases it with `CLOSE: <slug>` and starts the next session. The child closes only on that message. A report is not a go-ahead from you.

The root is the chat you started, or the one that replaced it. Only you close it: it stays open after the merge and after a chain ends, under every `handoff_close` value. When the PR link arrives, it links the worktree to the PR and checks CI. When you are done with that chat, run `qrtx change cleanup <slug>` from the main checkout: it refuses while a chat was active in the worktree in the last 15 minutes, and removing the worktree may close the chat.

A send to a root that was closed reopens it (seen with a chat closed by `close-self`; a chat closed by hand or before an Orca restart is untested). When the send fails, the child keeps its chat open with the report and says it was not delivered. A terminal agent takes no `agent send`, so as a root it receives nothing and as a child it cannot be sent a failed check.

### Closing finished chats

Where Orca has the worker commands, the chain starts both sessions as supervised workers (`orca orchestration worker-start --keep-open`) and releases each one once its work is verified: the build worker when every task is ticked, the validate worker when it has reported and the change is merged into origin's default branch (the same holds for a build worker that archived the change itself). Until then its chat stays open; when the chain ends there, a line names the command that closes it, the `--wait` form below. A released chat leaves the sidebar and `orca agent read` still reads it; qrtx deletes nothing. `--keep` leaves them open, and the prompts of the sessions it starts then ask for no close. With an older Orca the sessions are started as before and one line says the chat stays open, because the chain does not release it.

`qrtx change advance --change <slug>` runs the phases of a change as workers, each in a new worktree `<slug>-p<n>` cut from the current branch, so commit the plan first. Each phase waits for the one before. A phase counts as done only when qrtx sees it ticked and its branch merged, never on Orca's task status; `--release <n>` then closes that worker, and the next `advance` starts what became ready. `advance --watch` exits non-zero, naming the phase, when a worker is idle and silent for 3 minutes, needs a person or is gone.

A chat that is not a worker closes itself with `qrtx orca close-self`: a replaced chat, a child the root released, or a session the chain started (a chain worker's prompt says the same). The root does not run it unless you ask. Run in the background as the last step, it closes the chat after 15 seconds so that the final message is sent first. It uses an internal call of Orca (`agentSession.close`): when that is missing or refused, it says so and the chat stays open. The caller states which case it is:

- `--change <slug>`, for a chat that finished a change: it stays open until origin's default branch holds the change's archive (same folder and manifest), so a change that is not archived, has no PR or has an unmerged PR keeps its chat. One line says what is pending, or why the merge could not be checked. Nothing merges or waits for the merge: run the command again after it, then `qrtx change cleanup <slug>` from the main checkout.
- `--change <slug> --wait`, for a chat that nobody returns to (the next section): the same, except that it waits for the merge when that is all that is missing.
- `--handed-off`, for a chat whose change goes on in another session: it closes without looking at any change.

With neither flag it closes nothing.

#### Waiting for the merge

The chats that wait are the ones the chain starts, and a chat that replaces the chain's validation chat because its context was full, and that chat's replacement. The root, `--delegate` children, phase workers, every chat of a handoff without `--from-chain` and the sessions started under `--keep` do not. A `--resume --keep` does not reach a chat that was already told to close.

A validation chat of the chain that hands off runs `qrtx change handoff --change <slug> --role validate --from-chain`, as its prompt tells it. The new chat's prompt then holds the same close sentence and the same instruction (by `handoff_close`, with `handoff_in_app` off too), it is not told that it is the root, and the old chat closes right after the launch: nobody would wake it to link the PR, and the chain links none. `--from-chain` is refused without `--role validate` or with `--delegate`.

`qrtx orca close-self --change <slug> --wait` closes at once when the change is already merged. When the archive is not committed or not pushed, it names that step and leaves nothing behind. When the archive is pushed and not merged (or the fetch fails), it leaves a process of its own behind and returns; open the PR if there is none. The process:

- runs from the main checkout against origin's default branch, so switching branch, deleting the branch or removing the worktree does not stop it;
- looks every 3 minutes, and closes the chat only when the merge is in and Orca shows the chat as `done`, never in the middle of a turn or while it waits for you;
- tries again after a failed fetch or Orca call, and ends when the chat is gone from `orca agent list`, or after 14 days;
- is one for each chat: running the command again says that it already waits, and replaces a wait that died (a reboot ends it) or one for another archive.

It writes to `close-wait.log` in qrtx's state folder (`<git common dir>/sdd/`). Closing a chat can end the process too, so it logs `closing chat` and removes its record and lock before it asks Orca; a `closed chat` line may not follow. A refused close puts both back. Where Orca cannot close the chat (no session id, no unix socket, not a chat), the command says so and starts no process.

The Orca steps of `qrtx change handoff` end with that command by the `handoff_close` setting in `.sdd.yaml` (`qrtx config set handoff_close always|ask|never`). `always`, the default, closes the chat once the new session has started and no step is left that needs it; the go-ahead need not name archiving. A skipped rename counts as success; a failed or refused launch stops the later steps, the close included. These steps run `close-self --handed-off`; the validate handoff does so only after the PR is linked, except with `--from-chain`. `ask` keeps the earlier rule: close only when the go-ahead named archiving. `never` leaves the chat open. No step closes the root: the chain keeps the chat that ran it open, and the prompt of the session a handoff without `--delegate` starts says that it is the root that only you close. A chat closes itself after finishing only when its own launch prompt says so: the prompts of the sessions the chain starts, as workers or not, tell them to run `close-self --change <slug> --wait` once they have archived the change and nothing is left (under `ask` only when the go-ahead named archiving, and under `never` not at all). For a `--delegate` handoff the same setting decides when the root sends `CLOSE: <slug>` to a child. The Claude desktop steps are unchanged: they archive with the session tool only when the go-ahead named archiving.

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

## Tried and dropped: an orchestrator agent

qrtx does not have an agent that schedules sessions in Orca. One was built as the change `orca-orchestrator` (a `qrtx-orchestrator` chat started by `qrtx orchestrate start`, with `launch`, `wait`, `status` and `level` commands) and tried in a sandbox project on Orca 1.4.304 in December 2026. It was dropped because it did not work well in use, and PR #284 was closed unmerged. The plan and code stay on the branch `orca-orchestrator` of the repository, with a `DROPPED.md` that gives the reasons.

What the trial showed, so that a later try can avoid it:

- A launch approval was a claim by the agent (`--approved`), which qrtx cannot check; any plain request from the user was passed on as a yes.
- A chat that waits on `qrtx orchestrate wait` shows as `working` in Orca, so a second orchestrator in the same checkout made every launch refuse as `busy`, and `status` did not say which agent was working.
- `orca agent launch` cannot start Claude as a named agent (`claude --agent`), and Orca cannot close a session.
- The cost of an agent that stays open was never measured.

Sessions are still started by you: `qrtx workspace start`, `qrtx change handoff` with `handoff_chain`, and `qrtx change cleanup` stay user-run. The related ideas `orca-parallel-fanout` and `orca-orchestration-backend` were not dropped.

## See also

[Install](install.md) wires qrtx's skills and hooks into Claude Code. [Sync](sync.md) describes the hooks and says where they act.
