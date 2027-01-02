# Changelog

## Unreleased

## v0.11.125 — 2027-01-02

### Added

- **`cleanup_ignore` in `qrtx config`** (change `cleanup-ignore-setting`): `qrtx config set cleanup_ignore target/,dist/` writes the list of ignored paths that `change cleanup` deletes with a merged worktree; `config get` shows it and `config unset` removes it.

### Changed

- **Cleanup refusal names the setting** (change `cleanup-ignore-setting`): a worktree refused for ignored files now says how to list them with `qrtx config set cleanup_ignore`, and that listed files are deleted without asking.

## v0.11.124 — 2027-01-02

### Fixed

- **The sync daemon uses far less CPU while nothing changes** (change `sync-daemon-idle-cpu`): each tick of `qrtx sync serve` parsed the whole sync state and event log several times and scanned a project once for every live worktree. It now parses the state only after it changed, scans each project once per tick, and reads only the end of the event log. Events arrive as before.
- **A tracker that cannot be reached is asked again after `sync.interval`** (change `sync-daemon-idle-cpu`): the daemon retried a failed poll on every tick (5 seconds) and filled `sync.log` with the same error.

## v0.11.123 — 2026-12-31

### Added

- **Move a card by hand** (change `tracker-move-back`): `qrtx tracker move <ref>... --to <status>` sets cards to a board status, so a card can go back to Planned without dragging it on the board. `--to` also takes `backlog`, `unstarted`, `started`, `completed` or `canceled`; the `file` and `github` backends take only those.

## v0.11.122 — 2026-12-29

### Fixed

- **A build under way is not moved** (change `move-keeps-build`): `qrtx workspace move` now also refuses while a task claim of the change is live, the caller's own included, or a file its tasks name has uncommitted or unmerged edits in the folder, and only one move of a change runs at a time. The refusal names what it saw and how to go on; `qrtx change handoff --change <slug> --delegate --here` still builds in the folder.

## v0.11.121 — 2026-12-29

### Added

- **A busy folder gets its own workspace** (change `change-workspace`): inside Orca, a `change handoff --delegate` build from a folder where other work runs now moves the change to a workspace on branch `<slug>` with `qrtx workspace move <slug>` before anything starts. A free folder builds as before, and `--here` builds in the folder anyway. Run `qrtx update` for the skills.
- **`cleanup_ignore`** (change `change-workspace`): list ignored build output in `.sdd.yaml` so that `change cleanup` can remove a merged workspace that holds it.

### Changed

- **Root and chain steps name the change's folder** (change `change-workspace`): their checks, handoffs and `change chain` run there, and the chain's workers start in that folder whatever folder the caller is in.

## v0.11.120 — 2026-12-29

### Fixed

- **A chain's validation chat closes after the merge** (change `chain-chat-closes`): the sessions the chain starts now run `qrtx orca close-self --change <slug> --wait`, which leaves a process that closes the idle chat once origin's default branch holds the archive, and gives up after 14 days. A validation chat that hands off adds `--from-chain` to `qrtx change handoff --role validate`, so its replacement closes the same way. Run `qrtx update` for the skills.

## v0.11.119 — 2026-12-29

### Changed

- **Only you close the root chat** (change `keep-root-chat`): in Orca no printed step, launch prompt or skill asks the chat you planned in, or the chat that replaced it, to close itself, under any `handoff_close` value; run `qrtx change cleanup <slug>` when you are done with it. Replaced chats, checked children and workers close as before, and the sessions `change chain` starts are told in their own prompt when to close. Run `qrtx update` to refresh the skills.

## v0.11.118 — 2026-12-29

### Added

- **A held change is skipped** (change `claim-aware-next`): `qrtx change list --claims` and `claimed_by` in `qrtx change status` show which other live session holds a change, with its Orca chat id and title. `/sdd-propose` claims `<slug>/plan` while it plans, and `/sdd-apply` and the CLAUDE.md block skip held changes when asked for the next one. Run `qrtx update`, then `qrtx install`.

## v0.11.117 — 2026-12-29

### Fixed

- **A build reports back inside Orca** (change `orca-report-to-root`): after a `--delegate` handoff the chat you planned in stays open as the root, the started session sends it a report with `orca agent send`, and that session closes only when the root sends `CLOSE: <slug>`. Run `qrtx update` to refresh the installed skills.

## v0.11.116 — 2026-12-29

### Changed

- **A finished chat stays open until the merge** (change `finish-before-close`): `qrtx orca close-self` now takes `--change <slug>`, which closes only once origin's default branch holds the archive of the change and otherwise says what is pending, or `--handed-off` for a chat whose change goes on in another session. A bare call closes nothing. `change chain` releases the chat that finished a change only once it is merged. Run `qrtx update`, then `qrtx install`.

## v0.11.115 — 2026-12-29

### Added

- **A fresh session after an archive** (change `audit-token-trims`): the first prompt after `qrtx change archive` gets one rotation line, `This session archived <slug>`, that asks to start other work in a new session.
- **`--out` for the packets**: `qrtx change review-packet --out` and `critic-packet --out` write the packet to qrtx's state folder and print only its path, its size and what the author must still answer. `--out` takes no path.

### Changed

- **Leaner propose-context**: the backlog leaves out the change's own cards and shows a card another active change links as one line, named in `backlog_linked`.
- **The Kaneo list** reads a deferred description only for the tasks that pass the filter.
- `/sdd-apply` reads `pr_mode` with `qrtx config get pr_mode`, and the skills give a reviewer the packet's path.

### Removed

- The Mermaid `diagram` of propose-context's components, and the `url` of each backlog entry (`qrtx tracker get <ref>` still prints it).

## v0.11.114 — 2026-12-29

### Changed

- **`/sdd-apply` asks its fixed-choice questions with buttons** (change `apply-native-question-buttons`): the go-ahead, each constitution proposal (Accept, Reject, Edit) and the Orca launch-line question use `AskUserQuestion`; open questions and hosts without the tool stay in prose. Run `qrtx install` to refresh the installed skill.

## v0.11.113 — 2026-12-29

### Changed

- The size test for the `sdd-propose` and `sdd-apply` skills now holds one limit per skill (27,500 B and 19,000 B) instead of one sum for both, so a change to one skill no longer fails CI because the other used the margin.

## v0.11.112 — 2026-12-28

### Fixed

- The repair qrtx runs by itself at a session start no longer writes older skills over newer ones. When `.qrtx-skills.json` says a newer qrtx wrote the skills, an older `qrtx` on your `PATH` leaves the skills, the stamp and the builder agent alone and says so once a day. Explicit `qrtx install`, `qrtx update` and `qrtx skills refresh` still write what you ask.

## v0.11.111 — 2026-12-28

### Fixed

- **A planning chat that started the next session in Orca stayed open** (change `handoff-closes-planning-chat`): the `sdd-propose` handoff reference never named `handoff_close` and kept the planning chat open as the build session's parent, so a chat that wrote a handoff and started the next session did not close, with no phases or with them. Inside Orca it now follows `handoff_close` like `sdd-apply`: `always` (the default) closes it with `qrtx orca close-self` once the new session has started, with no question about archiving. Run `qrtx update` so the installed skills agree.

## v0.11.110 — 2026-12-28

### Changed

- **Faster caller search in review hints** (change `review-touches-cost`): the review hints check a line for the symbol's call pattern before they ask whether it is a definition, so `verify`, `finish-propose` and `finish-apply` are faster on plans that name symbols. Output is unchanged.

## v0.11.109 — 2026-12-28

### Changed

- **The apply and archive skills run the project's local check, not the whole suite** (change `faster-test-suite`): `sdd-apply` and `sdd-archive` now follow the check the constitution or contributor docs name, and do not run a suite those documents leave to CI. Run `qrtx update` to get the new skills.
- **Testing qrtx no longer loads the machine** (change `faster-test-suite`): `go run ./scripts/shorttest` now tests only what differs from `origin/main`, under a load cap; `-all` keeps the old whole run. CI names the slowest tests of every pull request, and the change cleanup tests build their git repositories once.

## v0.11.108 — 2026-12-28

### Changed

- **Faster review sources** (change `review-source-load-cost`): the review hints read the repository's source files and parse its Go files on every core instead of one at a time, and parse the text already read instead of reading each Go file a second time, so `verify`, `finish-propose` and `finish-apply` are faster on plans that name symbols. Measured on a plan with eight review lines, alternated with the previous build: median about 154 ms before and about 103 ms after, with the same file list and definitions (compared with the sequential code). Nothing is stored.

## v0.11.107 — 2026-12-28

### Fixed

- **`qrtx update --list` no longer calls a project without skills "behind"** (change `update-list-no-skills-label`): a remembered project that holds none of the sdd skills, so the global ones apply, was listed as `<path> - behind`, although `update --all` skips it and the "older skills" notice does not count it. It is now listed as `<path> - global`. Projects with skills keep `behind` and `current`.

## v0.11.106 — 2026-12-28

### Changed

- **Faster review index** (change `review-ref-index-cost`): `buildRefIndex` lists dotted identifiers and quoted literals with byte scans instead of two regular expressions, so `verify`, `finish-propose` and `finish-apply` are faster on plans that name symbols. Measured on a plan with eight review lines: 12 in-process runs, median about 140 ms before and about 87 ms after, with the same index (compared on every line of the repository). Nothing is stored.

## v0.11.105 — 2026-12-28

### Added

- **`handoff_close` closes the old Orca chat after a handoff** (change `handoff-closes-old-chat`): with `handoff_in_app: true` in Orca, the handoff steps closed the old chat only when the go-ahead named archiving, which no flow asks, so finished chats piled up. The new key `handoff_close` takes `always` (the default: close with `qrtx orca close-self` once the new session started, no question about archiving), `ask` (the old rule) or `never`. A session an Orca handoff starts is told to close itself the same way once its report is sent. Set it with `qrtx config set handoff_close ask`; run `qrtx update` so the installed skills agree.

### Fixed

- **A session that worked on two changes is named for neither** (change `handoff-closes-old-chat`): the context-size hook, `qrtx change compact` and the rotate hook took the change from the session's newest claim, so a root that had worked on several changes got handoff prompts for one of them, pointing at a builder's worktree. When a session's claims reach two active changes, none is named: the context line only asks to commit and continue in a fresh session, and no handoff is written. Run `qrtx change handoff --change <slug>` yourself in that case.

## v0.11.104 — 2026-12-28

### Changed

- **Faster review hints** (change `finish-apply-review-hint-cache`): `symbolUse.match` checks that a line contains the symbol's name before it runs the call patterns, so `verify`, `finish-propose` and `finish-apply` spend less time on plans that name symbols. Measured on a plan with eight review lines: 12 in-process runs, median about 400 ms before and about 142 ms after, with byte-identical review packets on five plans. Nothing is stored.

## v0.11.103 — 2026-12-28

### Changed

- `/sdd-propose` asks its fixed-choice questions (the next task to plan, the clarify question and, when plan mode did not run, the go-ahead) with `AskUserQuestion`, so they show as native buttons. In plan mode the `ExitPlanMode` approval is the go-ahead and no second question follows it. Where the host has no `AskUserQuestion`, the skill asks in prose. Run `qrtx install` to refresh the installed skill.

## v0.11.102 — 2026-12-28

### Changed

- **Faster `finish-propose`** (change `finish-propose-single-scan`): `qrtx change finish-propose` computes the review hints of a plan once instead of twice and no longer scans every Go package for a components report it never printed. It prints the same stdout, stderr and exit code, except that a `components:` warning (a failed package scan) no longer appears. `qrtx change propose-context` is unchanged.

## v0.11.101 — 2026-12-28

### Changed

- The `sdd-propose` and `sdd-apply` skills are smaller: the text that only a project with `handoff_in_app: true` or Orca workers needs moved to each skill's `references/handoff.md`, which the skill reads when that applies. `qrtx install`, `update`, `setup` and `skills refresh` write, check and refresh these files too and keep one you edited.
- `qrtx skills list` prints a state after each skill name (`ok`, `missing`, `stale`, `edited` or `linked`).
- New option `apply_builder_model` (`sonnet`, `opus`, `haiku` or `inherit`, default `sonnet`): the model `/sdd-apply` starts the builder agent on. Until now the builder ran on the session's model; `inherit` keeps that.

## v0.11.100 — 2026-12-28

### Changed

- **Constitution proposals carry their rule** (change `proposal-rule-summary`): `propose`, `accept`, `reject` and the `Constitution proposals waiting:` hook name a proposal by ID, title and a one-line summary of the rule, `constitution list` prints the body, and `/sdd-apply` and the hook say never to cite a proposal by ID alone.

### Added

- `qrtx constitution edit <id> [--title] [--body] [--evidence]` rewords a pending or rejected proposal under the same ID; a rejected one becomes pending again.

## v0.11.99 — 2026-12-28

### Added

- **Wait for blockers** (change `wait-for-blockers`): `qrtx change wait --change <slug> [--timeout <minutes>]` prints the blockers of a change that have not landed and exits 0 when none is open, 1 while one is, 2 when it cannot tell. A blocker has landed when its card is closed or its change is archived on origin's default branch. `/sdd-apply` stops while a blocker is open, `qrtx change chain` waits for it before it starts the build session, and `qrtx change finish-propose` warns when overlapping changes have no `blocks` link. See [sync.md](docs/sync.md).

## v0.11.98 — 2026-12-28

### Added

- **Cached gateway token** (change `gateway-token-cache`): add `cache: keychain` to a `gateway:` block in `oidc.yaml` and qrtx keeps the helper's token in the OS keychain until it expires, so the next command does not run the helper. Off by default. Update every qrtx on the machine before adding the key, because an older one refuses it. See `docs/providers.md`.

## v0.11.97 — 2026-12-28

### Changed

- **Faster change checks and tracker reads** (change `perf-second-round`): `change score`, `change verify`, `change lint-active` and `change review-packet` compute the review hints once and skip regexps on lines that cannot match. Sync hooks read the branch without a second git process, the Kaneo plugin sends a task's independent reads together, `docs gen` scans the Go packages once, and a cold index build prepares its inserts once. Output is unchanged.

## v0.11.96 — 2026-12-28

### Changed

- **Cheaper review hints and contract scan** (change `perf-hot-paths`): `qrtx change review-packet` runs its per-symbol regexps only on lines that contain the symbol, `roadmap` parsing builds its constant regexps once, and `FindContractPackages` walks with `filepath.WalkDir`. The text-index fallback skips its regexp on lines without the symbol, and one `docs gen` run scans the repository's Go packages once instead of once per change (change `perf-hot-paths-2`). Output is unchanged. The sync daemon asks git for the worktree list only when a file that list comes from changed, not on every 5 s tick (change `perf-hot-paths-3`).

## v0.11.95 — 2026-12-28

### Added

- **Orca chats close when the work is done** (change `orca-close-chat`): `qrtx change chain` starts its build and validate sessions as Orca workers and releases each once its work is verified; released chats stay readable, and `--keep` leaves them open. `qrtx orca close-self`, run in the background as the last step, closes the chat it runs in; the printed Orca steps use it when the go-ahead named archiving. An Orca without these calls behaves as before.
- **Phases as Orca workers** (change `orca-close-chat`): `qrtx change advance --change <slug>` starts each ready phase in its own worktree, counts it done only when it is merged and ticked, releases it with `--release <n>`, and `--watch` reports a stalled or gone worker. Phases run one after the other.

## v0.11.94 — 2026-12-28

### Added

- **Peer names in `sync status` and claim refusals** (change `sync-status-peer-names`): a session id is now followed by the name Claude Code gives that session, for example `claim demo/2.1  by 375c1042-… (leben-ab)`, so an agent can pass it to `SendMessage`. `--json` adds `name` (sessions) and `peer` (claims); a name shared by two running sessions is marked. Where Claude Code's session files are missing, the output is unchanged.

## v0.11.93 — 2026-12-28

### Added

- **A contract test for the Orca CLI** (change `orca-cli-contract-test`): `TestOrcaCLIContract` reads Orca's top-level and per-command help and fails, naming the command and the flag, when a flag qrtx passes (`--surface`, `--agent`, `--model`, `--effort` and the rest) is no longer there. It asks for help only and is skipped when no Orca CLI is found. `docs/orca.md` now says that per-command help works in Orca 1.4.304 and that the top-level help leaves some flags out.

## v0.11.92 — 2026-12-27

### Changed

- **`change handoff` says why it lists no start steps** (change `handoff-start-clarity`): a `No start steps: <reason>` line, and `no_steps` in `--json`, name the cause (toggle off, not inside Orca, Orca CLI not found, unreadable config) and the fix. The Orca steps say the session is the root for starting sessions, and the sdd-apply and sdd-propose skills tell an agent to run the command and read its output before concluding that no session can be started. Run `qrtx update` so the binary and the installed skills agree.

## v0.11.91 — 2026-12-27

### Added

- **Chain a build handoff into validation in Orca** (change `orca-launch-handoff`): set `handoff_chain: on` in `.sdd.yaml` and, inside Orca with `handoff_in_app: true`, a build handoff has the agent run the new `qrtx change chain --change <slug>` in the background. It starts and names the build session, waits until every task is done and no other session has been at work in the checkout for 3 minutes, then starts and names the validate session. It stops and says why when a session needs a person, the checkout goes quiet with tasks open, Orca stops answering or 6 hours pass; `--resume` goes on from the record it keeps. Off by default; with it off nothing changes. It never closes a session.

## v0.11.90 — 2026-12-27

### Added

- **Remove an Orca workspace on cleanup** (change `orca-workspace-cleanup`): when Orca lists the worktree, `qrtx change cleanup <slug>` removes it with `orca worktree rm --run-hooks`, so it leaves Orca's sidebar and the archive script of `orca.yaml` runs. It refuses while Orca shows an agent at work there, and uses `git worktree remove` as before when Orca cannot be asked.

## v0.11.89 — 2026-12-27

### Changed

- **`qrtx workspace start` always starts the agent as a chat** (change `orca-surface-chat`): `orca agent launch` and `orca worktree create` now carry `--surface chat`, so an Orca set to open agents in terminals no longer leaves a bare shell tab for the agent. When Orca falls back to a terminal anyway, the start still succeeds and says so in one line. The `orca.yaml` setup tab of a new workspace is unchanged. See [docs/orca.md](docs/orca.md).

## v0.11.88 — 2026-12-27

### Added

- **Orca automations for qrtx chores** (change `orca-automations`): `qrtx workspace automations` prints the `orca automations create` line of three read-only recipes for the project's main checkout: `update` (weekly `qrtx update --check`), `outbox` (hourly `qrtx tracker outbox`) and `backlog` (weekdays `qrtx tracker next --count 3`), on the model and effort of `handoff_model` and `handoff_effort`, which Orca takes only through `--extra-agent-args` on a project automation. Each prompt reports only, though `qrtx tracker next` first retries writes your sessions already queued. The command changes nothing; `--apply` creates the recipes Orca does not list yet after a yes on a terminal or `--yes`, and stops without creating any when Orca's list cannot be read. See [docs/orca.md](docs/orca.md).

## v0.11.87 — 2026-12-27

### Changed

- **`init` checks that Orca is ready** (change `orca-init-status`): `qrtx init` offers to add the project only when `orca status` reports `ready`.

### Fixed

- **Rename step of the Orca handoff** (change `orca-handoff-rename-kind`): the steps `qrtx change handoff` prints inside Orca told the agent to rename the new session "when the kind is chat", but Orca answers a chat with `outcome.kind` `structured`, so a literal reading skipped the rename. The step now reads `result.outcome.kind` and `result.outcome.sessionId`, renames for `structured` and skips, with one line saying why, for `terminal`, any other kind or a missing session id. See [docs/orca.md](docs/orca.md).

## v0.11.86 — 2026-12-27

### Added

- **`init` offers to add the project to Orca** (change `orca-projects-repos`): when Orca runs and does not list the repository, `qrtx init` asks before adding its main checkout; without a terminal it prints the `orca repo add` command. See [docs/orca.md](docs/orca.md).

## v0.11.85 — 2026-12-27

### Added

- **Orca steps for the handoff** (change `orca-native-handoff`): with `handoff_in_app: true` inside an Orca session, `qrtx change handoff` prints the steps by which the agent starts the next session as a chat (`orca agent launch`) and names it `<slug> · build` or `· validate`; the old session stays open, because Orca cannot close one. For `--role validate` a last step links the worktree to its PR with `orca worktree set`. New key `handoff_effort` (`low` to `max`, default `off`) adds `--effort` to the launch lines and steps when a model is named. See [docs/orca.md](docs/orca.md).

### Changed

- The `orca agent launch` line that `qrtx change handoff` prints now pins `--surface chat`.

## v0.11.84 — 2026-12-27

### Added

- **`qrtx workspace start <slug>`** (change `orca-workspace-start`): one command you run opens Orca and starts a Claude agent on a change, in the checkout that holds it or in a new workspace on branch `<slug>` with the `orca.yaml` setup run. It refuses when another live session claims the change or an agent is at work there, and `--dry-run` shows what it would do.

## v0.11.83 — 2026-12-27

### Added

- **Orca project setup** (change `orca-project-setup`): `orca.yaml` makes a new Orca worktree of this repository build its own `bin/qrtx` (nothing is installed over your `qrtx`) and, when a workspace is removed with `orca worktree rm --run-hooks`, warns about uncommitted plans under `sdd/changes/`. `docs/orca.md` explains the Orca set-up, multi-repo task folders and why qrtx hooks are silent at a task root.
- **`qrtx workspace import-orca`** (change `orca-project-setup`): prints the member repositories of an Orca multi-repo task folder, read from its `.orca-task-folder.json`, as a portable YAML list (name, path, kind, remote) with no absolute path and no credential; `--out <file>` writes it outside the Orca folder.

## v0.11.82 — 2026-12-27

### Fixed

- **Every `MODIFIES` target is hidden** (change `modifies-all-targets`): a promise that says `MODIFIES a/S4 and a/S6` now hides both older promises in the `existing_behaviour` section of `propose-context`, not only the first. Lists joined by commas or `and` work, also with the slug left out after the first (`a/Q2 and S3`). A `D<n>` target hides nothing, because contracts hold no decisions.

## v0.11.81 — 2026-12-27

### Fixed

- **Scenarios with text before `WHEN` are read** (change `scenario-prefix-evidence`): a line such as `S2 (Q1) MODIFIES old/S1 WHEN … THEN …`, or one with a comma after `WHEN` or `THEN`, now gets evidence, shows in the BDD view and is exported by `qrtx docs features`. This reverses the `gherkin-export` promise that a `MODIFIES` line is not exported, so a committed `features/*.feature` file of such a change fails `qrtx docs features --check` until you regenerate it with `qrtx docs features`. Past runs are not backfilled: run the check again to record it.

## v0.11.80 — 2026-12-27

### Fixed

- **Fresh handoff after a compaction** (change `handoff-refresh`): `handoff.md` is rewritten when the conversation resumes, so its open tasks, commit and uncommitted files are current; the Notes are kept. A `handoff.md` that cannot be read is no longer replaced.

## v0.11.79 — 2026-12-27

### Fixed

- **`change cleanup` could delete unmerged work** (change `session-flow-fixes`): in v0.11.78, `qrtx change cleanup` could delete a local branch whose last commit took already merged work out again (a stacked branch, or a hotfix that reached the default branch first). It now refuses. To get such a branch back, run the `git branch <name> <commit>` line that cleanup printed.
- **A moved or unmounted worktree** (change `session-flow-fixes`): cleanup unregistered it as already gone. It now refuses and names `git worktree repair` and `git worktree prune`, also for a folder deleted by hand.
- **A card that another worktree's change links** (change `session-flow-fixes`): cleanup closed it. It now leaves it open.
- **A removal that fails partway** (change `session-flow-fixes`): cleanup now names the folder left behind.
- **A branch that is a symbolic ref** (change `session-flow-fixes`): cleanup deleted the branch it points at. It now refuses.
- **Hooks waiting on the tracker** (change `session-flow-fixes`): a prompt or edit could start tracker plugins several times and wait as long as `tracker.timeout`. Most now start none, the rest wait at most about 3 seconds, and a hook never creates a tracker project.

## v0.11.78 — 2026-12-27

### Added

- **One command cleans up after a merge** (change `session-flow-fixes`): `qrtx change cleanup <slug>` lands the card, releases the claims and removes the merged worktree and local branch, and refuses when work could be lost.
- **The go-ahead names the GitHub account** (change `session-flow-fixes`): set `pr_account` (`qrtx config set pr_account <login>`) and the skills name that login in the go-ahead and run each `gh` write with its token, without switching the active account. Run `qrtx update` to get the skills.

### Fixed

- **Plugin and update lock race** (change `plugin-lock-race`): two runs that found the same stale lock could both take it, and one plugin then went missing from `plugins.json`. A stale lock is now removed only if it is still stale at the moment of removal. A small `<lock>.guard` file stays next to each lock.

- **A child session reports only when it is finished** (change `session-flow-fixes`): the apply skill and the brief of a child tell it to wait for a long run or a reviewer inside its turn, and to end the turn only with a report or a question.
- **The hooks name the change the session works on** (change `session-flow-fixes`): the rotation and compaction hooks take the change from the session's claims, also in another worktree, and no longer tell a session to hand off a leftover or another session's change.
- **The compaction point follows real compactions** (change `session-flow-fixes`): qrtx now learns it from the size Claude Code reports for a finished automatic compaction, and ignores compactions of idle sessions. Sessions are no longer told to hand off too early because of a size learned from a summary prepared ahead of time or after an idle gap. The sizes learned before are not used: the point is 367000 until the next compaction.

## v0.11.77 — 2026-12-27

### Changed

- **Finished phase sessions are archived sooner** (change `archive-confirmed-phases`): with `handoff_in_app` on and a go-ahead that named archiving, the root archives a phase session once its report passed the check and the next session has started, not only after the PR. Run `qrtx update` so the binary and the installed skills agree.

## v0.11.76 — 2026-12-27

### Changed

- **Only the root of a change starts sessions** (change `root-starts-phases`): with `handoff_in_app: true`, a session that another session started to build or validate a change no longer starts, moves or archives sessions. It reports to the root and stops after its phase; the root checks the work and starts the next session. Run `qrtx update` so the binary and the installed skills agree.

## v0.11.75 — 2026-12-27

### Changed

- **Planning sessions read by range** (change `propose-read-rule`): `/sdd-propose` now has the same source-reading rule as `/sdd-apply`. Run `qrtx install` to refresh the installed skills.
- **Rotation shares** (change `propose-read-rule`): `session_rotate_at` and `session_rotate_at_phase` accept a share of the compaction point, such as `55%`, and `0%` turns their lines off. `qrtx config` shows a share as `N%`.

### Fixed

- **The daemon no longer stops working while it waits to restart** (change `daemon-auto-stop`): when qrtx is updated while the daemon checks for merged changes, which can take minutes, the outbox, watch and poll now keep running until that check ends.

- **Percentage read as tokens** (change `propose-read-rule`): a value such as `session_rotate_at_phase: 78` now means 78% of the compaction point, not 78 tokens. Any value from 1 to 100 is read as a share.

## v0.11.74 — 2026-12-27

### Changed

- **The sync daemon restarts itself after an update** (change `daemon-auto-stop`): when the qrtx a daemon was started from is replaced (`qrtx update` or `go install`), it hands over to the new one, keeping sessions, claims and the outbox. You do not need `qrtx sync stop`, also for this update: the first heartbeat or claim of the new qrtx in a repository replaces its old daemon. A changed `sync.tick` now applies without a restart, and `qrtx sync status` shows the daemon's version and program.

## v0.11.73 — 2026-12-27

### Added

- **Merged cards close themselves** (change `auto-land-merged`): where `tracker.review_status` is set on a hosted tracker, the sync daemon fetches origin's default branch and moves a card in review to Done once every change it links is archived there. It is on by default, and the first pass also closes the backlog of merged cards. Each close shows in `qrtx sync inbox`; set `tracker.auto_land: false` to turn it off (see `docs/config.md`).

## v0.11.72 — 2026-12-26

### Changed

- **Faster hooks and sync daemon** (change `fewer-git-lookups`): qrtx asks git where the repository is once per process instead of before every use of its state folder, which on macOS cuts up to about half of what a sync hook or `qrtx tracker list` takes. A running daemon may take up to 30 seconds to notice a changed git setting.

### Fixed

- **A project opened through a symlink to a repository subfolder** (change `fewer-git-lookups`): it now uses that repository's state folder; before, every sync command warned and kept no state. In the rare case where the old path led into another repository's `.git`, run `qrtx tracker outbox` before updating: entries queued there stay there.

## v0.11.71 — 2026-12-26

### Changed

- **Leaner slow tests** (change `leaner-slow-tests`): for contributors, `-short` now also skips the release-script tests (run `go test ./src/core -run '^TestRelease(Cut|Tag|Hand)'` when a script changes), and a test run of `src/core` or `src/core/cli` removes its temporary folders instead of leaving built binaries behind.

## v0.11.70 — 2026-12-26

### Changed

- **Shorter handoff file** (change `minimal-handoff`): `handoff.md` now lists at most 10 open tasks and 10 uncommitted files and says how many it left out, and `qrtx change handoff` warns when the Notes run past 20 lines. Run `qrtx update` so the sdd-apply skill replaces the Notes instead of appending to them.

## v0.11.69 — 2026-12-26

### Changed

- **Faster local test run** (change `faster-short-suite`): `go run ./scripts/shorttest` runs the tests of `go test -short ./...` with `src/core` and `src/core/cli` split over several processes. On macOS the tests of both packages call the real git instead of the slower `/usr/bin/git` wrapper. Nothing changes in the `qrtx` binary.

### Fixed

- **Rotation no longer reads a doubled context after an advisor call** (change `context-last-iteration`): on such a request the transcript's top-level usage adds two passes together, so the hook could tell a session to hand off far too early, and a compaction could record the doubled size. qrtx now reads the last message pass. Run `qrtx update` to get the fix.

## v0.11.68 — 2026-12-26

### Added

- **A builder agent to try** (change `lean-build-sessions`): `qrtx install` writes `agents/qrtx-builder.md`, an agent with only file, search and shell tools, and a project that sets `apply_builder: phase` has `/sdd-apply` hand each phase to it. It is off by default and unmeasured: nothing shows yet that it saves context or money.

### Changed

- **Rotation lines after any edit** (change `lean-build-sessions`): `sync rotate --hook` now gives the due line after an edit of any file of the project, not only of the change's own files, and stays silent for calls made by an agent inside the session.
- **Leaner apply sessions** (change `lean-build-sessions`): `/sdd-apply` now reads source by search and line range, lists in the handoff Notes where the next phase looks, and says that a go-ahead which named archiving covers archiving each child that hands back and a session replaced for a full context (with `handoff_in_app` on). Run `qrtx skills refresh` to get the new skill text.
- **Newer default model for the handoff session** (change `lean-build-sessions`): an unset `handoff_model` now names `claude-sonnet-5-6`.

## v0.11.67 — 2026-12-26

### Changed

- **The session that hands off takes the PR back** (change `parent-handback`): with `handoff_in_app: true`, the planning-to-build and build-to-validate handoffs now run `qrtx change handoff --delegate`. The starting session stays open as the parent, the new session hands its PR back to it, and the parent follows CI, lands the card and archives the child. A handoff for a full context archives the old session as before. Run `qrtx update` to get the new skills.

## v0.11.66 — 2026-12-26

### Fixed

- **`tracker.mirror` no longer switches a global rule off** (change `global-tracker-defaults`, follow-up): `qrtx config set tracker.mirror` and `init --set tracker.mirror=…` wrote a `tracker:` block holding only `mirror`, which made a repository stop using its `trackers.yaml` rule without a word. They now refuse while a rule is in force and say to set `mirror` in the rule.

## v0.11.65 — 2026-12-26

### Added

- **One tracker rule for many repositories** (change `global-tracker-defaults`): `qrtx tracker setup kaneo --global --match 'github.com/<owner>/*' --url <url> --workspace <id>` writes a rule to the user-level `trackers.yaml`. A repository whose origin matches and has no `tracker:` block uses it, in a Kaneo project named after the repository that qrtx finds or creates on first use (new plugin op `ensure_place`; run `qrtx plugin update`). The setup wizard lists the rules, searches projects and can create one. `qrtx tracker setup --global --forget <repository>` clears a stored project.

## v0.11.64 — 2026-12-26

### Added

- **A setup wizard with arrow keys** (change `setup-wizard`): on a terminal, `qrtx init` and `qrtx tracker setup` ask with lists you move with up and down, left goes back, and Esc or Ctrl-C cancels without writing. `init` offers the tracker backend and confirms a summary before it writes, `tracker setup` with no backend opens the backend list, and the new `qrtx config edit` changes every option with the current value marked. Set `QRTX_PLAIN=1` for the line prompts; pipes, `TERM=dumb` and Windows use them already.

## v0.11.63 — 2026-12-26

### Added

- **Options in `init`, and `qrtx config`** (change `init-and-config-options`): on a terminal `qrtx init` asks about each `.sdd.yaml` option that is not set, and `--set key=value` sets one without asking. `qrtx config list|get|set|unset` shows and changes them later, editing only that line.

### Changed

- **Less waiting in `/sdd-apply`** (change `faster-apply-tests`): the skill now says to anchor `-run` filters and add `-short` while iterating, to write docs and ticks while the critic reads, and to run the whole-tree check once, after the last code edit; `/sdd-archive` does not repeat a whole-tree run that already passed. The two animated-image tests of `docs gen` and `docs publish` (48s together) are skipped under `go test -short`; CI still runs them. Run `qrtx skills refresh` to get the new skill text.

## v0.11.62 — 2026-12-21

### Added

- **Model for the handoff session** (change `handoff-session-model`): `qrtx change handoff` now names a model, `claude-sonnet-5-5` by default, in the in-app start step, the `claude` and `orca` launch lines, a `Model:` line and the `model` key of `--json`, so a build or validate session no longer inherits the starting session's model. Set `handoff_model: <id>` in `.sdd.yaml` to change it, or `off` / `inherit` to name none.

## v0.11.61 — 2026-12-21

### Changed

- **The desktop-app handoff is off unless `.sdd.yaml` sets `handoff_in_app: true`** (change `handoff-toggle`): `qrtx change handoff` prints only the prompt and the launch lines, with no `app` block and no steps, and the phase and ceiling rotation lines end "give the user the prompt it prints for a fresh session, and stop", as before `sessions-by-role`. Set `handoff_in_app: true` to get the steps that start the next session from the Claude desktop app. `--role build|validate` works either way.

## v0.11.60 — 2026-12-21

### Changed

- **`qrtx update` handles a partial global install** (change `update-partial-install`): an install whose files are all there but whose manifest is missing or short is recorded and refreshed as complete, and anything it restores is named (`global install: restored <item>`). A partial install (hooks only, skills only) gains no part, but its untouched older skills are refreshed and one line names what is held, what is missing and `run: qrtx install`. A plugin recorded in `plugins.json` whose binary is gone is named with `run: qrtx plugin install <name>`.

## v0.11.59 — 2026-12-21

### Changed

- **Handoffs start the next session inside the Claude desktop app** (change `sessions-by-role`): `qrtx change handoff` now prints the steps by which the agent starts the fresh session in the same checkout, moves it to top level and archives its own session, and takes `--role build|validate` so a phased change runs in a planning, a build and a validate session. Outside the app it prints what it printed before. The phase and ceiling rotation lines tell the agent to start the session when those steps are listed.

## v0.11.58 — 2026-12-21

### Changed

- **Session rotation follows where Claude Code compacts** (change `rotation-phase-boundary`): the fixed 100000-token rotation line is gone. qrtx learns the context size at which Claude Code compacts each model (a `PreCompact` hook records it, 367000 until one was seen) and works from it: a prepare line at 55% asks a session on a change to run `qrtx change handoff` and write the Notes and carry on, a phase line asks to stop when a phase was just finished, and a ceiling line at 85% asks any session to hand off before the conversation is compacted. The lines also arrive right after a task is ticked in the middle of a turn. Before a compaction `handoff.md` is written for the change and the summary is told what to keep, and after it the agent is told to read `handoff.md` and the open phase again. `session_rotate_at` (default: 85% of the compaction point, no longer 100000) and the new `session_rotate_at_phase` override the shares with token counts, and `off` silences them. `qrtx update` or `qrtx install` adds the two new hooks (`sync rotate --hook`, `sync compact --hook`); open sessions need a restart. `go run ./scripts/rotationbench` replays your transcripts through the earlier and the new rule.

## v0.11.57 — 2026-12-20

### Fixed

- **Edit guard: no reminder for a quoted commit message that mentions `sed -i`** (change `edit-guard-quoted-message`): the `sync edit-guard` hook now leaves the text of a plain quoted message argument (`-m "…"`, `-m '…'`, `-am`, `--message=`, `--body`, `--title`) of `git commit|tag|notes` and `gh pr|issue|release` out of the check, so `git add a b && git commit -q -m "… sed -i …"` no longer reminds. A double-quoted message that holds `$(…)` or a backtick still counts, and so does anything around the message.

## v0.11.56 — 2026-12-20

### Fixed

- **Edit guard: no reminder for a data heredoc on a chained line** (change `edit-guard-heredoc-chains`): the `sync edit-guard` hook now judges each top-level `&&`/`;` segment on its own, so `mkdir -p /tmp/x && cat > /tmp/x/a <<'EOF'`, `cat > /tmp/a <<'EOF' && echo ok`, `git add -A && git commit -m "$(cat <<'EOF' …)" && git push`, `git -C dir commit -m`, `git commit -am`, `git commit -F - <<'EOF'`, `gh … --body-file - <<'EOF'` and a `2>&1` after the operator no longer remind when the body only mentions `sed -i` or similar. A relative target after `cd <literal temp dir> &&` counts as temporary. A chain that can run the body (`eval`, `bash -c`, a pipe, `||`, a lone `&`, `>&N`), redefine `cat` (`alias`, `source`, `trap`, `BASH_CMDS[cat]=`, a `PATH` or zsh `path` change) or open an editor (`-e`, `git config`, `GIT_EDITOR=`) still reminds.

## v0.11.55 — 2026-12-20

### Added

- **Session rotation** (change `session-rotation`): when a Claude Code session's context passes `session_rotate_at` (default 100000 tokens; `off` to silence), the prompt hook tells the agent to hand off. `qrtx change handoff` writes `sdd/changes/<slug>/handoff.md` (open tasks, branch, commit, uncommitted files, Notes) and prints the prompt for a fresh session, with a launch line for the Orca CLI and for `claude` when found. `/sdd-apply` reads the handoff first; `qrtx change archive` removes it. Run `qrtx skills refresh` to get the new skill text.

### Fixed

- **Edit guard: no reminder for text inside a `cat` or `tee` heredoc** (change `edit-guard-heredoc-body`): the `sync edit-guard` hook no longer says a file was edited by script when a `cat > file <<'EOF'` or `tee file <<'EOF'` body only mentions `sed -i`, `perl -pi`, `cat > src/…` or python that writes, nor for a `git commit -m "$(cat <<'EOF' …)"` or `gh pr create --body "$(cat <<'EOF' …)"` message that does. A body is left out only when the shell cannot run it: the delimiter is quoted, `cat` or `tee` starts a top-level line, and it writes only to temporary files with nothing piped after it. Bodies that `bash`, `python`, `eval`, a pipe or a process substitution read are still checked.

## v0.11.54 — 2026-12-20

### Fixed

- **Edit guard: no reminder for a scratch file passed as an argument** (change `edit-guard-scratch-heredoc`): the `sync edit-guard` hook no longer says a file was edited by script when a python heredoc writes to a temporary path given on its command line (`open(sys.argv[1], "w")`, also through a name bound once to `sys.argv[N]`), or when a heredoc's target uses a shell variable set to a temporary path earlier in the same command. Writes to any other path still get the reminder.

## v0.11.53 — 2026-12-20

### Fixed

- **No more "run: qrtx init" when the global skills apply** (change `update-init-hint`): `qrtx update`, `qrtx update --all` and `qrtx skills refresh` in a directory without project sdd skills now say the global ones in the Claude config dir apply there, instead of suggesting `qrtx init`. Without global skills, and for a directory named in `qrtx update <dir>`, the hint is unchanged.

## v0.11.52 — 2026-12-20

### Changed

- **The home directory is no project for `skills refresh`, `init` and `skills install`** (change `skills-refresh-home`): in a directory whose `.claude/skills` is the global Claude Code skills directory, `qrtx skills refresh` prints one line naming `qrtx update` and exits 0, and `qrtx init` and `qrtx skills install` without `--dir` exit non-zero naming `qrtx install`. None of them writes anything there, and the "run: qrtx skills refresh" note is no longer printed there. `skills install --dir <path>` and `--hooks --global` are unchanged.

## v0.11.51 — 2026-12-19

### Fixed

- **`qrtx update` no longer treats a remembered home directory as a project** (change `home-not-remembered`): a root whose `.claude/skills` is the global Claude Code skills directory is taken off the remembered list by the next `qrtx update` (one line says so; `--all --dry-run` says it would be), is not counted among the projects that are behind, and is not remembered again. Naming it (`qrtx update <home>`) is a failure with nothing written under it.

## v0.11.50 — 2026-12-19

### Added

- **Pick the Planka board from a list** (change `planka-board-picker`): on a terminal, `qrtx tracker setup planka --url <url> --token-env <VAR>` without `--board` lists the boards your key can see as `project / board` lines with your role on each; type part of a name to narrow the list, then a number to pick. Run `qrtx plugin update` for the matching `qrtx-tracker-planka`. `--board <id>` still skips the list, and a list that cannot be fetched falls back to asking for the id.

### Changed

- **`qrtx update` updates everything** (change `one-update-command`): one run installs the latest qrtx over this binary, refreshes a complete global Claude Code install (skills, hooks, permissions, note), refreshes the current project (`--all`: every remembered one) and updates the plugins, with one result line per step. After a binary replace the new binary runs the rest. A step that cannot run is skipped with its reason and the others still run; a config dir that is not a complete install is left alone, and the global install step ends with the same check as `qrtx install --check`, failing the step when a part is missing or stale. New flags: `--check`, `--auto`, `--quiet`, `--no-binary`, `--no-install`. Outside a project a bare `qrtx update` is no longer a failure. The background check now runs `update --check --quiet` (or `update --auto --quiet` with `auto on`), and the notice ends with `run: qrtx update`.

### Removed

- **`qrtx self-update`** (change `one-update-command`): run `qrtx update` instead; `self-update` now exits non-zero with `self-update was removed; run: qrtx update`. The upgrade to this release is the last run of the old `qrtx self-update`, because the older binary's `update` has no binary step.

## v0.11.49 — 2026-12-19

### Added

- **Edit-tool rule for every project** (change `edit-tool-guard`): `qrtx change tick --change <slug> <id>... [--undo]` marks task and Validate lines `- [x]` without `sed`; a PostToolUse hook on Bash (`qrtx sync edit-guard --hook`) reminds the agent to use the Edit tool after a `sed -i`, `perl -pi`, python or `cat`/`tee` heredoc edit, and blocks nothing; `edit_guard: off` in `.sdd.yaml` silences it; the `sdd-propose` and `sdd-apply` skills state the rule. Run `qrtx install` to add the sixth hook (`qrtx install --check` reports `5 of 6` until you do) and `qrtx skills refresh` to update skill files already installed.

## v0.11.48 — 2026-12-19

### Changed

- **Faster `/sdd-propose`** (change `propose-faster`): `qrtx change finish-propose` now lists every fault of a plan in one run (the first 25, then `… and <n> more`) instead of stopping at the first. `qrtx change new` makes, links and starts a fresh slug's card without listing the board, and `finish-propose` no longer fetches the backlog, issue summary or known fixes it never prints, and opens no tracker for a change that already links a card. The `sdd-propose` skill batches its reads, writes the plan whole, repairs every listed fault at once and works while the reviewer reads: run `qrtx skills refresh` in each project to pick up the new text.

## v0.11.47 — 2026-12-17

### Added

- **Pick the Kaneo project from a list** (change `kaneo-project-picker`): `qrtx tracker setup kaneo --url <url>` without `--project`, on a terminal, now lists the projects your key can see as `workspace / project`. Type part of a name to filter, then a number to pick it. It works for a key, `--oidc-helper`, `--login-issuer` (after `qrtx tracker login`) and `--keyless`, and writes nothing until you pick. If the list cannot be fetched, setup says why and asks for the id as before. Run `qrtx plugin update` to get the `list_places` op in `qrtx-tracker-kaneo`.

- **Fetch the login client secret with a command** (change `login-client-secret-command`): `login.yaml` takes a new `client_secret_command`, a shell command that prints the OAuth client JSON or a one-line secret (for example `gcloud secrets versions access latest --secret=kaneo-iap-client --project=<project>`). qrtx runs it at `qrtx tracker login`, at token refresh and at logout, keeps the output in memory only and never writes it to a file, the keychain or a message. It is used instead of `client_secret_file` or `client_secret_env`, not with them. `qrtx tracker setup kaneo ... --login-google-iap --oauth-client-command "<cmd>"` writes it, taking the client id from the JSON the command prints, so a new PC with only `gcloud` signed in needs no copied file. Update qrtx on every machine before adding `client_secret_command` to its `login.yaml`: an older core refuses the whole file. A hook or the sync daemon may not have your program on `PATH`; use its full path in the command. See `docs/providers.md`.

## v0.11.46 — 2026-12-17

### Changed

- A push to `main` no longer repeats the `test`, `e2e` and `keychain` jobs that the pull request already ran; it runs `race`, `fuzz` and the changelog check. This saves three test jobs, two e2e jobs and three keychain jobs (one each on macOS, Windows and Linux) per merge. Two pull requests that merge cleanly but break each other now show up in `race` on `main` rather than in `test`.

- Animated WebP encoding (`qrtx docs gen`) is faster: each frame is copied onto the canvas as a straight copy of its palette indexes, not through a colour lookup per pixel, when the palette allows it (no colour twice, the same palette in every frame), which the renderer's palettes do. A benchmark of the four step flow went from about 296 ms to 192 ms per encode (median of four alternating runs), and from about 5.5 s to 3.7 s of CPU for the whole benchmark process. The files written are byte for byte the same as before; any other palette keeps the old path (change `webp-frame-prep`).

## v0.11.45 — 2026-12-16

### Changed

- **Animated diagram images draw about four times faster** (change `gif-render-speed`): the GIF, APNG and WebP renderer filled every rounded rectangle one pixel at a time and searched the whole palette for every pixel of text. It now fills rectangles by rows and remembers the palette answers for the frame it is drawing. Drawing the frames of an eight step flow took 2.12 s of CPU before and 0.56 s after (3.8 times, median of six alternating runs on one machine). The files written are byte for byte the same: the frames of the test diagrams and the encoded GIF, APNG and WebP are pinned by hash in `TestGIFFramesPinned`. The encoders (WebP frame preparation in particular) are now most of what is left and are not changed here.

## v0.11.44 — 2026-12-16

### Added

- **Animation by default** (change `docs-animate-config`): `docs.animate` in `.sdd.yaml`, a list of `local`, `wiki`, `gif`, `apng` and `webp`, makes `qrtx docs gen`, the publish at archive and `docs publish --retry` animate without flags. Flags add to the list, `docs gen --no-animate` leaves it out, and a bad value is reported by its key. `docs/config.md` now lists it and `docs.default_diagram`.

- **Animated GIFs of the diagrams** (change `docs-gif-animation`): `qrtx docs gen --gif` draws an animated GIF for each flow that has steps, in pure Go with no Chrome, ImageMagick or ffmpeg. Each step lights its wire and boxes in turn with the timing of the animated SVG; the architecture view and flows of more than 100 steps play as running dashes. The wiki page embeds the GIF in place of the SVG picture as a markdown image whose title lists the steps, so hovering it shows them; the SVG asset, the draw.io link and the Mermaid block stay. Files go to `docs/generated/anim/` and to the wiki as `generated/<name>.gif` unless `--local-only`. A GIF over 512 KiB (`--anim-max-kb <KiB>`) is redrawn at 75% and 50%, then skipped with a warning and the SVG stays. Without the flag the output is unchanged.

- **APNG and animated WebP** (change `docs-gif-animation`): `docs gen --apng` and `--webp` draw the same frames as an animated PNG (written over `image/png`, no new module) and as a lossless animated WebP (pure Go, with `github.com/HugoSmits86/nativewebp`). The three flags can be combined; each format has its own file and its own `--anim-max-kb` check, and the wiki page embeds the one named first. A format that fails costs a warning, not the run.

- **Animated images of sequence diagrams** (change `docs-gif-animation`): with `--gif`, `--apng` or `--webp` a sequence diagram also gets an animated image in which message *i* is lit in frame *i*, embedded on the wiki page with the numbered messages as its hover title. Use-case and C4 diagrams have no steps and get none.

- **"Animated copy" link on the local pages** (change `docs-gif-html-link`): after `qrtx docs gen --gif`, `--apng` or `--webp`, the HTML view of each flow or sequence that got an animated image links to it under `anim/`. The page still loads no image, and a page without an image flag is unchanged.

- **Sign in to Kaneo behind Google IAP with `qrtx tracker login`** (change `kaneo-iap-builtin-login`): `qrtx tracker setup kaneo --url … --project … --login-google-iap --oauth-client <file> --yes` writes the whole binding (a Google login with `as: gateway` in `login.yaml`, and the host `keyless` in `credentials.yaml`), `qrtx tracker login <host>` signs in with the shared Desktop OAuth client and prints the Google account, and the minted ID token goes in `Proxy-Authorization`. It replaces the `iap-token.py` helper, which kept its refresh token in a plain file off macOS; the refresh token now lives only in the OS keychain on every OS. `login.yaml` takes a new `client_secret_file` (an OAuth client JSON or a one-line file, `~`, `$HOME` and `%USERPROFILE%` expand), used instead of `client_secret_env`, and Google's sign-in now asks for offline access and accepts both spellings of its issuer. A new-PC walk-through for macOS, Linux and Windows, and a note on sharing and rotating the client secret, are in `docs/providers.md`. Update qrtx on every machine before adding `client_secret_file` to its `login.yaml`: an older core refuses the whole file. Nothing here runs against real Google in CI; run `qrtx tracker login` once on a new machine.
- **`qrtx tracker check --read-only`** (change `kaneo-iap-builtin-login`): checks capabilities and the list without creating, updating or transitioning anything on any backend; it cannot be combined with `--allow-writes`.
- **`~`, `$HOME` and `%USERPROFILE%` in `oidc.yaml` helper arguments** (change `kaneo-iap-builtin-login`): they expand to your home directory when the helper runs, so one `oidc.yaml` works on every OS; other variables stay literal.
- **A real-keychain CI job on Linux, macOS and Windows** (change `kaneo-iap-builtin-login`): one round-trip test of the OS credential store, the only Windows job while the full Windows matrix stays off.

### Changed

- **A login with no keychain says what that OS needs** (change `kaneo-iap-builtin-login`): the refusal names a Secret Service on Linux, an unlocked login keychain on macOS, or Credential Manager on Windows, and still points to a `helper` or `source` binding; nothing is written to a file.

### Fixed

- **The `race` job on `main` no longer times out** (change `race-job-timeout`): `go test -race ./...` ran past Go's ten minute limit in `src/core` and `src/core/cli` since the animated diagram images arrived, which failed `ci` on every push to `main` and so stopped `release-tag` from tagging. The job now runs every other package under `-race` in full, and in those two packages only the tests of the places that start goroutines or share state (the sync daemon, tracker executor, login, stored index, constitution queue and plugin installer). The single-goroutine rest, image encoding included, still runs without `-race` on every pull request.

- **No console windows flashing on Windows** (change `windows-hide-console-windows`, issue #216): the `qrtx sync serve` daemon and the other detached helpers (the plugin updater, the telemetry daemon) now start with a hidden console instead of none, so the `git` calls they run no longer open a window each. The git calls on the daemon's tick also ask for no window. Run `qrtx sync stop` once, so the next heartbeat starts the daemon with the new flags.
- **Hooks no longer open a window on Windows** (change `windows-hide-console-windows`, issue #216): `qrtx install`, `qrtx skills install --hooks [--global]` and `qrtx telemetry enable` build a small launcher, `qrtx-hook.exe`, with `go build` into the plugin directory, and write the hook commands to call it. It runs qrtx under a hidden console and passes stdin, stdout and the exit code through. Older plain `qrtx` hooks are rewritten to it in place, so each event still runs once. Existing users run `qrtx install` once: self-update, `skills refresh` and `install --heal` never build it. If the build fails (no Go on `PATH`) the install says so and keeps the plain `qrtx` hooks. To go back, run `qrtx install` with a qrtx from before this change; it does not know the launcher form, so remove the `qrtx-hook.exe` hook entries from `~/.claude/settings.json` by hand first.

## v0.11.43 — 2026-12-12

### Added

- **Gap check recorded in the plan** (change `propose-gap-check`): after the first `qrtx change finish-propose`, the propose skill has the agent write a `## Gaps` section (`- G1 <section> <finding> → applied|deferred|none`, or `- None: <what was checked>`). `finish-propose` checks that format and prints `gap check not recorded` for a plan without the section (not for the simple band); plans without it still pass.

## v0.11.42 — 2026-12-11

### Added

- **`docs gen` options and a report** (change `docs-gen-output-fixes`): `qrtx docs gen --local-only` writes `docs/generated` and the docs state and leaves the wiki alone; `--open` opens each page in the browser; on a terminal `docs gen` asks which diagram a page with several opens on and remembers the answer in the docs state (`--default-diagram <page>=<view id>` sets it without asking, and `docs.default_diagram` in `.sdd.yaml` is a hand-written choice that `docs gen` only reads). After a run it prints one line per page with its path, size, number of diagrams and `file://` address. `qrtx version` and `qrtx --version` print the version. `docs lint` lists the participants and messages of a sequence spec, and its help shows where `terms` goes. The sdd skills tell an agent to check diagrams with `docs gen --local-only` and to show the user the files.

### Fixed

- **Generated pages** (change `docs-gen-output-fixes`): the page heading no longer reads `%!s(MISSING)` and the pulse keyframes of `--animate-local` pages keep their percent signs, because the page head is no longer a format string. A scenario viewer fits its graph when the page loads, when it becomes visible and when its box is resized, takes the height of its graph instead of a fixed 560 pixels, keeps the box of an edge label inside the picture, and shows scenario text up to 120 characters whole (cut at a word, not at 60). The Mermaid of a scenario with a backtick or parentheses in its text parses: backticks become quotes and an edge label with brackets or parentheses is quoted.

## v0.11.41 — 2026-12-11

### Added

- **`qrtx install` and `qrtx remove`** (change `qrtx-install-remove`): `qrtx install` puts the three sdd skills, the sync hooks and a plan-with-qrtx block in the Claude Code config dir (`$CLAUDE_CONFIG_DIR`, else `~/.claude`), backing up each file it changes; run it again to repair or refresh. `qrtx install --check` changes nothing and exits non-zero when something is missing, and `--dry-run` prints what would change. `qrtx remove` takes out only what qrtx owns and leaves every other hook, setting and skill alone, including legacy `sdd` hooks.

## v0.11.40 — 2026-12-10

### Changed

- **`run-validate` and `evidence record` run one plain command** (change `validate-allowlist-strict`): the allowlist used to test only the start of the line, so `go test ./x; touch file` and `X=$(cmd) go test ./x` ran the second command too. A command with `;`, `&&`, `||`, `|`, `&`, a redirect or a newline outside quotes, or a `$(...)`, backtick or process substitution outside single quotes, or a quote left open, is now refused and nothing in it runs. The message names the operator; put each command on its own Validate line. `-run 'A|B'` and a leading `FOO=1` still work, `QRTX_RUN_VALIDATE=1` still runs anything, and a refusal prints a leading `NAME=value` as `NAME=<value>`. See `docs/config.md`.

## v0.11.39 — 2026-12-10

### Added

- **Evidence shown in the feature files and the wiki** (change `wiki-evidence-links`): `qrtx docs features` tags a scenario that has evidence with `@evidence-pass` or `@evidence-fail`, adds `@evidence-stale` when its text changed since the recording, and `@evidence-unreadable` for a broken evidence file; a scenario with none keeps its tags. `qrtx docs gen` adds an `Evidence:` line under each scenario of `generated/bdd-<slug>.md` (and its HTML page) with the result, `stale` and a screenshot count. Recording evidence now makes `docs features --check` fail until `docs features` is run again. See `docs/tracker-protocol.md`.

- **Shared rules for several repositories** (change `workspace-constitution-hub`): a `workspace:` block in `.sdd.yaml` makes qrtx read a lock file in the repo (`sdd/workspace-constitution.lock.md`) as a second constitution. Its rules are named `<name>/Rule N`, and plans cite them that way; `finish-propose` fails when the lock is missing and warns when a lock with a header was edited by hand or is stale. See `docs/workspace-lock.md`.

### Fixed

- **Rule citations pick the longest name**: when a plan's Constitution line matched several rules, the choice compared the rule's full title length instead of the matched name's, so a longer name did not always win.

## v0.11.38 — 2026-12-10

### Added

- **Test results and screenshots per scenario, kept in git** (change `test-evidence`): `qrtx evidence record --change <slug> --scenario S1 -- <command>` runs a command and writes `sdd/changes/<slug>/evidence/S1.json` (the command, exit status, base commit and pass or fail; never the output or a time), `qrtx evidence attach` stores a PNG, JPEG, GIF or WebP screenshot of at most 2 MiB (`evidence_max_bytes` in `.sdd.yaml`), and `qrtx evidence list [--change <slug>] [--json]` shows each scenario's result, whether its text changed since (`stale`) and its screenshots, for active and archived changes. `change run-validate` records the Validate lines it runs that say `covers S<n>`. The evidence moves with the change when it is archived. See `docs/tracker-protocol.md`.

## v0.11.37 — 2026-12-10

### Added

- **`qrtx update` brings every project up to date** (change `sync-projects`): it refreshes the sdd skills already installed in a project, asks about each `.sdd.yaml` option not set yet, and updates the plugins once. `qrtx update --all` covers every project qrtx remembers (added by `init`, `skills install`, `skills refresh` and `update`), `--list` shows which are behind, and `--dry-run` writes nothing. After a foreground `self-update`, one line says how many other projects are behind.

### Changed

- **`skills refresh` writes through a symlinked skill that stays inside the project** (change `sync-projects`): a link that leads outside the project, or nowhere, is skipped with the reason. The stamp is now rewritten only when it changes.

## v0.11.36 — 2026-12-09

### Added

- **Sync the base before a PR** (change `sync-base-before-pr-and-defer-questions`): set `pr_sync: rebase` or `merge` in `.sdd.yaml`, then run `qrtx change sync-base` to fetch origin and bring the branch up to date with the default branch. A conflict stops with the files listed; fix them, finish in git and run it again. The `sdd-archive` skill runs it after the archive commit, and the constitution gains Rule 9. The default is `off`.
- **Defer a question to the tasklist** (change `sync-base-before-pr-and-defer-questions`): `qrtx change defer --change <slug> <question>` adds an unchecked `ask later:` task. `qrtx change status` lists it, and `finish-apply` and `archive` do not pass until it is answered and ticked. The sdd skills offer it when a question needs an answer. Run `qrtx skills install --force` to pick up the new skill text.

### Changed

- **`skills refresh` asks about `pr_sync`** (change `pr-sync-in-skills-refresh`): when `.sdd.yaml` does not set it, `qrtx skills refresh` now asks whether to bring the branch up to date with the default branch before a PR (`off`, `rebase` or `merge`; a blank answer is `off`) and appends the answer. Run `qrtx skills refresh` to be asked.

## v0.11.35 — 2026-12-09

### Changed

- **Tracker protocol doc describes the shipped Gherkin export** (change `gherkin-docs-current`): `docs/tracker-protocol.md` no longer calls `qrtx docs features` planned, and shows the tags it really writes (`@S<n>`, `@Q<n>`). Test-result and screenshot evidence is still planned.

## v0.11.34 — 2026-12-09

### Added

- **One PR or one per phase** (change `pr-mode`): set `pr_mode: change` (the default) or `pr_mode: phase` in `.sdd.yaml`. `qrtx change propose-context` prints it; `/sdd-propose` plans phases that merge alone in `phase` mode, and `/sdd-apply` opens a PR per phase.

- **Self-update refreshes skills and asks about new options** (change `self-update-refresh`): after an update, or when already up to date, `qrtx self-update` runs `qrtx skills refresh` with the new binary in the current project. It replaces sdd skills that are older untouched copies, keeps ones you edited, and asks about each `.sdd.yaml` option that is not set yet (today `pr_mode`). Run `qrtx skills refresh` yourself any time; `--no-prompt` only lists what is missing.

## v0.11.33 — 2026-12-09

### Changed

- **The secret scan now covers plan-only pull requests** (change `secrets-sdd-prs`): the `gitleaks` scan moved from a job of `ci` to its own `secrets` workflow, which has no path filter, so a pull request that touches only `sdd/` is scanned too.

## v0.11.32 — 2026-12-09

### Added

- **`qrtx tracker next`** (change `tracker-next-task`): prints the open issue to do next, or the first `--count <n>`: not started, not a phase or domain parent, not blocked by an open issue, not assigned and not claimed by another live session in this project, highest priority first. `--session <id>` (or `QRTX_SESSION`) names you so your own claim does not hide an issue; `--json` prints the `tracker list --json` shape. It adds no write of its own. An empty queue exits 0 and says `no ready task` on stderr; a tracker that cannot be read exits non-zero. `/sdd-propose` with no argument offers that issue and claims it only after you say yes.

### Fixed

- **Flow badges stay clear of boxes** (change `flow-badges-repeated-step`): when a step is repeated between two boxes too close for its badge, the badge is now hung above or below the wire clear of every box and below the title, instead of sometimes landing inside a box. Flows that did not need this keep the same SVG.

## v0.11.31 — 2026-12-09

### Changed

- **Wider retrieval bench** (change `rank-bench-wider`): `rank_bench` has 52 rows (the 10 old ones first) and a cost column. Under a rule fixed before the run, graph and `fill` found the same 75 edited files in the top 3 as ranked-only, `replace` 69, hash embeddings 64 and 63, so all stay off (model embeddings were not measured: no server). No shipped behaviour changed.

## v0.11.30 — 2026-12-09

### Changed

- **First bearer-probe result recorded** (change `kaneo-verify-run1`): Kaneo 2.50.0 behind an identity proxy is `rejected` for an IdP token, so the docs still say Kaneo does not accept one. The Kaneo runbook now has a control step (send the token to `/api/auth/get-session`) so a proxy-served pass is not read as `accepted`.


## v0.11.29 — 2026-12-09

### Added

- **Names on diagram nodes** (change `docs-a11y-batch`): on the local docs page every node of a flow, sequence, use case and C4 diagram has an accessible name equal to its full label (a C4 node adds its type line); a node that opens a diagram is still named `Open <title>`. The wiki and standalone SVG are unchanged.

### Changed

- **C4 container text and decorative strokes** (change `docs-a11y-batch`): the text in a C4 container box is now dark (5.11 to 1 on its blue, was 3.49 with white), the fills are unchanged. Sequence lifelines and the use case boundary read 3.75 to 1 on the dark background (was 2.36) through a new `deco` theme colour, and stay the same on light. Run `qrtx docs gen` to regenerate.

## v0.11.28 — 2026-12-09

### Added

- **Kaneo behind Google SSO with no key on your machine** (change `kaneo-iap-key-proxy`): `qrtx-kaneo-proxy` checks Google IAP's signed header and adds one shared Kaneo key, and `qrtx tracker setup kaneo … --keyless` binds a host that takes only a gateway identity. Run `qrtx self-update` and `qrtx plugin update` on every machine before editing `credentials.yaml`. See `docs/kaneo-sso.md`.
- **One standard place for credentials** (Rule 8 in `sdd/constitution.md`, `docs/secrets.md`): `token_keychain` binds a key stored in the OS keychain with `qrtx tracker secret set <name>` (hidden prompt or stdin, never a flag), a binding may carry `owner`, `expires` and `rotated`, and `qrtx tracker check` warns before a key expires. CI now runs `gitleaks`.

### Changed

- **Plugins no longer get your whole environment for a `token_command` host.** qrtx runs the command itself and sends only the token, `capabilities` runs no command, and a 401 on a `token_command` value is replayed once with a fresh run. A plugin built before this change fails `capabilities` with an `auth` hint to run `qrtx plugin update`.
- **Credential files are written 0600 in a 0700 directory** through one routine (`credentials.yaml`, `oidc.yaml`, `login.yaml` and the tracker outbox); a failing `token_command` shows only its first stderr line (200 characters); an OIDC helper's arguments are no longer printed; `go list` and `go install` for plugins start with an allowlisted environment; the Planka example uses password authentication.

## v0.11.27 — 2026-12-08

### Fixed

- **`qrtx self-update` no longer misses a fresh release** (change `self-update-direct-lookup`): the public Go proxy caches `@latest` and lags a new tag by about ten minutes, so `qrtx self-update` and `--check` said "up to date" right after a release. The lookup now asks the origin first (`GOPROXY=direct`) and falls back to your own proxy setting when the origin cannot be reached; `go install` then uses the same route, so a tag the origin shows is never fetched through a proxy that has not seen it yet. A binary older than this release still has the old lookup: update it once with `GOPROXY=direct qrtx self-update`.

## v0.11.26 — 2026-12-07

### Changed

- **Step diagrams: straight arrows, a 15 px gap, a bouncing head.** An arrow in a flow picture is a straight line unless a box stands in its way, and only then a curve. Each arrow keeps 15 px clear of the box it leaves and the box it meets (less when the boxes are too close to leave a readable arrow); the columns are 90 px apart (the picture is 1110 px wide, was 1000) so a neighbour's arrow still has room for its badge and head. The head is its own shape: in the animated wiki SVG and with `--animate-local` it bounces when its step plays, and `prefers-reduced-motion` turns that off. The layered, C4, use-case and sequence pictures are unchanged.

- **Every box of a generated wiki diagram is reachable.** A wiki shows each flow as an image, so the boxes a flow's picture dims could not be clicked, and only boxes that open another diagram had a link. Each flow of a page now has a heading (`#### <flow title>`, so it has an anchor), and under each picture a `_Not in this flow:_` line links every dimmed box to the diagram it opens or, otherwise, to the first flow that uses it. A box no flow uses is named without a link. The anchors of the page are numbered with the flow headings counted, as GitHub numbers repeats. The local HTML pages are unchanged.

## v0.11.25 — 2026-12-07

### Added

- **GitHub Wiki as a wiki provider** (`docs.wiki.driver: github`): `qrtx-wiki-github` publishes the generated docs to a repository's own GitHub Wiki. A GitHub Wiki is a git repository (`<repo>.wiki.git`), so the plugin keeps a cached clone, commits each write and pushes fast-forward only; a rejected push re-reads the remote and returns `conflict` when the file changed, so two publishers never overwrite each other. The version is the file's git blob id. A page `generated/x.md` is the file of that name, so it shows in the GitHub UI, assets go under `assets/`, and hand-written pages are never changed (a valid one such as `Home.md` is listed; `_Sidebar.md` is skipped). GitHub flattens page URLs (`generated/x.md` is `/wiki/x`), so links between generated pages are stored as `x#anchor` and restored when read; SVG images and Mermaid blocks render as written (checked on a real wiki). Config is `repo` (or `remote`) and `branch`; credentials are your own git setup (ssh agent, credential helper), a `remote` with a password is refused. Install with `qrtx plugin install wiki-github`. A wiki plugin now also receives `SSH_AUTH_SOCK` and `GIT_*` from the environment (tokens are still not passed). The conformance suite gained `RunWith` options for a store that is slow per write.

## v0.11.24 — 2026-12-07

### Added

- **A card for every change, made when the change begins** (change `auto-card-all-backends`): on a hosted tracker, `qrtx change new <slug>` now creates the card, links it under `issues:` and starts it, and `qrtx change finish-propose` does the same for a change that has none, so the board shows To Do → In Progress → In Review → Done without `qrtx tracker card`. The file backend, `tracker.auto_card: false`, a change that already links an issue and a slug whose card is finished make no card, and a tracker that is down only warns (`qrtx tracker card <slug>` retries). The Kaneo, Planka, Jira and GitHub plugins each have a test of the whole flow against their fake API.

### Changed

- **GitHub refuses `tracker.review_status`** (change `auto-card-all-backends`): a GitHub issue has no status to hold a review stage, so the setting used to behave as "started". `qrtx tracker setup` and `qrtx tracker check` now stop with a message saying so; remove the line to carry on.
- **`/sdd-propose` no longer runs `qrtx tracker card` first** (change `auto-card-all-backends`): `change new` makes the card, and `tracker card` stays as the retry. Projects with the skills installed keep their old text, which still works; `qrtx init` refreshes it.

## v0.11.23 — 2026-12-07

### Changed

- **The generated architecture pages are a node graph, opening on every package** (change `docs-node-view`): each package diagram is a set of cards with one port per link (inputs on the left, outputs on the right, named by the box at the other end) and a curve per link with no words on the line, and cards can be dragged with their links following. An architecture with several diagrams opens on one graph of every package: compact nodes in a dashed island per namespace, a curve per import, each node opening its diagram. A strip of linked nodes always shows the path from that root to the diagram on screen, and a diagram that is not on screen leaves no heading line on the page. A hand-written diagram can ask for the card style with `"view": "nodes"`. Run `qrtx docs gen` to rewrite the pages; the wiki pages, SVG, markdown, Mermaid and draw.io output are unchanged.

## v0.11.22 — 2026-12-07

### Fixed

- **The words of two arrows no longer lie over one another on the local docs pages**: where two arrows share a gap (for example one each way between two boxes) the words are tried further out from the line, and when no free place is left they take the one that covers the least. `qrtx docs gen` rewrites the pages.

## v0.11.21 — 2026-12-07

### Changed

- **Local docs pages show one picture per diagram, with no line over a box, status icons and explained ids** (change `docs-journey-clarity`): a spec with flows is drawn as one picture instead of a tab per flow, and an arrow whose curve would cross a box is routed through the gaps between boxes. A box carries an icon for its `status` (built, proposed, gap, ask), set on the node or read from a tag word in its label. A spec may carry `terms` (id to sentence) and a node a `detail`: hovering or tapping a box fills a card under the picture, and the wiki markdown lists the terms. `docs gen` warns about an id such as `D8` or `OQ-17` that a box mentions with no entry in `terms`; qrtx does not guess what it means. The words of an arrow keep 10 pixels clear of boxes and other words and sit beside their line, lines that share a gap stay 10 pixels apart, and a **Labels: boxed / plain** button in the page header draws the words without their box. Run `qrtx docs gen` to rewrite the pages.

- **The generated architecture pages are a node graph** (change `docs-node-view`): each package is a card with one port per link (inputs on the left, outputs on the right, named by the box at the other end), and each link is a curve from port to port with no words on the line, so the import counts no longer pile up between columns. Cards can be dragged and their links follow. A hand-written diagram can ask for it with `"view": "nodes"`. Run `qrtx docs gen` to rewrite the pages; the wiki SVG, markdown, Mermaid and draw.io output is unchanged.

- **Local docs pages draw the whole journey with its arrows** (change `docs-whole-graph`): each box of a diagram on `docs/generated` shows its whole label and each arrow carries its words on the line, laid out in layers along the arrows, so a multi-flow journey reads end to end in one picture. A diagram spec may list `edges` that belong to no flow. The generated architecture pages draw the imports between packages and between the boxes of an overview (with the import count), leave the shared directory prefix off box labels, and, where a directory of many packages cannot be split by name, group them by place in the import graph (Entry points, Top level, Services, Foundations) instead of alphabetical spans such as `api … calls`. Run `qrtx docs gen` to rewrite the pages; the wiki SVG, markdown and draw.io output of a hand-written spec is unchanged.

## v0.11.20 — 2026-12-07

### Changed

- **`docs gen` reads Go modules below the repository root** (change `docs-nested-go-module`): in a repository with no `go.mod` at the root, such as a web project with its Go module in `workers/dss`, the architecture page now draws the imports and calls between that module's packages, and `--callgraph types` loads each module from its own directory instead of failing with "no package of the module could be loaded". A repository with a root `go.mod` is unchanged. Run `qrtx docs gen` to rewrite the pages.

- **Local docs pages are simpler to read** (change `docs-page-ux`): the pages under `docs/generated` no longer have Back, Up, Diagram or 100% buttons. The breadcrumb links to each diagram you came through and the browser's Back and Forward step through them. A line under the heading says what to click, a flow draws only the boxes it uses (with an All boxes view), the step panel shows one step at a time, and each picture has a text alternative. Generated architecture boxes are named for what they hold, with the package count on a second line, instead of `arch part N`. Run `qrtx docs gen` to rewrite the pages.

## v0.11.19 — 2026-12-07

### Added

- **Read-only docs preview for planning** (change `docs-preview-readonly`): `qrtx docs preview` lists the pages `docs gen` would write, prints one page (`--page`, Mermaid blocks cut to 40 lines unless `--full`) or one diagram (`--diagram <id>`), and renders a spec you are drafting (`--spec <file|->`), and it writes nothing. `qrtx docs lint` reads a spec from stdin (`-`) and takes `--hand` for the hand-written limits. The `/sdd-propose` skill lists the commands that are safe while planning and the ones that write. To get it, update the binary with `qrtx self-update` once released, then run `qrtx skills install --force` to refresh the installed skill text.

- **Kaneo bearer probe and results table** (change `kaneo-bearer-oidc-verify`): `examples/kaneo/README.md` has a "Verify a bearer route" runbook that uses `qrtx tracker check` to find out whether a Kaneo accepts an IdP-issued token and as which user, and `docs/providers.md` has an empty "Verified against" table. No run is recorded yet, so the docs still say a stock Kaneo does not accept a token.

### Fixed

- `qrtx docs status` no longer creates the wiki folder when it does not exist yet.

## v0.11.18 — 2026-12-06

### Added

- **Token exchange for a login host** (change `login-audience-exchange`): a `login.yaml` host can carry `exchange: {audience: A}` (or `qrtx tracker setup … --login-exchange-audience A [--login-exchange-resource R]`) so core trades the fresh ID token for a token of audience `A` through RFC 8693 and hands that token to the plugin (as the bearer, or with `as: gateway`). A failed exchange keeps the login usable. Update core on a machine before writing `exchange` there: an older core refuses a `login.yaml` that holds the key.

### Changed

- **Kaneo bearer route documented** (change `kaneo-bearer-oidc`): `docs/providers.md` now lists what a Kaneo must accept before a verified OIDC token works (the upstream requirement) and shows the signed-in `login.yaml` route for Kaneo beside the helper route. Stock Kaneo still needs the gateway route. No behaviour changes.

## v0.11.17 — 2026-12-06

### Added

- **`docs gen --animate-wiki` animates the Mermaid graph of each flow** (change `docs-mermaid-animation`): each edge of the flowchart under a flow image gets an id (`E1`, `E2`, …) and `animate: true`, so the edges move in the wiki. It needs a wiki that renders Mermaid 11.4 or later (the version it was checked on; older 11.x is untested), and `docs gen` warns about that. The flag is off by default, is not remembered by the next run, and changes only the flow Mermaid; sequence diagrams are unchanged. Regenerate with `qrtx docs gen --animate-wiki`.

### Fixed

- **A node named `end` no longer breaks the Mermaid graph of a flow** (change `docs-mermaid-animation`): `end` is a reserved word in a Mermaid flowchart, so a spec with that node id drew nothing in the wiki. Such an id (and `graph`, `class`, `style` and the other keywords) is now written with an `n_` prefix in the node line and in every edge; the label is unchanged.

## v0.11.16 — 2026-12-06

### Added

- **A pull request checks its changelog fragments** (change `changelog-ci-check`): the `ci` workflow has a `changelog` job that runs `scripts/changelog-collect.sh --check`. A fragment that is empty, has no `### ` heading, holds a `## ` line or has no bullet now fails the pull request with the file named, where it used to stop the release of main. The job writes nothing, and a pull request with no fragment passes. A test fails if the job is removed from `ci.yml`.

- **Login token as a gateway identity** (change `login-gateway`): a `login.yaml` host can set `as: gateway` (or `qrtx tracker setup … --login-as gateway`) so the signed-in token goes in `Proxy-Authorization` while the plugin keeps its own tracker key. Run `qrtx tracker login <host>` after binding.

### Fixed

- **Gateway-only credentials refresh on a 401** (change `login-gateway`): a request refused with 401 while the credential carried only a gateway identity (including an `oidc.yaml` `gateway:` without a bearer) now makes core refresh and replay once. Run `qrtx plugin update` to pick up the kit side.

## v0.11.15 — 2026-12-06

### Added

- **Local embeddings for `Semantic`, measured and left off** (change `local-embeddings`): `StoredIndex.Semantic` now answers from vectors kept in a `vecs` table of `.qrtx/index.db` (no schema version change) when an `Embedder` is installed with `SetEmbedder` (the `qrtx` binary installs none): a built-in hashed embedder or a client for a loopback OpenAI-compatible server, which only the bench builds (it reads `QRTX_EMBED_URL`, `QRTX_EMBED_MODEL`, `QRTX_EMBED_MAX`). `collectCodeHits` can use it in the ranked step (`embedMode` `replace` or `fuse`). The `rank_bench` rule gave `off`: edited files in the top 3 were off 13, hash-replace 11, hash-fuse 13, model-replace 14 (bge-small-en-v1.5 Q8), model-fuse 11, of 61, and none reached the +3 margin. `embedMode` stays `off`, the `qrtx` binary installs no embedder, and nothing changes for a user.

## v0.11.14 — 2026-12-06

### Added

- **The change workflow page drills down into the commands** (change `docs-qrtx-process-flow`): on the generated **Change workflow** diagram, `/sdd-propose`, `/sdd-apply` and `/sdd-archive` open a diagram each (`Propose: the commands`, `Apply: the commands`, `Archive: the commands`) listing the `qrtx` commands the skill runs, in order, each box pointing at its source file. The wiki lists the links under the diagram. A test checks every `qrtx change` and `qrtx sync` command these diagrams name against the CLI usage. `docs/diagrams.md` gains a "Drawing a process" section with a two-file skeleton for a process of your own. Regenerate with `qrtx docs gen`.

- **`qrtx tracker login` and `logout`** (change `tracker-login-pkce`): sign in to a tracker host through your company's SSO when no helper exists for it. Bind the host in the new `login.yaml` (`qrtx tracker setup <backend> ... --login-issuer <url> --login-client-id <id>`), then run `qrtx tracker login <host>`. It works with any OIDC issuer (authorization code with PKCE on a loopback listener); the refresh token stays only in the OS keychain, read only by core, and plugins get only a short-lived token. Only `login` opens a browser; check, sync and hooks refresh silently or fail with an `auth` error naming `qrtx tracker login <host>`. `logout` removes the entry and revokes it at the issuer. Google, a locked keychain read from a daemon and issuers that pin the redirect port are unverified (see `docs/providers.md`).

### Changed

- **Snippet compression for `code_hits` closed** (change `code-hits-compression`): `propose-context` prints each hit as path, line and source with no snippet (`code_hits` is 62 of 959 bytes of its JSON), so there is nothing to compress and a new snippet could only add tokens. No behaviour changes. The reasoning and the condition that reopens it are in `docs/embedding.md` and the archived plan `sdd/changes/archive/2026-12-06-code-hits-compression`.

## v0.11.13 — 2026-12-06

### Added

- **`↑ Up` button on drill-down diagram pages** (change `docs-drilldown-up-button`): the bar at the top of `docs/generated/*.html` goes to the diagram that opens the current one, even when you arrived from a link with no trail. `Alt+↑` does the same. Run `qrtx docs gen` to get it.

## v0.11.12 — 2026-12-06

### Added

- **A package box opens the files of the package** (change `docs-code-level-drilldown`): in the generated architecture, a package box opens a code diagram with one box per non-test Go file, labelled `(n) file.go` with `n` its exported top-level names, and no wires. A package of more than 12 files shows 11 boxes and an `N more files` box. `docs gen` draws these for the 60 most imported packages (ties by path), says how many it left out, and lists the links in the wiki under the architecture diagram. A package whose files do not parse no longer stops `docs gen`: it stays in the diagram with a warning and gets no code diagram. Regenerate with `qrtx docs gen`; the architecture page and its wiki page grow by the code diagrams.

### Fixed

- **`docs gen` no longer stops on two directories that differ only by `-`, `_` or `.`** (change `docs-code-level-drilldown`): `src/core-cli` and `src/core_cli` gave their boxes the same id and the run ended with `duplicate node id`; the boxes now get a numeric suffix. A file whose import block does not parse costs only its own imports and is named in a warning, where it used to stop the whole run.

## v0.11.11 — 2026-12-06

### Added

- **File reference graph in the stored index, switched off** (change `file-symbol-graph`): `.qrtx/index.db` now keeps each file's unresolved references beside its definitions (schema version 2; a version-1 index is dropped and rebuilt on the first lookup, and an older `qrtx` that meets version 2 falls back to `TextIndex` with one warning). `StoredIndex.Related` returns the callers and callees of the files a query names, one hop, hub names (defined in more than 3 files) making no edge. It stays off: the pre-registered `rank_bench` rule gave `stop`, because `collectCodeHits` never calls `Related` on the bench rows, so `Related` returns nothing until a later change makes it reachable. `QRTX_RANK_BENCH=1 go test ./src/core -run TestStoredGraphBench` reruns the column.

- **Graph neighbours of ranked hits, switched off** (change `graph-reachable-from-propose`): `StoredIndex.Neighbours(project, seeds, exclude, limit)` answers the callers and callees of given files through the new optional `NeighbourIndex` interface, and `collectCodeHits` can use it to fill empty slots (`fill`) or replace the third hit (`replace`) through `graphSlots`. It stays `off`: the pre-registered rule gave `off` (edited files in the top 3 of 61: off 13, fill 13, replace 12; `replace` lost one on a row). `QRTX_RANK_BENCH=1 go test ./src/core -run TestGraphSlotsBench` reruns the column. Behaviour is unchanged.

- **Light and dark sequence, use case and C4 diagrams, with hover** (change `docs-gen-style-kinds`): the wiki SVG of these three kinds carries a light palette under `prefers-color-scheme: light` and keeps its dark colours as attributes; on the local page the Light / dark button recolours them, and pointing at or tabbing to a node highlights it and the wires that touch it. C4 box fills keep their C4 colours. The page rules for the current step, focus and the Opens hover now reach ovals and stick figures too.

- **`docs status --graph`** (change `docs-status-callgraph`): prints a Mermaid flowchart of the packages that call each other, after the usual status lines, with no docs state and no write. At most 60 edges are drawn, the ones into the most imported packages first, and the output says how many edges and how many packages without calls were left out. `docs status` without the flag is unchanged.

### Changed

- **Changelog entries are fragment files** (change `changelog-fragments`): a pull request adds `changelog.d/<slug>.md`, starting with a `### Added`, `### Changed` or `### Fixed` heading, instead of editing `CHANGELOG.md`, so two open pull requests no longer conflict on `## Unreleased`. When a merge releases, `scripts/release-cut.sh` runs the new `scripts/changelog-collect.sh`, which folds the fragments and any bullets already under `## Unreleased` into one section per heading and deletes the fragments in the release commit; a bad fragment stops the cut, `--dry-run` included, and names the file. A hand-dated release runs the collector first. Bullets written under `## Unreleased` still release. `finish-apply` no longer asks for a task that names a file under `changelog.d/`. See `changelog.d/README.md`.

- **Rule 4 covers mass edits and renames** (change `edit-tool-mass-edits`): `sdd/constitution.md` and the `sdd-apply` skill now name a proper tool for each job: the Edit tool with `replace_all` for many occurrences in one file, `git mv` for renames, `gopls rename` or `gofmt -r` for a symbol across files, and an exact-pattern `sed` only as its own command with the diff read afterwards.

### Fixed

- **`rank_bench` rows unpack from the repository root** (change `file-symbol-graph`): after the move to `src/`, `git archive` run inside `src/core` archived nothing for a commit from before the move, so `TestRankBench` and `TestStoredIndexParityRankBench` saw empty trees; they now archive from the root.

- **Wiki links, lint and large overviews of drill-down** (change `docs-opens-hardening`): two diagrams of one page with the same title now get their own wiki link (`#payments`, `#payments-1`); `qrtx docs lint` of a file in `sdd/changes/<slug>/diagrams/` resolves each `opens` against the active changes and names the file, diagram and box, skipping a sibling that does not parse; and the tenth and later slices of a directory of 109 packages or more get the id `part10` and not `part:`, which the wiki and `opens` refused.

## v0.11.10 — 2026-12-06

### Fixed

- **No stray `.sdd` folder after a worktree is removed** (change `sync-no-stray-state`): the sync daemon kept using the worktree it was started from, so once that worktree was removed it rebuilt the folder with an empty `.sdd` and exited, stranding the other worktrees' sessions. The state directory is now never created under a root that is not an existing directory (the error names the path), a daemon keeps the state directory it resolved at start, skips live roots that no longer exist, and a failed tick is retried after a tick's sleep. Daemons that are already running keep the old behaviour: run `qrtx sync stop` once after upgrading.

## v0.11.9 — 2026-12-05

### Added

- **Light and dark flow diagrams, and hover** (change `docs-gen-style`): the wiki SVG of a flow now carries a light palette under `prefers-color-scheme: light` and keeps its dark colours as attributes, so a renderer that ignores the style still shows the dark picture; the animation reads its colours from the same custom properties and stays readable on both. On the local page the Light / dark button recolours the diagram with the page, and pointing at a box, or tabbing to it, highlights it and the wires that touch it and dims the rest, without changing the step state. Group and role outlines get a darker variant on the light card. Regenerate with `qrtx docs gen`; the generated architecture, workflow and scenario views are flow diagrams and change too. Sequence and use case diagrams, draw.io and Mermaid are unchanged.

- **Example `docs.llm.command`** (change `docs-llm-example`): `examples/docs-llm/llm.sh` is a shell script that speaks the `docs.llm` protocol, wraps any model command named in `QRTX_LLM_CMD`, and runs in a stub mode (`QRTX_LLM_STUB=1`) with no model so you can check the wiring first. Its README shows the `.sdd.yaml` block and the request and reply shapes, and a test runs it through `docs gen` so it cannot drift.

- **Drill-down between diagrams** (change `docs-diagram-drilldown`): a box of any diagram kind can name another diagram with `opens` (an id, or `<change>/<id>`). On the local page the box opens it on click or Enter, a breadcrumb and a Back button keep the path with each diagram's zoom, and the address names the open diagram; a drag never counts as a click. The wiki lists a link under each diagram, since its SVG holds none. A missing target stops `docs gen` with the file, diagram and box. A spec with no `flows` is now drawn as one picture of its boxes. A split architecture gets an **Architecture overview** with one box per namespace that opens its diagram of packages. See `docs/diagrams.md`.

### Changed

- **Constitution Rule 6** (change `constitution-no-stray-folders`): agents remove the folders they create when their work ends (a worktree folder and any state a hook wrote into it, scratch directories, empty folders), check `git worktree list` and the parent folder before reporting done, and change directory out of a worktree before removing it.

## v0.11.8 — 2026-12-05

### Added

- **C4 diagrams** (change `docs-c4-diagrams`): a hand-written spec can set `kind` to `c4` with a `level` of `context`, `container` or `component`, a list of `elements` (person, system, container, component, with technology, description, `external`, `group` and an optional `boundary`) and `relationships`. It is drawn in the colours of the C4 model: a person with a head and shoulders, grey external elements, dashed frames around the members of a system or container, labelled arrows, and a legend of the types and groups present. It gets one SVG for the wiki and a pan and zoom view on the local page, and `qrtx docs lint` names the file, the diagram and the element or relationship of every error. No Mermaid or draw.io output yet, and boundaries do not nest. See `docs/diagrams.md`.

## v0.11.7 — 2026-12-05

### Changed

- **Source layout** (change `repo-layout-src`): the Go source now lives under `src/`. The core is `src/core` (import path `github.com/millerscout/qrtx/src/core`, was the module root), the binary is `src/qrtx`, each plugin is `src/qrtx-<kind>-<name>` with its provider code in `provider/`, and `src/qrtx-kit` and `src/qrtx-telemetry` are the shared packages. Embedders must change their import path; install with `go install github.com/millerscout/qrtx/src/qrtx@latest` (the old `.../cmd/qrtx` path still works at tags before this one). `qrtx plugin install` falls back to the old `cmd/` path for older tags. The module path and `go.mod` are unchanged.

## v0.11.6 — 2026-12-05

### Fixed

- **Flow diagram layout** (change `docs-gen-flow-layout`): each flow of a diagram is now laid out by its own steps. The nodes it uses sit together in step order (every second row runs right to left) and the others follow dimmed, so wires no longer cross unrelated boxes in a large hand-written spec, and step badges are placed clear of boxes and of each other. A flow that uses at most four nodes in spec order is drawn as before; regenerate with `qrtx docs gen` to pick up the new layout. The draw.io export is unchanged.
- **Race CI job** (change `gorace-plugin-env`): the plugin environment allowlist now passes `GORACE`, so a race-built test binary acting as the plugin no longer sleeps one second at every exit, which had pushed `go test -race ./...` past its time limit on `main`.

### Added

- **Kaneo with OIDC** (change `kaneo-oidc-sso`): the Kaneo plugin now declares the `bearer` scheme, so a host bound with a `helper` or `source` in `oidc.yaml` sends the minted token as `Authorization: Bearer`, and `qrtx tracker setup kaneo --oidc-helper` no longer fails its check for a missing scheme. A token the service keeps refusing now fails with an `auth` error that names the host and the `oidc.yaml` binding, for every plugin; qrtx never falls back to the static key. A stock Kaneo still accepts only its key, so use the gateway route there; both are described in `docs/providers.md` and `examples/kaneo/README.md`. Run `qrtx plugin update` before adding a `helper` binding.

- **Federated tracker credentials** (change `tracker-credentials-federated`, issue #111): a host can be bound in a new `oidc.yaml` (beside `credentials.yaml`, `$QRTX_OIDC`) so qrtx mints a short-lived OIDC token per plugin operation through a helper argv (`qrtx tracker setup ... --oidc-helper gcloud-id-token --audience A`), the GitHub Actions ID-token source or the Google metadata server, keeps it in memory and passes it to the plugin in a new `credential` envelope field. Plugins declare `host`, `cred_scope` and `auth_schemes` in `capabilities` (answered before any credential is resolved); the kit sends a gateway identity in `Proxy-Authorization` beside the tracker key in `Authorization`, and an expired credential is replayed once with a fresh one (`retry_credential`). Plugins released before this change cannot serve an `oidc` host; qrtx says to run `qrtx plugin update`. Existing `token_env` and `token_command` bindings are unchanged. See docs/providers.md and docs/tracker-protocol.md.

### Changed

- **Plugins start with an allowlisted environment** (change `tracker-credentials-federated`): tracker and wiki plugins no longer inherit qrtx's whole environment, so ambient CI identity such as `ACTIONS_ID_TOKEN_REQUEST_TOKEN` does not reach them. They get the base set (`PATH`, `HOME`, `XDG_*`, `APPDATA`, proxy and `SSL_CERT_*` variables), `QRTX_*`, the `env_allow` list in `oidc.yaml` and the bound hosts' `token_env` and `email_env` variables; a host bound with `token_command` keeps the full environment. A plugin or fixture that read another variable needs it in `env_allow`.
- **Credential hardening** (change `tracker-credentials-hardening`, follow-up to `tracker-credentials-federated`): wiki plugins no longer get the full environment because a tracker host uses `token_command`, and they keep `AWS_*`, `GOOGLE_*`, `CLOUDSDK_*` and `AZURE_*` by default so S3 and GCS wikis keep working. A plugin that declares `bearer` or `gateway` but reports no host fails with an auth error naming `qrtx plugin update` instead of silently skipping `oidc.yaml`; an unreported `cred_scope` reads `(none reported)`; a minted token or gateway identity echoed in a plugin error is replaced with `[redacted]`. Docs say that no first-party plugin declares `bearer` and that a plugin must not print a credential.
- **Credential lifetime and stderr** (change `tracker-credentials-followups`): qrtx refuses a minted JWT whose `exp` has passed, and reuses a token with more than a minute left in memory for the same host and scope within one process, so a sync runs the helper once; a `retry_credential` replay or an `auth` refusal mints again, and nothing is written to disk. A minted token or gateway identity in a plugin's stderr is replaced with `[redacted]` line by line (a line over 1 MiB is withheld). A tracker plugin's `capabilities` call no longer gets the full environment because a host uses `token_command`; a plugin that fails it with `auth` is retried once with the full environment.

## v0.11.5 — 2026-12-05

### Added

- **Sequence and use case diagrams** (change `docs-diagram-kinds`): a hand-written spec can set `kind` to `sequence` or `usecase`. A sequence has lifelines, numbered messages, dashed replies and activation bars, and also gets a Mermaid block; a use case has a system boundary, ovals, actors and labelled include and extend arrows. Both use group colours and a legend, pan and zoom on local pages, and make one SVG each. Flow specs are unchanged. See `docs/diagrams.md`.

## v0.11.4 — 2026-12-04

### Added

- **Hand-written diagrams** (change `docs-gen-hand-specs`): `qrtx docs gen` renders every `sdd/changes/<slug>/diagrams/*.json` to wiki SVGs, a draw.io file, a `spec-<slug>` wiki page and a local page, with limits of 48 nodes and 16 flows and a grid that grows by rows. A node can name a `group`, drawn in its own colour with a legend. Local pages can be panned and zoomed, and `--animate-local` animates their arrows. See `docs/diagrams.md`.

## v0.11.3 — 2026-12-04

### Added

- **Core self-update** (change `core-self-update`): `qrtx self-update` installs the latest release over the running binary with `go install`, in the same cgo and tag build mode, and only when the binary sits in the `go install` directory; a failed build or a binary that does not report the new version or start leaves the old one. `qrtx auto notify|on|off|status` sets one mode for qrtx and plugins: by default (`notify`) a command checks the Go module proxy in the background once a day and prints one line when a newer release exists; `on` also installs it and then updates the plugins; `off` stops it, and `QRTX_NO_UPDATE_CHECK=1` stops the check for one environment. It installs from `src/qrtx` with no fallback, so a binary built before the source moved under `src/` reinstalls once with `go install github.com/millerscout/qrtx/src/qrtx@latest`. See [docs/plugins.md](docs/plugins.md).
- **Plugin install** (change `plugin-download`): `qrtx plugin install <name>` builds a first-party tracker or wiki plugin with `go install` at the running qrtx's version and puts it in a plugin directory that the lookup searches after the executable's directories and before `PATH`; `plugin list` shows each plugin's version and marks outdated ones, `plugin update` refreshes them, and `plugin auto on` (off by default) refreshes installed plugins in the background at most once a day. Nothing is fetched otherwise: a missing plugin prints `qrtx plugin install <name>`. See [docs/plugins.md](docs/plugins.md).
- **Optional LLM prose for generated wiki pages** (change `wiki-llm-enrich`): with `docs.llm.command` set in `.sdd.yaml`, `qrtx docs gen` asks that program for prose per generated view and writes it in a separate `<view>-prose` chunk, and the scenario page lists a `Suggested component (LLM)` for scenarios no task maps, only when it names a real package. Replies are cached, a failing command only warns, `docs gen --no-llm` skips it, and the local HTML is unchanged. Off unless configured; see docs/config.md.

## v0.11.2 — 2026-12-04

### Fixed

- **release-tag reads past Unreleased** (change `release-tag-version-heading`): `scripts/release-tag.sh` now takes the first `## ` heading that is not `## Unreleased`, so a dating PR that keeps a fresh `## Unreleased` above `## vX.Y.Z — date` is tagged. It was skipped before, which is why v0.11.0 needed a hand-pushed tag.
## v0.11.1 — 2026-12-04

### Added

- **Draw.io export** (change `docs-gen-drawio`): `qrtx docs gen` now writes one `generated/<spec id>.drawio` wiki asset per diagram spec that has a flow, and each generated page links to it. The file has a page per flow, every node at the SVG's grid position in its role colour on the SVG's dark background (nodes off the flow faded), the full node label with the source path as its tooltip, and the steps as arrows labelled `1`, `2. <step label>` and so on. It is uncompressed XML with ids taken from the spec, so it is byte-identical between runs, holds no link or script, and opens in draw.io for editing; edits are not read back. The wiki media type of `.drawio` is `application/vnd.jgraph.mxfile`. The first `docs gen` after the upgrade rewrites each generated page once, to add the link line.
- **Object-store wikis** (change `wiki-object-store`): `docs.wiki.driver` can now name a plugin. For any driver other than `fs`, qrtx runs `qrtx-wiki-<driver>` once per op over the wiki@v1 envelope, with the `docs.wiki.config` block and a `docs.wiki.timeout` (seconds, default 30). Two plugins ship: `qrtx-wiki-s3` (S3 and S3-compatible stores such as MinIO) and `qrtx-wiki-gcs` (Google Cloud Storage). Writes are conditional in the store itself (`If-None-Match` and `If-Match` on S3, generation preconditions on GCS), so two publishers never overwrite each other silently, and the object's ETag or generation is the page version. Credentials come from the cloud SDK's own chain, never from `.sdd.yaml`. A missing plugin fails the op with the places searched and the `go install github.com/millerscout/qrtx/cmd/qrtx-wiki-<driver>@latest` line, and the publish stays queued. `docs.wiki.mode: pr` works only with `fs`. `docs status` and `docs gen` name the bucket location, and `docs status` prints `wiki: unavailable` instead of stopping when the plugin fails. The AWS and Google storage SDKs are pinned to versions that keep `go 1.24.0`; the `qrtx` binary imports neither. New package `wiki/objstore` holds the shared store and a conformance suite.
- **Wiki pull requests** (change `wiki-pr-drafts`): with `docs.wiki.mode: pr` and a `docs.wiki.root` that git does not ignore, publishing a change (at archive or with `docs publish --retry`) commits the changed pages and assets on a branch `docs/<slug>` in a temporary git worktree, pushes it without force and opens a draft pull request with `gh`, against `docs.wiki.base` or the branch `origin/HEAD` names. Your checkout, index and current branch are untouched. Nothing changed against the base means no branch and no pull request; a failed push or a missing `gh` leaves the publish queued; publishing the same slug again adds a commit to its open pull request, and a closed or merged one gets a fresh `docs/<slug>-<n>` branch. `docs gen` still writes the wiki root locally and, in `pr` mode, does not retry the queue. `docs status` shows `wiki mode:`. Default is `direct`, unchanged.
- **Release on merge** (change `auto-release-on-merge`): a merge that adds a bullet under `## Unreleased` is released by the `release-tag` workflow once `ci` passes: it dates the section as the next patch version, adds a fresh `## Unreleased`, commits `Release vX.Y.Z` to main and pushes it with the tag. A hand-dated heading still tags as before; see CONTRIBUTING.md, Releasing.

## v0.11.0 — 2026-12-04

### Added

- **Call-based architecture flows** (change `docs-gen-callgraph`): a flow of the architecture view now follows the calls between packages, each step labelled with the function called (`calls Run`), and falls back to the import chain when a flow has no call. By default `docs gen` reads source only (the `syntactic` finder: package-qualified calls, no build needed, misses calls through methods and interfaces; a file with a syntax error is skipped with a warning). About once a month, or with `docs gen --callgraph types`, it runs the `type-checked` finder instead, which sees methods and interfaces and needs a module the go command can load; if that fails, `docs gen` falls back to the default finder and says why, and the failed run counts toward the window. The page names the finder and carries no date; `docs status` shows the last type-checked run and when the next is due. `.sdd.yaml` gains `docs.callgraph.auto` (`on` or `off`) and `docs.callgraph.window_days` (default 30). Adds the `golang.org/x/tools` module, used only by the type-checked finder.
- **Animated flow SVGs** (change `docs-gen-animated`): the SVG of each flow that `qrtx docs gen` writes to the wiki now animates with CSS inside the file, so it runs wherever a page shows the SVG as an image, with no script and no SMIL element, and the SVG safety check is unchanged. The BDD and workflow views play in sequence (each step lights up in order and a glow travels along its arrow); the architecture view shows flowing dashes. A flow can pick its mode with `motion` (`sequence` or `flow`) in its spec, and `docs lint` reports any other value. A `prefers-reduced-motion` rule turns it all off, no text is hidden, the loop lasts at most 11 seconds for any step count, and the output is byte-identical between runs. The local HTML page is unchanged.
- **Gherkin export** (change `gherkin-export`): `qrtx docs features [--change <slug>]` writes `features/<slug>.feature` from a change's scenarios, one Scenario per scenario line tagged `@S<n> @Q<n>`, with the WHEN as a `When` step and the THEN as a `Then` step, verbatim. The file is committed, starts with a `# qrtx:generated` line, and a file without that line is never overwritten. Scenario lines the export cannot read (for example `MODIFIES` lines) are named in the output. `--check` exits 1 when a file is missing or stale and writes nothing. The archive lookup of `docs gen --change` now needs the exact name, so `export` no longer finds `<date>-gherkin-export`.
- **Constitution proposals** (change `constitution-proposals`): `qrtx constitution propose|list|accept|reject` keep a queue of proposed rules in `constitution-proposals.json` in the shared state directory. `propose` needs evidence, refuses duplicates and a sixth pending proposal; `accept` needs the user's reply in `--answer` and appends the next `## Rule <n>` to the constitution file without committing it; `reject` needs `--why` and keeps the title from coming back. `sync inbox --hook` lists up to three pending proposals once an hour, outside the 10-event cap. Rule 3 of this repository's constitution says Validate lines are targeted, `finish-propose` warns on a Validate line that runs `go test ./...` with none of `-run`, `-short`, `-skip`, and the sdd-apply skill carries the Edit-tool, no-chaining and background-run habits.
- **Auto-generated docs** (change `docs-gen-wiki-adapter`): `qrtx docs gen` writes an architecture view (one node per Go package, a flow per entry point that follows its imports), a workflow view (propose, apply, archive, sync) and, for each change, a BDD view (one flow per scenario: its WHEN, the Go packages of the files the covering tasks name, its THEN). Each view is a diagram spec of nodes and linear flows, rendered as a static SVG per flow, Mermaid and Markdown for the wiki, and one self-contained interactive HTML page under `docs/generated/` that makes no network request and is not published. The output is byte-identical between runs. `qrtx docs lint <spec.json>` checks a spec; `qrtx docs status` shows what was generated, the published page versions, queued publishes, coverage and scenarios with no mapped component. `propose-context` gains a `components` section: the Go packages a change touches, their callers and callees, and a Mermaid diagram.
- **Wiki contract `wiki@v1`:** pages as text and assets as bytes on the adapter envelope (kind `wiki`), with conditional writes (`conflict` on a stale base version) and a built-in `fs` engine that writes atomically. An SVG with a script, an `on*` attribute, a `foreignObject`, or a link or CSS `url(...)` or `@import` to another file is refused, naming the construct. `qrtx-wiki-http` serves the contract over HTTP and sends assets with `Content-Security-Policy: sandbox`. Generated text goes between `<!-- qrtx:begin <id> -->` and `<!-- qrtx:end <id> -->` markers; text outside them is never changed, and a page with an unmatched marker is refused whole. See `docs/wiki-protocol.md`.
- **Publish at archive (opt-in):** with a `docs.wiki` block in `.sdd.yaml`, `change archive` queues the change's docs after the move, sends them, and ticks a `## Wiki` task if the manifest has one. A wiki failure never fails the archive; `qrtx docs publish --retry` sends what is queued.

### Fixed

- **Stored code index log growth** (change `stored-index-wal-bound`): `.qrtx/index.db-wal` grew by about 0.9 MB on every refresh under file churn (37.8 MB after 40 runs on a 1.5 MB database) and was never reclaimed. A refresh that leaves the log above 1 MiB now truncates it, waiting at most 200 ms for readers and ignoring a busy result, and the connection sets `journal_size_limit` of 4 MiB. The schema is unchanged.

## v0.10.1 — 2026-12-03

### Added

- **Stored code index** (change `persistent-code-index`): the `qrtx` binary now keeps what `TextIndex` re-reads on every call in `.qrtx/index.db` (SQLite through the pure-Go `modernc.org/sqlite`) and refreshes it by file size and modification time, then content hash. `Symbols` and `Ranked` return the same hits, in the same order, as `TextIndex` (the ten `rank_bench` rows are identical and the verdict stays `go`); the cited line of each ranked hit is still chosen from the file itself, so only the few returned files are re-read. On this repository's 136 files a ranked lookup took 81 ms by walking and 4.3 ms from the index, a `Symbols` lookup 44 ms and 1.3 ms; the first lookup builds the index (218 ms) and the file is 1.5 MB for 0.96 MB of source. A file edited without a change of size or modification time stays stale until touched. A locked, read-only, newer-schema or unbuildable index falls back to `TextIndex` with one line on stderr; a file that is not a database is deleted and rebuilt. `.qrtx/` carries its own `.gitignore` and is safe to delete. `qrtx.NewIndex(root, stderr)` is the constructor, and only `cmd/qrtx` imports the driver (the binary grew by 6.0 MB; `go 1.24.0` is kept by pinning `modernc.org/sqlite` v1.46.0); `TextIndex` is unchanged, and an index installed with `SetCodeIndex`, such as Aurora's, replaces it as before.
- **`propose-context` prints the backlog in its default output:** the open issues (id, status category, priority, title and trimmed description) were only in `--json`; the text report now lists them under `backlog:`, and prints nothing when there are none.
- **Superseded promises are hidden from `propose-context`:** a scenario or requirement that says `MODIFIES <change>/S<n>` now replaces that older archived promise in the `existing_behaviour` section, so stale behaviour no longer takes up context or contradicts the new one. A block left with no promises loses its heading, and one line names what was hidden and what replaced it (the first five, then a count). `contract.sdd.md` is not edited, so history stays. A promise never supersedes itself.
- **`sdd-apply` runs an independent critic on larger changes:** when the diff touches more than three files and a separate reviewer can be started, apply gives that reviewer a shell and only `qrtx change critic-packet` output, then fixes the findings that name a broken promise. The reviewer is told to run the deliverable and try cases the author missed (the part of the research that carries the gain), not only read the diff, and to use a cheaper, different model than the author when it can. The three-file gate and running by default are this project's choices, not results of the paper; cost and findings are unmeasured here. Small changes skip it, since removing routing (#69) showed extra machinery costs more than it saves on them.
- **Critic packet:** `qrtx change critic-packet --change <slug> [--json]` prints the promised behaviour (Acceptance, Requirements, Scenarios) and the change's diff, capped at 60 KB, and leaves out Decisions, Assumptions, Risks and task ticks, so a critic who did not write the change judges the diff against the promises. The packet also lists the plan's `## Validate` commands as a starting point for the critic. Based on arXiv 2610.34577, whose critic had a shell and ran the deliverable.
- **Domains** (change `tracker-domains`): a repository can list its areas in `sdd/domains.yaml` (`id`, `title`, optional `paths` and `match` words). `qrtx domain propose [--write]` suggests them from top-level code directories, package contracts, bracketed title tags and issue labels, with the evidence for each, and writes nothing without `--write`. `propose-context` shows a change's `domain_id` beside the existing `domain` directory line, and a manifest can set `domain:`. `qrtx tracker domain <ref> <id>` makes an issue a subtask of the domain's parent issue, created once. `qrtx domain apply [--yes]` previews, then assigns open issues whose title holds a domain's `match` word or whose label equals it, never moves an issue that already has a parent, stops on a rate limit, and can be rerun. Domain parents are left out of `tracker list` without `--all` and of the propose backlog, and `tracker start` refuses them; a change started from an issue under a domain gets that domain in its manifest. A malformed `sdd/domains.yaml` now fails `change verify`, `finish-apply` and `archive`, naming the line. Without the file and without domain parents nothing changes.

- **Diff check** (change `diff-vs-tasks`): `qrtx change finish-apply` now compares the files git shows as changed with the file paths named in the change's tasks. It warns about a ticked task that names a file the diff leaves alone and about a changed file that no task names (leaving out `sdd/`, `contract.sdd.md`, `CHANGELOG.md`, `go.sum` and `testdata/`). `diff_check: warn|fail|off` in `.sdd.yaml` sets the mode, `warn` by default, and a `{: nodiff}` line exempts one task. Outside git it prints one skip line. See [docs/config.md](docs/config.md#diff_check).

### Removed

- **Model routing** (change `remove-routing`): `qrtx change route`, `qrtx change route-log`, the `routing:` block of `.sdd.yaml`, tier attributes on roadmap phases, the routing records, and the routing steps of `sdd-apply` are gone. A measurement on one small two-phase change (change `task-route-before-after`) found routing on cost 46.6% more than off at API prices (median 0.3431 against 0.2341 USD, 5 runs each, all passing, noise band 18.0%). A leftover `routing:` block or `tier=` attribute is ignored, and `telemetry disable --purge` still deletes old `routing-*` files. An older installed `sdd-apply` keeps working: its route call gets an unknown-subcommand error, the case it already handles. Run `qrtx skills install --force` to refresh it. See [docs/routing-evidence.md](docs/routing-evidence.md) for why a paper on per-step precision routing is not followed.

### Changed

- **`propose-context` backlog drops bookkeeping fields:** each backlog issue no longer carries `client_ref`, `updated_at`, `sdd` refs, `extra` or `assignee_ids`, which the propose agent does not read and which are the bulk of each entry. All are optional in the issue schema, so the output still validates; `tracker get` shows them. Descriptions are cut at 160 runes. Scripts that read those keys from the propose-context backlog should use `tracker get`.

### Fixed

- **Archived promises were cut from the wrong end:** when a package's `## Behaviour` passed 4000 runes, `propose-context` kept the oldest archived blocks and dropped the newest. It now drops the oldest and marks the cut with a leading `…`.
- **Diff check in `fail` mode passed when it could not run:** outside git, with no default branch or no merge-base, or after a git error, `finish-apply` now fails in `fail` mode instead of passing. An empty diff still passes.
- **`propose-context` backlog descriptions** are cut at 160 runes; `tracker get` still shows the full text.
- **`telemetry stop` could report an error** (change `telemetry-stop-and-fuzz`): the receiver closed its connection while the reply to the shutdown request was still being sent, so `qrtx telemetry stop` could fail with `EOF` although the receiver stopped. The receiver now sends the reply and shuts down gracefully, and `stop` treats a connection that ends after the request as sent and waits for the receiver to go away. Restart a running receiver to get the first half.
- **Editing a change's `issues:` could write an unreadable manifest:** a change block whose last line ends in a form feed came back from the edit with a control character in the middle, which `qrtx` then rejected. The edit now refuses a result it cannot read back and leaves the file as it was.

## v0.10.0 — 2026-12-01

### Added

- **Assignees** (change `tracker-assignee`): `qrtx tracker start` now refuses an issue someone else holds (`--force` starts and leaves them, `--take` assigns you) and assigns you to a free one; `tracker assign` and `unassign` set and clear it; `tracker list` and `get` show it. Your id on each backend comes from the user-level `identity.yaml` or `QRTX_ASSIGNEE_<BACKEND>` (see [docs/providers.md](docs/providers.md#who-you-are-assignees)). Plugins declare `assign` and accept `set_assignee`; upgrade qrtx and the plugins together. **Before downgrading:** drain the outbox (`qrtx tracker outbox` shows it empty).
- **Title tags to labels** (change `tracker-title-tags`): `qrtx tracker retag` previews, and with `--yes` turns the bracketed tags at the start of issue titles into labels and removes them from the titles, recording the old titles. `qrtx tracker title <ref> <title>` renames one issue, and `tracker list` and `tracker get` now show labels (`list` adds a `labels` field before `blocked by`).
- **Moves within one backend** (change `tracker-migrate-scoped`): pointing a repo at another GitHub repository, Jira project, Planka board or Kaneo project is now a switch: `qrtx tracker setup` asks copy, keep or none. Refs can name a place, `github@owner/repo:15`, and writes queued before a move still go to the old place. Plugins report the place as `scope` in their capabilities; upgrade qrtx and the plugins together, in every clone. When a changed config's place cannot be read, as before a new repository's credentials are bound, setup treats it as a move and says why. When the old place cannot be read and active plans or queued writes refer to it, every choice, `none` included, is refused. See [docs/providers.md](docs/providers.md#moves-within-one-backend).
- **Hand-edit detection:** setup records `tracker.applied`, and when the `tracker:` block then names another place, every tracker write is refused until setup runs; reads keep working. Repositories set up earlier are checked after their next setup.
- **Before downgrading:** drain the outbox (`qrtx tracker outbox` shows it empty) and rewrite or remove refs written as `github@owner/repo:15`; an earlier qrtx ignores both scopes.

### Changed

- `qrtx tracker setup` keeps `comments`, `timeout` and `status_map` when you rerun it for the same place; before, a rerun dropped them.
- A plugin config URL of `http://LocalHost:…` is accepted as loopback, in any case.

## v0.9.0 — 2026-12-01

### Fixed

- **Wrapped `covers` notes** (`change finish-apply`; change `covers-continuation`): a scenario id on a continuation line of a checked task or Validate item, such as an indented `verify: … covers S1` paragraph, now counts as covered. Before, `change verify` and `finish-propose` accepted it and `finish-apply` reported it as uncovered. An item ends at the next unindented line (a `{:` attribute line does not end it) or at a nested checkbox.
- **Stopping the sync daemon** (`sync stop`; change `daemon-stop-latency`): a stop request now skips the rest of the daemon's background pass (outbox drains, watch and poll steps). The daemon waits only for the step already running, at most 30s as before, then does the final drain and exits. One slow step or that drain can still make `sync stop` report a timeout. Restart a running daemon to get it.
- **Plain sentences in a request** (`change propose-context`, `change finish-propose`; change `band-reads-prose`): a capitalised or all-caps word, `e.g.`, or a pair such as `and/or` is no longer read as code or a path, so such a request can score `context` instead of `simple` and `finish-propose` asks it for phases. Those words no longer set the `domain:` line or the validate directory, or start a code lookup. A slash word counts as a path only with a clear shape, such as a file extension, a trailing `/` or a source directory like `internal/`; `docs/notes` no longer counts. Mixed-case product names such as `GitHub` still count as code. An active change can move from `simple` to `context`, so running `finish-propose` on it again can ask for phases.

### Added

- **Subtasks** (change `tracker-phase-subtasks`): `qrtx tracker parent <ref> <parent-ref>|--none` and `qrtx tracker add --parent <ref>` make an issue a subtask of another on the `file` backend and Kaneo, where a parent is a `subtask` relation, also read back when drawn there. Other backends answer `unsupported`. A tracker copy sets parents and lists those it cannot set. Plugins declare the new `parent` capability.
- **Phase subtasks** (change `tracker-phase-subtasks`): with `tracker.mirror: phases` (off by default), a change that lists an issue shows each roadmap phase as a subtask of it, with its tasks as a checklist. `change finish-propose`, `finish-apply` and `archive` keep them up to date, as does `qrtx tracker mirror --change <slug>`; a tracker failure only warns. `tracker list`, the propose backlog and the sync poll leave them out. Upgrade every clone and the plugin before turning it on, because an older qrtx rejects the value. See [docs/tracker-protocol.md](docs/tracker-protocol.md#phase-subtasks).
- **Ranked code hits** (change `ranked-code-hits`): `change propose-context` now fills the code-hit slots that exact lookups leave empty, up to 3 in all, with files ranked against the words of the request, in every score band. They are marked `text`, are guesses to open before citing, and change neither `domain:` nor `existing_behaviour`. Hosts opt in by implementing `RankedIndex`. Ranking runs in memory with no new dependency. On 10 archived changes of this repository it put an edited file in its top 3 on 7; no usage saving was measured.
- **Kaneo relations** (change `tracker-relations-labels`): `blocks` and `relates` links are now Kaneo task relations, shown on the board and read back when drawn there; `duplicates` stays in the `qrtx` field. `qrtx tracker relink [--dry-run]` moves links stored by the earlier plugin. Upgrade every clone first. A tracker copy now drops a link the destination refuses instead of stopping.
- **Label commands** (change `tracker-relations-labels`): `qrtx tracker add --label <name>` and `qrtx tracker label add|remove <ref> <name>...`. The Kaneo plugin also lists new labels in the workspace.
- **Model routing hints** (change `task-route-hints`): `qrtx change route` gives each phase a tier, `standard` or `strong`, from fixed rules or a `tier` attribute on the roadmap line, with the model that a new `routing:` block in `.sdd.yaml` names (off by default). `qrtx change route-log` records attempts in the local telemetry store, which `telemetry disable --purge` also deletes. qrtx starts no model. See [docs/format.md](docs/format.md#model-tiers).
- **Routing in apply** (change `task-route-hints`): with `routing.enabled: true`, `sdd-apply` runs each phase in a subagent on its tier's model when the host allows it, and retries a failed `standard` phase once on `strong`. With `false` it applies as before and records attempts; without the block nothing changes. Reinstall the skills to get it (`qrtx skills install`, with `--force` for an edited copy). The saving is unmeasured. See [README.md](README.md#model-routing).
- **Kaneo tracker** (`qrtx-tracker-kaneo`, change `tracker-kaneo`): keep a repo's backlog in a self-hosted Kaneo project, one project per repo. A task's status is its category (`planned` for the backlog, `archived` for canceled), and qrtx's links live in a `qrtx` custom field, which survives edits in Kaneo's editor. The plugin waits out Kaneo's rate limit, so a tracker switch can copy a large backlog. `qrtx tracker setup kaneo --url --project --token-env|--token-command` sets it up, and `examples/kaneo/` runs Kaneo 2.50.0 locally with Docker Compose.
- **Comparing versions with telemetry** (change `telemetry-compare`): `qrtx telemetry report --session <id>` shows one session's usage, `qrtx telemetry compare` gives a verdict between two versions from runs files, and the developer program `scripts/telemetrybench` runs a smoke test or a task for two versions. Runs are matched against the stored metrics, which include advisor usage. The program starts Claude Code only with `QRTX_TELEMETRY_BENCH=1`. See [docs/telemetry.md](docs/telemetry.md).

## v0.8.1 — 2026-11-29

### Fixed

- **URLs in a request** (`change propose-context`, `change finish-propose`; change `url-not-a-path`): a `scheme://` URL is no longer read as a file path or an identifier. It adds nothing to the score band, the `domain:` line, the first request path, the regression validate command or the code lookup. A request that names only a URL now scores like any request that names no file, so `finish-propose` can ask it for phases.

## v0.8.0 — 2026-11-29

### Added

- **Switching tracker backends** (change `tracker-migrate`):
  - **Asked before switching:** `qrtx tracker setup <backend>` (and `qrtx init --tracker`) now notices when the backend changes while the old one still holds issues or queued writes. It prints the counts and asks whether to **copy** the issues across, **keep** the old backend readable, or leave them (**none**); for a copy it asks open only (the default) or all.
  - **No terminal:** without one, setup refuses before writing anything unless `--migrate copy|keep|none` (and `--migrate-scope open|all`) is given.
  - **Copy:** a copy is resumable and records its progress in `sdd/tracker-moves.jsonl` (append-only, `merge=union`). It rewrites links between copied issues and this worktree's plan refs, and old refs (`file:sdd-abc`) then resolve to their new issue.
  - **Keep and none:** both record the old block in `tracker.previous`, which later setups keep. With keep, refs and queued writes for the old backend keep working.
- **`tracker setup file`** and **`tracker setup <plugin> --config key=value`**, for any tracker plugin.

### Changed

- **Bare issue refs are rejected:** `qrtx change verify` rejects a bare ref in a plan's `issues:` list (`[15]` instead of `[github:15]`), naming the qualified form, because a bare ref would change meaning when the backend changes. qrtx itself always wrote qualified refs.

## v0.7.0 — 2026-11-29

### Added

- **Local telemetry** (change `local-telemetry`): `qrtx telemetry enable` points Claude Code's OpenTelemetry export at a receiver built into qrtx, on loopback only, and qrtx records its own commands. `status`, `report`, `disable` and `--purge` manage it. Opt-in; see [docs/telemetry.md](docs/telemetry.md).

### Changed

- **Contributor License Agreement:** outside pull requests must sign off on `CLA.md` in each commit; the `cla` workflow checks it.

## v0.6.0 — 2026-11-29

### Fixed

- **`-h` and `--help`** (change `subcommand-help`): `qrtx <subcommand> --help` or `-h` anywhere before a bare `--` prints that subcommand's usage on stdout and exits 0 without running it. Before, every subcommand ignored the flag: `qrtx init --help` installed the skills and wrote `sdd/constitution.md` into the current folder, and `change new --help`, `constitution init --help`, `graph --help` and `sync serve --help` did their work too. `qrtx --help`, `-h` and `help` print the top-level usage. `init`, `graph`, `sync-from-code`, `verify-ast` and `mutate` have usage text for the first time. To pass a value that is literally `-h` or `--help`, such as an issue title, put it after `--` (`qrtx tracker add -- --help`).
- **Sync notices** (`sync inbox`, `sync watch`; change `sync-marks`):
  - A task is reported once. The daemon watches the files `change status` counts: `phases/*.md` when a change has them, else `change.sdd.md`. A phase index line such as `1.1` no longer repeats task `1.1`. For phased changes, `V*` and `## Wiki` checkboxes are no longer reported.
  - `sync inbox --brief` leaves the events it does not print unread, so the `sync inbox` it points at shows them.
  - A session's inbox leaves out task ticks in its own worktree, unless another live session shares that worktree.
  - Watch snapshots of deleted files, such as those of removed worktrees, are dropped.
  - Ticks found in one scan of one file are listed in task order (1.2 before 1.10).
- **Sync daemon start:** a daemon no longer exits when a concurrent `sync status` or heartbeat is probing its lock at the moment it starts.
- **Tracker plugins** are looked up next to the `qrtx` binary before `PATH`, so a daemon started from an app with a minimal `PATH` finds them. A missing plugin's error names every place searched (change `sync-hardening`, as are the entries below). Hosts that embed qrtx set the directories with `SetPluginDirs`.
- **Task attribution:** a `task_progress` event names the project in the worktree where the box changed, not the one whose scan found it.
- **Legacy claim keys** are migrated when `state.json` loads, so one claim never expires twice.
- **Manifest `issues:` editing:** `tracker start` no longer corrupts a manifest whose list spans several lines or whose ```` ```change ```` line carries text. A block it cannot edit safely is an error.
- **Outbox count:** `sync status` reports pending tracker writes before sync has ever run.
- **`claim --release`** no longer extends the session's lease or re-creates an expired session.
- **Windows:** a killed daemon's lock is taken over at once instead of after 60s. A release retries while another process is reading the lock file, so the lock is not left behind.

### Added

- **Planka tracker** (`qrtx-tracker-planka`, change `tracker-planka`): keep a repo's backlog on a self-hosted Planka v2 board, one board per repo. A card's list is its status (Backlog, To do, Doing, a closed Done list, and the board's Archive for canceled). It authenticates with an API key only. `qrtx tracker setup planka --url --board --token-env|--token-command` sets it up, and `examples/planka/` runs Planka v2.3.1 locally with Docker Compose.
- A `qrtx sync` command that finds no session id warns on stderr, and `sync status` marks its session `unattributed`.

### Changed

- **Go 1.24 is the minimum** (change `go-minimum`; was Go 1.22). On macOS 26, binaries that Go 1.22's internal linker builds with cgo on abort at start with `dyld: missing LC_UUID load command`, which hit `qrtx`'s test binaries and the `qrtx-tracker-*` plugins. Go 1.24 is the first release whose internal linker writes LC_UUID, so CI no longer forces external linking. With the default `GOTOOLCHAIN=auto` an older `go` command fetches 1.24 on its own; with `GOTOOLCHAIN=local` it refuses to build. Go 1.22 and 1.23 are end of life.

### Testing

- **Regression suite** (change `regression-suite`):
  - CI now runs race-detector, fuzz and e2e jobs. A Windows test job was added and then turned off while Windows releases are deferred (change `disable-windows-ci`); Windows builds are not tested in CI.
  - New `e2e/` package drives the built binaries like Claude Code (hooks, `CLAUDE_ENV_FILE`, worktrees, daemons), with known-bug scenarios gated by `QRTX_E2E_KNOWN_BUGS`.
  - JSON goldens for `sync status`/`inbox`, `tracker list`/`check`, the backlog and event lines.
  - Fuzz targets for the merge driver, the marker, ADF and manifest editing.
  - Nightly real-GitHub check and a 5-minute soak.
  - See `docs/testing.md`.

### Removed

- **Support for the old `sdd` name** (change `no-legacy-sdd`). Before upgrading:
  - **Credentials:** `<config dir>/sdd/credentials.yaml` is no longer read. Move it to `<config dir>/qrtx/credentials.yaml`.
  - **Hooks:** `qrtx skills install --hooks` (project or `--global`) no longer replaces hooks that call `sdd`, and no longer counts them as sync hooks. Remove them by hand.
  - **Validate commands:** `run-validate` no longer allowlists `sdd …` or `./sdd …`. Change such lines to `qrtx …`, or list `sdd ` under `validate_allow`.

## v0.5.0 — 2026-11-27

### Changed

- **Renamed to qrtx.** The tool, the Go module (`github.com/millerscout/qrtx`) and the binary (`go install github.com/millerscout/qrtx/cmd/qrtx@latest`) are now qrtx; the root package is `qrtx`. The method keeps its name, spec-driven development, and so do its files: `.sdd.yaml`, `sdd/`, `*.sdd.md` and the `sdd-*` skills. Breaking:
  - **Tracker plugins** are found as `qrtx-tracker-<name>` on `PATH` (was `sdd-tracker-<name>`).
  - **Environment variables** are `QRTX_*` (was `SDD_*`), including `QRTX_REPO`, `QRTX_CREDENTIALS`, `QRTX_SESSION`, `QRTX_NO_DAEMON`, and `QRTX_CRED_HOST`/`QRTX_CRED_SCOPE` for token commands.
  - **Credentials** live in `<config dir>/qrtx/credentials.yaml`; an existing `<config dir>/sdd/credentials.yaml` is still read when the new file is missing.
  - **Installed skills** still tell agents to run `sdd …`; replace them with `qrtx skills install --force` (a plain install reports them as local edits).
  - **Hooks:** re-run `qrtx skills install --hooks` to replace hooks that call `sdd`, and `qrtx init` (or `qrtx tracker init`) to point the issues merge driver at the new binary.
  - **Unchanged on purpose:** the plugin protocol id (`sdd.adapter/v1`), issue ids (`sdd-…`), the tracker `sdd` refs field and `<!-- sdd:v1 … -->` marker, the Jira `sdd` property, the `sdd-issues` merge driver name and `.git/sdd/` state, so existing data and remote issues keep working.

### Fixed

- **Tracker review fixes** (change `tracker-review-fixes`).
  - **Merge driver:** `qrtx init` and `qrtx tracker init` register the issues merge driver as `qrtx tracker merge-driver …` when `PATH` resolves `qrtx` to the running binary, so upgrades behind that name keep merges working. From any other binary they record its path and print a `warning:`, and they never replace a working `PATH` driver with a temporary path.
  - **`tracker get`:** no longer repeats the context line without a change once the issue is started, and drops empty fields. `--json` is unchanged.
  - **`tracker start`:** warns on stderr when the issue is already linked from an active change in this or a sibling worktree. It still links the issue and exits 0.

### Added

- **Precedence between issues** (change `tracker-precedence`; unstable until v1). Ship `qrtx`, `qrtx-tracker-github` and `qrtx-tracker-jira` together; older plugins keep working and leave links and priority alone.
  - **Links and priority:** `qrtx tracker link <a> blocks|relates|duplicates <b>`, `unlink` and `priority <ref> <0-4>`, and `tracker add --priority N`, on the file backend, GitHub, Jira and plugins that declare `update_issue` (new `add_links`, `remove_links` and `priority` fields). They write directly and report a backend that did not store the change. GitHub keeps them in a second `<!-- sdd-prec:v1 … -->` body line and Jira in the `sdd-precedence` issue property, apart from the `sdd` refs.
  - **`tracker start`:** refuses an issue that an open issue blocks, naming the blockers and creating nothing; `--force` starts it and says so. It fails closed when the open-issue listing is incomplete, and warns and skips the check when the backend cannot list issues.
  - **`tracker list`:** orders by priority (1 first, none last, backend order among equals) and ends a blocked issue's line with `blocked by <refs>`, whatever the filter. `--json` keeps the issue schema.
  - **`change propose-context`:** names which of two overlapping changes goes first when their linked issues are related by `blocks` (`goes_first`), or warns when the tracker cannot be reached.
- **`qrtx skills install --hooks --global`** (change `global-session-hooks`): installs the sync hooks once, in `~/.claude/settings.json` (or `$CLAUDE_CONFIG_DIR/settings.json`), so every Claude Code session on the machine takes part in sync. It installs hooks only, replaces hooks that call the old `sdd` binary, reports `unchanged` on a re-run, and prints a `note:` when the current project's own settings still run sync hooks; remove those so each hook runs once. It refuses a temporary `go run` build when `qrtx` is not on `PATH`.
- **Sync hooks act only in qrtx projects:** `qrtx sync heartbeat|begin|end|inbox --hook` exit 0 silently and create no state unless the session's folder is in a project whose root holds `sdd/changes/`, `sdd/constitution.md` or `.sdd.yaml` (a `.git` or `go.mod` alone no longer counts, and `$QRTX_REPO` does not bypass it). A repository that used hooks without any of those files goes quiet; `qrtx init` or `qrtx change new` turns it back on. Commands without `--hook` are unchanged.
- **`qrtx sync`: coordination between agent sessions in one repository** (change `tracker-sync`; unstable until v1).
  - **Leases:** one-hour leases that heartbeats extend.
  - **Claims:** advisory claims on issues and `<slug>/<task>`.
  - **Inbox:** each session sees the others' claims, task checkboxes flipped in any worktree, and remote tracker changes.
  - **Daemon:** a small daemon started on demand expires leases, flushes the outbox, watches worktrees and polls trackers, and exits when every session is idle.
  - **Claude Code hooks:** `qrtx skills install --hooks` sets them up (`SessionStart`, `UserPromptSubmit`, async `PostToolUse`, `SessionEnd`).
  - **Skills:** the bundled skills claim and release work.
  - **Docs:** see `docs/sync.md`.
- **Faster `qrtx tracker add`:** a new add skips the plugin's duplicate lookup (`fresh` in `create_issue`), which saved about 3s per add on GitHub.
- **`qrtx tracker add --client-ref`:** after a timed-out add, qrtx prints the exact command that retries it without making a duplicate.
- **Fresh issues in `qrtx tracker list`:** an issue created in the last minute is listed even while the provider's list lags behind.
- **Clearer plugin timeouts:** plugins get a deadline a little before qrtx stops them, so a stalled request is reported by the plugin with what it was doing.
- **`qrtx skills install --hooks`:** adds `.claude/settings.local.json` to `.gitignore` unless git already ignores it, and says the hooks are local to the clone (`--shared` commits them).
- **Outbox draining:** only one process drains at a time, and the outbox lock is taken per entry, never across a tracker call.
- **Windows locks:** lock files record their owner, so a process never removes a lock it no longer owns.

- **First-party tracker plugins `sdd-tracker-github` and `sdd-tracker-jira`** (change `tracker-providers`; unstable until v1). Install them with `go install github.com/millerscout/sdd/cmd/sdd-tracker-{github,jira}@latest`.
  - **GitHub:** "in progress" is a label; `client_ref` and the sdd links live in a hidden body marker; pull requests are skipped; listing is paged.
  - **Jira Cloud:** REST v3 with ADF bodies; issues move through workflow transitions; cancelling sets a "Won't Do"-style resolution; idempotency uses a `sdd-cref-` label.
- **`qrtx init`** sets up a repository or folder: skills, constitution, merge driver and, with `--tracker`, the tracker. **`qrtx tracker setup github|jira`** writes the `.sdd.yaml` tracker block (keeping comments), binds credentials and runs a read-only check. Both are safe to re-run.
- **User-level `credentials.yaml`:** binds each tracker API host and an allow-list of repos or projects to a `token_env` or `token_command`. It never holds a literal token. `token_command` gets `QRTX_CRED_HOST`/`QRTX_CRED_SCOPE` for short-lived scoped tokens. Redirects to another host are refused.
- **Package `tracker`:** the protocol types, `Conformance` and the marker helpers, using only the standard library. Root `qrtx` keeps aliases.
- **Package `providers/kit` and `kittest`:** for writing providers.
- **Plugin environment:** qrtx passes `QRTX_TRACKER_DEADLINE` to plugins.
- **`from-deferred` duplicates:** `qrtx tracker from-deferred` skips bullets whose issue already exists.

- **Project backlog and pluggable issue trackers** (change `tracker-standard`; unstable until v1).
  - `qrtx tracker add|list|get|close|start|from-deferred|outbox|check|init|merge-driver`.
  - **Built-in `file` backend:** `sdd/issues.jsonl`, with hash IDs, sorted canonical lines and a per-issue merge driver.
  - **Plugin backends:** any `sdd-tracker-<name>` on `PATH` that speaks `sdd.adapter/v1`. The contract is in `docs/tracker-protocol.md` and `docs/schema/tracker/v1/`.
  - **Manifest field `issues:`:** links tracker issues to a change. `change archive` comments on each linked issue and completes it, unless another active change still links it. The writes go through a crash-safe outbox, so a tracker failure never blocks the archive.
  - **`.sdd.yaml` keys:** `project:` and `tracker:` (`backend`, `config`, `status_map`, `mirror`, `comments`, `timeout`).
  - **`propose-context` JSON:** gains `backlog`, up to 20 open issues.

## v0.4.2 — 2026-11-26

### Added

- Plan bench row `daylist-break` (Aurora's day-list deep-regression request): `goldfish`, domain `scripts`, apply_ok. `TestPlanBench` now expects 21 rows, unchanged 21, apply_ok 18, apply_fail 1, apply_skipped 2.

## v0.4.1 — 2026-11-26

### Fixed

- `go test github.com/millerscout/sdd` failed from a consumer's module cache: the v0.4.0 golden fixture `cites-go-mod` held a `go.mod`, so Go treated it as a separate module and left it out of the module download. That row is now `cites-package-json`, and the `go.mod` case is tested with a file written at run time.

### Added

- `TestTestdataSurvivesModuleZip` fails on anything under `testdata/` that the module zip leaves out: a `go.mod`, a `vendor/` or VCS folder, or a symlink.

## v0.4.0 — 2026-11-26

### Changed

- Observed grounding in `ScoreChangeManifest` (`sdd change score`, `finish-propose`) now credits any regular file inside the repository root, not only paths under `internal/`, `scripts/`, `docs/` or `homepage/`. Root-level files such as `manifest_quality.go` now ground. It never credits a directory, a missing file, an absolute path, a path that leaves the root (symlinks resolved on both sides), a plan file under `sdd/`, or a dependency manifest (`go.mod`, `go.sum`, `package.json`, lockfiles and similar). Scores of plans that cite only Aurora-style paths are unchanged.

### Added

- `sdd change score` and `finish-propose` JSON gain `tasks_paths_total` and `tasks_paths_observed`: file paths named in task prose (before `verify:`, roadmap phase files included) and how many of them Observed also cites. They are reported and never added to `score`. Both commands now build their JSON from one helper, `sdd.ScoreJSON`.
- Golden rows `root-layout-grounded`, `cites-directory`, `self-cite` and `cites-go-mod` lock the grounding rule.

## v0.3.1 — 2026-11-26

### Fixed

- The contract graph walk (`sdd graph`, `.sdd-graph.json`) now skips every dot-directory (`.git`, `.claude/worktrees`, `.theia`, ...). Before, contracts in a hidden folder, such as a stale worktree copy, were listed as packages.

## v0.3.0 — 2026-11-25

### Changed (breaking for JSON readers)

- `propose-context --json`: the known-fixes list is now under `known_fixes` (was `fixledger`).
- Code hits from the code graph now have `"source": "graph"` (was `"kuzu"`). Embedding hits keep `"source": "embedding"`.
- The human `propose-context` output heads that section `known fixes:` (was `fixledger:`).

### Added

- A golden test pins every key and source value of `propose-context --json` (`testdata/fixtures/sdd_propose_context_json.golden.json`).

## v0.2.0 — 2026-11-25

### Added

- **Project constitutions.** A constitution is the project's standing rules: `sdd/constitution.md`, or the files listed under `constitution:` in `.sdd.yaml`. Each `##` or `###` heading is a rule. See [docs/format.md](docs/format.md#constitution).
- `sdd constitution show [--json]` lists the rules; `sdd constitution init [--force]` writes a starter `sdd/constitution.md`.
- In a repository with a constitution, `sdd change new` adds a `## Constitution` section. `finish-propose` requires it, with `- C<n> <rule> → <how the plan complies>` lines that name real rules, or a single `- None: <reason>`.
- `propose-context` and the review packet list the rules; `C<n>` lines are review claims.
- The `sdd-propose` skill has a new step 5c (Constitution); `sdd-apply` and `sdd-archive` follow the rules.
- Library: `LoadConstitution`, `ConstitutionFiles`, `InitConstitution`, `ConstitutionDoc`, `RepoConfig.Constitution`.

### Compatibility

- Repositories without a constitution behave exactly as in v0.1.0.
- `verify` and `archive` do not check the Constitution section, so changes written before a constitution existed still archive.
- New JSON fields (`constitution` in `propose-context --json` and `review-packet --json`) are omitted when empty.

## v0.1.0 — 2026-11-24

First release.

- `sdd` CLI: `change new|list|status|propose-context|verify|score|review-packet|finish-propose|finish-apply|run-validate|archive|lint-active`, `graph`, `verify-ast`, `sync-from-code`, `skills list|install`.
- Change manifests with requirements, scenarios, decisions, risks, deploy and rollback, validate, and a second-reader review packet.
- Package contracts (`contract.sdd.md`) with Go export drift checks and living behaviour appended on archive.
- `.sdd.yaml`: `validate_allow`, `quick_check`, `verify_packages`.
- Bundled agent skills: `sdd-propose`, `sdd-apply`, `sdd-archive`.
- Go library with pluggable `CodeIndex`, `ContextProvider`, `LineClassifier` and `SecondReader`; `TextIndex` as the built-in code index.
- Pure-Go build with `CGO_ENABLED=0`; with cgo, tree-sitter indexes TypeScript, JavaScript, Python, Rust and Swift too.
