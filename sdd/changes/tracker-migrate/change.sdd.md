```change
name: tracker-migrate
status: planning
packages: []
issues: []
```

## Why

Switching a repo's tracker to another backend today (for example `file` to Planka, or GitHub to Planka) quietly strands its backlog:
- **Setup:** `qrtx tracker setup` overwrites the `tracker:` block without asking, and it knows only `github` and `jira`.
- **Issues and refs:** issues stay in the old backend, and refs to an old plugin backend stop resolving, because the plugin is rebuilt with no config.
- **Queued writes:** writes for the old backend fail forever.
- **Bare refs:** a bare ref in a plan (`issues: [15]`) silently starts meaning an id in the new backend.

This change makes setup ask before a switch to a different backend:
- **copy:** move the issues across (resumable, refs rewritten);
- **keep:** keep the old backend readable;
- **none:** leave things as they are.

Without a terminal, setup refuses until a flag says which. It also bans bare refs in plans. Same-backend moves (another repo or board) and hand edits are the follow-up change `tracker-migrate-scoped`.

## User request

"we need to check ways to migrate (asking the user) when it changes setups", said while LeadHype was moving its repos to a Planka board. Answers given on 2026-11-29:
- Offer copy, keep and none; for a copy, ask which issues, defaulting to open only.
- Without a terminal, refuse unless a flag says what to do.
- Setup learns `file` and any plugin.
- Concurrent copies from two clones may duplicate, and the docs say so.
- Bare refs are banned in plans.
- Split the work: this change covers moves between different backends; scoped refs, same-backend moves and detecting hand edits (including committed ones) come in `tracker-migrate-scoped`.

## Acceptance

- **Asked on a switch:** in a terminal, `qrtx tracker setup planka …` in a repo whose tracker is `file` with 12 issues (8 open) prints what it found, asks "copy, keep, or none?", and for copy asks "open only (8) or all (12)?" with open only as the default.
- **Copy:** afterwards `qrtx tracker list` shows the 8 open issues on the board with the same titles, descriptions, labels, priority, plan links, and status category where the backend has it. This worktree's active plans point at the new refs, and `qrtx tracker get file:sdd-abc` finds the issue through its new ref.
- **Copy is safe to resume:** interrupting a copy and running setup again offers to resume, and finishes with no duplicate issues, even past 100 issues.
- **Keep:** afterwards `qrtx tracker get github:15` still reads the old GitHub issue, and queued writes for GitHub still go through.
- **No terminal:** an agent or CI run that would leave issues behind fails, naming `--migrate copy|keep|none`, and writes nothing (including `qrtx init`'s other steps).
- **Nothing to migrate:** a first setup with no issues, or a re-run with the same backend and config, asks nothing and prints today's lines in today's order.
- **Bare refs:** `qrtx change verify` rejects a bare ref in an active plan's `issues:`, printing the qualified form to use.

## Requirements

- Q1 `qrtx tracker setup` SHALL accept `file` (no flags) and any other plugin name with repeated `--config key=value`, besides `github`, `jira` and `planka`. A value is kept as a string, unless it is `true`, `false` or a number written without leading zeros. `qrtx init --tracker` SHALL pass the same flags.
- Q2 Setup (and `init --tracker`) SHALL detect a switch: the configured backend, or `file` when there is no block and `sdd/issues.jsonl` holds issues, differs from the requested backend. Detection SHALL count the old backend's open and total issues using its config, and read the queued writes for it in every worktree. It SHALL write nothing. When the backend is the same but its config changes, setup behaves as today; that case is `tracker-migrate-scoped`'s.
- Q3 On a switch with at least one issue or queued write, setup SHALL print the counts. In a terminal it SHALL ask `copy`, `keep` or `none` (no default), and for copy, `open` (default) or `all`. Without a terminal it SHALL fail before writing anything (for `init`, before its other steps), naming `--migrate copy|keep|none` and `--migrate-scope open|all`.
- Q4 When counting fails with a network error, a timeout, a 5xx, or `not_found` for the old place, the old backend SHALL be treated as unreachable: a warning, and only keep or none are offered. An `auth` error SHALL stop setup with a message to fix the old binding or choose `--migrate keep|none`. When a host has installed its own tracker, setup SHALL say so and skip migration.
- Q5 Before any switch, setup SHALL rewrite bare refs in this worktree's active plans to `<old backend>:<id>`. `qrtx change verify` SHALL reject a bare ref in an active plan's `issues:`, naming the qualified form.
- Q6 `keep` SHALL append the old block, with `mode: keep`, to `tracker.previous`, so `For(old backend)` builds it with its config and its refs and queued writes keep working. `none` SHALL append it with `mode: none` and warn, naming the issues left behind; refs to a `none` backend fail with a message naming that entry.
- Q7 `SetTrackerConfig` SHALL keep `tracker.previous` and keys it does not know when it replaces the block, and leave them out of its unchanged check.
- Q8 `copy` SHALL refuse while any worktree has queued writes for the old backend, and when the new backend's credentials binding was declined. It builds the new tracker from the new config before writing it, and copies each selected issue: title, description, labels, priority and sdd refs, with `client_ref: migrate:<old ref>`. Then it transitions the issue to its category when that is not the default, and calls `RecordCreated`.
- Q9 Copy progress SHALL live in `sdd/tracker-moves.jsonl`, whose records are only ever appended and are read as a set. Before each create it appends `{attempt, copy, old}`; after the create, `{move, copy, old, new}`; after the switch, `{final, copy}`; and when a resume is declined, `{abandon, copy}`. A resume reuses the newest unfinished copy id for the pair. It skips olds that have a move in that copy, and creates olds that have an attempt but no move with `Fresh: false`; the others are created with `Fresh: true`. The file is marked `merge=union` in `.gitattributes`, appended to without rewriting the file.
- Q10 `copy` SHALL rewrite links between copied issues, drop links to issues not copied (and list them), and rewrite this worktree's active plans to the new refs. Then it appends the old block (`mode: copy`) to `previous`, writes the new block, and appends the final record. A failure before the final record leaves the old block in place.
- Q11 A move SHALL redirect a ref only when its copy is final and not abandoned, and when the move's old backend is not the current one, for `tracker get/start/close/link/unlink/priority` and archive's transition. Chains are followed with cycle detection. Sync claim keys that hold an issue ref (they contain `:` but no `/`) SHALL also be resolved, so a moved ref and its new ref claim the same issue.
- Q12 Setup SHALL print its steps in today's order (block, binding, plugin, check), with migration lines before them. A declined binding on a setup without copy SHALL still write the block, as today.
- Q13 A setup that is not a switch, or a switch with nothing to migrate, SHALL behave and print as today. The JSON goldens and the existing setup tests SHALL stay unchanged.

## Scenarios

- S1 (Q2, Q13) WHEN setup runs with no tracker block and no `sdd/issues.jsonl`, or re-runs with the same backend and config, or changes only the github repo on the same host (as `TestTrackerSetup` does) THEN it asks nothing, and its output matches today's line for line.
- S2 (Q2, Q3) WHEN a terminal setup switches `file` (12 issues, 8 open) to the planka fake THEN it prints `12 issues (8 open) and 0 queued writes in file`, asks copy/keep/none, and on copy asks open/all with open as default. Detection writes nothing (file mtimes, the fake's request log).
- S3 (Q3) WHEN the same switch, or `qrtx init --tracker planka …`, runs without a terminal and without `--migrate` THEN it exits non-zero naming `--migrate copy|keep|none`, and `.sdd.yaml`, `.gitattributes`, `.claude/`, `credentials.yaml`, git config and `sdd/` are unchanged.
- S4 (Q8, Q9, Q10, Q11) WHEN `--migrate copy` switches `file` to the planka fake THEN 8 cards exist with the same title, description, labels, priority, refs and category; a `blocks` link between two copied issues names the new ref, and a link to an uncopied issue is dropped and listed; the moves file holds 8 attempt records, 8 move records and 1 final record; this worktree's `issues: [file:sdd-abc, 7]` becomes `[planka:N, file:7]`; `qrtx tracker get file:sdd-abc` shows `planka:N`.
- S5 (Q9, Q10) WHEN a copy of 120 issues to the test fake plugin loses the answer to the 104th create (the issue is stored, the caller sees unavailable) THEN `.sdd.yaml` still names `file`, and `tracker get` of a moved ref still reads the file issue. WHEN setup runs again THEN it offers resume, creates issue 104 with `Fresh: false` and the rest with `Fresh: true`, and ends with 120 issues on the fake (no duplicates, with the fake skipping its lookup for fresh refs as real providers do) and a final record. A crash between the new block and the final record still resolves moves (self-heal: the block names the target and `previous` ends with the source in mode copy).
- S6 (Q8) WHEN the shared outbox holds a queued write for `file`, or the target's plugin is missing THEN `--migrate copy --yes` fails naming the cause, and nothing is written: no credentials, plan refs, `.gitattributes` or moves.
- S7 (Q6, Q7) WHEN `--migrate keep` switches from the github fake to planka, and later setup re-runs planka with the same config THEN `.sdd.yaml` has `tracker.previous: [{backend: github, config: {repo: o/r}, mode: keep}]`, `tracker get github:3` reads the fake, a queued transition for `github:3` drains, and the re-run prints `unchanged`.
- S8 (Q5, Q6) WHEN `--migrate none` switches with an active plan holding `issues: [7]` THEN the plan reads `issues: [file:7]`, `previous` has a `none` entry, and stderr names the open issues left behind. WHEN a plan holds a bare ref THEN `qrtx change verify` fails naming `file:7`.
- S9 (Q1) WHEN `qrtx tracker setup file` and `qrtx tracker setup fakeplug --config url=http://localhost:9 --config board=0012 --config on=true` run THEN `.sdd.yaml` holds those blocks (`board: "0012"` as a string, `on: true`), and a missing plugin prints the install hint.
- S10 (Q4) WHEN the old backend answers unavailable, or its plugin is not installed THEN setup warns that it is unreachable, offers only keep/none when something local refers to it, and otherwise warns and switches. WHEN it refuses its credentials THEN setup stops naming the binding. WHEN a host tracker is installed THEN setup says the host owns the tracker and asks nothing.
- S11 (Q11) WHEN a copy is abandoned, or `tracker.backend` is set back to `file` after a final copy THEN `tracker get file:sdd-abc` reads the file issue. WHEN `sync claim file:sdd-abc` and then `sync claim planka:N` run after a final copy THEN the second conflicts.
- S12 (Q12, Q13) WHEN `go test ./...` runs THEN it passes with no golden file changed, and setup's existing tests pass unchanged.

## Decisions

- D1 This change covers moves between different backends only. Refs already name their backend, so `keep` routes `github:15` to the `previous` entry with no new ref syntax. Rejected: scoped refs now. The user split them into `tracker-migrate-scoped`, with same-backend moves and hand-edit detection.
- D2 Bare refs are banned in active plans (Q5). qrtx itself already writes `backend:id` (`tracker_lifecycle.go:247-249` via `normalizeRef`), so only hand-written refs are affected. Rejected: inferring which bare refs predate a switch, because it needs git history guesses per worktree.
- D3 Copy builds the new tracker from the new config (`OpenTrackerWith`) and writes the block last. The steps run as detect, bind credentials, copy, write block, check, while the printed lines keep today's order (Q12). Rejected: switching first, because a failure would leave the backlog split across two trackers.
- D4 Copy progress is an append-only record set: attempt, move, final and abandon (Q9). Rejected: relying on each provider's idempotent create alone. GitHub's scan sees only the creator's 100 newest issues and waits 3s per miss, and every provider skips the lookup when `Fresh` is true.
- D5 Two clones or branches copying at once can duplicate issues. This is accepted and documented: the docs say to migrate from one place (user's choice). Rejected: `Fresh: false` on every create, because it costs about 3s per issue on GitHub.
- D6 Links to issues that were not copied are dropped and reported. Rejected: cross-backend links, because `tracker unlink` and `BlockerIndex` work within one backend (`tracker_precedence.go:18-21`).
- D7 Copy refuses on queued writes for the old backend in any worktree. Rejected: replaying them onto the copies, because entries carry backend-specific ids and natives.
- D8 Scope defaults to open (backlog, unstarted, started), and `all` adds completed and canceled, created then transitioned. Rejected: copying comments, because the protocol has no op to read them.

## Risks

- Two clones copy at once → duplicates; documented (D5).
- GitHub lists lag 3–4s → `RecordCreated` per copy hides it from `tracker list`.
- `none` chosen by mistake → the old backend is recorded in `previous` and its issues are untouched, so running setup back to it with keep recovers.
- Existing plans with hand-written bare refs fail `verify` after the upgrade → the error names the exact qualified ref, and setup qualifies this worktree's plans on a switch.
- An older qrtx sees `tracker.previous` → it ignores the unknown key and builds old backends unconfigured, as today: a ref to the old backend fails and retries; nothing is misdelivered.

Deploy: ship with the next release. Older clones keep today's behaviour (Risks). The docs say to upgrade every clone before switching backends.

Rollback: before the final record nothing has switched, and the moves are not yet in effect. After a switch, run setup back to the old backend with `--migrate keep`, and moves from the now-current backend stop redirecting (Q11). Old issues are never modified.

## Observed

- `tracker_setup.go:21-36,54-67` `SetTrackerConfig` rebuilds the block from six known fields and replaces it whole, comparing old and new for `unchanged`.
- `cli/setup.go:78-152` setup accepts `github`, `jira` and `planka`; others fail with "set tracker.backend … by hand". It writes the block (`:157`) before binding credentials, and a declined binding still succeeds.
- `cli/setup.go` `runInit` installs skills, writes the constitution and `.gitattributes`, and runs `git config` before `trackerSetup`.
- `tracker_open.go:41-59` `build(name, configured)` passes no config for other backends; a host tracker (`SetIssueTracker`) replaces the configured one.
- `tracker_open.go:101` `ParseIssueRef`: a bare id takes `defaultBackend`. `tracker_lifecycle.go:247-249` writes `normalizeRef` output, which is always qualified.
- `tracker_outbox.go:19-21,99-104,245` entries carry `RepoRoot` and `Backend`, and `ListOutbox` filters by `RepoRoot`.
- Ref callers: `tracker_lifecycle.go:61,143,161,367-386`, `tracker_open.go:244-260`, `tracker_precedence.go:9-22,77,129`, `sync.go:565-571`.
- `providers/github/github.go:282-323` and `providers/jira/jira.go:304` skip the lookup when `Fresh` is true; GitHub's scan reads 100 issues and sleeps 3s on a miss. `providers/planka/planka.go` does the same.
- `tracker_file.go:217-224` returns an existing line by `client_ref` whatever `Fresh` is.
- `tracker_recent.go:44-65` `RecordCreated`; `cli/tracker.go:444-460` `registerMergeDriver` appends to `.gitattributes`.
- `change.go:102` `ListChanges` lists active plans; `change_validation.go:13` `ValidateChangeManifest` is verify's manifest check.
- `cli/setup_test.go:79-87` changes the github repo on one host (S1 keeps it a non-switch).

## Assumptions

- Every clone runs a qrtx with this change before a switch (Deploy).

## Non-goals

- Same-backend moves, scoped refs, and detecting hand-edited or committed tracker blocks (`tracker-migrate-scoped`).
- Copying comments, attachments, assignees or history.
- Deleting or closing issues in the old backend.
- Two-way sync, and rewriting other worktrees' or archived plans.

## Deferred

- `tracker-migrate-scoped`: refs carrying a scope (`github@o/r:15`) for same-backend moves (identity keys per backend), and detecting hand edits against `HEAD` and committed ones against the previous commit (user chose to check history). Also: the scope in outbox entries' backend field, subproject-aware `git show`, and the check in `OpenTracker` and the daemon. Second review R27–R32, R36–R38 belong there.
- Marking old issues as moved (a comment or label naming the new ref).

## Tasks

### Phase setup learns backends and detects switches
{: id="phase-01" status="accepted" file="phases/01-detect.md"}

### Phase keep, none and bare refs
{: id="phase-02" status="accepted" file="phases/02-keep-none.md"}

### Phase copy
{: id="phase-03" status="accepted" file="phases/03-copy.md"}

### Phase docs
{: id="phase-04" status="accepted" file="phases/04-docs.md"}

## Validate

- [x] V1.1 `go test . -run 'TestMigrate' -count=1` covers the core cases. covers S4,S5,S6,S7,S8,S10,S11
- [x] V1.2 `go test ./cli/ -run 'TestTrackerSetup|TestInit|TestHelp' -count=1` covers the prompt and flags. covers S1,S2,S3,S9
- [x] V1.3 `go test ./... -count=1` passes with `git status --short testdata/golden` empty. covers S12

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/tracker-migrate/` in the qrtx repo.

## Review

- R1 Q7 vs `SetTrackerConfig` replacing the whole block → Q7: `previous` and unknown keys are kept and excluded from `unchanged`; S7 checks it.
- R2 A1 vs setup knowing only some backends → Q1: `file` and `--config`. Hand edits → `tracker-migrate-scoped` (user split).
- R3 Q10 vs setup writing the block before credentials → D3: `OpenTrackerWith` and the new order; copy refuses on a declined binding (Q8).
- R4 refs that carry only a backend vs same-backend moves → those moves are out of this change (D1, Non-goals); S1 keeps a same-host repo change a non-switch.
- R5 GitHub's 100-issue scan vs a resume past 100 → D4/Q9: the attempt and move records drive the resume; S5 resumes past 100.
- R6 moves resolving during a failed copy → Q11: only final, unabandoned moves resolve.
- R7 ref callers outside get/start/close → Q11 lists them, including archive's transition and claims (S11).
- R8 other worktrees and archived bare refs → D2 bans bare refs; this worktree is qualified, other worktrees' plans fail verify with the qualified form, and archives are a Non-goal.
- R9 a first setup with issues in `sdd/issues.jsonl` → Q2 counts it as a switch from `file`.
- R10 links between backends → D6.
- R11 GitHub having no backlog → Acceptance says "status category where the backend has it".
- R12 moves never invalidated → Q11: moves from the current backend don't redirect, and abandon records are honoured; S11.
- R13 a host tracker → Q4/S10.
- R14 `init`'s earlier writes → Q3: `init` checks first; S3.
- R15 `TestTrackerSetup`'s repo change → a same-backend change is not a switch (Q2, S1).
- R16 resume vs keep/none after a partial copy → Q9: abandon records.
- R17 hint: the file backend and `client_ref` → not a conflict: it matches whatever `Fresh` is.
- R18 hint: `merge=union` vs the `sdd-issues` driver → not a conflict: union is built into git and covers a different path; it is appended after detection.
- R19 hint: the recent-creates cache → `RecordCreated` per copy (Q8).
- R20 hint: `cli/cli.go` `initUsage` → task 1.2 updates `initUsage`, `trackerUsage` and the value-flag set.
- R21 C1 vs Rule 1 → not a conflict.
- R22–R25 (advisor, on the scoped design) → moved with scoped refs to `tracker-migrate-scoped`.
- R26 `Fresh: true` making `migrate:` client refs useless, and the in-flight issue unknown → Q9 attempt records (`Fresh: false` for attempted issues with no move); concurrent copies duplicating is accepted (D5, the user's choice).
- R27 committed hand edits → `tracker-migrate-scoped` (the user chose to check history there).
- R28 outbox scope stamping → not needed here: a different backend already separates entries; scoped stamping is deferred.
- R29 per-worktree catch-up → replaced by the bare-ref ban (D2, the user's choice).
- R30 scope dropped when refs are formatted → no scoped refs here; deferred.
- R31, R32 `git show HEAD` and detection in `OpenTracker` and the daemon → deferred with hand-edit detection.
- R33 discarding moves in an append-only file, and the resume id → Q9: abandon records, resume reuses the newest unfinished copy id, and records are read as a set.
- R34 print order and a declined binding → Q12.
- R35 `tracker_at_archive` without a writer → dropped; bare refs are banned instead (D2).
- R36 claim keys → Q11: keys with `:` and no `/` are issue refs and resolve through moves; S11.
- R37 YAML scalars in `--config` → Q1: strings unless `true`/`false` or a plain number; S9.
- R38 last-colon splitting → no new ref syntax here; deferred.
- R39 404 and 401 on the old place → Q4: not_found, 5xx, network and timeout count as unreachable; auth stops setup; S10.
- R41 (advisor, after apply) a refused copy wrote credentials and plan refs before the queued-writes check → refusals (queued writes, missing target plugin, unreachable, auth) now run in `decideMigration` and at the top of `Migrate`, before any write; S6 covers it in the CLI.
- R42 (advisor) an unreachable old backend with nothing local switched silently → `planSetup` prints the warning; `TestTrackerSetupUnreachableWarns`.
- R43 (advisor) ticked lines named fakes and cases that did not run → S5, S6, S10 and tasks 1.1/3.1 reworded to the fakes used: the core fake plugin for copy details and resume, the Planka fake for the CLI switch.
- R44 (advisor) a lost final record after the switch → self-heal in `ResolveMovedRef` (`TestMigrateResolveHealsLostFinal`).
- R40 `change.go` uncited → cited in Observed (`ListChanges`, and verify's `ValidateChangeManifest`).
