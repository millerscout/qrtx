```change
name: tracker-planka
status: planning
packages: []
issues: []
```

## Why

LeadHype wants its qrtx backlog on a kanban board it runs itself, locally, instead of GitHub Issues. Planka v2 is a self-hosted kanban app (Docker, Postgres) with a REST API and per-user API keys. It is free to self-host for internal use under its Fair Use License. qrtx already speaks to trackers through exec plugins (`qrtx-tracker-<name>`) built on `providers/kit`. So the approach is a third plugin, `qrtx-tracker-planka`, plus a pinned local Docker Compose setup and a one-step `qrtx tracker setup planka`.

## User request

"lets plan using planka locally": after weighing GitHub Issues, Kanboard and a local file for the LeadHype repos (database-sales-system and infrastructure), the user chose Planka, run locally. Answers given on 2026-11-29: one board per repo inside a "LeadHype" project; the Compose setup lives in qrtx `examples/`; canceled issues go to the board's Archive list.

## Acceptance

- **Local Planka:** `docker compose -f examples/planka/docker-compose.yml up -d` starts Planka v2.3.1 on `http://localhost:3000`, reachable only from this machine, and `examples/planka/README.md` says how to create the admin user, the "LeadHype" project, a board per repo, and an API key.
- **Setup:** `qrtx tracker setup planka --url http://localhost:3000 --board <board id> --token-env PLANKA_API_KEY --yes` writes the `.sdd.yaml` tracker block and binds `localhost:3000` to that board in `credentials.yaml`, and its built-in check passes.
- **Backlog on the board:** `qrtx tracker add`, `list`, `start <ref> <slug>`, `close` and `close --canceled` create and move cards on that board. `add` puts a card in Backlog, `start` moves it to Doing, `close` to Done, and `close --canceled` to the board's Archive list. Each card's description carries the `sdd:v1` marker with the repo and client ref, and the change ref appears after `start`.
- **No duplicates:** a create that is retried after a timeout leaves one card on the board.
- **Other backends untouched:** GitHub, Jira and file trackers, their tests and the goldens behave as before.

## Requirements

- Q1 `qrtx-tracker-planka` SHALL implement every tracker op of `sdd.adapter/v1` (`capabilities`, `list_issues`, `get_issue`, `create_issue`, `update_issue`, `transition_issue`, `comment`) on `providers/kit`, and pass `kittest.Run` against a fake Planka API.
- Q2 A card's category SHALL come from its list. An active list named in `tracker.config.lists` maps to that category (`backlog`, `unstarted`, `started`), and any other active list maps to `unstarted`. A list of type `closed` maps to `completed`, and the board's `archive` or `trash` list maps to `canceled`. The status name SHALL be the list's name, or `Archive` or `Trash` for those built-in lists, whose name is null.
- Q3 A transition SHALL move the card with `PATCH /api/cards/:id` (`listId`, plus `position` at the end of the list for active and closed lists). A non-empty `native` names the target list and wins. Otherwise `backlog`, `unstarted` and `started` go to the configured active list, `completed` goes to `lists.completed` or else the board's only closed list, and `canceled` goes to the board's archive list. A missing target list, or zero or several closed lists with no `lists.completed`, SHALL fail with `invalid_transition` naming the list, as Jira does. `create_issue` SHALL create the card (`type: project`, `position` at the end) in the list for `in.Category`, defaulting to backlog.
- Q4 `create_issue` with a `client_ref` and `Fresh` false SHALL return the existing card when a card in an active, closed or archive list already carries that client ref in its marker. A replayed create (a new plugin process, `Fresh` false) SHALL leave exactly one card. The create POST is not retried inside one process (`kit` never retries an unsafe POST).
- Q5 `list_issues` SHALL cover every card on the board: the board's active and closed lists from `GET /api/boards/:id`, then the archive list page by page (`GET /api/lists/:id/cards` with its `before` cursor), behind one opaque cursor. Filters `categories`, `labels`, `change` and `text` SHALL apply in-process; `assignee` never matches, since members are a non-goal. Trashed cards are not listed.
- Q6 Labels SHALL be the board's labels, created on first use. Priority and links SHALL use the shared `sdd-prec` line (`tracker.EncodePrec`), and comments SHALL post to the card.
- Q7 The plugin SHALL authenticate only with an API key from `kit.Credentials(host:port of url, board id)`, sent as `X-Api-Key`. A 401 SHALL be an `auth` error saying the key is missing, invalid, or the server is older than v2.0.3 (no API keys). The plugin SHALL NOT call `/api/access-tokens`.
- Q8 `qrtx tracker setup planka` (and `qrtx init --tracker planka`) SHALL take `--url`, `--board` and `--token-env` or `--token-command`. It writes `tracker: {backend: planka, config: {url, board}}` and binds the url's `host:port` with scope = board id, like the GitHub case.
- Q9 `examples/planka/docker-compose.yml` SHALL pin `ghcr.io/plankanban/planka:2.3.1` and a Postgres major version, bind port 3000 to `127.0.0.1` only, and read `SECRET_KEY` from an env file the user creates, never a literal secret.
- Q10 A real-Planka check SHALL run only when `QRTX_PLANKA_URL`, `QRTX_PLANKA_BOARD` and `QRTX_PLANKA_API_KEY` are set, and skip with a message otherwise.
- Q11 Existing backends SHALL behave as before: `go test ./...` (GitHub, Jira, file, goldens) stays green with no golden updates.

## Scenarios

- S1 (Q1) WHEN `go test ./providers/planka/` runs `kittest.Run` against the fake THEN every conformance op passes.
- S2 (Q2) WHEN the fake board has lists Backlog, To do, Doing (active), Review (active, unmapped), Done (closed), plus archive and trash (null names), with one card in each THEN `list_issues` reports backlog, unstarted, started, unstarted, completed and canceled (`Archive`), with each status name equal to its list name, and `get_issue` on the trash card reports canceled (`Trash`).
- S3 (Q3) WHEN an issue is transitioned to started, then completed, then canceled THEN the fake records `PATCH /api/cards/:id` with the Doing, Done and archive list ids in that order, with `position` on the first two. The fake answers 422 to a move into an active or closed list, or a create, that lacks `position` (or `type`). WHEN `lists.started` names a list the board lacks, or the board has two closed lists and no `lists.completed`, THEN the transition returns `invalid_transition` naming it, and the card does not move.
- S4 (Q4) WHEN the fake stores a created card and then stalls past the deadline, and a second provider (fresh `Init` and deadline, as an outbox replay) creates with the same `client_ref` and `Fresh` false THEN it returns that card and the board holds one card. WHEN the matching card has been moved to the archive list THEN create still returns it instead of making a new one. WHEN `Fresh` is true THEN no scan request is made.
- S5 (Q5) WHEN the archive list holds 120 cards (three pages of 50) THEN `list_issues` returns all of them across cursor pages, with no card twice.
- S6 (Q6) WHEN an issue is created with label `bug` and priority 2 THEN the board gains a `bug` label once (not on a second create), the card has it, and `get_issue` returns priority 2 from the `sdd-prec` line.
- S7 (Q7) WHEN the fake returns 401 THEN the plugin returns `auth` with the message naming the key and v2.0.3. WHEN the plugin runs any op THEN the fake saw `X-Api-Key` on every request and no request to `/api/access-tokens`. WHEN `url` is `http://example.com` THEN it is refused as non-https (kit loopback rule).
- S8 (Q8) WHEN `qrtx tracker setup planka --url http://localhost:3000 --board 123 --token-env PLANKA_API_KEY --yes` runs in a temp repo with the fake on localhost THEN `.sdd.yaml` has `backend: planka` with that url and board, `credentials.yaml` binds `localhost:3000` (or the fake's port) with scope `123`, and the check lines pass. Without `--board` THEN it fails naming `--board`.
- S9 (Q9) WHEN `docker compose -f examples/planka/docker-compose.yml config` runs with `.env.example` copied to a temp `.env` THEN the image is `ghcr.io/plankanban/planka:2.3.1`, the port is `127.0.0.1:3000:1337`, and `SECRET_KEY` comes from `env_file`. Without `.env` THEN it fails naming the file.
- S10 (Q10) WHEN `go test ./providers/planka/ -run TestRealPlanka` runs without the three env vars THEN it skips with a message. WITH them against the local Compose Planka THEN conformance passes, a list of more than 50 archived cards pages correctly (proving the `before[...]` query form), and the cards it made end in Archive.
- S11 (Q11) WHEN `go test ./...` runs THEN it passes with no golden file changed.

## Decisions

- D1 Talk to Planka's REST API with an API key in `X-Api-Key`, through a `kit.AuthFunc`. Rejected: the email/password exchange at `/api/access-tokens`, because qrtx never stores passwords and that route can demand TOTP and terms acceptance.
- D2 The plugin is `qrtx-tracker-planka` in this repo, with a hand-written fake (`providers/planka/fakeapi`) built from the route list and observed behaviour. Rejected: copying Planka code into the fake, because Planka is under the Fair Use License and qrtx is Apache-2.0; and a separate repo, because GitHub and Jira live here too.
- D3 One board per repo, configured by board id (`tracker.config.board`, shown in the board's URL), which is also the credential scope. Rejected: one shared board with repo labels (the user chose a board per repo); and naming the board by title, because titles can repeat across projects.
- D4 Category comes from the list (Q2), with active-list names configured in `tracker.config.lists`, defaulting to `Backlog`, `To do` and `Doing`. Canceled is the board's built-in archive list. Rejected: a `canceled` label in Done (the user chose Archive); and labels for every state, because lists are how Planka shows state.
- D5 Idempotent create scans markers once in active, closed and archive lists, only when `Fresh` is false (Q4). It pages the whole archive list: Planka's `search` input was not checked to cover descriptions, so it is not used. Rejected: GitHub's 3s rescan, because Planka reads from Postgres with no search-index lag; and a "reference" field, because Planka cards have none.
- D6 Priority and links reuse the `sdd-prec` description line, and labels are board labels created on first use with one fixed color. Rejected: Planka custom fields for priority, because they need extra setup per board and the `sdd-prec` line already works for GitHub.
- D7 The local setup is `examples/planka/` in qrtx, pinned to v2.3.1, bound to 127.0.0.1. Rejected: `latest`, because the API changes between majors; and an uncommitted folder under `~/projects/leadhype` (the user chose `examples/`).
- D9 Category-to-list mapping lives in `tracker.config.lists`, because the plugin must map lists back to categories when listing, and it only gets config. `tracker.status_map`'s `native` still works for transitions and wins. Rejected: only `status_map`, because `list_issues` never sees it.
- D10 `board` is read as a JSON string or integer (`json.Number`), since 19-digit snowflake ids that a hand-written YAML leaves unquoted lose precision as float64. Rejected: requiring quotes, because YAML users won't know.
- D8 Webhooks stay out; sync keeps polling through `list_issues`. Rejected: Planka webhooks now, because qrtx's sync has no webhook receiver yet.

## Risks

- Planka changes its API in a minor release → the image and the fake are pinned to v2.3.1, the real check (Q10) is the canary, and docs name the tested version.
- A board with hundreds of cards makes a replayed create's scan slow, and it must finish inside one plugin deadline (about 27s at the default timeout) → the scan runs only when `Fresh` is false, stops at the first match, gets active and closed cards in one call. A scan that runs out of time returns `unavailable`, so the outbox retries it later.
- A new Planka board has only Archive and Trash → the README creates Backlog, To do, Doing (active) and Done (closed), and a missing list fails with `invalid_transition` naming it.
- The API key's user is admin but not a board member, and card writes need board-editor rights → the README has that user create the board or join it as editor.
- The trash list empties itself, so a canceled card can vanish → canceled goes to Archive, not Trash. A card deleted by hand is `not_found`, like a deleted GitHub issue.
- A user puts a real secret in the compose file → `SECRET_KEY` comes only from a git-ignored `.env`, and the README generates it with `openssl rand -hex 64`.

Deploy: ship the plugin binary with the next qrtx release (`go install ./cmd/qrtx-tracker-planka`). Older qrtx versions never see `backend: planka`; a repo configured for it with no plugin gets the existing "plugin not found" error.

Rollback: set `tracker.backend` back to `file` (or remove the block). Cards stay on the Planka board and can be read there; nothing in the repo besides `.sdd.yaml` changes.

## Observed

- Planka's latest release is v2.3.1 (2026-11-05, GitHub releases API). Routes were read from `server/config/routes.js` at `master`, and controllers and models at the `v2.3.1` tag:
  - Auth (`server/api/hooks/current-user/index.js`): `Authorization: Bearer <token>` or `X-Api-Key: <key>`. API keys are created by `POST /api/users/:id/api-key`, which `config/policies.js` limits to admins (`is-admin`).
  - `GET /api/boards/:id` returns lists, labels and cards, but only cards in "finite" lists (`List.FINITE_TYPES = [active, closed]`); archive and trash cards are not included.
  - `GET /api/lists/:listId/cards` pages 50 cards (`LIMIT = 50` in the Card query methods) with a `before: {listChangedAt, id}` cursor and an optional `search`.
  - List types are `active`, `closed`, `archive` and `trash`. A card has `name`, `description`, `listId`, `position`, `type` (`project` or `story`, required on create) and `isClosed`, and no external-reference or priority field.
  - Labels need `position`, `name` and `color` (`Label.COLORS`, e.g. `muddy-grey`). Card labels link by `labelId`. Comments take `text`.
  - Webhooks exist (`/api/webhooks`) but are not used here (D8).
- V1.4 ran on 2026-11-29 against a throwaway local Planka 2.3.1 (this compose file; terms accepted for the test admin with the user's OK). `TestRealPlanka` passed, including archive paging past 50 with the `before[listChangedAt]`/`before[id]` query form. With the built binaries, `qrtx tracker setup planka`, `tracker check --allow-writes` (all 10 lines pass), and `tracker add` → `start` → `close` moved a real card Backlog → Doing → Done. The instance and its volumes were then deleted.
- `providers/kit/http.go`: `NewClient` allows `http` only for a loopback host (`isLoopback`: `localhost` or a loopback IP), and auth is pluggable through `AuthFunc` (`BearerAuth`, `BasicAuth`).
- `providers/kit/credentials.go:116` `Credentials(hostport, scope)` reads the binding for `host:port`.
- `providers/github/github.go` is the model: `findByClientRef` with its 3s rescan, `EncodeMarker`/`EncodePrec`, `ensureLabel`, `TransitionIssue`. With `cmd/qrtx-tracker-github`, the provider is about 700 lines.
- `cli/setup.go:79-131` has `github` and `jira` cases, and its empty-backend error says `(github or jira)`.
- `cli/setup_test.go:260` runs `tracker check --backend <b> --allow-writes` against the fakes.
- `.github/workflows/nightly.yml` runs the real GitHub check only when `TRACKER_SCRATCH_TOKEN` is set.
- Licence: Planka is "fair-code" under its Fair Use License; internal self-hosting is free, and OIDC/SSO moved to Pro in v2.2.0 (project docs and issue #1754).

## Assumptions

- LeadHype runs Planka only on the developer's machine for now (localhost), so no TLS or SSO.
- The user is the Planka admin locally and creates the API key in the admin screen.
- Moving a card into a closed-type list sets `isClosed` on the server; the plugin reads category from the list type either way.

## Non-goals

- Planka v1, or servers older than v2.0.3 without API keys.
- Password or TOTP login, OIDC/SSO.
- Webhooks and real-time sync (D8).
- Listing trashed cards (Trash empties itself).
- Card members (so `assignee` filters never match), due dates, task lists, attachments and custom fields.
- Hosting Planka for anyone outside LeadHype (that needs Planka Pro).

## Deferred

- Wiring database-sales-system and infrastructure to Planka: after release, run `qrtx tracker setup planka` in each repo, left uncommitted for the user to review. This is setup in those repos, not a qrtx change.
- `tracker-planka-webhooks`: push updates from Planka webhooks into sync once sync has a receiver.

## Tasks

### Phase Planka provider
{: id="phase-01" status="accepted" file="phases/01-provider.md"}

### Phase setup command
{: id="phase-02" status="accepted" file="phases/02-setup.md"}

### Phase local Planka, real check and docs
{: id="phase-03" status="accepted" file="phases/03-local-docs.md"}

## Validate

- [x] V1.1 `go test ./providers/planka/ -count=1` covers S1–S7. covers S1,S2,S3,S4,S5,S6,S7
- [x] V1.2 `go test ./cli/ -run 'TestTrackerSetup|TestInit|TestProviderBinaries|TestTrackerPlankaLifecycle' -count=1` covers S8. covers S8
- [x] V1.3 `go test ./... -count=1` passes with `git status --short testdata/golden` empty. covers S11
- [x] V1.4 manual: with the local Compose Planka up and the three `QRTX_PLANKA_*` vars set, `go test ./providers/planka/ -run TestRealPlanka -v` passes, including more than 50 archived cards; without them it skips. covers S9,S10

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/tracker-planka/` in the qrtx repo, and the LeadHype wiring is listed under Deferred as setup, not as tasks here.

## Review

- R1 S2 vs Q5/Q2: trash cards are never listed → Q5 says so and S2 checks trash only through `get_issue`; listing Trash is a Non-goal.
- R2 Q3, S3, 1.1/1.2: Planka needs `position` for moves into active or closed lists and on create, and `type` on create → Q3 says so, and the fake answers 422 without them (S3).
- R3 S4, task 1.3 vs `kit.Client.Do` and the per-process deadline: the kit never retries a create, so the retry is an outbox replay in a new process → S4 uses a second provider with `Fresh` false; the scan's time budget is a Risk.
- R4 Acceptance: there is no `tracker done`, and `add` writes no change ref → Acceptance names `add`, `list`, `start <ref> <slug>`, `close`, `close --canceled`, and the change ref arriving after `start`.
- R5 A1/A2/D4 vs new Planka boards (Archive and Trash only): create's list and the closed-list rule were missing → the README creates the four lists; Q3 covers create's list and zero or several closed lists; a Risk notes the missing-list error.
- R6 Q2 vs null names on archive and trash → status names `Archive` and `Trash` (Q2, S2).
- R7 Q5 vs `IssueFilter`: there is no `client_ref` filter, and `text`/`assignee` were missing → Q5 lists `categories`, `labels`, `change`, `text` in-process; `assignee` never matches.
- R8 D4/Q3 vs `tracker.status_map` and Jira's `invalid_transition` → D9: `config.lists` owns the mapping, `native` wins on transitions, and errors use `invalid_transition`.
- R9 Q9/S9/3.1: the Postgres settings were missing, and `compose config` fails without `.env` → task 3.1 lists them; S9 copies `.env.example` to a temp `.env`, and checks the error without it.
- R10 D3/Q8: snowflake board ids in unquoted YAML → D10 reads `board` as `json.Number`; the README and tests quote it.
- R11 task 2.1 verify missed `TestProviderBinaries` and `pluginPath` → both named in 2.1 and V1.2.
- R12 D5: `tracker add` sends `Fresh` → D5 skips the scan when `Fresh` (S4 checks it). During apply, `search` was dropped, because its fields were never checked.
- R13 hint: `before` cursor → not a conflict: `GET /api/lists/:id/cards` works for archive with `before{listChangedAt,id}`, newest first, 50 per page. The HTTP query form is unproven, so S10/V1.4 page more than 50 archived cards on a real Planka.
- R14 Q7/S7 auth → not a conflict: `X-Api-Key` is read and 401 is mapped to `auth`. Board-editor rights became a Risk and a README step.
- R15 Q7/Q8/S8 host:port binding → not a conflict: `hostOf` and `NewClient` both use `u.Host`, so `localhost:3000` and the fake's `127.0.0.1:<port>` bind alike.
- R16 S10 cleanup → not a conflict: `tracker.Conformance` already ends by canceling, so cards end in Archive.
- R17 hint: `.claude/skills` in `cli/cli.go:424` → not a conflict: Planka touches no skills; `init` runs skills install before `trackerSetup`.
- R18 hint: `nightly.yml` → not a conflict: no Planka nightly job, since the server is localhost-only and V1.4 checks it by hand.
- R19 C1 vs Rule 1 → not a conflict: the plan lives under `sdd/changes/tracker-planka`, and the LeadHype wiring is Deferred.
