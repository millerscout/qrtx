```change
name: orca-project-setup
status: complete
packages: []
issues: ["kaneo:dsc2isp6d26jhy7nhuadow04"]
```

## Why

Orca runs coding agents in isolated git worktrees, and the user wants to organise their repositories as Orca projects and keep sessions short. Two things stand in the way. A new Orca worktree of this repository has no qrtx build and nobody has said what must not happen to the global `qrtx` binary, and removing a workspace silently throws away a plan that Rule 2 keeps uncommitted. And nothing explains how qrtx behaves inside an Orca multi-repo task folder, where the session opens at a folder that is not a qrtx project, so qrtx hooks stay silent there. This change gives the repository an `orca.yaml`, a page that explains the Orca set-up and its limits, and a read-only step that turns an Orca task folder's member list into a portable list of repositories.

## User request

{: id="user-request"}
Make qrtx work better with Orca (https://orca.dev). The user wants Orca projects to organise their repositories and sessions kept short to spend fewer tokens. Plan three things: (1) an `orca.yaml` at the repository root, with `scripts.setup` for a new worktree and `scripts.archive` for cleanup before a workspace is removed, and a decision on whether setup should build qrtx at all, since installing a worktree's build over the global `qrtx` is a risk; (2) a page under `docs/` on running qrtx inside Orca: adding the folder that holds several repositories as an Orca multi-repo project so each task gets a task folder with one worktree per repository and sessions start inside a workspace, and putting the Orca CLI on `PATH`; (3) the one-time `import-orca` step that the archived change `2026-12-10-workspace-constitution-hub` left out of scope: `.orca-task-folder.json` in an Orca task folder lists member repositories with absolute paths, per machine.

Tracker: `kaneo:dsc2isp6d26jhy7nhuadow04`

## Acceptance

- A new Orca workspace of this repository, made in an Orca project that holds this repository on its own (a git project), ends setup with a qrtx binary at `bin/qrtx` inside the workspace, `bin/` is ignored by git, and no binary outside the workspace is written and the `qrtx` on the user's `PATH` is not replaced; when `go` is missing, setup stops and says so. (Setup does fill the shared Go module and build caches.) Whether a member repository of a multi-repo task folder runs this setup is not promised: Orca's pages do not say.
- Once the primary checkout of this repository in Orca holds `orca.yaml`, removing a workspace with `orca worktree rm --run-hooks` is never blocked by the archive script; the script deletes only `bin/`, and it prints a warning that names each uncommitted file under `sdd/changes/` that the removal would lose.
- `docs/orca.md` says how to put the Orca CLI on `PATH`, how to add the parent folder of several repositories as a multi-repo project, what a task folder holds, where the `orca.yaml` scripts are read from, what needs the `--run-hooks` flag, which kind of Orca project runs this repository's `scripts.setup`, and that qrtx hooks stay silent at a task root, with the two commands that show it.
- `qrtx workspace import-orca` prints, from the `.orca-task-folder.json` of the folder it runs in (or an ancestor), the member repositories as `name`, `path`, `kind` and `remote` with no absolute path, id or inode, and it changes nothing in the Orca folder or the member repositories (it writes a file only when `--out` names one outside them).

## Requirements

- Q1 Setup SHALL build qrtx only into the new worktree, at `bin/qrtx`, and SHALL NOT write a binary outside it or replace any file on `PATH` (the Go module and build caches that `go` fills are shared and do not count).
- Q2 `orca.yaml` SHALL be accepted whole by Orca: no duplicate key, no unknown key, both scripts valid Bash.
- Q3 Setup SHALL stop with a message that names the cause when `go` is not on `PATH`.
- Q4 The archive script SHALL never fail a workspace removal, and SHALL print a warning for each uncommitted file under `sdd/changes/`.
- Q5 The archive script SHALL remove only `bin/` and leave every other file as it found it.
- Q6 `docs/orca.md` SHALL state the Orca set-up, the origin of each script and the task-root limit, and the README SHALL link it.
- Q7 `qrtx workspace import-orca` SHALL print a portable list of the task folder's member repositories in file order, with no machine-specific field.
- Q8 `qrtx workspace import-orca` SHALL NOT print a credential that sits in a repository's remote URL.
- Q9 `qrtx workspace import-orca` SHALL, on a missing or unreadable member file, print no manifest on stdout and an error naming the folder or file on stderr, and SHALL list a member whose source repository is gone, has no remote, or has a remote that is a local path with an empty remote and a warning.
- Q10 `qrtx workspace import-orca` SHALL give the same bytes for the same input, ignore fields it does not know, and SHALL NOT overwrite an existing `--out` file without `--force` or leave a half-written one.
- Q11 `qrtx workspace import-orca` SHALL only read: it writes nothing under the Orca folder or a member repository (it refuses an `--out` inside them), and an unknown flag SHALL print the usage and fail.

## Scenarios

- S1 (Q1) WHEN `orca.yaml` is read THEN `scripts.setup` runs `go mod download` and then `go build -o bin/qrtx ./src/qrtx`, contains none of `go install`, `GOBIN`, `/go/bin` or `/usr/local`, `git check-ignore bin/qrtx` exits 0 and `git ls-files bin` prints nothing.
- S2 (Q1) WHEN the setup script runs in a temporary worktree with `ORCA_WORKTREE_PATH` set, a stand-in `go` first on `PATH` and a temporary `HOME` THEN the stand-in is called with `mod download` and then `build -o bin/qrtx ./src/qrtx`, from the worktree, and `HOME` holds no new file (the stand-in `go` writes nothing, so the test shows that the script itself writes nothing; the real `go` fills the shared Go caches).
- S3 (Q2) WHEN `orca.yaml` is decoded with duplicate keys and unknown keys rejected THEN it decodes, its only keys are `scripts.setup` and `scripts.archive`, it is under 256 KiB, and `bash -n` accepts both scripts.
- S4 (Q3) WHEN the setup script runs with no `go` on `PATH` THEN it exits non-zero, prints a line that names `go`, and creates no `bin/`.
- S5 (Q4) WHEN the archive script runs in a worktree with a modified tracked file and an untracked file under `sdd/changes/` THEN it exits 0 and prints one `qrtx:` warning line per such file naming its path.
- S6 (Q4) WHEN the archive script runs in a worktree with no change under `sdd/changes/`, or in a folder that is not a git repository THEN it exits 0 and prints nothing.
- S7 (Q5) WHEN the worktree holds `bin/qrtx`, an ignored `.env` and an untracked `notes.txt` THEN after the archive script only `bin/` is gone.
- S8 (Q6) WHEN `docs/orca.md` is read THEN it names `--run-hooks`, the primary checkout as the source of the archive script, `bin/qrtx`, the `PATH` line for `/Applications/Orca.app/Contents/Resources/bin`, and that hooks are silent at a task root together with the two commands that show it (`qrtx change list` and `qrtx sync inbox --hook`, run from the task root), and `README.md` links it.
- S9 (Q7) WHEN a task folder file lists two git members and one plain-folder member THEN the output holds three entries in that order, each with `name`, `path` (the member's relative path), `kind` and `remote`, and no key named `sourcePath`, `checkoutPath`, `gitdirPath`, `gitMarkerInode`, `memberId` or `id`, and no string that starts with `/`.
- S10 (Q8) WHEN a member's `origin` is `https://someone:fake-token@example.com/acme/app.git` THEN the output holds `https://example.com/acme/app.git` and no `fake-token`.
- S11 (Q9) WHEN the folder and its ancestors hold no `.orca-task-folder.json`, or the file is not JSON, or has no `members` list THEN the command exits non-zero, prints an error on stderr that names the folder or file, and prints no manifest on stdout.
- S12 (Q9) WHEN a member's source path no longer exists, or has no `origin`, or its `origin` is a local path (starts with `/` or `file:`), or `git` is not on `PATH`, THEN that member is listed with `remote: ""`, a `warning:` line on stderr names it, and the exit status is 0; a member whose `checkoutPath` is gone but whose source repository exists keeps its remote.
- S13 (Q10) WHEN the file holds unknown top-level and member fields, and the command runs twice, once from a member's subfolder THEN both runs exit 0 and print the same bytes.
- S14 (Q10) WHEN `--out <file>` names an existing file THEN the command exits non-zero and the file is unchanged; with `--force` it replaces the file; and a failure partway leaves no partial file.
- S15 (Q11) WHEN the command runs without `--out` THEN the Orca folder and every member repository hold the same files as before (names, sizes and modification times); WHEN `--out` names a file inside the task folder or inside a member's source or checkout path THEN it exits non-zero, writes nothing and prints a line that names the folder.
- S16 (Q11) WHEN the command gets an unknown flag, or `workspace` gets an unknown subcommand THEN it prints the usage to stderr and exits non-zero.

## Decisions

- D1 Setup builds `bin/qrtx` in the worktree with `go build`, after `go mod download`, and installs nothing. Rejected: `go install ./src/qrtx` because it writes to `$GOBIN` (`~/go/bin/qrtx` on this machine) and would replace the `qrtx` that the user's hooks and every other session run with a build of a feature branch. Rejected: no build at all because the first `go` command in a new workspace would then pay a cold build, and a test of the CLI itself needs a binary of the worktree (a warm build takes about 4 seconds on this machine; a cold one is slower and runs once per workspace).
- D2 Setup leaves `setupAgentStartupPolicy` unset, so the agent starts at once. Rejected: `wait-for-setup` because the agent plans with the `qrtx` on `PATH` and needs `bin/qrtx` only to test the worktree's own CLI, and a cold build would hold every session back.
- D3 `bin/` is added to `.gitignore` as `/bin/`. Rejected: building into `.claude/` because it is ignored but holds Claude Code state, not build output, and a plain `bin/` is where users of `go build` look.
- D4 The archive script warns and exits 0; it never exits non-zero. Rejected: failing the hook when `sdd/changes/` holds uncommitted files, because Orca runs hooks with `set -e` and a non-zero exit blocks removal unless the caller adds `--allow-failed-archive-hook`, and an expected case (a plan that never reached code) would then need that flag every time. The warning is the user's only prompt, so each line names the path to rescue.
- D5 The archive script deletes only `bin/` (`rm -rf bin`). Rejected: `git clean -fdx` because it would delete files the user left in the worktree on purpose, and Orca's own removal already deletes the folder; the script exists to warn, and to take away the one thing setup made.
- D6 `qrtx workspace import-orca` lives in this repository and only reads. Rejected: leaving it to the managing tool that the archived change `2026-12-10-workspace-constitution-hub` defers, because the user asked for it here; that change's Non-goals ("No manifest, `workspace` command, hub sync, Orca import or hub write in this repository") are narrowed by this one to the read-only `import-orca` and nothing else (no manifest file, no `workspace list|add|sync|status`). Rejected: a name outside `workspace` (`qrtx orca import`) because the archived change already names `workspace import-orca`.
- D7 The output is YAML: a `repos:` list of `name` (the Orca display name), `path` (the relative path in the task folder), `kind` (`git` or `folder`) and `remote` (the source repository's `origin`, from `git -C <sourcePath> remote get-url origin`, with user information removed). Rejected: copying `sourcePath` and `checkoutPath` because they are per machine, which the archived change rules out ("never by absolute path"). Rejected: a `branch` field because a task folder's branch belongs to one task, not to the repository.
- D8 `import-orca` finds `.orca-task-folder.json` in the given folder or the nearest ancestor, and reads the remote from `sourcePath`, not from `checkoutPath`. Rejected: reading `checkoutPath` because the observed file lists a member (`sdd`) whose `checkoutPath` is gone from disk while its `sourcePath` exists.
- D9 `docs/orca.md` leads with the desktop Add project flow, and quotes only commands that appeared in `orca --help` of Orca 1.4.304. Rejected: documenting `orca repo add --path <p> --kind folder` as the way to make a multi-repo project, because the help shows the flag but not that it scans for member repositories.
- D11 `import-orca` refuses an `--out` path inside the task folder or inside any member's source or checkout path, and keeps a remote that is a local path (starts with `/` or `file:`) out of the output with a warning. Rejected: allowing `--out` anywhere because a file written into a member repository would show up in its `git status`, and a local-path remote is a machine-specific absolute path, which D7 rules out.
- D10 qrtx hooks at an Orca task root are not changed here. The docs state the limit and name the follow-up in Deferred. Rejected: teaching `IsProject` to treat a folder with `.orca-task-folder.json` as a project because that changes which folders get hooks, state files and plans for every user, and it needs its own scenarios.

## Risks

- A feature branch cut before `orca.yaml` reaches the base has no setup script, because Orca reads setup from the new worktree → the docs page says so, and a workspace made earlier is fixed with `go build -o bin/qrtx ./src/qrtx`.
- The archive script is read from the primary checkout (`/Users/aurora/projects/mimile/sdd` for this user), which is many releases behind main and holds another change's uncommitted work → until that checkout carries `orca.yaml`, removal runs no archive script and nothing breaks; the docs say to update the primary checkout when its own work is safe, and the plan does not touch it.
- Orca asks for approval before it runs a script from `orca.yaml` → the docs say to expect that one prompt per script.
- A cold `go build` is slow, and a build failure leaves a half-made workspace → setup stops on the first failing line with Orca's own terminal output; the agent is not held back (D2).
- The archive hook only runs with `--run-hooks`, so a removal from the Orca CLI without it loses the plan silently → the docs show `orca worktree rm --worktree <selector> --run-hooks` and name the flag.
- A task root is not a qrtx project, so a session opened there gets no qrtx hook output (no inbox lines, no rotation line) → the docs name the limit and the two checks that show it (S8), and `orca-task-root-hooks` in Deferred owns the fix.
- `import-orca` asks `git` for a remote, and a remote URL can hold a token → user information is removed (S10), and a failing `git` only empties the remote (S12).
- The `.orca-task-folder.json` shape belongs to Orca and may change → unknown fields are ignored, and the command fails, naming the file, when `members` is missing (S11, S13).

PRs: one for the change

Deploy: merge to main first. Orca reads `scripts.setup` from the revision of each new worktree, so only worktrees cut from a base that holds `orca.yaml` get it. It reads `scripts.archive` from the primary checkout; update the primary checkout (`git pull` in `/Users/aurora/projects/mimile/sdd`) only once the uncommitted work there is safe. `qrtx workspace import-orca` ships with the next qrtx release; nothing else depends on it.

Rollback: revert the commit. Workspaces already made keep an ignored `bin/qrtx` that nothing reads; delete it by hand if wanted. `import-orca` writes nothing unless `--out` is given, so a manifest written by it is a plain file the user can delete.

## Observed

- `qrtx` on this machine is `/Users/aurora/go/bin/qrtx`, version v0.11.54 (`which qrtx`, `qrtx --version`); a worktree that ran `go install ./src/qrtx` would replace it.
- `go build -o <scratch>/qrtx-timing ./src/qrtx` in this worktree took 3.5 s wall time with a warm cache (`time` output).
- Orca 1.4.304, `/Applications/Orca.app/Contents/Resources/bin/orca --help` lists `repo add --path <path> [--kind git|folder]`, `repo list`, `project list`, `worktree create`, `worktree rm --worktree <selector> [--run-hooks] [--allow-failed-archive-hook]`, `worktree list` and `agent launch --agent <id> [--worktree <selector>]`. `orca repo --help` and `orca worktree --help` print the subcommand lists. `orca repo add --help`, `orca repo list --help` and `orca worktree create --help` fail with `Unknown command: repo add` and print the top-level help; the usage lines above come from that top-level help.
- https://orca.dev/docs/model/orca-yaml (read): `scripts.setup` runs in the new worktree and is read from the new worktree's `orca.yaml`; `scripts.archive` is read from the primary checkout's `orca.yaml`, runs with the worktree as working directory, runs only when the caller enables hooks (`--run-hooks` on the CLI) and runs with `set -e`; an invalid or duplicate-key file is rejected whole; a valid file does not bypass command approval; the setup runner gets `ORCA_ROOT_PATH`, `ORCA_WORKTREE_PATH` and `ORCA_WORKSPACE_NAME`.
- https://orca.dev/docs/model/worktrees (read): "Folder project workspace setup and archive scripts run in the shared project folder: setup runs when creating a workspace, and archive runs before removal"; folder projects are excluded from automatic cleanup; deleting a worktree removes its directory and branch. Nothing there says that a member repository's own `orca.yaml` runs inside a task folder.
- https://orca.dev/docs/model/multi-repo-projects (read): a non-git parent folder added as a project is scanned for nested repositories; each new workspace makes a task folder with one worktree per selected repository on the same branch, links regular files of the parent, and opens agents at the task root; membership changes apply to new tasks only.
- `/Users/aurora/orca/workspaces/qrtx/.orca-task-folder.json` has keys `id, projectId, taskRootPath, branchName, members, extraRoots, linkedRootEntries, createdAt, updatedAt`; each member has `memberId, displayName, kind, sourcePath, checkoutPath, relativePath, branch, gitdirPath, gitMarkerInode, gitMarkerIdentityOrigin, branchCreatedByOrca`. Five members: Aurora, lara-berry, sdd, qrtx-board, qrtx-product, all `git`. The checkout of `sdd` (`/Users/aurora/orca/workspaces/qrtx/sdd`) does not exist, while its `sourcePath` exists (python check of the file and `os.path.exists`).
- `/Users/aurora/orca/workspaces/qrtx` holds symlinks `.sdd`, `.claude` and `.DS_Store` to the parent folder `/Users/aurora/projects/mimile`, and no `.sdd.yaml`, `go.mod` or `.git` (`ls -la`).
- From `/Users/aurora/orca/workspaces/qrtx`, `qrtx change list` prints nothing and exits 0, and `qrtx sync inbox --hook` prints nothing and exits 0; from `/Users/aurora/orca/workspaces/qrtx/sync-updates` `qrtx change list` prints `docs-page-ux`. `rootMarkers` in `src/core/verify.go:111` is `.sdd.yaml`, `go.mod`, `.git`, `IsProject` (`src/core/verify.go:153`) needs `sdd/changes`, `sdd/constitution.md` or `.sdd.yaml` in that root, and `docs/sync.md` says hooks act only in a qrtx project.
- `.gitignore` ignores `/sdd` (re-included as `/sdd/`), `*.test`, `*.out`, `.sdd-graph.json`, `/docs/wiki/`, `/docs/generated/`, `.DS_Store` and `.claude/`; it has no `bin/` entry. `src/qrtx/main.go` is the main package (`go build ./src/qrtx`).
- `gopkg.in/yaml.v3 v3.0.1` is in `go.mod`; its decoder refuses a duplicate mapping key and, with `KnownFields(true)`, an unknown key.
- Rule 2 in `sdd/constitution.md` keeps a plan uncommitted until its code is ready, so a removed worktree takes the plan with it.
- The archived change `sdd/changes/archive/2026-12-10-workspace-constitution-hub/change.sdd.md` lists "No manifest, `workspace` command, hub sync, Orca import or hub write in this repository" under Non-goals, and `workspace-manifest` (`workspace list|add|sync|status|import-orca`) under Deferred; its Assumptions say repositories are identified by remote URL plus mount name, never by an absolute path. No `workspace` command exists in `src/core/cli/cli.go`.
- Commands are dispatched in `dispatch` in `src/core/cli/cli.go` through a `subUsage` map and one `if args[0] == "<name>"` line each; `src/core/cli/evidence.go` is a small example (`evidenceUsage`, `runEvidence`).
- `changelog.d/README.md` requires one fragment per change, named `changelog.d/<slug>.md`; `scripts/changelog-collect.sh --check` checks it.

## Assumptions

- `go mod download` and `go build` fill the shared Go module cache and build cache (`~/go/pkg/mod`, the user cache dir); those are shared by every Go project on the machine, which is why the plan counts only binaries and `PATH` files (Q1).
- The workspace that matters for A1 is one made in an Orca project that holds this repository on its own; Orca's pages do not say that a member repository of a folder-rooted task runs its own `scripts.setup`, and say that scripts of a folder project run in the shared project folder, so the docs call that case unverified.

- The user's multi-repo project is the parent folder `/Users/aurora/projects/mimile`, and the only qrtx repository in it that Orca makes workspaces of is the one this plan changes.
- The setup script runs with the new worktree as working directory (the Orca page says "Runs in the new worktree"); the script uses relative paths, and `ORCA_WORKTREE_PATH` is not needed.
- Orca runs both scripts with Bash; the scripts use no Bash feature beyond POSIX `sh` plus `set -e` semantics.
- The session-rotation change (a separate pull request) is not a dependency; this page does not mention `qrtx change handoff`.
- Tests run on Linux and macOS, where `bash` exists; a test skips when `bash` or `git` is missing.
- The remote of a member is the `origin` of its source repository; a member with another remote name gets an empty remote and the warning of S12.

## Non-goals

- No change to Orca, no `orca` command run by qrtx, and no creation of Orca projects, repositories or workspaces.
- No `.worktreeinclude`, `defaultTabs`, `issueCommand`, `worktree.sharedDirectories` or `environmentRecipes` in `orca.yaml`.
- No manifest file format, no `qrtx workspace list|add|sync|status` and no consumer of the `import-orca` output (the archived change's deferred `workspace-manifest`).
- No change to which folders count as qrtx projects (D10).
- No update of the primary checkout `/Users/aurora/projects/mimile/sdd`.

## Deferred

- `orca-task-root-hooks`: make qrtx hooks, `qrtx change` and plans work for a session that opens at an Orca task root (a gitless folder with `.orca-task-folder.json`), which today is not a qrtx project; it needs its own decision on where the plan lives and which member repository a claim belongs to.
- `workspace-manifest` (the archived change's deferred slug): the manifest that would consume the `import-orca` list.

## Tasks

### Phase orca-yaml
{: id="phase-01" status="accepted" file="phases/01-orca-yaml.md"}

### Phase orca-docs
{: id="phase-02" status="accepted" file="phases/02-orca-docs.md"}

### Phase import-orca
{: id="phase-03" status="accepted" file="phases/03-import-orca.md"}

## Validate

- [ ] V1.1 `go test ./src/core -run 'TestOrcaYAML|TestOrcaSetupScript|TestOrcaArchiveScript' -count=1` covers S1,S2,S3,S4,S5,S6,S7
- [ ] V1.2 `go test ./src/core -run 'TestOrcaDocs' -count=1` covers S8
- [ ] V1.3 `scripts/changelog-collect.sh --check` covers S8
- [ ] V1.4 `go test ./src/core -run 'TestOrcaImport' -count=1` covers S9,S10,S11,S12,S13,S14,S15
- [ ] V1.5 `go test ./src/core/cli -run 'TestWorkspaceImportOrca' -count=1` covers S9,S15,S16
- [ ] V1.6 manual: before the PR is opened, in the Orca desktop app with this repository added as its own project, make a workspace from the branch of this change; the file bin/qrtx exists in it and the qrtx version on PATH is unchanged covers S1,S2
- [ ] V1.7 manual: a step for the user once the primary checkout holds orca.yaml (Deploy); remove a throwaway workspace with orca worktree rm --worktree selector --run-hooks after adding an uncommitted file under sdd/changes; the removal finishes and the terminal shows the qrtx warning covers S5

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan passes `finish-propose` before any file other than the plan changes.
- C2 Rule 2: plan, code and archive in one PR → task 3.5 archives the change on the branch, and the plan stays uncommitted until then.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.5 name tests by `-run` in one package; V1.6 is manual.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its verify command as its own call.
- C5 Rule 5: Long test runs go in the background → the verify commands run named tests in one package; the stand-in `go` of S2 keeps them from compiling qrtx.
- C6 Rule 6: Leave no empty or useless folders → the worktree `qrtx-orca-project-setup` is removed after the merge, and the archive script removes the one folder (`bin/`) that setup makes.
- C7 Rule 7: One go-ahead per change between plan and PR → the user is asked once for the plan, the push and the PR; Decision D6 changes an archived Non-goal, so scope is confirmed in that same go-ahead.
- C8 Rule 8: Credentials are saved by reference, never by value → S10 and task 3.2 strip user information from a remote URL, so no token reaches output or `--out`; the test uses a `fake-` value.
- C9 Rule 9: Sync the base before the PR → task 3.5 runs `qrtx change sync-base` when `pr_sync` is set; this repository sets `pr_mode: change` only.

## Review

- R1 uncited-writer sdd/changes, D4 D5 S5 S6: the readers and writers of `sdd/changes` that the packet lists (`src/core/change.go`, `diffcheck.go`, the tracker and docs code) all run inside a live session, while the archive script runs when Orca removes the workspace, after the session; the script only reads `git status` for that path and never writes it → not a conflict because the archive script is read-only on `sdd/changes` and deletes only `bin/`.
- R2 Q10 S14: Q10 said the command never overwrites `--out`, while S14 lets `--force` replace it → Q10 now says it does not overwrite an existing file without `--force` and leaves no half-written file.
- R3 Q1 A1 S2 D1: "installs nothing outside the worktree" is false for the Go module and build caches, and S2 passes only because `go` is a stand-in → Q1 and A1 now count only binaries and `PATH` files, S2 says why the stand-in matters, and Assumptions names the shared caches.
- R4 A2 K2 Deploy: A2 promised the archive warning although the archive script is read from the primary checkout, which this plan leaves alone → A2 now starts "Once the primary checkout of this repository in Orca holds `orca.yaml`", and V1.7 is the check for that step.
- R5 A4 Q11 D6: `--out` writes a file and could point into the Orca folder or a member repository → Q11, A4 and S15 now refuse such an `--out`, and D11 records the choice.
- R6 S9 Q7 A4 D7: a remote that is a local path would print an absolute machine path → S12 and D11 list such a remote with `remote: ""` and a warning.
- R7 Q9 S11: "no output" disagreed with an error naming the file → Q9 and S11 say no manifest on stdout and an error naming the folder or file on stderr.
- R8 A3 K6 S8: the plan promised "the checks that show it" while S8 named none → S8 now names `qrtx change list` and `qrtx sync inbox --hook` run from the task root, and A3 says "the two commands".

## Gaps

- G1 Tasks Q4 promises the archive script never fails a removal, but `rm -rf bin` can still fail on a permission error and `set -e` would stop the hook → applied: task 1.2 writes `rm -rf bin || true`.
- G2 Tasks Task 3.3 held the CLI, README, docs and changelog edits together, too large to verify alone → applied: split into 3.3 (CLI code and test) and 3.4 (README row, docs section, changelog bullet), and the final task is now 3.5.
- G3 Scenarios Whether a member repository's `scripts.setup` runs inside a folder-rooted multi-repo task is not documented by Orca (its Worktrees page only says a folder project's own scripts run in the shared project folder) → applied: A1 and V1.6 now cover a workspace of a project that holds this repository on its own, and the docs (task 2.2) call the multi-repo case unverified; the first multi-repo task made after the merge shows it.
- G6 Validate V1.6 expected the archive script to run before the primary checkout carries `orca.yaml`, and ran after a merge that task 3.5 precedes → applied: V1.6 is a setup check before the PR, V1.7 is the archive check once the primary checkout is updated.
- G4 Decisions The task-root limit (hooks silent where the session opens) works against the user's goal of short sessions in multi-repo tasks → deferred: `orca-task-root-hooks` in Deferred, with D10 saying why it is not folded in here.
- G5 Scenarios Phase 3 rests on D6, which narrows an archived Non-goal at the user's request → none: phases 1 and 2 stand alone, so the user can drop phase 3 at the go-ahead without touching the rest.
