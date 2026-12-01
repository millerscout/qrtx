```change
name: tracker-kaneo
status: complete
packages: []
issues: []
```

## Why

A team wants its qrtx backlog on Kaneo, a self-hosted, MIT-licensed project board, instead of Planka. qrtx already reaches trackers through exec plugins built on `providers/kit`, so Kaneo is a fourth plugin, `qrtx-tracker-kaneo`, with a pinned local Docker Compose setup and `qrtx tracker setup kaneo`. Planka's way of keeping qrtx data (a hidden comment in the description) does not work here: Kaneo's editor deletes it on the first edit. The plugin keeps that data in a Kaneo custom field instead. The protocol, the kit and the other providers do not change.

## User request

"ok planka is implemented now we need a new provider Kaneo lets plan it", then "we need to change anythin on qrtx?". Answers given on 2026-11-30: Kaneo replaces Planka for the user's own project; qrtx backlog maps to Kaneo's `planned` status and canceled to `archived`, with In Progress and In Review both counting as started; the editor behaviour was to be tested on a local Kaneo before planning.

## Acceptance

- **Local Kaneo:** `docker compose -f examples/kaneo/docker-compose.yml up -d` starts Kaneo 2.50.0 on `http://localhost:5173`, reachable only from this machine, and `examples/kaneo/README.md` says how to create the first account, a project per repo and an API key.
- **Setup:** `qrtx tracker setup kaneo --url http://localhost:5173 --project <project id> --token-env KANEO_API_KEY --yes` writes the tracker block, binds the host and project in `credentials.yaml`, and its check passes.
- **Backlog on the board:** on a project with Kaneo's default columns, `tracker add` puts a task in the Backlog (`planned`), `start <ref> <slug>` moves it to In Progress, `close` to Done, and `close --canceled` archives it.
- **Edits are safe:** after someone edits a task's description in Kaneo's UI, qrtx still knows its change refs, links and client ref.
- **No duplicates:** a create retried after a timeout or a rate limit leaves one task.
- **Replacing Planka:** switching a Planka repo with `--migrate copy` finishes under Kaneo's rate limit, keeps title, description, labels, priority, links and status category, and old refs resolve to the new tasks.
- **Other backends untouched:** file, GitHub, Jira and Planka behave as before.

## Requirements

- Q1 `qrtx-tracker-kaneo` SHALL implement every tracker op of `sdd.adapter/v1` (`capabilities`, `list_issues`, `get_issue`, `create_issue`, `update_issue`, `transition_issue`, `comment`) on `providers/kit`, use only routes present in Kaneo 2.50.0, and pass `kittest.Run` against a fake Kaneo API.
- Q2 A task's category SHALL come from its status: `planned` is backlog, `archived` is canceled, a column with `isFinal` is completed, a column whose slug is in `tracker.config.columns.started` (default `in-progress`, `in-review`) is started, and any other column is unstarted. The status name SHALL be the column's name, or `Planned` or `Archived`.
- Q3 A transition SHALL send `PUT /api/task/status/{id}`. A non-empty `native` names a column slug, a column name, `planned` or `archived` (case-insensitive) and wins. Otherwise backlog goes to `planned`; unstarted to `columns.unstarted` (default `to-do`); started to the first existing slug in `columns.started`; completed to `columns.completed` or else the only final column; canceled to `archived`. A missing target, or zero or several final columns with no `columns.completed`, SHALL fail with `invalid_transition` listing the allowed statuses, as SHALL a configured target whose Q2 category differs from the requested one.
- Q4 qrtx's `client_ref`, change refs and links SHALL live in a project text custom field named `qrtx`, created on first write, and never in the description. A create SHALL send it in the same request as the task. A missing or blank value SHALL read as empty and be writable. A non-blank value that is not valid qrtx JSON SHALL read as empty, and an update that would overwrite it SHALL fail with `invalid` naming the task. Writes use the `qrtx` field with the lowest position, then lowest id.
- Q5 A create with `Fresh` false SHALL return the existing task (the one with the lowest number if several) whose field value carries that client ref, in any status, adding any requested label it lacks; otherwise it creates one task directly in the status for `in.Category` (backlog by default). All reads a create needs SHALL happen before its `POST`; the returned issue is built from responses, and any failure after the `POST` SHALL be `unavailable`, so the caller retries with the same client ref.
- Q6 `list_issues` SHALL return every task of the project, planned and archived included, 100 a page sorted by `number`, newest first (sync reads only the first 200), behind an opaque cursor, with complete labels (following `relatedPage`) and full descriptions (reading the task when `descriptionDeferred`). Filters `categories`, `labels`, `change` and `text` apply in-process; `assignee` never matches.
- Q7 Priority SHALL use Kaneo's native field: 1 `urgent`, 2 `high`, 3 `medium`, 4 `low`, 0 or none `no-priority`, read as no priority. An `update_issue` that sets 0 SHALL return priority 0.
- Q8 Labels SHALL be Kaneo task labels, matched by name ignoring case, added with `POST /api/label` (with `taskId`, `workspaceId` and color `#6b7280`) and removed with `DELETE /api/label/{id}/task`. The plugin SHALL never delete a workspace label.
- Q9 `updated_at` SHALL be a valid RFC 3339 `date-time` (the task's `createdAt` to the second, with a nine-digit fraction derived from a hash of the fields below) that SHALL change whenever title, description, status, priority, labels or the qrtx field change, and stay equal otherwise, in both list and get (labels sorted before hashing).
- Q10 The plugin SHALL authenticate with `Authorization: Bearer <API key>` from `kit.Credentials(host:port of url, project id)`. 401 and 403 SHALL be `auth` errors naming the key, and on 403 any `missingPermissions` (read by the plugin's own transport, because `kit` drops that field). An unknown id, or a readable task of another project, SHALL be `not_found`; a task in a project the key cannot open stays `auth`. Every write, comments included, SHALL check the task's project first.
- Q11 On a 429 with `Retry-After`, the plugin SHALL wait and resend any request except a comment `POST` when the wait ends before the plugin deadline, and SHALL repeat the client-ref lookup before resending a create that has one; otherwise it returns `rate_limited` with the retry time (`unavailable` after a create's `POST`, per Q5). `tracker setup kaneo` SHALL write `timeout: 90` unless the existing Kaneo block sets a timeout, and a migration into Kaneo SHALL use it.
- Q12 A comment longer than 10,000 UTF-16 units SHALL be cut to that limit, ending in `… (truncated by qrtx)`, and posted once.
- Q13 `qrtx tracker setup kaneo` (and `qrtx init --tracker kaneo`) SHALL take `--url`, `--project` and `--token-env` or `--token-command`, and usage and error texts SHALL name `kaneo`. A rerun for the same url and project SHALL keep `config.columns`.
- Q14 `examples/kaneo/` SHALL pin `ghcr.io/usekaneo/kaneo:2.50.0` and `postgres:16-alpine`, publish only `127.0.0.1:5173`, and read secrets only from a git-ignored `.env`.
- Q15 A real-Kaneo test SHALL run only when `QRTX_KANEO_URL`, `QRTX_KANEO_PROJECT` and `QRTX_KANEO_API_KEY` are set, and skip with a message otherwise.
- Q16 Existing backends SHALL behave as before.

## Scenarios

- S1 (Q1) WHEN `go test ./providers/kaneo/` runs `kittest.Run` against the fake THEN every conformance op passes, and the fake, which answers 404 to routes absent from 2.50.0 (such as `PATCH /api/task/{id}`), saw none.
- S2 (Q2) WHEN the fake project has the default columns plus `Blocked`, with a task in each column, in `planned` and in `archived` THEN the categories are unstarted (To Do), started (In Progress, In Review), completed (Done), unstarted (Blocked), backlog and canceled, with matching status names.
- S3 (Q3) WHEN a task goes started, completed, canceled, backlog THEN the fake records status `in-progress`, `done`, `archived`, `planned`. WHEN there are two final columns and no `columns.completed`, or `columns.started` names only missing slugs THEN the transition returns `invalid_transition` and the status is unchanged. WHEN `native` is `In Review` THEN the status is `in-review`. WHEN `columns.completed` names a non-final column THEN close is `invalid_transition`.
- S4 (Q4) WHEN a task is created with a client ref and a change ref THEN one `POST /api/task/{project}` carries the field value, the stored description equals the input, and after the fake rewrites the description as the editor does, `get_issue` returns the same refs and a description without trailing `&nbsp;` lines. WHEN the field value is `hello` THEN get returns no refs, and `update_issue` adding a ref fails with `invalid` and leaves the value. WHEN the value is missing or blank THEN adding a ref succeeds.
- S5 (Q5) WHEN the fake stores a created task and stalls past the deadline, and a second provider creates with the same client ref, `Fresh` false THEN it returns that task and the project holds one. WHEN the task is archived first, or the first create failed on its second label THEN the replay returns it, with both labels. WHEN `Fresh` is true THEN no field values are read. WHEN a label request fails after the `POST` THEN the error is `unavailable`.
- S6 (Q6) WHEN the project holds 205 tasks including planned and archived, one page carries over 100 labels, and one description exceeds 64 KB THEN `list_issues` returns each task once with all labels and the full description, newest first.
- S7 (Q7) WHEN issues are created with priority 1 to 4, 0 and none THEN the fake stores `urgent`, `high`, `medium`, `low`, `no-priority`, `no-priority`, and get returns 1 to 4 and no priority; `tracker priority <ref> 0` succeeds.
- S8 (Q8) WHEN labels change from `[bug, ui]` to `[Bug, api]` THEN `bug` stays, `ui` is removed with the `/task` route, `api` is added, and another task's `ui` label remains.
- S9 (Q9) WHEN a title, description, status, priority, label or field value changes between two lists THEN that task's `updated_at` differs and no other does; list and get agree.
- S10 (Q10) WHEN the fake answers 401, or 403 with `missingPermissions` THEN the error is `auth` with that text. WHEN the id belongs to another readable project THEN every op on it is `not_found` and nothing is written. WHEN `url` is `http://example.com` THEN it is refused as non-https.
- S11 (Q11) WHEN the fake answers one create with 429 and `Retry-After: 1` under a long deadline THEN the create succeeds with one task. WHEN the wait exceeds the deadline THEN the error is `rate_limited` carrying the seconds and no task exists. WHEN a comment gets 429 THEN it is sent once and returns `rate_limited`.
- S12 (Q11) WHEN setup copies 30 issues from the Planka fake to a Kaneo fake that rate limits every 20 requests, once with `Retry-After: 28`, THEN the copy completes without a second run, `.sdd.yaml` has `timeout: 90`, categories, labels, priority and links match, and `qrtx tracker get <old ref>` returns the new task.
- S13 (Q12) WHEN a 12,000-character comment with surrogate pairs near the limit is posted THEN the fake receives one valid comment of at most 10,000 units ending in the truncation note.
- S14 (Q13) WHEN setup runs without `--project` THEN it fails naming `--project`. WHEN it runs with all flags against the fake THEN the block, the binding and the check lines are as in Acceptance, and a rerun keeps hand-added `config.columns`.
- S15 (Q14) WHEN `docker compose -f examples/kaneo/docker-compose.yml config` runs with `.env.example` copied and filled THEN both images are pinned and the only published port is `127.0.0.1:5173`; without `.env` it fails naming it.
- S16 (Q15) WHEN `go test ./providers/kaneo/ -run TestRealKaneo` runs without the variables THEN it skips. WITH them THEN conformance passes, paging with a test page size of 2 returns every task, and the tasks it made end archived.
- S17 (Q16) WHEN `go test ./...` runs THEN it passes, and any golden change is only added `kaneo` text in usage output.

## Decisions

- D1 Plugin `qrtx-tracker-kaneo` in this repo with a hand-written fake in `providers/kaneo/fakeapi`. Rejected: generating a client from Kaneo's OpenAPI file, because the plugin needs about 15 routes and the other providers are hand-written.
- D2 One Kaneo project per repo, `tracker.config.project`, which is also the credential scope. Rejected: one shared project with repo labels, because the Planka setup is one board per repo and migration maps one to one.
- D3 qrtx data goes in a text custom field (Q4). It survives UI description edits, is written atomically on create, and one request reads it for the whole project. Rejected: the hidden description comment, because a UI edit deleted it in the test; a fenced code block in the description, which survived but sits inside the text people edit (the field also shows as an editable chip on each task, but outside that text); external links, because titles stop at 200 characters; comments, because reading them costs one request per task.
- D4 Priority uses the native field and links go in the custom field, so nothing is written to the description. Rejected: the `sdd-prec` line, for the same editor reason.
- D5 Backlog is `planned` and canceled is `archived` (user's choice), so a default project needs no new columns. Rejected: hand-made Backlog and Canceled columns.
- D6 Columns are configured by slug, because the API status value is the slug and a rename keeps it. Rejected: names, which change.
- D7 `updated_at` is `createdAt` with a content-hash fraction (Q9), because 2.50.0 list and get return no modification time, `docs/schema/tracker/v1/issue.json` requires `date-time`, and `sync_watch.go` only compares for equality. The value is not a modification time, which the docs say. Rejected: a `kaneo:<hash>` string, which breaks the schema; plain `createdAt`, which would hide remote changes; reading activity per task, which costs a request each.
- D8 Rate limits are handled inside the plugin with a 90 s timeout (Q11), since a 429 is refused before the handler runs. Comments never wait, because a long send can outlive the daemon's stop and a repeated comment cannot be detected. Rejected: teaching `tracker migrate` to wait, a core change the plugin can avoid; asking users to loosen the limit, which Kaneo 2.50.0 fixes in code for new keys at 100 a minute.
- D9 Bearer auth through `kit.BearerAuth`. Rejected: `x-api-key`, which also works but needs a new `AuthFunc`.
- D10 Comments are truncated (Q12). Rejected: failing, which would leave a queued write that can never succeed; splitting, because a partial failure would repeat parts.
- D11 Kaneo is pinned at 2.50.0, the latest tag on 2026-11-30. Rejected: `latest` or main, whose task `PATCH` route is not in the release.
- D12 Planka stays in qrtx; moving a repository to Kaneo is a setup step after release (Deferred). Rejected: removing the Planka provider, because the migration reads from it and the user asked only to replace it for one project.

## Risks

- A person edits or clears the `qrtx` field, or deletes the field → refs and links for those tasks are lost; invalid values are never overwritten (Q4), the README says to leave the field alone.
- Two plugin processes create the field at once → two `qrtx` fields; reads merge all of them and writes use the lowest position, then lowest id.
- Only an owner or admin can create the custom field (the member role lacks project update), and the read-only setup check does not catch it → the README says to use an owner or admin key; the first write otherwise fails with `auth` naming the permission.
- Update is several requests, so a failure can leave it half applied → each is an idempotent PUT or a label add checked first; the outbox retries queued writes, and the user reruns direct `link` and `priority`.
- A large copy takes minutes (at least 4 requests plus one per label per issue; 100 a minute) → it waits within the timeout and is resumable.
- A send waiting up to 90 s can outlast the daemon's 30 s stop wait, and on Windows the 60 s stale drain lock → comments never wait, a create repeats its lookup after waiting, and the other writes are idempotent.
- A task created or deleted while a list is paging can repeat or skip one entry → the next poll reads it again.
- A project without exactly one final column or a `to-do` column stops a copy → the README says to copy into default columns; the copy resumes after the columns are fixed.
- The field values route is not paged → the response is capped at 32 MB by the kit; at about 300 bytes a task that is far above a few hundred tasks.
- A duplicated task copies the field, so two tasks share a client ref → a replay picks the lowest number.
- Port 5173 is also Vite's default → the README shows how to change the port and `KANEO_CLIENT_URL` together.

Deploy: release `qrtx` and `qrtx-tracker-kaneo` together (setup needs the new `kaneo` case); start Kaneo; then switch repos one at a time from one clone, after upgrading every clone. Older qrtx never sees `backend: kaneo` until a repo is switched.

Rollback: a failed copy writes no new tracker block, so the repo stays on Planka; run setup again to resume or choose another backend. After a switch, `tracker.previous` keeps Planka refs readable; switching back is another `tracker setup planka`, and Planka's data is never modified by a copy.

## Observed

qrtx at `af91083` (main):
- `providers/kit/provider.go` is the whole provider interface; `providers/planka/planka.go` is the model. `grep -niI planka cli/*.go *.go` finds backend names only in `cli/setup.go` (case and empty-backend error), `cli/cli.go` (init usage) and `cli/tracker.go` (tracker usage). So no protocol, kit or core library change is needed.
- `providers/kit/http.go`: `Do` retries once, only safe requests and only within the deadline; it maps 429 with `Retry-After` to `rate_limited`.
- `tracker_exec.go` `pluginDeadline` is the timeout minus at most 3 s; the default timeout is 30 s (`repoconfig.go`). `tracker_setup.go` writes `timeout` when set.
- `tracker_migrate.go` `copyIssues` stops at the first create error and resumes on the next setup; `ResolveMovedRef` follows chains, so `file:` refs copied to Planka resolve on to Kaneo. No rate-limit wait exists there.
- `sync_watch.go:230` compares `UpdatedAt` for equality only. `docs/schema/tracker/v1/issue.json:37` types `updated_at` as `date-time`.
- A repository on this machine uses `backend: planka` with a few hundred issues, copied there from `file`; it is the first one to move.

Kaneo, source at tag `v2.50.0` and a local `ghcr.io/usekaneo/kaneo:2.50.0` run on 2026-11-30:
- Editing a description in the UI saved `"Hello **marker** test. Edited in UI.\n\n\n\n&nbsp;"`: both `<!-- sdd… -->` lines were gone. A fenced block and a text custom field value both survived an edit.
- `PATCH /api/task/{id}` answers 404. Updates are `PUT /api/task/{status,title,priority,description}/{id}`; a bad status answers 400 listing the valid ones.
- `POST /api/task/{projectId}` needs `title`, `description`, `priority`, `status` (400 without `priority`) and accepts `customFields`, stored with the task. A 5,000-character text value was accepted.
- `GET /api/task/tasks/{projectId}?limit&page&sortBy=number` returns `data.columns[].tasks`, `data.plannedTasks`, `data.archivedTasks`, labels per task, `pagination.totalPages` and `relatedTotalPages` (labels and columns, 100 per `relatedPage`). `description` is null with `descriptionDeferred` above 64 KB. Neither list nor get returns `updatedAt`.
- `GET /api/custom-field/project/{id}/values` returns all task values; `POST /api/custom-field` (needs project update permission) creates a field; `PUT /api/custom-field/value` sets one.
- A default project has `to-do`, `in-progress`, `in-review`, `done` (final). `planned` and `archived` are statuses without a column; `planned` shows in the Backlog tab. `update-column.ts` keeps the slug on rename.
- Labels: `POST /api/label` with `workspaceId` and `taskId` is repeat-safe; `DELETE /api/label/{id}/task` removed it.
- API keys: any user, Settings → Account → API keys, with expiry. `Authorization: Bearer` and `x-api-key` both work; a bad key answers 401. The limit is 100 requests per 60 s: the 429 carried `Retry-After: 60`.
- Comments: `POST /api/comment/{taskId}`; 10,001 characters answer 400.

Apply, 2026-11-30:
- On a fresh volume of `examples/kaneo/docker-compose.yml`, with registration disabled, `localhost:5173` showed the first-account setup form (not submitted); `utils/registration-policy.ts` and `auth.ts` allow that first account.
- V1.4 ran on the throwaway 2.50.0 instance from planning (same image, its own Compose file, project `qrtx spike`), not on a volume of `examples/kaneo/`. `TestRealKaneo` passed with the variables set and skipped without them. A copy of 30 issues from `file` finished in one run in 63 s, waiting out the real rate limit. `add`, `start`, `close`, `close --canceled` and priority 2 then 0 worked on real tasks; after a UI description edit the change ref was still there; an old `file:` ref resolved to its Kaneo task.
- Checked only against the fake: creating the custom field through the plugin (the project already had one), label removal, a second `relatedPage`, deferred descriptions, and a copy from Planka.

## Assumptions

- Kaneo runs on the developer's machine (localhost), so no TLS or SSO.
- The API key belongs to the instance's first account, which owns its workspace.
- `Migrate` builds the destination tracker from the new block, timeout included (S12 proves it).

## Non-goals

- Kaneo versions older than 2.50.0, and Kaneo Cloud billing behaviour.
- Assignees (the `assignee` filter never matches), due dates, subtasks, relations, time entries, attachments.
- Copying comments or attachments during a migration.
- Putting task labels in Kaneo's workspace label picker.
- Setup flags for column names; non-default columns are edited in `.sdd.yaml` after setup.
- Webhooks; sync keeps polling.
- Removing the Planka provider.

## Deferred

- Switching that repository after release: `qrtx tracker setup kaneo … --migrate copy --migrate-scope all`, left uncommitted for the user to review, with Planka kept until the user confirms. Setup in that repo, not a qrtx change.
- `tracker-migrate-scoped` (open plan) lists a scope string per backend. Whichever change lands second adds Kaneo's: lowercased `host:port`, `/`, project id.

## Tasks

### Phase Kaneo provider
{: id="phase-01" status="accepted" file="phases/01-provider.md"}

### Phase setup command
{: id="phase-02" status="accepted" file="phases/02-setup.md"}

### Phase local Kaneo, real check and docs
{: id="phase-03" status="accepted" file="phases/03-local-docs.md"}

## Validate

- [x] V1.1 `go test ./providers/kaneo/ -count=1`. covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S13
- [x] V1.2 `go test ./cli/ -run 'TestTrackerSetup|TestInit|TestProviderBinaries|TestTrackerKaneo' -count=1`. covers S12,S14
- [x] V1.3 `go test ./... -count=1` passes and `git diff testdata` shows at most added `kaneo` usage text. covers S17
- [x] V1.4 manual: with the Compose Kaneo up, `go test ./providers/kaneo/ -run TestRealKaneo -v` passes (and skips without the variables); `add`, `start`, `close`, `close --canceled` move real tasks, and a UI description edit keeps the refs. covers S4,S15,S16

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/tracker-kaneo/` in the qrtx repo; the repository switch is Deferred as setup, not a task here.

## Review

- R1 Q7/S7 vs `tracker_precedence.go` → update returns priority 0 when 0 was set.
- R2 Q10 vs `kit` `apiMessage` dropping `missingPermissions` → the plugin's transport reads it; no kit change.
- R3 Q6/D7 vs sync's 200-issue poll → list newest first.
- R4 Q11/D8 vs daemon stop and Windows drain lock → comments never wait, creates look up again; a Risk records it.
- R5 Q5/Q11 vs the CLI retry hint printing only for `unavailable` → no reads after a create's POST; later failures are `unavailable`; request count corrected.
- R6 Q4 vs tasks made in the UI → blank values are writable.
- R7 S12 passing at the default timeout → one 28 s wait in S12.
- R8 Q10 vs Kaneo's 403 for closed projects → narrowed; writes check the project first.
- R9 Q2/Q3 → targets of the wrong category are rejected.
- R10 Q13/Q3 vs setup rebuilding config → reruns keep `config.columns`; column flags are a Non-goal and a Risk covers copies.
- R11 field creation permission → Risk, Assumption and README step.
- R12 Q8 → label color is required and set.
- R13 field defaults are enforced by Kaneo → that Risk was dropped; field choice has an id tie-break.
- R14 direct writes are not retried by the outbox → Risk reworded.
- R15 Q9 label order → sorted before hashing.
- R17 D7 vs `docs/schema/tracker/v1/issue.json` `date-time` → the hash is carried in a valid timestamp's fraction.
- R16 hint uncited-writer `sdd/changes`, D2,D3,D6,D8 → not a conflict because those files handle local plan files, not Kaneo data, and no manifest format changes.
