# Tracker protocol (`sdd.adapter/v1`, kind `tracker`)

qrtx keeps a project's backlog in an issue tracker. The tracker can be the built-in `file` backend (`sdd/issues.jsonl`), or any program that implements this protocol: Jira, GitHub Issues, Linear, GitLab, or your own. This document and the JSON Schemas in [`schema/tracker/v1/`](schema/tracker/v1/) are the whole contract. You do not need to read qrtx's Go code to write a plugin.

The protocol is **unstable until qrtx v1**.

## Choosing a backend

```yaml
# .sdd.yaml
project: shop                  # optional; names this project in issue refs
tracker:
  backend: github              # file (default) | <name> → qrtx-tracker-<name> on PATH
  config: { repo: owner/name } # passed verbatim to the plugin; never secrets
  status_map:                  # optional: exact native status per category
    started: In Progress
    completed: Done
  mirror: change               # change | phases (a subtask per roadmap phase)
  comments: summary            # summary | minimal | off (archive comments)
  timeout: 30                  # seconds per plugin call
```

- **Names:** a backend name matches `^[a-z0-9-]+$`, and qrtx finds the program as `qrtx-tracker-<name>` on `PATH` only. qrtx never runs a path from inside the repository.
- **Credentials:** qrtx never puts secrets in the request. A plugin resolves them per host and repo/project from the user-level credentials file (see Credentials below), never from `.sdd.yaml`.
- **Mirror:** `change`, the default, keeps one issue per change. `phases` also keeps a subtask per roadmap phase (see [Phase subtasks](#phase-subtasks)).

## Calling convention

qrtx starts the plugin once per operation, as `qrtx-tracker-<name> <op>`, and writes one JSON request to its stdin:

```json
{"protocol":"sdd.adapter/v1","kind":"tracker","op":"get_issue","config":{"repo":"owner/name"},"args":{"id":"123"}}
```

The plugin writes one JSON response to stdout and exits:

```json
{"result": { …issue… }}
{"error": {"code": "not_found", "message": "issue 123 does not exist"}}
```

- **Exit code:** 0 with `result`, or 1 with `error`. Anything else on stdout, or a missing response, counts as a failure.
- **stderr:** shown to the user; use it for diagnostics.
- **Timeout:** qrtx kills a call after the timeout (30s by default).

### Error codes

| Code | Meaning | Does qrtx retry a queued write? |
|---|---|---|
| `not_found` | the issue does not exist | no |
| `unsupported` | the operation is not implemented | no |
| `auth` | credentials are missing or rejected | yes |
| `invalid` | the arguments are wrong | no |
| `invalid_transition` | the workflow cannot reach the category; set `allowed` to the native statuses it can reach | no |
| `rate_limited` | try again later; set `retry_after` in seconds | yes |
| `unavailable` | network or server failure | yes |

## Operations

qrtx always calls `capabilities` first, and never calls an operation the plugin does not list in `ops`.

| Op | `args` | `result` |
|---|---|---|
| `capabilities` | `{}` | `{"protocols":["sdd.adapter/v1"],"interfaces":["tracker@v1"],"ops":[…],"link_types":[…],"native_links":false,"parent":false,"assign":false,"scope":"owner/repo","host":"api.example.com","cred_scope":"owner/repo","auth_schemes":["api_key","gateway"]}` |
| `list_issues` | `{"filter":{"categories":[…],"labels":[…],"assignee":"","text":"","change":"","limit":0,"cursor":""}}` | `{"issues":[…],"cursor":"…"}` |
| `get_issue` | `{"id":"…"}` | an issue |
| `create_issue` | `{"title","description","category","labels","sdd":[…],"priority","parent","client_ref","fresh"}` | the issue |
| `update_issue` | `{"id","title","description","labels","add_sdd":[…],"add_links":[…],"remove_links":[…],"priority","set_parent","set_assignee"}`; absent fields are left alone | the issue |
| `transition_issue` | `{"id","category","native"}`; `native` is set when `status_map` names one | the issue |
| `comment` | `{"id","markdown","client_ref"}` | `{}` |
| `list_places` (optional) | `{}` | `{"places":[{"id","label","detail"}]}` |
| `list_parents` (optional) | `{}` | `{"places":[…]}` (same shape as `list_places`) |
| `ensure_place` (optional) | `{"name":"…","parent":"…"}` | a place: `{"id","label","detail"}` |

`list_places` lists the places (projects, boards) the credential can read, for `qrtx tracker setup`'s picker. It is the one op that may run with a `config` that names no place yet (a Kaneo `url` with no `project`, a Planka `url` with no `board`); a plugin MUST refuse every other op in that case with `invalid`. `label` is what the user searches and reads, such as `Workspace / Project`; `id` is the value written to the config. Only `qrtx tracker setup` sends it, and only to a plugin that lists it in `ops`.

`list_parents` lists what a place lives inside (Kaneo workspaces), empty ones included, so `qrtx tracker setup --global` can offer a workspace before it has any project. Only `qrtx tracker setup` sends it.

`ensure_place` finds or creates the place called `name` inside `parent` (a Kaneo workspace id) and returns it. qrtx sends it the first time a repository that matches a rule in `trackers.yaml` uses its tracker, and when the wizard creates a project. A plugin MUST make it idempotent: a live place of that name is returned, never duplicated. An archived place of that name is an error that names it (`invalid`), not a second place and not an unarchive. A `parent` that does not exist or cannot be read is `not_found` or `auth`; an empty `name` or `parent` is `invalid`. A plugin that does not list the op in `ops` is refused by qrtx with a message that names `qrtx plugin update`; nothing is stored.

### Version negotiation

`protocols` lists every envelope version the plugin speaks. qrtx uses the newest version both sides know. When there is none, qrtx stops with a message that names both lists.

### Idempotent create (MUST)

qrtx queues every write in a local outbox and may resend it after a crash or timeout. `create_issue` carries a `client_ref`.
- **Before creating,** a plugin MUST look for an existing issue with that `client_ref` and return it if one exists.
- **`fresh`:** when `true`, qrtx has never sent this `client_ref` before, so the plugin MAY skip that lookup. qrtx never sets it on a resend. A plugin that ignores it stays correct, only slower.
- **Where to keep it:** store the `client_ref` in the sdd marker (below) or in a backend field.
- **Checking it:** `qrtx tracker check --allow-writes` creates twice with the same `client_ref` and fails the plugin if two issues come back.

`comment` carries a `client_ref` too. Plugins SHOULD skip a comment whose `client_ref` is already on the issue.

### Pagination

`list_issues` returns at most `limit` issues (all of them when `limit` is 0) and an opaque `cursor` when more exist. qrtx sends the cursor back unchanged. Plugins handle the vendor's rate limits themselves, and return `rate_limited` only when they give up.

## The issue

See [`schema/tracker/v1/issue.json`](schema/tracker/v1/issue.json). The required fields are `id`, `title` and `status.category`.

- **Status categories:** `status.category` is one of `backlog`, `unstarted`, `started`, `completed` and `canceled`, the same model as Linear's state types. `status.name` keeps the native status, for example "In Review".
- **Unknown fields:** a plugin keeps backend fields in `extra`. Unknown top-level keys and `extra` MUST survive a read-modify-write unchanged.
- **`sdd` refs:** each entry ties the issue to a repo, a project and a change, and can add `role`, `phase`, `domain`, `tasks`, `scenarios`, `branch` and `commit`. `role: "deferred"` marks work a change split off for later. Archiving that change does not close it. `role: "phase"` marks the subtask of one roadmap phase, named by `phase`. `role: "domain"` marks the parent issue of one domain of `sdd/domains.yaml`, named by `domain` (the domain id); see [domains.md](domains.md). qrtx leaves domain parents out of `tracker list` (without `--all`) and the propose backlog, and `tracker start` refuses them.
- **Scope:** `scope` names the place the plugin's config points at, so qrtx can tell a move within one backend (another repository or board) from an edit that leaves the place alone. It is a string that is equal for every config reaching the same issues and different otherwise, compared exactly; omit it when the plugin cannot tell. The released plugins report: GitHub `owner/repo` lowercased, after the API host and `/` when that is not `api.github.com`; Jira the site host, `/`, the project key; Planka the host, `/`, the board id; Kaneo the host, `/`, the project id. The host is lowercased and carries a port only when it is not the scheme's default. qrtx writes it into refs (`github@owner/repo:15`) and `.sdd.yaml`, so changing a plugin's rule needs a migration note. A plugin may refuse `capabilities` for a place its credentials do not cover (the released ones answer `auth`); setup then treats a changed config as a move.
- **Parent:** a plugin that can make one issue a subtask of another declares `"parent": true` in its capabilities. It then MUST accept `parent` on `create_issue` and `set_parent` on `update_issue` (a bare id on the same backend; an empty `set_parent` clears it), and return `parent` from every operation that returns an issue, `list_issues` included. A create replayed by `client_ref` MUST set a missing parent. qrtx sends neither field to a plugin that does not declare it, and fails with `unsupported`. `qrtx tracker parent` and `add --parent` refuse an issue as its own ancestor and a parent on another backend, so a plugin need not.

- **Assignees:** `assignee_ids` lists the stable ids of every assignee (a GitHub login, a Jira account id, a Planka or Kaneo user id) and `assignee` the name shown for the first. A plugin that can store assignees declares `"assign": true`; it then MUST accept `set_assignee` on `update_issue` (an id makes that user the only assignee, an empty string clears them) and return `assignee_ids` from every operation that returns an issue, `list_issues` included. qrtx sends `set_assignee` only to a plugin that declares `assign`, and otherwise fails with `unsupported`. The built-in `file` backend never declares it, because its store is committed. `qrtx tracker check --allow-writes` clears the assignees of its test issue as a check.

- **Links and priority:** `add_links` and `remove_links` are lists of `{"type":"blocks|relates|duplicates","id":"…"}`, held on the source issue (`A.links` has `{blocks, B}`; `id` is a bare id on the same backend). Both are idempotent. `priority` is 0 (none) to 4 (low), 1 being urgent; 0 clears it. A plugin that declares `update_issue` SHOULD store them and return them as the issue's `links` and `priority`. `qrtx tracker link`, `unlink` and `priority` read the returned issue and report a backend that did not store the change. `qrtx tracker start` lists the open issues and refuses to start an issue that an open one blocks, so `list_issues` SHOULD return `links` too (without `list_issues` the check is skipped with a warning).

### Keeping `sdd` refs in a backend that has no field for them

A plugin MUST round-trip `sdd` and `client_ref`. When the backend has no custom field for them, add a machine block at the end of the description and strip it again on read:

```markdown
<!-- sdd:v1 {"client_ref":"3f9c0a1b2c3d","sdd":[{"repo":"github.com/acme/shop","change":"dark-mode"}]} -->
```

Keep links and priority apart from the `sdd` marker, because a plugin that predates them rewrites the whole `sdd` marker or property and would erase them. The first-party plugins use a second marker line before the `sdd` one, and the Jira plugin an issue property of its own:

```markdown
<!-- sdd-prec:v1 {"priority":2,"links":[{"type":"blocks","id":"124"}]} -->
<!-- sdd:v1 {"client_ref":"3f9c0a1b2c3d","sdd":[…]} -->
```

The `sdd:v1` marker stays the last line. Jira keeps `{"priority":…,"links":[…]}` in the issue property `sdd-precedence`.

Labels such as `sdd:change/dark-mode` and `sdd:project/shop` are optional extras that let people filter in the tracker's own UI.

## Lifecycle

| qrtx command | Tracker writes (queued in the outbox, then sent) |
|---|---|
| `qrtx tracker start <ref> <slug>` | `update_issue(add_sdd)` and `transition_issue(started)`, then `update_issue(set_assignee)` when the user is known, the plugin declares `assign` and the issue has no assignee (see Assignees below) |
| `qrtx change archive <slug>` | `comment` (unless `comments: off`; dropped if the plugin has no `comment`), then `transition_issue(completed)` only when no other active change lists the issue in its `issues:` |
| `qrtx tracker from-deferred --change <slug>` | `create_issue` per `## Deferred` bullet, with `role: deferred` |
| `qrtx tracker parent <ref> <parent-ref>\|--none`, `qrtx tracker add --parent <ref>` | `update_issue(set_parent)` or `create_issue(parent)`, sent at once and checked |
| `qrtx tracker domain <ref> <id>`, `qrtx domain apply --yes` | `list_issues`, then `create_issue(parent…)` once per domain, then `update_issue(set_parent)`, sent at once and checked |
| With `mirror: phases`: `change finish-propose`, `change finish-apply`, `change archive`, `qrtx tracker mirror --change <slug>` | the phase subtasks (see below) |

- **Labels:** `qrtx tracker add --label` sends `labels` with the create. `qrtx tracker label add|remove <ref> <name>...` reads the issue and sends the whole new set with `update_issue`, ignoring case, so a plugin MUST make `labels` replace the set (keeping any labels it manages itself) and return it. Both report a backend that did not store the labels. A label edit made elsewhere between the read and the write is lost.
- **Titles:** `qrtx tracker title <ref> <title>` calls `update_issue` with `title` at once and fails unless the returned issue carries it. `qrtx tracker retag [--yes]` moves bracketed title tags into labels: labels first, then, once a fresh `get_issue` shows them, the title in a separate `update_issue`.
- **Native links:** a plugin that stores links as the backend's own relations declares `native_links`. `qrtx tracker relink [--dry-run]` then sends every issue's `blocks` and `relates` links back through `update_issue` `add_links`, one at a time, so links the plugin holds elsewhere move into relations. Adding a stored link MUST be a no-op. Links refused as `invalid` or `not_found` are listed and left alone; a tracker copy likewise drops them and continues.
- **Direct writes:** `qrtx tracker link`, `unlink`, `priority` and `title` call `update_issue` at once, as `close` does, and check the issue it returns. They are not queued, because the re-read would run before the outbox drained.
- **Assignees:** `qrtx tracker start` reads the issue's `assignee_ids`. When the user (see [providers.md](providers.md#who-you-are-assignees)) is not among them it refuses before creating anything and names the holders; `--force` starts and leaves them, `--take` starts and replaces them with the user (`--force` also skips the blockers refusal, `--take` does not). An unassigned issue gets one `update_issue(set_assignee)` queued last; when it is sent, qrtx reads the issue first and drops the write, with a warning, if someone else holds it by then. A refused write (`invalid`, `not_found`, `unsupported`) is dropped with a warning and never blocks the issue's other entries. `qrtx tracker assign <ref> [--take]` and `unassign <ref> [--force]` write at once and fail unless the returned issue shows the change. `change archive` and `sync claim` never touch assignees.
- **Where the outbox lives:** in `<git common dir>/sdd/`, or in `.sdd/` outside git.
- **Draining:** each `qrtx tracker` command drains the outbox before and after its own work.
- **Watching it:** `qrtx tracker outbox` shows what is pending.

## Phase subtasks

With `tracker.mirror: phases`, a change that lists an issue gets one subtask per roadmap phase under its first listed issue, on that issue's backend, which must declare `parent`. The `file` backend and the Kaneo plugin do.

- **Identity:** qrtx finds a subtask by its `sdd` ref (repository, change, `role: phase` and phase id), so renaming a phase keeps its subtask and a tracker copy keeps the link. Changing a phase id creates a new subtask and cancels the old one. The `client_ref` only makes the create idempotent.
- **Content:** the title follows the phase heading and the description lists the phase's tasks as a checklist. qrtx maintains both; edits made in the tracker are overwritten. Descriptions are compared ignoring spaces at line ends and trailing blank lines.
- **Status:** `unstarted` with no task checked, `started` with some, `completed` with all. A phase removed from the plan has its subtask canceled.
- **When:** after `change finish-propose`, `finish-apply` and `archive` succeed, and on `qrtx tracker mirror --change <slug>`, which also reads an archived change. Only what differs is written. A failure is a warning, never a failed command; running it again completes the work. A plan whose phases cannot be read, or with no phase files, changes nothing.
- **Archive:** the final state of existing subtasks is queued in the outbox ahead of the issue's completion. Subtasks that do not exist yet are created by the mirror run after it.
- **Listings:** `tracker list`, the `propose-context` backlog and the sync poll leave `role: phase` issues out before any limit; `list --all` and `list --change <slug>` show them. Blocker checks still see them.
- **Turning it on:** upgrade every clone first, because an older qrtx rejects the value and its tracker commands stop. Set `mirror: change` to go back; existing subtasks stay on the board.

## Credentials

`.sdd.yaml` is committed, so it must not be able to steer a token. Plugins built with the kit read the user's `credentials.yaml` and use a credential only when all three hold:
- the file binds the exact API host (and port, when the URL has one);
- the binding's `scopes` lists the repo or project the request is for;
- no redirect changes the scheme, host or port.

Bindings name an environment variable or a `token_command`, never a token. `token_command` gets `QRTX_CRED_HOST` and `QRTX_CRED_SCOPE`, so an OIDC or zero-trust broker can mint a short-lived, narrowly scoped token. Plugins written without the kit SHOULD follow the same rules. See [providers.md](providers.md#credentials).

qrtx sets `QRTX_TRACKER_DEADLINE` (RFC 3339) in the plugin's environment: the moment qrtx stops waiting. A plugin should not start a retry it cannot finish by then.

### Plugin environment

A plugin starts with an allowlisted environment, not qrtx's: `PATH`, `HOME`, `USERPROFILE`, `SystemRoot`, the temp directories, `XDG_*`, `APPDATA`, `LOCALAPPDATA`, locale, proxy and `SSL_CERT_*` variables, `GORACE`, every `QRTX_*` variable, the names in `env_allow` in `oidc.yaml`, and the `token_env` and `email_env` variables of the bindings. Once a plugin has reported its `host` in `capabilities`, only that host's variables are passed; until then every binding's are, because plugins built before this change resolve them before answering `capabilities`. No binding widens it: a `token_command` or `token_keychain` key is resolved by qrtx itself (the command runs in qrtx's own environment, with `QRTX_CRED_HOST` and `QRTX_CRED_SCOPE`) and sent to the plugin in the envelope, so the plugin never needs the command's tools or variables, and `capabilities` runs no command and reads no keychain. A plugin built before this change that still runs the command itself fails `capabilities` with `auth`; run `qrtx plugin update`. So an ambient CI identity such as `ACTIONS_ID_TOKEN_REQUEST_TOKEN` does not reach a plugin. A wiki plugin never gets the full environment (a `token_command` binding does not widen it) and also gets every `AWS_*`, `GOOGLE_*`, `CLOUDSDK_*` and `AZURE_*` variable, because the object-store plugins read their SDK's credential chain. `env_allow` is read from `oidc.yaml`, which may hold only that key. qrtx replaces a minted or resolved credential, and the value of a bound `token_env` variable, with `[redacted]` in the error message and detail a plugin returns and, line by line, in its stderr when a credential was sent (a line over 1 MiB is withheld, and a run with no credential streams stderr as it is). The exact strings qrtx sent are replaced, not re-encoded forms, so a plugin MUST NOT print a credential. qrtx refuses a minted JWT whose `exp` has passed, and reuses a token with an `exp` more than a minute ahead in memory for the same host and scope within one process (a gateway token whose `oidc.yaml` block says `cache: keychain` is also reused across processes from the OS keychain); `retry_credential` always mints fresh.

### Auth schemes and the `credential` field

A plugin declares in `capabilities`:

- `host`: the API host, with its port when the URL has one, as `credentials.yaml` keys it;
- `cred_scope`: the string a binding's `scopes` is checked against (the repo or project, not the `host/project` of `scope`);
- `auth_schemes`: any of `api_key` (a key the plugin resolves itself), `bearer` (it accepts a short-lived OIDC token from the envelope as the tracker credential) and `gateway` (it sends a gateway identity in `Proxy-Authorization`).

A plugin that declares `auth_schemes` MUST answer `capabilities` with these three fields before it resolves any credential, so a host with no binding at all still gets an answer. A plugin that declares no `auth_schemes`, or that fails `capabilities` with `auth` before reporting any (every plugin released before this field), is `api_key` only: it cannot serve a host bound in `oidc.yaml`, and once it reports its `host` qrtx fails the call with an `auth` error that says to run `qrtx plugin update`, without running the helper. An `api_key`-only plugin that reports no host cannot be tied to an `oidc.yaml` host and runs as before. A plugin that declares `bearer` or `gateway` MUST report its `host`; qrtx fails the call with an `auth` error if it does not.

For a host bound in `oidc.yaml`, qrtx mints the credential itself and sends it on every operation after `capabilities`, in an optional field of the request:

```json
{"protocol":"sdd.adapter/v1","kind":"tracker","op":"list_issues","config":{…},"args":{…},"credential":{"token":"…","gateway":"…"}}
```

`token` is the tracker credential and `gateway` the gateway identity; either may be absent. The plugin MUST use `credential.token` instead of resolving one, MUST send `gateway` as `Proxy-Authorization: Bearer …` and the tracker credential in `Authorization`, MUST never store or log either, and MUST not send them to another scheme, host or port. When no `credential` arrives the plugin resolves its own binding as before; plugins that do not know the field ignore it.

When the service answers 401 to a credential from the envelope, the plugin returns `auth` with `"retry_credential": true`. qrtx then mints a fresh credential and replays the operation once; a second failure is returned as it is. A plugin does no refresh of its own.

## Writing a provider with the kit

Go providers use `github.com/millerscout/qrtx/src/qrtx-kit`. It imports only the protocol package `github.com/millerscout/qrtx/src/core/tracker` (standard library only), not the rest of qrtx.

```go
type Provider struct{ client *kit.Client }

func (p *Provider) Init(config json.RawMessage) error {
	// decode config, then:
	c, err := kit.NewClient(apiURL, project, "qrtx-tracker-acme", kit.BearerAuth)
	p.client = c
	return err
}
// Capabilities, ListIssuesPage (returns a cursor), GetIssue, CreateIssue
// (idempotent per client_ref), UpdateIssue, TransitionIssue, Comment …

func main() { kit.Main(kit.Tracker(&Provider{})) }
```

What the kit provides:
- **`kit.Serve`/`kit.Main`:** checks the envelope, dispatches by `kind` and `op`, and turns errors into adapter errors. A plain Go error becomes `invalid`, and an `*tracker.AdapterError` is returned as it is.
- **`kit.Client`:** maps HTTP statuses to error codes, retries a failed GET/PUT/PATCH once within the deadline, and refuses cross-host redirects.
- **`tracker.EncodeMarker`/`DecodeMarker`:** keep `client_ref` and `sdd` links in a description when the backend has no field for them.

Test with `kittest.Run(t, provider, config)` against a fake of the API. It runs the same conformance sequence as `qrtx tracker check --allow-writes`. The GitHub and Jira providers in `src/qrtx-tracker-*/provider/` are worked examples, with their API fakes in `src/qrtx-tracker-*/provider/fakeapi`.

## Checking a plugin

```bash
qrtx tracker check --backend <name>                 # read-only: capabilities, list_issues
qrtx tracker check --backend <name> --allow-writes  # also create (twice), get, update, transition, comment
```

## Alignment with other work

- **ai-sdlc:** the operation names follow ai-sdlc's `IssueTracker@v1` (`listIssues`, `getIssue`, `createIssue`, `updateIssue`, `transitionIssue`), so a bridge to it is a thin mapping.
- **Linear and omnitrack:** the status categories match Linear's state types and omnitrack's normalized categories.

## Gherkin export and evidence tags

`qrtx docs features [--change <slug>] [--check]` exports the scenarios of a change to `features/<slug>.feature`. With no `--change` it exports every active change (the archive is not exported). Each file starts with the line `# qrtx:generated by qrtx docs features; do not edit`, and a file without that line was written by hand and is never touched. `WHEN` becomes one `When` step and `THEN` one `Then` step, verbatim. Each scenario is tagged `@S<n>` (its own id) and one `@Q<n>` for each requirement it proves:

```gherkin
@S1 @Q1
Scenario: S1
  When the user runs `x`
  Then two packages show
```

`--check` writes nothing and fails for a file that is missing or differs from the scenarios, so a CI step can keep the files current.

A scenario that has evidence (see below) also carries tags for it, after its `@Q<n>` tags:

| Tag | Means |
|---|---|
| `@evidence-pass` | the recorded check passed |
| `@evidence-fail` | the recorded check failed |
| `@evidence-stale` | the scenario's `WHEN` or `THEN` text changed after the recording (it comes after the result tag) |
| `@evidence-unreadable` | the scenario's evidence file cannot be read; the export names it and goes on |

```gherkin
@S1 @Q1 @evidence-pass @evidence-stale
Scenario: S1
```

A scenario with no evidence gets none of these, so a file exported before the evidence existed is still current. Recording evidence changes the tags, so `docs features --check` fails after an `evidence record` until `docs features` is run again. A change name that `evidence list` refuses (it takes lowercase words joined by hyphens) still exports, with no evidence tags and one line naming the reason.

The export does not write `@sdd:`, `@req:`, `@issue:` or `@project:` tags. Tracing a scenario back to issues is still planned.

### Evidence per scenario

`qrtx evidence` records what a scenario's check left behind, as files committed in git beside the change that owns the scenario: `sdd/changes/<slug>/evidence/S<n>.json`, plus the screenshots in `evidence/S<n>/`. The folder moves with the change when it is archived.

- `qrtx evidence record --change <slug> --scenario S1,S2 -- <command>` runs the command (it must pass the same allowlist as `run-validate`, so it is refused when it is not one plain command), streams its output and stores none of it, and writes one file per scenario. `run-validate` writes the same file for each Validate line it runs that says `covers S<n>`. A ticked line is not run again, so record it with this command.
- `qrtx evidence attach --change <slug> --scenario S1 --file shot.png [--note <text>]` copies a PNG, JPEG, GIF or WebP file, judged by its content (a file that only starts with the right signature is refused) and at most 2 MiB (`evidence_max_bytes` in `.sdd.yaml`), to `evidence/S1/<12 hex of its sha256>.<ext>`. Attaching the same bytes again changes nothing. Review an image before you commit it: images are not scanned for secrets.
- `qrtx evidence list [--change <slug>] [--json]` shows each scenario's result (`pass`, `fail` or `none`), whether its text changed since it was recorded (`stale`), and its screenshots, for every active change or for the one named, which may be archived. `--json` prints `{"schema": "qrtx.evidence.list", "version": 1, "evidence": [...]}` with the keys `<slug>/S<n>`; that is the read contract for joining evidence to the `.feature` files.

A file holds the command, its exit status, `base` (the commit `HEAD` pointed at when it ran, so the commit that carries the file is its child), `dirty` (uncommitted changes outside the change folder), the id of the Validate line that ran it, a hash of the scenario's `WHEN` and `THEN` text, and the screenshots. It never holds command output or a time, so recording the same result again leaves it byte-identical. The value of a leading `NAME=value` in the command is stored as `<value>`; pass a credential by reference, never in the command line.

The evidence reaches the `.feature` files as the tags above, and the wiki scenario page `generated/bdd-<slug>.md` (and its HTML page) as one `Evidence:` line under each scenario: `pass`, `fail` or `none`, then `stale` when the scenario text changed, then the number of screenshots. The screenshots are counted, not shown or copied to the wiki (`wiki-evidence-screenshots` would do that). Both commands only read the evidence; a broken file or a change name the reader refuses is named once and never stops the export or the generation.
