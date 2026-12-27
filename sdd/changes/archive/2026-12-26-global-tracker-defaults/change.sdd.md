```change
name: global-tracker-defaults
status: complete
packages: []
issues: ["kaneo:yylwakxm5vafxtcf83jl3m2f"]
```

## Why

Every repository needs its own `qrtx tracker setup kaneo --url … --project …`, which writes a tracker block into that repository and adds the project to the host's scopes. A person who keeps all their repositories on one Kaneo wants to say that once. The approach is a user-level file of rules keyed by the origin remote (`github.com/millerscout/*`): a repository that matches and has no tracker block of its own uses the rule's tracker, in a project of its own that qrtx finds or creates the first time the tracker is used.

## User request

{: id="user-request"}
"would be nice to have a global config for kaneo based on the github path like: https://github.com/millerscout/* so everythin on this path would be configured to the same kaneo on its own project (auto-create it) same with orgs"

Asked where the repository's project is remembered, the user chose "User-level only": a file beside `credentials.yaml`, nothing written into `.sdd.yaml`. Asked when the project is created, the user chose "First tracker use": the first tracker command that needs the project finds or creates it, with no prompt. Asked what a second repository of the same name in one workspace gets, the user chose "Its own owner/name project".

Asked again after the first plan: "check latest changes, we need to configure and in the wizard selector we should check in the global a configured tracker if available and list to the user, also the project id or create a new one, the user may search using the wizard as well"

Tracker: `kaneo:yylwakxm5vafxtcf83jl3m2f`

## Acceptance

- One rule for `github.com/millerscout/*` in a user-level file makes every repository under that owner use the same Kaneo, with no `qrtx tracker setup` in the repository.
- Each such repository gets its own Kaneo project, named after the repository, created without a prompt the first time a tracker command runs there; later runs reuse it.
- A rule for an organisation (`github.com/<org>/*`) works the same way and may point at another Kaneo or workspace.
- Nothing is written into the repository, and a repository with its own tracker block behaves as it does today.
- `qrtx tracker setup kaneo --global --match <pattern>` writes the rule, so the file need not be written by hand.
- The wizard's tracker list shows the trackers configured in the user-level rules, the one matching this repository first.
- Choosing one lists its projects, searchable by typing, with a row that creates a new project.
- Choosing a configured tracker asks for no credential that is already bound and changes none of its sources.

## Requirements

- Q1 A repository whose origin matches a rule and whose `.sdd.yaml` has no tracker block SHALL use the rule's tracker in a place of its own, in every command that opens the tracker.
- Q2 A repository with its own tracker block, with no origin, matching no rule, or run under a host tracker SHALL behave as it does today.
- Q3 Resolving a rule SHALL write nothing inside the repository's working tree.
- Q4 The first use on one machine SHALL end with exactly one project per repository under failure, concurrency and an existing project of that name.
- Q5 Credentials SHALL stay references: the rule file holds none, and a binding scoped to a workspace SHALL cover the projects qrtx resolves in it.
- Q6 The tracker's source SHALL be visible to the person, and file issues left behind SHALL be pointed out.
- Q7 A plugin that cannot find or create a place SHALL be refused with a message that names the fix.
- Q8 `qrtx tracker setup <backend> --global --match <pattern>` SHALL write or replace one rule and touch no repository.
- Q9 A repository's place SHALL change only when the person asks, and never while writes are queued for the old one.
- Q10 The wizard SHALL list the trackers configured in the rule file before the plain backends.
- Q11 The wizard SHALL let the person search the chosen tracker's projects and pick one.
- Q12 The wizard SHALL create a new project only after the person has confirmed the writes.
- Q13 Choosing a configured tracker SHALL keep the host's existing credential sources.

## Scenarios

- S1 (Q1) WHEN `qrtx tracker list` first runs in a repository whose origin is `github.com/millerscout/foo`, with a rule for `github.com/millerscout/*` and no tracker block THEN a Kaneo project named `foo` exists in the rule's workspace, the command lists from it and exits 0, and in that same process the tracker's scope is `<host>/<project id>`.
- S2 (Q1) WHEN the command runs again THEN no `ensure_place` and no project list is sent; the stored id is used.
- S3 (Q1) WHEN a second rule matches `github.com/acme/*` with another url and workspace THEN a repository `github.com/acme/bar` gets project `bar` there, and the millerscout repository is unaffected; the first matching rule in file order wins.
- S4 (Q2) WHEN the repository's `.sdd.yaml` has a `tracker:` block with any key (a backend of kaneo, github or `file`, or only `mirror`) THEN no rule is read for it and its commands behave as before.
- S5 (Q2) WHEN the repository has no origin remote, or its origin matches no rule, or no rule file exists, or a host tracker is set THEN it behaves as before and no place is resolved.
- S6 (Q3) WHEN the first use has finished THEN `git status --porcelain` in the repository prints nothing new and `.sdd.yaml` has the same bytes.
- S7 (Q4) WHEN Kaneo cannot be reached on first use THEN the command fails naming the url, nothing is stored, no file-backend issue is written and no write is queued (a queued write needs a place to be stamped with), and the next run tries again.
- S8 (Q4) WHEN two processes on one machine make the first use at once THEN one project exists afterwards and both use its id.
- S9 (Q4) WHEN a live project with the repository's name already exists in the workspace and no other repository in the place file holds it THEN it is adopted and none is created; WHEN it is archived THEN the command fails naming the project instead of creating a second one of that name.
- S10 (Q5) WHEN the host's binding (in `credentials.yaml`, `oidc.yaml` or `login.yaml`) lists the rule's workspace id in `scopes` THEN operations on the resolved project are allowed without the project id being listed, and those files keep their bytes; WHEN it does not THEN the `auth` error names the workspace and the host; WHEN the stored project is not in that workspace THEN the operation is refused.
- S11 (Q5) WHEN the rule file cannot be parsed or holds a key outside the allowed set (for example `token`) THEN tracker commands fail naming the file and the key in every repository that has an origin and no tracker block; repositories with a tracker block or without an origin keep working. WHEN the file is readable by others THEN a warning names it (not on Windows).
- S12 (Q6) WHEN `qrtx tracker check` runs in a matching repository THEN its output has a `place` line naming the backend, the url, the project id and the rule's pattern and file, and its JSON output gains one entry of the existing shape.
- S13 (Q6) WHEN a matching repository still has open issues in `sdd/issues.jsonl` THEN tracker commands print one warning on stderr naming their count and the two ways out (`backend: file` in `.sdd.yaml` to stay on the file backend, or `qrtx tracker setup kaneo` in the repository to copy them), and still run.
- S14 (Q7) WHEN the installed plugin does not declare `ensure_place` THEN the first use fails saying to run `qrtx plugin update`, and nothing is stored.
- S15 (Q8) WHEN `qrtx tracker setup kaneo --global --match 'github.com/millerscout/*' --url U --workspace W` runs outside any repository THEN the rule file holds that rule (replacing one with the same pattern), every file that binds the host and does not already cover W (`credentials.yaml`, `oidc.yaml`, `login.yaml`) gains scope W after the usual confirmation, and no `.sdd.yaml` is written; a pattern whose host or owner segment holds `*` is refused.
- S16 (Q9) WHEN the stored project was deleted or archived in Kaneo THEN the command fails naming the project and `qrtx tracker setup --global --forget <repository>`; WHEN the rule's url or workspace no longer equals the stored ones THEN the command fails the same way instead of resolving again.
- S17 (Q9) WHEN `--forget` runs while the repository's outbox holds writes for the stored place THEN it refuses, naming their count and `qrtx tracker outbox`; otherwise it removes the entry, lists the active plans whose refs name the old place, and the next tracker command resolves again.
- S18 (Q1) WHEN `qrtx change propose-context` or `qrtx change new` runs in a matching repository with no `sdd/issues.jsonl` THEN the backlog comes from the rule's tracker and the change gets its card there.
- S19 (Q4) WHEN the place file shows another repository holding the project named after this one (two owners, one workspace) THEN this repository gets a project named `<owner>/<name>`, found or created the same way.
- S20 (Q1) WHEN the rule sets `mirror: phases` THEN phase subtasks are made as they are for a repository whose own block sets it.
- S21 (Q10) WHEN `qrtx init` or `qrtx tracker setup` opens the tracker list on a capable terminal in a repository that matches a rule and has no tracker block THEN the first row is that rule's tracker, highlighted, naming backend, url host and pattern; the other rules follow, then the backends; with a tracker block "keep current" stays highlighted and every rule row writes `.sdd.yaml` as in S25 MODIFIES setup-wizard/S6.
- S22 (Q10) WHEN there is no rule file, or the terminal is not capable THEN the list and the line prompts are as today.
- S23 (Q11) WHEN a rule's row is chosen THEN the projects of that rule's workspace are listed and narrow as letters are typed, with the stored project, else the one named after the repository, highlighted; "create a new project" and "type the id by hand" stay reachable when the list is empty or nothing matches.
- S24 (Q11) WHEN a project is picked for the matching rule and the summary is confirmed THEN it is stored in the place file and no `tracker:` block is written (so `init` skips the `tracker.mirror` question; the rule's `mirror` applies); `tracker setup` shows the same summary as `init` before writing; no migration is asked and the summary says that open file issues are not copied; replacing a stored project while writes are queued for it, or picking a project another repository holds, is refused MODIFIES setup-wizard/S5.
- S25 (Q11) WHEN a rule that does not match the repository is picked THEN `.sdd.yaml` gets its url, workspace and the chosen project, with the migration question as today.
- S26 (Q12) WHEN "create a new project" is chosen THEN its name is asked (default as in D8, refused when the list already has it) and nothing is created until the writes are confirmed; Back or Cancel creates nothing; a failed create leaves the place file and `.sdd.yaml` unwritten.
- S27 (Q13) WHEN the host is already bound THEN no token or helper is asked, the sources and existing scopes of every binding of the host (key and gateway) are kept and at most the workspace id is added to each after the usual confirmation; declining stops before any write, skills and constitution included MODIFIES setup-wizard/S18.
- S28 (Q10) WHEN the `file` row is chosen in a matching repository THEN `tracker: {backend: file}` is written and later commands read no rule.
- S29 (Q8) WHEN `qrtx tracker setup <backend> --global` runs on a capable terminal without all its flags THEN it asks the pattern (default `<host>/<owner>/*` from the origin), the url, a key source only when the host is unbound, and the workspace from a list that includes empty workspaces (typed by id when the plugin cannot list them); on any other terminal it names the missing flags.

## Decisions

- D1 Rules live in their own user-level file, `trackers.yaml` beside `credentials.yaml` (`$QRTX_TRACKERS`). Rejected: a `defaults:` key in `credentials.yaml` because plugins built earlier fail the whole file on a key they do not know (the reason `oidc.yaml` is separate).
- D2 The resolved place is kept in a second file, `tracker-places.json`, written only by qrtx. Rejected: writing it into `trackers.yaml` because rewriting a hand-edited file loses comments and layout. Rejected: writing `.sdd.yaml` because the user chose user-level only.
- D3 A rule applies only when `.sdd.yaml` has no `tracker:` block at all, and then every tracker setting comes from the rule; writing `tracker: {backend: file}` opts a repository out. Rejected: a rule overriding a repository's block because a committed block is a team's choice. Rejected: mixing a rule's backend with a repository's `mirror`, `previous` or `applied` because `detectHandEdit` and `mirrorEnabled` read `.sdd.yaml` alone and would disagree with the rule.
- D4 Finding or creating the place is a new optional plugin op, `ensure_place`, with a name and a parent. Rejected: core calling Kaneo's HTTP API because core holds no provider code. Rejected: `list_places` plus a create op because the find-by-name rule and the archived case would then live in core for every backend.
- D5 A binding whose scopes list the workspace covers that workspace's projects: when a workspace is configured the Kaneo plugin opens its client with the workspace id as the credential scope and reports it as `cred_scope`, which is what core compares for keychain, `token_command`, `oidc.yaml` and `login.yaml` bindings; it confirms the project belongs to that workspace and is not archived from the project read it already makes, or one read where an op makes none. Rejected: adding each new project id to the binding on first use because three files would be rewritten by a command that is not setup. Rejected: requiring scope `*` because it also covers other workspaces.
- D6 The place is resolved on the first plugin call, not in `OpenTracker`, which keeps its promise to start no plugin; the capabilities read before resolving is dropped afterwards. Rejected: resolving in `loadTrackerSettings` because `change_validation` calls it on every validation.
- D7 The match is a glob over the normalized origin (`host/owner/name`), compared without case; the host and owner segments are literal and only the name segment may hold `*`. Rejected: matching the directory path because clones live anywhere. Rejected: `*` in the host or owner because `*/*/*` would send every repository on the machine to one tracker.
- D8 The project is named after the repository's last path segment, and `<owner>/<name>` when the place file shows another repository holding that name's project (the user's answer). Rejected: always `owner/name` because one rule usually covers one owner, so the owner would repeat in every name. Rejected: sharing the project because two repositories' cards would mix on one board.
- D9 An archived project of the same name stops the command. Rejected: creating a second project of that name because two projects with one name cannot be told apart in the picker. Rejected: unarchiving because it changes something the person archived on purpose.
- D10 An unreachable tracker on first use is an error for every command, queueing ones included, not a silent fall to the file backend or a queued write with no place. Rejected: falling back because issues would be written into a repository that is meant to hold none. Rejected: queueing with an empty scope because the drain would send it to whichever project is resolved later.
- D11 `DetectSwitch` and `qrtx tracker setup` by flags or a plain backend row inside a matching repository keep reading `.sdd.yaml` alone (a pick of the matching rule's row writes no block and runs no switch detection), so the place they leave is the file backend and setup copies the file issues as it does today. Rejected: comparing against the rule's place because setup to the rule's own project would then be "same place" and copy nothing.
- D12 A stored place is never replaced silently: a rule whose url or workspace changed, or a project that is gone, is an error naming `--forget`, and `--forget` refuses while writes are queued for the old place. Rejected: resolving again automatically because unscoped `kaneo:` refs in plans and queued writes would then mean another project. Rejected: keeping old places as `previous` entries in the place file because it rebuilds the in-repository migration for a case `qrtx tracker setup` already covers.
- D13 A rule file readable by others is a warning, skipped on Windows, as for the other user-level files; an unknown key is the error. Rejected: refusing the file on its mode because `credentials.yaml`, which names the keys, is not refused for it.
- D14 The wizard's configured trackers are the rules in `trackers.yaml`. Rejected: the hosts in `credentials.yaml` or `oidc.yaml` because they record neither a backend nor a url scheme, so a row could not be built from them.
- D15 A pick for the matching rule is kept in the place file; a pick from another rule writes `.sdd.yaml` as setup does today. Rejected: writing `.sdd.yaml` for the matching rule because the user chose user-level only. Rejected: the place file for another rule because no later command would read that rule for this repository.
- D16 In a matching repository "keep the file backend" becomes a `file` row that writes the block. Rejected: keeping the row as it is because writing nothing now means the rule applies.
- D17 The create is a row of the existing filterable list, run in the apply step through `ensure_place`. Rejected: creating when the row is chosen because `planSetup` writes nothing and Back replays it.
- D18 The wizard seeds every binding of the host from what it already has, with scopes the existing ones plus the workspace id (never the project id), because `BindOIDC` and `BindLogin` replace the whole entry. Rejected: asking for a key source again because `BindHost` replaces sources and could overwrite a keychain reference.
- D19 Workspaces are listed by a new optional op, `list_parents`, and `list_places` honours a configured workspace. Rejected: deriving workspaces from the project list because an empty workspace would never appear.

## Risks

- A rule sends a repository's cards to a server the person did not expect → S12 names the rule, and a repository's own block always wins.
- A repository that used the file backend loses sight of its open issues once a rule matches → S13 warns on every command until the person opts out or copies them; `file:` refs keep resolving.
- A fork under the person's owner gets a project of its own → that is the rule as written; `tracker: {backend: file}` in the fork opts out.
- The place file and Kaneo disagree after a project is deleted → S16 and S17.
- Kaneo's project-create request differs from the assumed shape → task 2.1 checks it against the local server before anything is built on it.
- Two rules on one host with different workspaces share one binding → the binding lists both workspace ids; each project is checked against its own rule's workspace (S10).
- Tests read the developer's own rules and place file → task 1.1 points `QRTX_TRACKERS` at a missing path in the test mains.
- A hook or daemon that opens the tracker makes the first use, so a project appears for a repository the person only opened → accepted: the user asked for creation without a prompt; `qrtx tracker check` shows it and an empty project can be deleted.
- Two machines make the first use at the same moment → each may create a project of the name; outside that moment the second machine adopts the first one's project (S9). Not prevented: named in Non-goals.

PRs: one for the change

Deploy: core and the Kaneo plugin ship in one release. A new core with an old plugin is S14; an old core ignores `trackers.yaml`. Nothing is migrated: no file exists until `--global` writes one.

Rollback: remove `trackers.yaml` (or the rule); matching repositories return to the file backend at once for new work. Writes still queued for the rule's place stay in the outbox and fail to send until the rule is restored or they are dropped with `qrtx tracker outbox`; `kaneo:` refs in plans no longer resolve until then. `tracker-places.json` may be deleted once the outbox is empty. Projects already created in Kaneo and their cards stay; workspace ids added to a binding's scopes stay until removed by hand.

## Observed

- `src/core/tracker_config.go` `loadTrackerSettings` reads only `.sdd.yaml`, and `validateTrackerConfig` turns an empty backend into `file`. Its callers are `src/core/tracker_open.go` (`OpenTracker`), `src/core/tracker_migrate.go` (`ResolveMovedRef`), `src/core/tracker_mirror.go` (`MirrorChange`), `src/core/tracker_review.go`, `src/core/tracker_lifecycle.go` and `src/core/change_validation.go`.
- These read the tracker block through `LoadRepoConfig` instead: `src/core/tracker_migrate.go` `DetectSwitch`, `src/core/tracker_applied.go` `detectHandEdit`, `src/core/tracker_mirror.go` `mirrorEnabled`, `src/core/tracker_open.go` `proposeTracker` (no tracker when no backend is named and `sdd/issues.jsonl` is absent), `src/core/cli/setup.go` `planSetup` and `kaneoKept`, and `src/core/cli/wizard.go`.
- `src/core/tracker_lifecycle.go` `RepoName` returns the normalized origin (`github.com/owner/name`) for https and scp-style remotes, else the directory name.
- `src/core/tracker_open.go` `OpenTracker` starts no plugin; `build` passes `settings.Config` to `newExecTracker` in `src/core/tracker_exec.go`, which marshals the config when it is built and caches capabilities for its lifetime; a plugin runs one process per operation. With a host tracker `build` returns it whatever the settings say. `OpenTrackerWith` builds a plugin without `build`.
- `src/core/tracker_scope.go` `Scope` returns "" when the plugin cannot be asked, and `src/core/tracker_lifecycle.go` queues writes stamped with it; `src/core/tracker_outbox.go` keeps the outbox under `.git/sdd`, outside the working tree, and `build` refuses a queued entry whose scope `.sdd.yaml` does not know.
- `src/core/tracker_keysource.go`, `src/core/tracker_oidc.go` and `src/core/tracker_exec.go` compare a binding's scopes with the one `cred_scope` the plugin reports; `src/qrtx-kit/provider.go` fills it from the scope the client was opened with.
- `src/core/tracker_identity.go` `identityPath` is the pattern for a user-level file: an environment variable, else `<config dir>/qrtx/<name>`. `src/core/login_refresh.go` `takeLoginLock` takes a lock file beside one through `lockWithin`. `src/core/login_flow.go` warns, except on Windows, when such a file is readable by others.
- `src/core/tracker/issue.go` declares `OpListPlaces` and `Place{ID, Label, Detail}`; `src/qrtx-kit/provider.go` serves it through the optional `Placer` interface before the `Readier` check.
- `src/qrtx-tracker-kaneo/provider/kaneo.go` `Config` has `url`, `project` and `columns`; `Init` opens the client with the project id as the credential scope, and `Capabilities` reports no scope without a project. `src/qrtx-tracker-kaneo/provider/model.go` `board` reads the project's columns and workspace. `src/qrtx-tracker-kaneo/provider/places.go` `ListPlaces` opens the client with scope `*` and reads `GET /api/workspace` and `GET /api/project?workspaceId=`, skipping archived projects. No code creates a project.
- `src/qrtx-kit/credentials.go` `scopeAllowed` accepts `*` or an equal scope; `BindHost` merges scopes into a binding and the file's mode is not checked on read.
- `src/core/cli/setup_places.go` `listPlaces` runs `list_places` against throwaway copies of the three credential files, because the real binding rarely allows `*`.
- `src/core/cli/tracker.go` `runTracker` has a `check` subcommand that prints `pass`/`FAIL` lines or a JSON list of results.
- `src/qrtx-tracker-kaneo/provider/fakeapi/fakeapi.go` serves `GET workspace`, `GET project` (list and one) and has no `POST project`.
- `src/core/propose_score_test.go` `TestMain` isolates `QRTX_CREDENTIALS` only.
- `docs/providers.md` documents `credentials.yaml`, `identity.yaml` and Kaneo setup; `docs/tracker-protocol.md` documents the ops; `examples/kaneo/README.md` documents the local server; release notes are files in `changelog.d/`.
- `src/core/cli/wizard.go` `chooseBackend` lists "keep" and the plain backends; `pick` is the filterable list with a "type the id by hand" row whose value is ""; `wizardPlan` and `wizardInit` call them.
- `src/core/cli/setup_places.go` `pickFromSource` asks `--token-env` when no flag names a source, even for a bound host, and skips the picker when the list is empty; `writePlacesBindings` widens scopes in throwaway files.
- `src/core/tracker_setup.go` `SetTrackerConfig` writes the block even for `backend: file`; `src/core/cli/setup.go` `applySetup` writes it before the binding when nothing migrates.
- Since #248 this repository's `.sdd.yaml` tracks on `https://kaneo.lara-berry.casa`: a keychain key in `credentials.yaml` and a gateway with scope `*` in `oidc.yaml`; `sdd/tracker-moves.jsonl` maps this change's card to `kaneo:yylwakxm5vafxtcf83jl3m2f`.
- The user's `credentials.yaml` binds `localhost:5173` and `kaneo.lara-berry.casa` by project ids with keychain references, so a new project on either is outside the binding today.

- Task 2.1, against the local Kaneo 2.50.0 (throwaway projects, deleted afterwards): `POST /api/project` takes `{"name","workspaceId","slug","icon"}`, all four required (400 `VALIDATION_ERROR` without `slug` or `icon`), and answers 200 with the project (`id`, `workspaceId`, `slug`, `name`, `archivedAt`). A `slug` already used in the workspace answers 409 `{"code":"CONFLICT"}`; a repeated `name` with another slug is accepted. A name may hold `/`. An archived project has `archivedAt` set (there is no `isArchived`), is left out of `GET /api/project?workspaceId=` and is listed with `&includeArchived=true`; `PUT /api/project/{id}/archive` archives one.

## Assumptions

- The lab Kaneo (`https://kaneo.lara-berry.casa`) answers as the local 2.50.0 server does.
- Kaneo 2.50 creates a project with `POST /api/project` taking a name, a workspace id, a slug and an icon; task 2.1 checks this first.
- A fork whose origin is under another owner does not match; a repository with no origin does not match.
- Worktrees of one repository share the origin, so they share one project.
- The binding is user-level only, the project is created on first tracker use, and a second repository of one name in a workspace gets `<owner>/<name>` (the user's answers).

## Non-goals

- No rule for a repository that is not a qrtx project: only commands that already read `.sdd.yaml` consult the rules.
- No migration of file issues when a rule starts to match; `qrtx tracker setup` in the repository does that today (D11).
- No `ensure_place` in the GitHub, Jira or Planka plugins.
- No sharing of the place file between machines, and no guard against two machines creating the same project at the same moment; another machine adopts the project by name (S9).
- Credential hosts without a rule are not offered as trackers (D14).

## Deferred

- `ensure_place` for Planka (a board per repository) and Jira.
- A rule keyed by something other than the origin (a directory prefix) for repositories with no remote.
- `qrtx config` showing the rule in force.

## Tasks

### Phase Rules file and matching
{: id="phase-01" status="accepted" file="phases/01-rules.md"}

### Phase Find or create the place
{: id="phase-02" status="accepted" file="phases/02-ensure-place.md"}

### Phase Setup and visibility
{: id="phase-03" status="accepted" file="phases/03-setup.md"}

### Phase Wizard lists configured trackers
{: id="phase-05" status="accepted" file="phases/05-wizard.md"}

### Phase Docs
{: id="phase-04" status="accepted" file="phases/04-docs.md"}

## Validate

- [x] V1.1 `go test ./src/core -run 'TrackerDefaults|TrackerPlaces' -count=1` passes; covers S2,S3,S4,S5,S6,S7,S8,S10,S11,S13,S14,S16,S17,S18,S19,S20
- [x] V1.2 `go test ./src/qrtx-tracker-kaneo/... -run 'EnsurePlace|WorkspaceScope' -count=1` passes; covers S1,S9,S10,S19
- [x] V1.3 `go test ./src/core/cli -run 'SetupGlobal|TrackerCheck' -count=1` passes; covers S12,S15,S17
- [x] V1.4 `go test ./src/qrtx-kit -run 'EnsurePlace' -count=1` passes; covers S14
- [x] V1.6 `go test ./src/core/cli -run 'WizardGlobal' -count=1` passes; covers S21,S22,S23,S24,S25,S26,S27,S28,S29
- [x] V1.7 manual: on the lab Kaneo, behind its gateway, run `qrtx tracker setup kaneo --global` for `github.com/millerscout/*`, then `qrtx tracker setup` in a matching scratch clone, searching and creating a project; covers S21,S23,S26,S27,S29 (2026-12-26: `--global` setup ran on the lab; the interactive wizard step was waived by the user, covered by V1.6 against the fake)
- [x] V1.5 manual: against the local Kaneo, in a scratch clone with origin `github.com/millerscout/<name>` and no tracker block, `qrtx tracker list` twice creates one project and leaves `git status` clean; covers S1,S2,S6

## Constitution

- C1 Rule 1 → planned with /sdd-propose here, built with /sdd-apply, archived with /sdd-archive.
- C2 Rule 2 → the plan stays uncommitted on `global-tracker-defaults` until its code is ready; plan, code and archive go in one PR.
- C3 Rule 3 → V1.1 to V1.4 each name one package or tree with a `-run` filter; V1.6 names one package with a `-run` filter; V1.5 and V1.7 are manual checks.
- C4 Rule 4 → plan and code are edited with the Edit or Write tool; tests run as their own calls.
- C5 Rule 5 → the `src/core` run of V1.1 goes in the background.
- C6 Rule 6 → the scratch clones and the Kaneo projects of V1.5 and V1.7 and the throwaway project of task 2.1 are removed, and the worktree is removed when the change has merged.
- C7 Rule 7 → one go-ahead naming push and PR before implementation.
- C8 Rule 8 → `trackers.yaml` and `tracker-places.json` hold a url, a workspace id and project ids, never a key (S11 refuses an unknown key such as `token`); setup writes them mode 0600 in the 0700 config directory through the existing writer; the key stays where the binding names it, and D5 adds only a workspace id to its `scopes`.

## Review

- R1 D5,S10,S15 core compares a binding's scopes with the one `cred_scope` the plugin reports (`src/core/tracker_keysource.go`, `src/core/tracker_oidc.go`, `src/core/tracker_exec.go`), so a plugin-side workspace check alone is refused in core → D5 changed: the plugin opens and reports the workspace id as `cred_scope`; S10 covers the three binding files; S15 adds W to the file that binds the host.
- R2 S13,K2 `DetectSwitch` reads `.sdd.yaml` through `LoadRepoConfig`, not `loadTrackerSettings`, and comparing from the rule's place would stop setup copying file issues → D11; task 1.3 reworded; S13 names both ways out.
- R3 S16,RB replacing a stored place is a move with none of the in-repository safeguards (scoped refs, stamped outbox, `previous`) → D12, S16 changed, S17 added; Rollback says what happens to queued writes and `kaneo:` refs.
- R4 S7,D10,D6 `Tracker.Scope` returns "" on error and lifecycle commands queue with it, so an unreachable first use would queue a write with no place → S7 and D10 changed; task 2.6 fails queueing commands while the place is unresolved.
- R5 S1,S14 capabilities are cached for the exec tracker's life, so the project-less read would leave scope and `cred_scope` empty in the first-use process → D6 and task 2.6 drop the cache after resolving; S1 checks the scope.
- R6 Q1,S1 `proposeTracker` returns no tracker when `.sdd.yaml` names no backend and there is no issues file → Q1 widened, S18 added, task 1.3.
- R7 D8,S9,Q4 naming by the last segment plus adopt-by-name lets two repositories of one name share a project → asked the user; D8 changed, S19 added, S9 adopts only an unheld project.
- R8 S4,D3 a tracker block with keys but no backend was undefined, and `mirrorEnabled` and `detectHandEdit` read `.sdd.yaml` alone → D3 changed (no block at all), S4 changed, S20 added, task 1.3 routes `mirrorEnabled` through the settings.
- R9 S2,D5 a plugin runs one process per operation, so "reads the project once" is a read per call → S2 reworded; D5 reuses the project read ops already make.
- R10 S16,D9 no normal op checks `isArchived`, so an archived stored project would keep being used → D5 and task 2.3 refuse an archived project in the same check.
- R11 V1.1 test mains isolate `QRTX_CREDENTIALS` only, so tests would read the developer's rules → task 1.1 and a Risks line.
- R12 D4,S8,Q4 `EnsurePlace` is list-then-create inside the plugin and the lock covers one machine → D4's reason reworded; Q4 and S8 say one machine; two machines named in Risks and Non-goals.
- R13 S11 a file that cannot be parsed cannot say what it matches → S11 reworded to the repositories task 1.2 fails.
- R14 S11,C8 no user-level file is refused for its mode today → D13: a warning, skipped on Windows.
- R15 S4,S5 a host tracker wins in `build`, but a rule would still change the default backend for bare refs → S5 and Q2: no rule is read under a host tracker.
- R16 D7 `*/*/*` has a host and an owner segment → D7 and S15: host and owner are literal.
- R17 D11 `OpenTrackerWith` builds a plugin without `build`, and a rule's settings must not reach `MigrateTracker` → not a conflict because D11 keeps `DetectSwitch` on `.sdd.yaml`.
- R18 `src/qrtx-kit/credentials.go` `CredentialsPath` and `identityPath` derive the same directory → not a conflict because D1's "beside `credentials.yaml`" and task 1.1 agree.
- R19 `src/core/plugin_install.go`, `src/qrtx-telemetry/store.go` (uncited) use the same directory derivation → not a conflict because neither reads tracker data.
- R20 `src/core/cli/setup_places.go` throwaway credential files → not a conflict because `--global` setup takes `--workspace` and binds it through the existing confirmation; a workspace picker would list with the plan's binding as the project picker does.
- R21 `.claude/skills` lines in `src/core/cli/cli.go`, `src/core/cli/skills_refresh.go`, `src/core/cli/update.go`, `src/core/cli/wizard.go`, `src/core/docs_workflow.go`, `src/core/projects.go` (uncited) → not a conflict because no claim touches the skills directory; the wizard's tracker list is covered by S21.
- R22 S21,S24,D3 `init` would ask `tracker.mirror` after a rule pick and writing it creates a block that turns the rule off → S24 skips the question.
- R23 S21,S4,D15 a repository with its own block would have the rule row highlighted → S21 limited to no block; with a block a rule pick writes `.sdd.yaml`.
- R24 Q12,S26 `tracker setup` has no summary step and asks nothing when the binding covers the scope → S24 and task 5.5 add the summary.
- R25 S27,D18 `planSetup` replaces gateway scopes with the project id and `BindOIDC`/`BindLogin` replace the entry → D18 changed.
- R26 S27,D5 `binder` writes one file → S27 and task 5.5 add the scope to every binding of the host.
- R27 S27 gateway hosts come from flags only, so a seeded host is still asked for a key → task 5.3 derives it from the bindings.
- R28 S23,D19 the list cache key and `list_places` config carry no workspace → task 5.3.
- R29 S24,D11 `DetectSwitch` would ask to migrate for the rule row → D11 changed, task 5.4.
- R30 S25,S26 `Migrate` needs the project id before the project exists → task 5.5 creates first.
- R31 S27 a declined binding does not stop `init` today → S27 aborts before any write, marked MODIFIES setup-wizard/S18.
- R32 S26 `applySetup` writes the block before the binding → task 5.5 orders it after `ensure_place`.
- R33 Q4,S24,D8 a pick could take a project another repository holds → S24 refuses it; task 5.5 saves under the lock of 2.5.
- R34 S29 an unbound host cannot list workspaces and an older plugin had no behaviour → S29 changed.
- R35 S23,S26 `Place.Label` is "workspace / name" and `pick` takes no default → tasks 5.1 and 5.4.

## Gaps

- G1 Risks a hook or daemon that opens the tracker makes the first use, so a project can appear for a repository the person only opened → applied: a Risks line; accepted because the request asks for creation without a prompt.
- G2 Scenarios `tracker check --json` is read by scripts and S12 added a line → applied: S12 says the JSON list gains one entry of the existing shape.
- G3 Tasks the throwaway project of task 2.1 was not in the clean-up → applied: C6 names it.
- G4 Decisions `identity.yaml` keys a user id by `kaneo@<host>/<project>`, which a person cannot write before the project exists → applied: docs task 4.1 says a plain `kaneo:` key covers every project of the backend.
- G5 Validate the first-use path could only be proved against the fake → none: V1.5 runs it against the local server.
