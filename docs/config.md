# Configuration

## `.sdd.yaml`

Optional, at the repository root. Every key is optional.

| Key | Type | Used by | Default |
|---|---|---|---|
| `validate_allow` | list of command prefixes | `change run-validate`, `finish-apply`, `archive --run-validate` | none beyond the built-ins |
| `quick_check` | shell command | `change archive --quick-check` | unset; the flag fails |
| `constitution` | list of Markdown files | `constitution show`, `change new`, `propose-context`, `review-packet`, `finish-propose` | `sdd/constitution.md` when it exists |
| `workspace.name`, `workspace.lock`, `workspace.max_age` | name prefix, lock file, duration | `constitution show`, `change new`, `propose-context`, `review-packet`, `finish-propose`; see [workspace lock](workspace-lock.md) | no workspace; with `workspace: {}`: `W`, `sdd/workspace-constitution.lock.md`, `720h` |
| `diff_check` | `warn`, `fail` or `off` | `finish-apply` | `warn` |
| `cleanup_ignore` | list of paths from the repository root; a folder ends in `/` | `change cleanup` (ignored files under these paths, such as build output, are deleted with a merged worktree; every other ignored, changed or untracked file still refuses it; it is read from the checkout the command runs in; listed files are deleted without asking. `qrtx config set cleanup_ignore target/,dist/` writes the whole list as one line; a multi-line list is edited by hand; `init` does not ask for it) | unset: every ignored file refuses |
| `evidence_max_bytes` | integer, bytes | `evidence attach` | `2097152` (2 MiB) |
| `pr_mode` | `change` or `phase` | `propose-context`, `/sdd-propose`, `/sdd-apply` | `change` |
| `verify_packages` | list of package dirs | `verify-ast`, `sync-from-code`, `StatusForRepo` when no package is named | every directory with a `contract.sdd.md` |
| `pr_sync` | `off`, `rebase` or `merge` | `change sync-base` | `off` |
| `edit_guard` | `off` or unset | `sync edit-guard --hook` (the Bash reminder hook) | on; `off` silences the reminder after a scripted edit |
| `session_rotate_at` | a share of the compaction point (`1` to `100`, with or without `%`), a token count above 100, or `off` | `sync inbox --hook`, `sync rotate --hook`, `sync compact --hook` (the ceiling line, see [sync.md](sync.md#session-rotation)) | 85% of the compaction point of the model (367k until a compaction was seen, so 311950); `off`, `0` or `0%` silences every rotation line and makes the two hooks do nothing; any other value, such as `101%`, counts as unset |
| `session_rotate_at_phase` | like `session_rotate_at` | `sync inbox --hook`, `sync rotate --hook` (the prepare and phase lines) | 55% of the compaction point; `off`, `0` or `0%` silences those two lines and the archived line, and keeps the ceiling line; any other value counts as unset |
| `handoff_in_app` | `true` or `false` | `change handoff`, `sync inbox --hook`, `sync rotate --hook` (the steps for starting the next session in the Claude desktop app, and the phase and ceiling lines that point at them; only the root of a change starts sessions, a child reports to it and stops; `change handoff --delegate` gives steps that keep the root open as the new session's parent, which confirms each report, starts the next session, takes the PR back and, when the go-ahead named archiving, archives each phase session once it is confirmed and the next has started, and the rest after the PR; run `qrtx update` after updating; see [sync.md](sync.md#session-rotation)) | off; `true`, `yes` and `on` turn it on, any other value counts as off |
| `handoff_effort` | `off`, `low`, `medium`, `high`, `xhigh` or `max` | `change handoff` (`--effort <level>` on the `claude` and `orca` launch lines and in the Orca steps, only when a model is named; see [sync.md](sync.md#session-rotation)) | `off`; any other value counts as `off` |
| `handoff_model` | a model id, or `off` / `inherit` | `change handoff` (the model named in the in-app start step, the `claude` and `orca` launch lines and `--json`; see [sync.md](sync.md#session-rotation)) | `claude-sonnet-5-6`; `off` or `inherit` (any case) names no model; an empty, odd or non-scalar value counts as unset |
| `handoff_chain` | `on` or `off` | `change handoff` (with `handoff_in_app: true` inside Orca, a build handoff has the agent run `change chain` in the background in place of starting the session itself) and `change chain` (starts the build session, waits until every task is done and no other session is at work, then starts the validate session; see [sync.md](sync.md#the-chain-in-orca)) | `off`; only a plain `on` turns it on, any other value counts as `off` |
| `handoff_close` | `always`, `ask` or `never` | `change handoff` (with `handoff_in_app: true` inside Orca: whether the root of a `--delegate` handoff releases a checked child, whether the steps of another handoff close the old chat with `qrtx orca close-self --handed-off`, and whether the prompt of a session the chain starts tells it to close itself with `--change <slug> --wait`, which leaves it open until the merge and then closes it; only the user closes the root, under every value; `always` closes a replaced chat once the new session started, `ask` only when the go-ahead named archiving, `never` leaves it open; see [orca.md](orca.md#closing-finished-chats)) | `always`; a plain `ask` or `never` changes it (any case when read from the file; `config set` takes lowercase), any other value counts as `always` |
| `apply_builder` | `off` or `phase` | `/sdd-apply` (`phase` hands each open phase of a change to the `qrtx-builder` agent, which `qrtx install` writes; the session keeps the claims, runs the phase's test and ticks, and builds the phase itself when the builder fails or is absent) | `off`; any other value counts as `off`. Whether the builder saves anything is not measured |
| `apply_builder_model` | `sonnet`, `opus`, `haiku` or `inherit` | `/sdd-apply` (the model it starts the `qrtx-builder` agent on; `inherit` names none, so the builder runs on the session's model) | `sonnet`; any other value, a full model id included, counts as `sonnet` |
| `pr_account` | a GitHub login of at most 39 characters (letters, digits and inner hyphens or `_`); a name, never a token: a value starting with a token prefix (`ghp_`, `gho_`, `ghu_`, `ghs_`, `ghr_`, `github_pat_`, any case) is refused without being repeated | `/sdd-propose`, `/sdd-apply` (the go-ahead names it and each `gh` write runs with its token, `t=$(gh auth token -u <login>) && GH_TOKEN="$t" gh …`; the active `gh` account is not switched) | unset: the active `gh` account; any other value counts as unset |
| `docs.wiki.driver` | `fs`, or a plugin name (`s3`, `gcs`) | `docs` commands | `fs` |
| `docs.wiki.root` | directory, relative to the repository | `docs` commands | `docs/wiki` |
| `docs.wiki.config` | map passed to the driver's plugin | non-`fs` drivers | none |
| `docs.wiki.timeout` | seconds per plugin op | non-`fs` drivers | `30` |
| `docs.wiki.mode` | `direct` or `pr` | `docs` commands | `direct` |
| `docs.wiki.base` | branch name | `pr` mode | the branch `origin/HEAD` names |
| `docs.llm.command` | list: the program, then its arguments (no shell) | `docs gen` | none (off) |
| `docs.llm.timeout` | whole seconds per call, 1 to 3600 | `docs gen` | `60` |
| `docs.callgraph.auto` | `on` or `off` | `docs gen` | `on` |
| `docs.callgraph.window_days` | positive whole number of days | `docs gen` | `30` |
| `docs.exclude` | list of globs relative to the repository root (`*` within a directory, `**` across directories) | `docs gen`, `docs preview` | none |
| `docs.animate` | list of `local`, `wiki`, `gif`, `apng`, `webp`; see [animating by default](diagrams.md#animating-by-default) (`wiki` needs Mermaid 11.4) | `docs gen`, publishing | none (off) |
| `docs.default_diagram` | map of page name (`architecture`, `bdd-<slug>`) to view id: the diagram a local page opens on | `docs gen` | the answer saved by `docs gen`, else the first diagram |

The architecture scan never enters dot directories, `vendor`, `node_modules`, `testdata`, `third_party` or `bower_components`, and it leaves out every path `docs.exclude` matches (a glob that matches a directory leaves out what is below it). Go code under no `go.mod` is not the repository's own: it is left out and `docs gen` prints how many directories it skipped, so a vendored sample in a C# repo no longer makes an architecture page. When nothing is left, no architecture page is written. `docs gen --emit-specs <dir>` writes every diagram as `<view>__<id>.json` for `docs lint` (files of hand-written views, `spec-*`, are linted with `--hand`).

`docs.llm.command` adds prose to the generated wiki pages with a program you supply; qrtx ships only an example, [examples/docs-llm](../examples/docs-llm/README.md), a shell script that wraps any model command and runs in a stub mode with no model. Once per view (`architecture`, `workflow` and each change's `bdd-<slug>`) `docs gen` runs it, writes one JSON request to its stdin and reads one JSON reply, `{"text": "..."}`, from its stdout. The request is `{"task": "prose", "view": "<view>", "specs": [...]}` (the diagram specs of that page), or `{"task": "name_component", "view": "<view>", "scenario": {"id", "when", "then"}, "packages": [...]}` for a scenario that no task maps to a package; the reply to that one is a single package directory. Only generated spec text and scenario clauses are sent, never file contents, and what you send onward depends on your program, so check it before turning this on. A reply over 8 KiB, with no text, not JSON, or holding a `<!-- qrtx:` marker is rejected. The prose goes in its own chunk, `<view>-prose`, beside the generated one, and the BDD page's chunk also lists `Suggested component (LLM) for S<n>` lines for packages that exist; neither touches text outside the markers, the diagrams or the local HTML. Replies are cached per view in `docs-llm-cache.json` in the state directory, so an unchanged view makes no new call; delete that file to ask again. A failing, slow or malformed call prints a warning and leaves that page's prose chunk as it is; `docs gen` still succeeds. `docs gen --no-llm` skips the command for one run.

`docs gen` finds calls between packages by reading source (the `syntactic` finder: package-qualified calls such as `wiki.Open()`, no build needed, calls through methods and interfaces are missed). Once per `docs.callgraph.window_days` it also runs the `type-checked` finder, which sees methods and interfaces but needs a module the go command can load; `docs gen --callgraph types` runs it on request and restarts the window, and `docs.callgraph.auto: off` stops the automatic run. If the type-checked finder fails, `docs gen` uses the syntactic one and says so; the failed run counts toward the window. `docs status` shows the last run and when the next is due.

`docs.wiki.mode: pr` proposes generated pages as a draft pull request instead of writing the wiki root: a publish commits the changed pages and assets on a branch `docs/<slug>` in a temporary git worktree, pushes it without force and runs `gh pr create --draft`. It needs `docs.wiki.root` set to a directory git does not ignore (the default `docs/wiki` is ignored), `gh` logged in, and a remote named `origin`. `docs gen` keeps writing the wiki root in the working tree and does not retry the queue in this mode.

A `docs.wiki` block also turns on publishing at archive: `change archive` then queues the change's docs, sends them, and ticks a `## Wiki` task if the manifest has one. Without the block, archive does not touch the wiki. A failure to publish never fails the archive; `docs publish --retry` sends what is queued.

### Closing cards after the merge: `tracker.auto_land`

Where `tracker.review_status` is set and the backend is not `file`, the sync daemon moves a card in that status to Done once its changes are archived on origin's default branch. Every `sync.interval` (default 2 minutes) while a session is live, and on the daemon's first tick, it fetches that branch (never prompting; ssh runs in batch mode unless `GIT_SSH_COMMAND`, `GIT_SSH` or `core.sshCommand` is set) and lists the unfinished cards, keeping those in the review status whatever category the board gives that column. A failed fetch uses the last known `origin` ref, and a tracker that cannot be reached is tried again at the next interval. Only a remote-tracking ref counts (`origin/HEAD`, else `origin/main`, else `origin/master`), so an archive on a feature branch or an unpushed `main` moves nothing.

A card moves when it links at least one change and every change it links is archived there. It stays when:

- it links a change of another repository, or (in a project below the git top level, or with `project` set) of another project;
- an active change in any worktree links it, unless that change is already archived on origin and the worktree has not pulled the archive;
- any worktree holds an archive of the change that origin lacks (by folder name or manifest text), or a new active change next to the merged archive; an unmerged archive also holds the cards its manifest links.

Refs with a role (phase, deferred, domain) are not change links, and a card with none of the others is left alone. qrtx closes a card once for the archives it saw: move it back to In Review and it stays there. Each close shows in `qrtx sync inbox` and `sync.log`; the record is `autoland.json` in the shared state directory.

```yaml
tracker:
  review_status: In Review
  auto_land: false   # optional; turns auto-land off
```

`auto_land: false` in any worktree of the project (or in the `trackers.yaml` rule that applies) turns it off for all of them, and `qrtx tracker setup` keeps the key. Nothing runs when the daemon is off (`CI`, `--no-daemon`, `QRTX_NO_DAEMON=1`) or the repository has no `origin`. `qrtx tracker land` works as before. A daemon that was already running when you upgraded gets the behaviour at its next start (`qrtx sync stop` to hurry).

### `qrtx config` and `qrtx init`

`qrtx config edit` changes them with arrow keys (see [the wizard](#the-wizard)). `qrtx config list [--json]` (or bare `qrtx config`) shows each settable option with the value that applies and where it comes from. `get <key>` prints one value, `set <key> <value>` writes it and `unset <key>` removes it, so the default applies again. The settable keys are `pr_mode`, `pr_sync`, `diff_check`, `edit_guard`, `handoff_in_app`, `handoff_model`, `handoff_effort`, `handoff_chain`, `apply_builder`, `apply_builder_model`, `pr_account`, `cleanup_ignore`, `session_rotate_at`, `session_rotate_at_phase` and `tracker.mirror`; the other keys are edited by hand, and the tracker connection is set by `qrtx tracker setup`.

Only the key's own line is edited, so comments and the rest of the file stay. A file that cannot be edited that way (not valid YAML, flow style, several documents, a value over several lines, or a link out of the project) is left alone with a message.

On a terminal `qrtx init` asks about each of these options that is not set, `cleanup_ignore` excepted. Enter keeps the default: for `pr_mode` and `pr_sync` it is written, so it is asked once, and the others stay unset and are asked again by the next `init`. `qrtx init --set key=value` (repeatable) sets an option without asking. Without a terminal `init` asks nothing.

#### The wizard

When stdin and stdout are a terminal that can move the cursor, `qrtx init` is a wizard. Up and down move, Enter accepts, left goes back one step (in a text field, only when it is empty) and Esc or Ctrl-C cancels. Without `--tracker` the first step is the tracker backend (`file`, `github`, `jira`, `planka`, `kaneo`, or keep the current one; another plugin is named with `qrtx tracker setup <name>`). A flag or `--set` that answers a step skips it. After the last step a summary offers Write, Back and Cancel, and nothing in the repository is written before Write. A credential binding is then asked on its own, default No, still before the first write. A cancelled run exits non-zero and says nothing was written. An error after that, while the answers are being written, is not undone: the message lists what was already written.

`qrtx config edit` runs the same wizard over every option with the current value marked, "use default" unsets a key, and only what changed is written, in one replacement of the file. It needs such a terminal; elsewhere use `qrtx config set`.

The line prompts are used instead when stdin or stdout is piped, `TERM` is `dumb`, `QRTX_PLAIN=1` is set, or on Windows.

### `pr_sync`

Unstable until v1. `qrtx change sync-base` brings the current branch up to date with the default branch before a PR opens, and the `sdd-archive` skill runs it after the archive commit (constitution Rule 9 in this repository).

| Value | Meaning |
|---|---|
| `off` | Print `pr_sync: off, nothing to do` and change nothing. The default. |
| `rebase` | Fetch `origin`, then `git rebase` onto the default branch. Refused with `branch already pushed; use pr_sync: merge` once `origin/<branch>` exists, because publishing a rebase needs a force push. |
| `merge` | Fetch `origin`, then `git merge` the default branch. |

The base is the remote-tracking default branch (`origin/HEAD`, else `main` or `master`) after the fetch. The command refuses with `commit or stash first` when tracked files are modified. It prints `up to date with <ref>` and changes nothing when the branch already holds the base, and `sync-base: skipped (<reason>)` and exits 0 when it cannot run: not a git repository, a detached HEAD, no default branch, the current branch is the default branch, or the fetch failed (offline or no `origin`; the base may be stale). On a conflict it leaves git mid-rebase or mid-merge, lists the conflicted files with the abort command and exits non-zero. Fix the files, finish in git (`git rebase --continue` or `git commit`) and run it again. After a successful sync it prints `git reset --hard ORIG_HEAD`, which undoes it. Any other value is an error.

### Deferred questions

`qrtx change defer --change <slug> <question>` appends an unchecked `<id> ask later: <question>` task after the last task in the change's `## Tasks` section. `qrtx change status` lists open ones as `deferred_questions`, and `finish-apply` and `archive` fail while one is unchecked. Answer it and tick the task. A change whose tasks live only in `phases/` files has no task in `change.sdd.md` to follow, and the command refuses it.

### `pr_mode`

`change` puts every phase of a change in one pull request. `phase` opens one pull request per phase, so `/sdd-propose` plans each phase to be mergeable on its own and `/sdd-apply` pushes and opens a PR as each phase completes; the archive travels in the last phase's PR. `propose-context` prints the resolved value as `pr_mode:` (and `pr_mode` in `--json`); any other value is a warning there. A repository whose constitution puts a change's plan, code and archive in one pull request (this one does, Rule 2) keeps `change`.

### Refreshing skills and asking for new options

`qrtx skills refresh [--no-prompt]` updates the sdd skills already installed under `.claude/skills` to the ones bundled with the running binary, then asks about each option in the table above that `.sdd.yaml` does not set yet (today `pr_mode` and `pr_sync`, the latter defaulting to `off` on a blank answer). `qrtx update` runs it for the current project with the new binary, also when already up to date; `update --check` and `--auto` do not.

- `skills install` and `init` write `.claude/skills/.qrtx-skills.json`: the qrtx version and a hash of each skill as written. A skill whose hash still matches is an untouched older copy and is replaced. One that differs was edited and is kept (`skills install --force` replaces it). A skill that is a symlink is written where it really lives when that is a regular file inside the project; a link that leads outside the project, or nowhere, is skipped and the line says so. A skill that is not installed is not created. The stamp is rewritten only when its content changes.
- A skill installed before the stamp existed has no hash. On a terminal `refresh` asks before replacing it, and a "no" is remembered so it is not asked again; without a terminal it keeps it. When the stamp is missing or names another version, qrtx commands print one `note:` line suggesting `skills refresh` until it runs (a background auto-update never refreshes by itself).
- The question is asked once: the answer, even the default, is appended to `.sdd.yaml` as `key: value`, and comments and key order stay as they were. Without a terminal, or with `--no-prompt`, nothing is written and each missing option is listed instead.

### Updating every project: `qrtx update`

`qrtx update [<dir>...] [--all] [--list] [--dry-run] [--no-prompt] [--no-binary] [--no-install] [--no-plugins]` is the one command to run after a release. It runs five steps in this order and prints one result line per step:

1. **The binary.** `go install` of the latest release over this binary, as `qrtx updated v0.11.0 -> v0.12.0`, or `qrtx v0.12.0 is up to date`. A build that is not a release, a missing `go`, a binary outside the `go install` directory or another update in progress is a skip (`qrtx: not updated, <reason>`, exit 0); a failed lookup or an unwritable install directory is a failure (`qrtx: failed: <error>`, exit non-zero). After a replace the old process starts the new binary as `update --no-binary` with your other arguments, on your terminal, so steps 2 to 5 run with the new skills and hooks; if it cannot start it, the line names `qrtx update --no-binary`. Running sync daemons move to the new binary by themselves ([sync.md](sync.md#the-daemon)).
2. **The global Claude Code install** (what `qrtx install` writes: skills, sync hooks, permissions, the plan-with-qrtx note), refreshed when `qrtx-install.json` records a complete install, or when every part is whole on disk and the manifest is missing or lists fewer parts (update then records all four; `global install: restored <item>` names anything it put back). A partial install gains nothing: update refreshes the global skills it holds that are untouched copies of an older bundle, and prints one line (`global install: partial in <dir>: has hooks; missing CLAUDE.md block, permission rules, skills; run: qrtx install`) that names the parts held, what is missing and the command that adds it. It exits 0. A config dir with no qrtx part, or one you took qrtx out of with `qrtx remove`, is left byte for byte as it is, and one line says so and names `qrtx install`. A new hook only loads in Claude Code sessions started afterwards. A temporary build skips the refresh of a complete or whole install (its hook commands would point at the temporary binary), but still refreshes the skills of a partial one. After the refresh the step runs the same check as `qrtx install --check` and says so on its line (`global install: updated hooks, checked (<dir>)`); a part the check finds missing or stale fails the step and names the parts. `--dry-run` runs no check.
3. **The projects**: for each project it does what `skills refresh` does (skills, then the options `.sdd.yaml` does not set yet) and prints one line: `<path>: updated 3, unchanged 0, kept 0, options set 1, unset 1`.
4. **How many other remembered projects are behind**, as `2 other projects have older sdd skills; run: qrtx update --all` (not with `--all`, or with a `<dir>`).
5. **The plugins**: `plugin update` once.

A step that is skipped or fails does not stop the later ones; the run exits non-zero when a step failed and zero when steps were only skipped. `--no-binary`, `--no-install` and `--no-plugins` leave that step out. `--check` only looks up the latest release, records it and prints `qrtx v0.12.0 is available (you have v0.11.0)` or `is up to date`. `--auto` (what `qrtx auto on` runs in the background) installs the binary and updates the plugins and nothing else; `--quiet` with either prints nothing. `--check` and `--auto` take no directory, `--all`, `--list` or `--dry-run`.

- With no `<dir>` it covers the current project; outside a project (no sdd skills there) it says there is nothing to refresh and exits 0, naming the global skills in the Claude config dir when they are there and suggesting `qrtx init` only when they are not (`skills refresh` and a remembered project in `--all` say the same), and in the home directory, whose `.claude/skills` is the global skills directory, it skips the directory with a reason, asks nothing and writes no `.sdd.yaml`. `<dir>...` names projects, and a directory with no skills is a failure there; `--all` covers every project qrtx remembers. A remembered path that no longer exists is reported as `gone` and dropped.
- The home directory is no project (with the default config dir its `.claude/skills` is the global skills directory, which `qrtx install` and `qrtx update` own): `skills refresh` there says so and exits 0, `init` and `skills install` without `--dir` refuse it, nothing is written, and no command there prints the "run: qrtx skills refresh" note.
- qrtx remembers a project when `init`, `skills install`, `skills refresh` or `update` runs in it. The list is `projects.json` in the qrtx config directory, or `$QRTX_PROJECTS_FILE`. A linked git worktree is remembered like any project, and one you delete is pruned by `update --all`. A list that is not valid JSON is left as it is.
- `--list` shows each remembered project with the version that wrote its skills and `behind` or `current`; it writes nothing. A build that is not a release shows none as behind.
- `--dry-run` does the release lookup (and records it), prints `would update`, `would keep` and `would set option` lines, what the global install and the plugin step would do, starts no other binary, asks nothing and writes nothing else. `--no-prompt` still updates skills but asks nothing and sets no option.
- A project whose `.claude/skills` leads outside it is skipped. One that fails does not stop the others, and the exit code is non-zero. `update` never runs git: it ends with a reminder that the changed files are uncommitted, and each project decides whether they go through a pull request (`pr_mode`).

### `diff_check`

Unstable until v1. `finish-apply` compares the files git shows as changed with the file paths named in the change's tasks (`Tasks` and `phases/*.md`). The changed files are those that differ from the merge-base of `HEAD` and the default branch (`origin/HEAD`, else `main`, else `master`), plus uncommitted and untracked files. It reports a ticked task that names a file the diff leaves alone, and a changed file that no task names. It leaves out `sdd/`, `changelog.d/`, `contract.sdd.md`, `CHANGELOG.md`, `go.sum`, anything under `testdata/`, and a `_test.go` file whose non-test file is named. A `{: nodiff}` line under a task exempts its paths from the first report; a task that names no path is not checked.

| Value | Meaning |
|---|---|
| `warn` | Print each finding on stderr and exit as before. The default. |
| `fail` | Return the findings as an error. |
| `off` | Do not run the check. |

Outside git, with no default branch, or with no changes against it, `finish-apply` prints one `diff check: skipped (…)` line. In `fail` mode a check that could not run (not git, no default branch, no merge-base, a git error) returns an error instead of passing; only the empty-diff skip still passes. An older qrtx ignores the key.

### Which `Validate` commands run

`run-validate` executes an unchecked `- [ ] V… <command>` line only when the command is one plain command and, after any leading `VAR=value` assignments, starts with one of:

- `go test `, `go run `
- `python3 -m unittest `, `python3 scripts/`
- `qrtx ` or `./qrtx ` (the CLI name)
- a `validate_allow` prefix

One plain command means none of `;`, `&&`, `||`, `|`, `&`, `<`, `>` or a newline outside quotes, no `$(...)`, backtick, `<(...)` or `>(...)` outside single quotes (a leading `VAR=$(...)` counts), and no quote left open. Operators inside single quotes are fine, so `go test ./src/core -run 'TestA|TestB' -count=1` runs. A line that needs two commands goes on two Validate lines. A `validate_allow` prefix does not lift this, and a refusal says which operator it found and prints a leading `VAR=value` as `VAR=<value>`. `qrtx evidence record` refuses the same lines.

Lines marked `manual:` are skipped. Set `QRTX_RUN_VALIDATE=1` to run any command. Manifests are trusted input, like a Makefile; see [SECURITY.md](../SECURITY.md).

## Environment

| Variable | Effect |
|---|---|
| `QRTX_REPO` | Repository root. Otherwise the nearest directory with `go.mod`, else the working directory. |
| `QRTX_PROJECTS_FILE` | The list of projects `qrtx update --all` walks. Otherwise `projects.json` in the qrtx config directory. |
| `QRTX_RUN_VALIDATE=1` | `run-validate` runs commands that are not allowlisted. |
| `QRTX_TELEMETRY_DIR` | Where [local telemetry](telemetry.md) is stored. `telemetry enable` also writes it into the Claude Code settings. |
| `QRTX_PACKET_PLANS`, `QRTX_PACKET_OUT` | Test-only: `TestReviewPacketSnapshot` writes review packets for a glob of plans, to compare two builds. |

## Files `qrtx` writes

- `sdd/changes/<slug>/` — new changes; `sdd/changes/archive/<date>-<slug>/` after archive.
- `<package>/contract.sdd.md` — `## Behaviour` appended on archive; exports rewritten by `sync-from-code`.
- `.sdd-graph.json` — written by `qrtx graph` and `propose-context --refresh-graph`.
- `.claude/skills/sdd-*/SKILL.md` — written by `qrtx skills install`, `init` and `skills refresh`; `.claude/skills/.qrtx-skills.json` beside them records the version and a hash of each.
- `projects.json` (in the qrtx config directory, or `$QRTX_PROJECTS_FILE`) — the projects `init`, `skills install`, `skills refresh` and `update` have run in, which `qrtx update --all` walks.
- `.sdd.yaml` — `skills refresh` appends a `key: value` line for an option you answer; `config set`, `config unset` and `init` add, replace or remove the line of one option. Nothing else in it is touched.
- `sdd/constitution.md` — written by `qrtx constitution init`.
- The user's Claude Code settings and the telemetry store — written by `qrtx telemetry enable`; see [telemetry](telemetry.md).
