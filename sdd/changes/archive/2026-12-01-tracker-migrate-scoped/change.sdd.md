```change
name: tracker-migrate-scoped
status: complete
packages: []
issues: []
```

## Why

`tracker-migrate` handles a switch between two backends (`file` to Planka, GitHub to Planka). It does not see a move inside one backend: pointing `tracker.config.repo` from `o/r` to `o/other`, a Planka repo to another board, or a Jira repo to another project. Today that edit is a silent rewrite: `DetectSwitch` returns early when the backend name is unchanged, `github:15` starts meaning issue 15 of the new repo, and queued writes for the old repo are sent to the new one. The same happens when someone edits `.sdd.yaml` by hand (or an agent does and commits it) instead of running `qrtx tracker setup`: no prompt runs at all.

This change gives each backend place a scope, lets refs carry it (`github@o/r:15`), offers copy, keep or none for a move within one backend, and records the place setup last applied (`tracker.applied`) so a hand edit, committed or not, is noticed and writes stop until setup has asked.

## User request

Plan the deferred `tracker-migrate-scoped` work: refs that carry a scope for moves within one backend, and detecting hand edits of the tracker block, including committed ones. The user's choices:
- An unscoped ref always means the current place. A move rewrites this worktree's plans; other worktrees' unscoped refs then mean the new place, which is a documented limit.
- A detected hand edit refuses tracker writes until `qrtx tracker setup` runs; reads still work.
- Detection compares the block with a place recorded by setup (`tracker.applied`), not git history (chosen after review: no git, merges and non-git repos behave the same, and repos set up before this release are not checked until their next setup).
- Detection runs where writes happen, never on reads such as `propose-context` or `tracker list`.

## Acceptance

- `qrtx tracker setup github --repo o/other` in a repo on `o/r` with open issues asks copy, keep or none, the same way a switch between backends does; editing only `timeout`, `status_map` or a non-place config key asks nothing.
- After a keep, `qrtx tracker get github@o/r:15` reads the old repo's issue, and `github:15` reads the new repo's.
- After a copy, `github@o/r:15` resolves to the copied issue, as `file:sdd-abc` does today.
- A queued write made before the move still goes to the old place.
- Editing `tracker.config.repo` by hand, committed or not, makes `qrtx tracker add`, `close`, `link`, `priority`, `label`, `relink`, `parent`, `start`, archive's tracker step and the daemon's drain refuse with a message naming both places and `qrtx tracker setup`; `qrtx tracker list` and `get` still work; running setup then asks copy, keep or none for the recorded old place.
- Plugins that do not report a scope, and repos with no `tracker.applied`, keep today's behaviour.

## Requirements

- Q1 A tracker plugin SHALL report the place its config points at as `scope` in its capabilities response: github `owner/repo` lowercased, prefixed with the API host and `/` when `api_url` names a host other than `api.github.com`, jira the lowercased site host plus `/` plus the project key, planka the URL's host plus `/` plus the board id as a decimal string, kaneo the URL's host plus `/` plus the project id. In the github, planka and kaneo scopes the host is lowercased and carries its port only when the URL names one other than the scheme's default (80 for http, 443 for https). A plugin that reports none has no scope.
- Q2 Issue refs SHALL accept `<backend>@<scope>:<id>`. A ref whose text before the first `:` is a valid backend name parses as today; a ref with `@` before its first `:` matches the scope against the current and `tracker.previous` scopes of that backend (longest match) and takes the rest as the id; any other scoped ref is an error naming the known scopes. An unscoped ref means the current scope, and a ref scoped to the current scope means the same as the unscoped one.
- Q3 Every place that formats, compares or keys a ref SHALL keep its scope when the scope is not the current one: `Tracker.Ref`, `ResolveRef`, moves records and copy client refs, plan rewrites, link normalisation, overlap ordering, claim keys, the recent-creates cache, the outbox's blocked-ref map, remote-change keys, label, priority and parent command output, mirror reports and the outbox keys of archived subtasks. A parent in another place (backend plus scope) is refused as one on another backend is today, and mirroring keeps a change's subtasks in the place of its first issue.
- Q4 `qrtx tracker setup` and `qrtx init --tracker` SHALL treat a scope change within one backend as a switch, with the same counts, prompts, flags and refusals as a switch between backends; an edit that leaves backend and scope unchanged SHALL not be a switch. When the config changed within one backend and either place's scope cannot be read, setup SHALL treat it as a move and name the error; setup SHALL refuse the move in every mode, `none` included, before asking or writing, while active plans or queued writes refer to an old place whose scope cannot be read; with neither, the move SHALL be allowed.
- Q5 Copy, keep and none SHALL work for a move within one backend, and setup SHALL offer to resume an unfinished copy even when the block already names the copy's target: `tracker.previous` entries carry `scope`; `Tracker.For` builds the old place from the matching entry; `ResolveMovedRef`, its self-heal, resume detection and the queued-writes check compare backend plus scope; keep rewrites this worktree's plan refs to the scoped form; none makes a ref scoped to the old place fail with the "left behind" error.
- Q6 Outbox entries SHALL carry the scope they were queued for, and a drain SHALL send each to that place. Entries queued before the upgrade carry none; setup stamps them with the old scope before it writes a new block, and a drain treats any other unscoped entry as the current scope.
- Q7 Setup (and a finished migration) SHALL record the place it applied as `tracker.applied` (backend, scope, config, and `previous_count`, the number of `tracker.previous` entries in the block as written, counting those `SetTrackerConfig` keeps from the existing block), including when the rest of the block is unchanged. qrtx SHALL detect a hand edit when `tracker.applied` exists and the block's backend differs from it, or its config differs and the scope the plugin reports for it differs from `applied.scope` (or cannot be read), unless a `previous` entry added after `applied` was written (at position `previous_count` or later) names the applied place.
- Q8 While a hand edit is detected, every tracker write SHALL fail with an error naming the applied and current place and `qrtx tracker setup`: queueing an outbox entry, draining it, and every direct write, including `tracker add` (with or without `--parent`), `close`, `link`, `unlink`, `priority`, `label`, `relink`, `parent` and mirroring, where a mirror run reports it as its usual warning. Reads SHALL keep working, and `qrtx tracker setup` SHALL treat the applied place as the place it switches from.
- Q9 Detection SHALL run only on those write paths and in setup, SHALL spawn no plugin when the block's backend and config equal `applied`, and SHALL do nothing in a repo with no `tracker.applied`.
- Q10 Reading a scope SHALL be lazy: `OpenTracker` spawns no plugin, and a failure to read the current scope never fails a read command.
- Q11 A plugin without a scope and a repo that never moves SHALL see no change: refs, outbox, claims, prompts and JSON outputs stay as they are, apart from setup writing `tracker.applied` and keeping settings per Q12.
- Q12 Setup SHALL keep the block's `comments` and `timeout` when the backend is unchanged, and its `status_map` only when the place is also unchanged: both scopes read and equal, or the config unchanged. A value setup sets itself wins, and `mirror` is kept on every rerun as today.

## Scenarios

- S1 (Q1) WHEN the github, jira and planka plugins are initialised with `repo: O/R`, `url: https://X.atlassian.net, project: ABC` and `url: http://LocalHost:3000, board: "12"`, and the kaneo plugin with `url: https://Kaneo.Test:443, project: p1` THEN their capabilities report `o/r`, `x.atlassian.net/ABC` and `localhost:3000/12`, the kaneo one reports `kaneo.test/p1`, `board: 12` written as a number reports the same scope, and github with `api_url: https://GHE.Test/api/v3` reports `ghe.test/o/r` while `api_url: https://api.github.com` reports `o/r`.
- S2 (Q2) WHEN refs `github:15`, `github@o/r:15`, `plug:a:b` and `github@nope:15` are resolved in a repo on `o/other` with `o/r` in `previous` THEN they mean `o/other` 15, `o/r` 15, id `a:b` on `plug` as today, and an error listing `o/other` and `o/r`.
- S3 (Q3) WHEN `tracker link`, `tracker get`, overlap ordering and `sync claim` are given `github@o/r:15` after a keep, and `tracker add` created an issue on `o/r` just before the move THEN each acts on the old repo's issue, a claim on `github@o/r:15` does not conflict with `github:15`, printed refs keep the `@o/r`, and `tracker list` on `o/other` does not show the `o/r` create from the recent-creates cache.
- S4 (Q4, Q12) WHEN `qrtx tracker setup github --repo o/other --migrate keep` runs in a repo on `o/r` with open issues THEN it records `{backend: github, scope: o/r, mode: keep}` in `previous`, and the block's `timeout` and `comments` are kept and its `status_map` is not.
- S5 (Q4) WHEN the same move runs without a terminal and without `--migrate` THEN it refuses before writing anything, as for a switch between backends.
- S6 (Q5) WHEN a copy from `o/r` to `o/other` is interrupted and resumed THEN setup offers the resume, every open issue exists once on `o/other`, `github@o/r:15` resolves to its copy, a copy back from `o/other` to `o/r` does not reuse the first copy's client refs, and this worktree's plans name the copies unscoped.
- S7 (Q5) WHEN the move was `none` THEN `qrtx tracker get github@o/r:15` fails with the "left behind" error and `github:15` reads `o/other`.
- S8 (Q6) WHEN a close is queued for `github:15` while the plugin is down, then setup moves to `o/other` with keep, then the plugin comes back THEN the drain closes `o/r` issue 15 and leaves `o/other` untouched, and a failed `o/r:15` entry does not block an `o/other:15` entry; an outbox file from before the upgrade is read without error.
- S9 (Q7, Q8) WHEN `.sdd.yaml` is edited by hand from `o/r` to `o/other` after a setup, committed or not THEN `tracker add`, `close`, `link`, `priority`, `label`, `relink`, `parent` and `start`, each with something to write, exit non-zero naming both places and `qrtx tracker setup`, `tracker list` and `get` succeed, and the daemon log shows the refused drain with the entry still queued; and WHEN a change with `mirror: phases` finishes proposing there THEN the command succeeds, warns with the same error and creates no subtask.
- S10 (Q8) WHEN `qrtx tracker setup github --repo o/other` then runs THEN it reports a switch from `o/r`, asks copy, keep or none, records the answer and the new `applied`, and writes succeed afterwards.
- S11 (Q9) WHEN a repo set up before this release (no `applied`) has its block edited by hand THEN nothing is refused; and WHEN the block equals `applied` THEN a write spawns no extra plugin for detection.
- S12 (Q7) WHEN only a non-place config key changes by hand (planka `lists`) THEN the scope matches and nothing is refused; WHEN the edited config's plugin cannot start THEN writes are refused with the plugin's error in the message.
- S13 (Q10) WHEN `propose-context`, `tracker list` and `tracker get` run with the plugin unable to report capabilities, or with a detected hand edit THEN they behave as today and start no plugin process just for a scope.
- S15 (Q7) WHEN a repo set up before this release (no `applied`) re-runs `qrtx tracker setup` with the same values THEN setup reports the block updated, writes `applied`, asks no migration question, and a later hand edit is detected.
- S16 (Q7) WHEN an older qrtx ran setup from `file` to `github` (recording `previous: file` and keeping a stale `applied` for `file`) THEN the new qrtx detects no hand edit, also after the older qrtx moves a second time; and WHEN a copy was interrupted after the block was written but before its final record THEN setup with the same target offers the resume.
- S17 (Q8) WHEN a host tracker is in use THEN no detection runs; and WHEN `tracker check --allow-writes` runs on a hand-edited repo THEN it reports the Q8 error instead of a create failure.
- S18 (Q7) WHEN setup moves a repo from `o/r` to `o/other` and back to `o/r`, re-runs setup for `o/r`, and the block is then edited by hand to `o/third` THEN the hand edit is detected although `previous` holds an `o/r` entry.
- S19 (Q12) WHEN setup is re-run for the same place THEN `status_map`, `comments`, `timeout` and `mirror` are kept; and WHEN it switches to another backend THEN the old `status_map`, `comments` and `timeout` are not in the new block, apart from values setup sets itself, and `mirror` is kept.
- S20 (Q3) WHEN, in a repo on a parent-capable plugin moved with keep, `tracker parent` is given a child in the old place and a parent in the current one THEN it fails and writes nothing; WHEN a change whose first issue is scoped to the old place is mirrored and archived THEN its subtasks are created, updated and queued in the old place; and WHEN the move was a copy THEN parents are set between the copies.
- S21 (Q7) WHEN the move of S4 has run THEN `applied` names `o/other`; and WHEN only `timeout` is edited by hand afterwards THEN writes work and a setup re-run asks no migration question.
- S22 (Q4) WHEN the plugin refuses `capabilities` for a place its credentials do not cover THEN a setup to a new place asks copy, keep or none and names the error, refuses without a terminal before writing anything, and after the binding records the new scope; and WHEN the binding then shows the place is the same THEN no `previous` entry is written.
- S23 (Q4) WHEN plans or queued writes refer to an old place whose scope cannot be read THEN setup and init refuse `copy`, `keep`, `none` and a run without `--migrate` before writing anything, asking nothing on a terminal; WHEN nothing refers to it THEN the move is allowed; and WHEN the old repository is gone but the plugin has a token again THEN `none` moves and scopes the plan refs.
- S14 (Q11) WHEN a repo with a scope-less plugin and no moves runs the existing tracker, sync and migrate tests THEN they pass with only `applied` added to setup's expected block, and the JSON goldens are unchanged.

## Decisions

- D1 The scope comes from the plugin's capabilities response (`scope`, omitted when empty), computed from its own config after `Init`. Rejected: hashing the whole config in qrtx because cosmetic keys, YAML number-versus-string and case differences would cause false switches (old R37), and qrtx cannot know which keys name the place for a third-party plugin.
- D2 Scoped refs are `<backend>@<scope>:<id>`, parsed by matching the scope against the scopes qrtx knows for that backend (longest match), because Jira and Planka scopes contain `:` and `/`. Rejected: splitting at the last `:` because ids are opaque and may contain `:` (old R38), and rejected percent-encoding the scope because refs are written by hand in plans.
- D3 An unscoped ref means the current scope (the user's choice); a move rewrites this worktree's plans and other worktrees' unscoped refs follow the new place, which the docs state. Rejected: requiring a scope after a move because every worktree's plans would need a hand edit, and resolving from git history because it is complex and fails outside git.
- D4 A claim key is an issue ref when it contains `:` and the text before the first `@` or `:` is a valid backend name; otherwise it is a task key (`<slug>/<task id>` never has `:`). Rejected: today's "has `:` and no `/`" because scoped refs contain `/` (old R36).
- D5 Writes are guarded in two places: `queueEntry`, and a `guard func() error` field that `Tracker.build` sets on the `execTracker` and `fileTracker` it creates, checked first by their create, update, transition and comment methods. That covers the outbox drain and the direct writes in `cli/tracker.go` (add, close), `tracker_precedence.go` (link, priority), `tracker_labels.go`, `tracker_relink.go`, `tracker_parent.go` and `tracker_mirror.go`, and keeps the `*fileTracker`/`*execTracker` type assertions in `tracker_open.go:129,201,233` working. `OpenTrackerWith`, used by migration, sets no guard. Rejected: guarding only `queueEntry` and `DrainOutbox` because add, close, link and priority write directly (review R1), and rejected wrapping the `IssueTracker` because the type assertions behind the propose-context budget, the file-store warnings and the check retry delay would silently stop matching.
- D6 Hand edits are found by comparing the block with `tracker.applied`, which setup and `Migrate` write (the user's choice after review). Rejected: walking git history because merges have no single parent, edits made before this release would be refused, and the old place's scope is unknown when its plugin is down (review R9–R11).
- D7 Detection costs nothing when backend and config equal `applied`, compared after a recursive normalisation: scalars by their canonical string (`12`, `12.0` and `"12"` are equal, booleans as `true`/`false`), maps by key, lists in order, and a null value equal to an absent key. Only a differing config spawns the plugin's capabilities to compare scopes. It runs on write paths and in setup only. Rejected: running it in every `qrtx tracker` command because `list` and `get` would pay a plugin start (review R8); this narrows the earlier "tracker commands" choice to the commands that write, matching "reads still work".
- D8 For a differing config, a plugin that cannot start is treated as a hand edit, with the plugin's error in the message, because a write would fail on that plugin anyway; a plugin that starts but reports no scope is not checked for config edits, only for a backend change (Q11). Rejected: treating a scope-less plugin's config edit as a hand edit, because third-party plugins would then refuse writes after any config change (review R30).
- D19 Setup treats a changed config whose scope cannot be read as a move (the user's choice during apply, extending D8 to setup): released plugins look up credentials before `capabilities`, and setup reads the new place before it binds them. After binding, `Migrate` reads the new scope and writes no move when it equals the old one. A move whose old scope cannot be read is refused in every mode while plans or queued writes refer to it (the user's choice), because they could not be scoped and would then mean the new place. There is no override: the way out is to make the plugin readable again, or to remove the plan refs and drop the queued writes. Rejected: allowing `none` there, which leaves unscoped refs meaning the new place instead of failing as left behind; changing the plugins to look up credentials on the first request, which moves auth errors for every provider; and treating an unread scope as unchanged, which is the silent rewrite.
- D9 `previous` entries are matched by backend plus scope; an entry without `scope` (written by `tracker-migrate`) matches its backend with any scope, so existing repos keep working. Rejected: requiring a scope on every entry because old `.sdd.yaml` files would fail validation.
- D10 Setup stamps unscoped queued entries of the backend it moves away from with the old scope before writing the new block; a drain sends any other unscoped entry to the current scope. Rejected: refusing a move while unscoped entries are queued, because a keep is meant to let those writes finish later.
- D12 Setup always includes `applied` in the block it writes, so re-running setup with unchanged values on a repo set up before this release reports the block as updated and turns detection on. Rejected: leaving `applied` out of the unchanged check like `previous`, because such repos would then never get it.
- D13 A mismatch with `applied` is not a hand edit when a `previous` entry at position `applied.previous_count` or later names the applied place (backend, and scope when both have one): that is a move made by an older qrtx, which appends to `previous` but keeps a stale `applied` as an unknown key. Rejected: any `previous` entry for the applied place, because the list only grows, so after a move away and back every later hand edit would pass; the newest entry only, because a second move by an older qrtx would refuse writes; and forbidding setup on old binaries, because teammates upgrade at different times (review R23).
- D14 `For` takes a scope (`For(backend, scope)`); an empty scope means the current place, and a scope matching a `previous` entry builds that place. The outbox drain, link normalisation and `ResolveRef` callers pass the scope they hold. Rejected: encoding the scope into the backend string, because backend names are validated and used as plugin names (review R27).
- D15 Setup carries settings from the existing block into the block it writes per Q12, comparing against the place it switches from (Q8) and comparing configs with D7's normaliser; `mirror` stays as `cli/setup.go` keeps it today. Rejected: today's drop of `comments`, `timeout` and `status_map`, because D12 makes every pre-release repo re-run setup to gain `applied` (review R29), and carrying them across any switch, because `status_map` holds the old place's native status names (review R35).
- D18 A github scope carries the API host only when it is not `api.github.com`, and a default port is left out, so github.com scopes stay `owner/repo` and two spellings of one URL are one place. Rejected: `owner/repo` alone, because moving to another GitHub host with the same name would be the silent rewrite this change stops; and always naming the host, because every github.com ref would grow for no gain.
- D16 Detection is skipped when a host tracker is in use (`hostTracker`), because the host owns that configuration and `build` returns it before any guard (review R24). Rejected: guarding host writes too because the host, not `.sdd.yaml`, decides where they go.
- D17 The detection result is cached per `Tracker` value and reset when `SetTrackerConfig` or `Migrate` writes the block; the guard returns a plain error, never an adapter error with a non-retryable code, so a refused drain leaves entries queued (review R25, R26). Rejected: a per-process cache because the daemon and setup would keep a stale result after the block is repaired.
- D11 `Tracker` reads its scope lazily, on the first scoped ref, scoped `previous` entry or detection that needs it, and caches it for the process. Rejected: reading it in `OpenTracker` because its contract is "runs no plugin" and propose-context, the daemon and sync watch call it (review R7).

## Risks

- A plugin's scope rule changes in a later release (for example case folding) → the scope rules are part of each provider's tests (S1) and the protocol doc; a change needs a migration note.
- Someone hand-edits `tracker.applied` too → out of scope; the docs say `applied` is written by setup only, and editing both together is treated as a setup.
- A hand edit in one worktree blocks the daemon's drain for every root it serves → the refusal is per root (`drainRoot`), logged, and leaves entries queued; other roots keep draining.
- Outbox files from before the upgrade lack `scope` → D10 stamps or defaults them; S8 reads an old file.
- After an older qrtx moves a repo, later hand edits are not detected until a new qrtx setup rewrites `applied`, because the older one records only the place it left → documented with `tracker.applied`.
- Credentials are bound per host with one token source, so a kept old place on the same host is read with the newest source → the docs say the token must reach both places.
- `tracker-title-tags` or `tracker-domains` may land first and add writes and ref uses (the retag record's refs, domain parents) → task 1.3 re-runs its search, scopes them and keeps a domain parent in its issues' place; the D5 guard covers their writes.
- Two branches recording the same old place with different modes, or different `applied` blocks → a merge conflict in `.sdd.yaml` that a person resolves; the newest matching `previous` entry wins, as `previous()` does today.

Deploy: one release ships the plugins (reporting `scope`) and `qrtx` together. A new `qrtx` with old plugins sees no scopes and behaves as today (S14, Q11); old `qrtx` with new plugins ignores the unknown `scope` key in capabilities, and ignores `applied` and `previous` entries' `scope` in `.sdd.yaml` (decoded non-strictly); old readers of new outbox lines ignore `scope`.

Rollback: revert the release. Before downgrading, drain the outbox (`qrtx tracker outbox` shows it empty), because old qrtx ignores an entry's `scope` and would send a kept-place write to the current place; and rewrite or remove refs written as `github@o/r:15`, which old qrtx reads as bare ids. Both steps are in the CHANGELOG entry. `tracker.applied` is ignored by old qrtx and kept by its setup as an unknown key.

## Observed

- `tracker_migrate.go` `DetectSwitch` returns with no switch when `rep.FromBackend() == rep.To` (around line 280); `ResolveMovedRef` skips moves whose source is the current backend (line ~170); `finishedBySwitch` compares backend names (lines ~211-219); `queuedFor` filters by backend only (lines ~315-329); `copyIssues` (line ~509) sets `ClientRef: "migrate:" + old` with `old` as `backend:id` (line ~549), and its parent pass (line ~593) rebuilds `from + ":" + is.ID` and calls `normalizeLink(is.Parent, from)`.
- `tracker_open.go` `ParseIssueRef` splits at the first `:` when the text before it is a valid backend name; `github@o/r` is not, so `github@o/r:15` falls back to the default backend with the whole string as id. `Tracker.previous(backend)` matches by backend only. `OpenTracker`'s comment says it "runs no plugin", and `proposeTracker`, `drainRoot` and sync watch call it.
- `tracker_exec.go` starts a plugin process per call and asks `capabilities` before ops (lines ~118, ~173-194); `providers/kit/provider.go` calls `Init(config)` before dispatching `capabilities`, so a plugin can derive a scope from its config.
- `sync.go` `claimKey` treats a key as an issue ref only when it has `:` and no `/` (line ~730).
- `tracker_outbox.go` `OutboxEntry` has `Backend` and no scope; `queueEntry` (line ~99) queues every outbox write; `DrainOutbox` (line ~209) keys its blocked map by `e.Backend + ":" + e.IssueID` (lines ~245, ~264) and sends through `For(e.Backend)` (line ~332).
- Direct writes outside the outbox: `cli/tracker.go:168` `CreateIssue` (add), `cli/tracker.go:217` `TransitionIssue` (close), `tracker_precedence.go:49,82` `UpdateIssue` (link, priority), `tracker_labels.go:66`, `tracker_relink.go:74`, `tracker_parent.go:88`, and `tracker_mirror.go:320-345`; `tracker_mirror.go:439,446` queue the archived subtasks' writes.
- `tracker_recent.go:79-80` filters recent creates by backend name; `cli/tracker.go:194` records `t.Backend`.
- Ref joins appear as `+ ":" +` and `+":"+` in `tracker_precedence.go`, `sync.go`, `review.go`, `tracker_open.go`, `tracker_migrate.go` (incl. line ~227), `tracker_lifecycle.go` (lines ~262-386), `tracker_outbox.go`, plus `change_validation.go:132`, `sync_watch.go:228` (`t.Ref("", is.ID)`), `tracker_parent.go`, `tracker_mirror.go`, `cli/tracker.go` and `cli/setup.go`. `tracker_parent.go` `SetParent` and `ParentForCreate` compare backend names only.
- `tracker_setup.go` `SetTrackerConfig` rewrites only `knownTrackerKeys` and keeps others; `repoconfig.go` `PreviousTracker` has backend, config, status_map, timeout and mode, no scope.
- `tracker/issue.go` `TrackerCaps` has `protocols`, `interfaces`, `ops`, `link_types`, `serve`, `native_links` and `parent`. Providers implement `Capabilities` in `providers/github/github.go:72`, `providers/jira/jira.go:78`, `providers/planka/planka.go:80`, `providers/kaneo/kaneo.go:124`; their config holds `Repo` and `APIURL` (github), `URL`/`Project` (jira, kaneo) and `URL`/`Board json.Number` (planka).
- The archived `tracker-migrate` plan's Review defers R27–R32 and R36–R38 here; they are answered by D2 (R38), D4 (R36), D6 (R27, R31, R32: no git, so no subproject or `HEAD` path questions), Q3 (R30), D1 (R37), D10 (R28).

## Assumptions

- No released plugin besides github, jira, planka and kaneo needs a scope now.
- People change the tracker block through `qrtx tracker setup`, and `tracker.applied` is never edited by hand.

## Non-goals

- Archived plans' refs are not rewritten (as in `tracker-migrate`).
- Other worktrees' unscoped refs are not rewritten; after a move they mean the new place (D3).
- Concurrent copies from two clones may still duplicate (accepted in `tracker-migrate`).
- Same-backend moves for plugins that report no scope.
- Detecting hand edits in repos with no `tracker.applied` (set up before this release) until their next setup.

## Deferred

- Marking old issues as moved (a comment or label naming the new ref), carried over from `tracker-migrate`.

## Tasks

### Phase scopes and scoped refs
{: id="phase-01" status="accepted" file="phases/01-scopes.md"}

### Phase moves within one backend
{: id="phase-02" status="accepted" file="phases/02-moves.md"}

### Phase hand-edit detection
{: id="phase-03" status="accepted" file="phases/03-hand-edits.md"}

### Phase docs
{: id="phase-04" status="accepted" file="phases/04-docs.md"}

## Validate

- [x] V1.1 `go test ./providers/... -run 'Scope' -count=1` covers S1
- [x] V1.2 `go test . -run 'TestScopedRef|TestMigrateScoped|TestHandEdit' -count=1` covers S2,S3,S6,S7,S8,S9,S11,S12,S13,S16,S17,S18,S20,S23
- [x] V1.3 `go test ./cli/ -run 'TestTrackerSetupScoped|TestTrackerSetupHandEdit|TestTrackerSetupApplied' -count=1` covers S4,S5,S10,S15,S19,S21,S22,S23
- [x] V1.4 `go test ./... -count=1` passes with `git status --short testdata/golden` empty, and `go test -tags e2e ./e2e/ -count=1` passes. covers S14

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/tracker-migrate-scoped/` in the qrtx repo, proposed before any code changes.

## Review

- R1 D5, Acceptance vs direct writes (`cli/tracker.go:138,169`, `tracker_precedence.go:49,82`) → D5 guards `queueEntry` and the write methods of the trackers `Tracker.build` creates; S9 tests add, close, link, priority and start.
- R20 (advisor, on the rewrite) a wrapper around `IssueTracker` breaks the type assertions at `tracker_open.go:129,201,233` → D5 uses a guard field on `execTracker` and `fileTracker` instead.
- R21 (advisor) a pre-release repo re-running setup with the same values might stay `unchanged` and never get `applied` → D12 and S15.
- R23 a teammate on old qrtx keeps a stale `applied` → D13; S16.
- R24 a host tracker bypasses the guard → D16; S17.
- R25 a per-process cache keeps a repaired block refused, and setup's own check sees a stale result → D17 caches per `Tracker` and resets on writes.
- R26 `queueEntry` takes a repo root and a non-retryable guard error would drop entries → D17; task 3.2 calls `detectHandEdit(repoRoot)` from `queueEntry` and returns a plain error; S9 checks the entry stays queued.
- R27 `sendEntry` calls `For(e.Backend)`, which returns the current place → D14; task 2.3.
- R28 `DetectSwitch` and `Migrate` read `rep.From` from the block (`tracker_migrate.go:280,289,475`) → task 3.2 names all three to read `applied` when it differs.
- R29 setup drops `timeout`, `status_map`, `comments` and `mirror` (`tracker_setup.go:66-79`, `cli/setup.go:194`) → D15; S4 rewritten.
- R30 D8 vs scope-less plugins (Q11) → D8 checks scope-less plugins for backend changes only.
- R31 "normalising scalars" undefined → D7 defines the recursive normaliser.
- R32 a copy interrupted after the block write is never offered for resume → Q5 and task 2.2 check `unfinishedCopy` even when from equals to; S16.
- R33 `tracker check --allow-writes` on a hand-edited repo → S17: it reports the Q8 error.
- R22 (advisor) Deploy's "decoded non-strictly" → checked: `repoconfig.go:86` uses plain `yaml.Unmarshal` and capabilities use `json.Unmarshal` (`tracker_exec.go:203`), neither strict, so old qrtx ignores `applied` and `scope`.
- R2 Q3 vs the outbox blocked map keyed by backend (`tracker_outbox.go:245,264`) → Q3 and task 2.3 key it by scoped ref; S8.
- R3 Q3 vs the recent-creates cache keyed by backend (`tracker_recent.go:79-80`) → Q3 and task 1.3 store the scope; S3.
- R4 Q5 vs `ResolveMovedRef`, `finishedBySwitch`, `DetectSwitch`'s early return, `unfinishedCopy` and `queuedFor` comparing backend names → Q5 and task 2.2 compare backend plus scope; S6 checks the resume offer.
- R5 copy client refs `migrate:backend:id` colliding across scopes → Q3 and task 2.2 put the scope in them; S6 copies back.
- R6 task 1.3's grep missed `+":"+` forms, `change_validation.go:132` and `sync_watch.go:228` → task 1.3 lists them and greps both forms.
- R7 reading the scope in `OpenTracker` spawns a plugin and can fail reads → Q10/D11 read it lazily; S13.
- R8 detection in `tracker list` spawning plugins → D7/Q9 run it on write paths and setup only, with a no-spawn fast path; narrows the earlier choice to writing commands, matching "reads still work".
- R9 merge commits in a history walk → D6: no history walk (the user chose the recorded place).
- R10 pre-release hand edits refused → D6: repos with no `applied` are not checked (Non-goals); S11.
- R11 old plugin down hides same-backend edits → D6: the old place comes from `applied`, no plugin needed; D8 covers a current plugin that cannot start; S12.
- R12 Rollback vs scoped outbox entries under old qrtx → Rollback drains the outbox first.
- R13 hint uncited-writer (`sdd/changes` users) → not a conflict because those files read change slugs and manifests, never `.sdd.yaml`, the outbox or the moves file.
- R14 `QRTX_SESSION` users (`cli/sync.go:85`, `cli/telemetry.go:196`) → not a conflict: session ids are unchanged.
- R15 `sdd/changes` path users (`change.go:18`, `cli/cli.go:212`, `cli/tracker.go:222`, `roadmap.go:180` and others) → not a conflict: the layout is unchanged.
- R16 the sdd marker's refs → not a conflict: markers carry repo and project refs, not issue refs; only copy client refs need the scope (R5).
- R17 `claimKey` → D4, task 1.3.
- R18 provider config fields for Q1 → not a conflict: `Repo`, `URL`/`Project` and `Board json.Number` exist.
- R19 C1 vs Rule 1 → not a conflict.
- R34 D13 vs an append-only `previous`: after a move away and back, a hand edit passed → Q7 and D13 count only entries added after `applied` was written; S18, task 3.1.
- R35 D15 carried `status_map` into another backend or place → Q12 and D15 limit what is carried; S4, S19, task 2.1.
- R36 Q1 named a kaneo scope that task 1.1, S1, Observed and Assumptions left out → all four name it.
- R37 Q1 github scope ignored `api_url`, and a URL without a port had no rule → Q1, D18; S1.
- R38 task 1.3's search could not pass → it names the matches that may remain.
- R39 Q3, Q8 vs `label`, `relink`, `parent` and mirroring (released in v0.9.0) → Q3, Q8, D5; tasks 1.3 and 3.2; S9, S20.
- R40 task 2.2 vs the parent pass in `copyIssues` → task 2.2 scopes it; S20.
- R41 task 2.3 stamped the current scope on writes meant for a kept place → it stamps the ref's scope.
- R42 phase order: S3 needed a keep, S4 an `applied` and task 4.1 setup tests → task 1.3 writes the `previous` entry by hand, S21 holds the `applied` checks, task 3.1 the test expectation.
- R43 a kept place on the same host shares its token source; two unbuilt tracker plans add writes → Risks.
- R44 (apply) D1 and task 2.1 vs plugins that need credentials before `capabilities` (`providers/kit` `NewClient` in `Init`) → D19; S22, task 2.1.
- R45 (apply) S1 spells a loopback URL `http://LocalHost:3000`, which `providers/kit/http.go` rejected as not https → `isLoopback` compares `localhost` ignoring case; host names are case-insensitive.
- R46 (review of PR #50) D19 vs `none`: `Refuse` allowed it while plans referred to the unreadable place, and the plan rewrite needs the scope, so `github:15` then meant the new place → every mode is refused; Q4, D19, S23, task 2.1.
