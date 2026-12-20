# qrtx in Orca

[Orca](https://orca.dev) runs coding agents in isolated git worktrees. This page says how this repository sets itself up inside Orca, how to organise several repositories as one Orca project, and where qrtx works and does not work there. It was checked against Orca 1.4.304 and Orca's docs pages "orca.yaml & .worktreeinclude", "Worktrees" and "Multi-repo projects & task folders".

## Put the Orca CLI on `PATH`

The Orca CLI is not on `PATH` after you install the app. Add its folder to your shell profile:

```bash
export PATH="$PATH:/Applications/Orca.app/Contents/Resources/bin"
```

Open a new shell and run `orca status`. In Orca 1.4.304 per-command help such as `orca repo add --help` fails with `Unknown command`; the top-level `orca --help` lists every command with its flags and is the reference.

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
- The archive script runs only when the removal enables hooks: `orca worktree rm --worktree <selector> --run-hooks`. Without `--run-hooks` the plan is lost without a warning.
- Orca asks you to approve a script from `orca.yaml` before it first runs. Expect one prompt per script.
- Orca rejects the whole file on a duplicate key. A test (`TestOrcaYAML`) keeps the file strict.

Setup is promised only for a workspace of a project that holds this repository on its own (a git project). Orca's pages say that the setup and archive scripts of a folder project run in the shared project folder; they do not say that a member repository's own `scripts.setup` runs inside a multi-repo task. That case is unverified here: make one task after the first merge and look for `bin/qrtx` in the member.

## Organise several repositories as one project

The folder that holds your repositories (for example `~/projects/acme`, which is not itself a git repository) can be one Orca multi-repo project:

1. In the Orca app choose **Add project** and select the parent folder. Orca scans it for nested git repositories and makes a multi-repo project anchored to that folder. To pick up a repository cloned later, open **Project Settings → Repositories & folders** and re-scan.
2. Create a workspace in that project and pick the repositories it needs. Orca makes a **task folder** (for example `~/orca/workspaces/<task>/`) with one worktree per selected repository, all on the same branch, and links the parent folder's root files and dot entries (`.claude`, `.sdd`) into it. A `.orca-task-folder.json` in the task folder lists the members.
3. Agents and terminals open at the task root, so one session sees every repository of the task.

Membership changes apply to new tasks only. Before you delete a task, commit or stash in each member: deletion removes the task's worktrees and links.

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

## See also

[Install](install.md) wires qrtx's skills and hooks into Claude Code. [Sync](sync.md) describes the hooks and says where they act.
