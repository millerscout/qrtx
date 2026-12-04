```change
name: tracker-assignee
status: complete
packages: []
issues: []
```

## Why

When qrtx starts work on a tracker issue it never looks at who the issue is assigned to and never says who is working on it. Two people, or two agents for two people, can start the same issue and the board shows nobody on it. This change makes `tracker start` check the assignee, assign the user when the issue is free, and show assignees where qrtx shows issues.

## User request

The user observed that when qrtx works on a task (`qrtx tracker start <ref> <slug>`, `qrtx sync claim` and whatever else begins work on an issue) it neither checks whether the issue already has an assignee nor sets the user as the assignee. Asked what to do when someone else holds the issue, they chose to refuse with an override; asked what the override should do, they said qrtx must alert the user so the user decides, which became two explicit flags. Asked how qrtx learns who the user is, they said a plugin using Google SSO will come later and, for now, a setting in a config file, with the SSO work added to the backlog; they chose a user-level file per backend. Asked about archive, they chose to leave the assignee in place.

## Acceptance

- `qrtx tracker start <ref> <slug>` on an issue assigned to someone else stops before creating anything, names who holds it, and says how to go on; `--force` starts the change and leaves the assignment, `--take` starts it and assigns the user.
- `start` on an unassigned issue assigns the user, once the write has gone out; on an issue the user already holds it writes nothing about assignees.
- Where qrtx cannot know the user, or the backend cannot assign, `start` works as before and, when something could not be checked or written, says what on stderr.
- `qrtx tracker assign <ref>` and `qrtx tracker unassign <ref>` set and clear the assignee at once and fail when the backend did not store it.
- `tracker list` and `tracker get` show an issue's assignee.
- GitHub, Kaneo, Jira and Planka each read and write assignees; the file backend only reads them.
- Archiving a change and `sync claim` leave the assignee alone.
- `--force` still overrides the blockers check, and also the assignee refusal; `--take` fails rather than being ignored when qrtx cannot assign.

## Requirements

- Q1 The user's identity SHALL come from the user-level file `identity.yaml` next to `credentials.yaml`, or from the environment variable `QRTX_ASSIGNEE_<BACKEND>` (the backend name upper-cased, other characters as `_`), which wins. A key is a backend name or `backend@scope`, the longer one winning; its value is that backend's stable user id (a GitHub login, a Jira account id, a Planka or Kaneo user id). qrtx SHALL NOT read an identity from `.sdd.yaml`, and SHALL fail naming the line when the file has a repeated key or a non-string value.
- Q2 The issue schema SHALL gain `assignee_ids`, the stable ids of every assignee, beside `assignee`, the name shown for the first. A plugin that can write assignees SHALL declare `"assign": true` in its capabilities and accept `set_assignee` on `update_issue`: an id makes that user the only assignee and an empty string clears them; the returned issue carries `assignee_ids`. qrtx SHALL send `set_assignee` only to a plugin that declares `assign`, and otherwise fail with `unsupported`. Unknown keys keep surviving a read-modify-write.
- Q3 `qrtx tracker start` SHALL, after reading the issue and before the change is created, refuse with an error that names the assignees and both flags when the identity is set, the issue has assignee ids and the user is none of them (the cases Q5 covers only warn); `--force` SHALL start without changing assignees, and `--take` SHALL start and assign the user, replacing them. `--force` overrides every refusal `start` makes (blockers and assignees) and `--take` only the assignee one, so `--take` on a blocked issue still refuses for its blockers. `--force --take` together SHALL start past both refusals and assign the user. `--take` SHALL fail before anything is created when no identity is set or the plugin does not declare `assign`. A refusal SHALL leave no change, manifest edit or queued write behind.
- Q4 When the identity is set, the plugin declares `assign` and the issue has no assignee, `start` SHALL queue one `update_issue` with `set_assignee`, after its `add_sdd` update and its transition, so no other write waits behind it. The entry says whether the start was `--take`, in a new field of its arguments. When the send runs without `--take`, qrtx SHALL read the issue first, in a branch of `sendEntry` that does not exist today, and send nothing if it is already the user's; if someone else holds it by then, SHALL drop the entry, not retry it, and warn naming the assignee, through a drop that carries its warning text. When the issue is already the user's, `start` SHALL queue no assignee write.
- Q5 Without `--take`, when no identity is set or the plugin does not declare `assign`, `start` SHALL behave as before, and SHALL print one warning on stderr when there is something it could not check or write: the issue has assignees it cannot compare, or an identity is set but the plugin cannot assign. The warning names the assignees and what was skipped. With no identity and no assignee, and whenever no assignment is queued, it SHALL print nothing new. A plugin that fills `assignee` but not `assignee_ids` SHALL get the same warning, never a refusal.
- Q6 A refused assignment (`invalid`, `not_found`, `unsupported`) SHALL be dropped from the outbox with a warning in the drain report, without marking the issue blocked for its other entries, and leave the started change in place; `auth`, `rate_limited` and `unavailable` SHALL keep it in the outbox for the next drain, as for other queued writes.
- Q7 `qrtx tracker assign <ref>` SHALL assign the user and `unassign <ref>` SHALL clear the assignee, each at once and not queued, and each SHALL fail when the issue the plugin returns does not show the change. `assign` SHALL refuse an issue held by someone else unless `--take` is given; `unassign` SHALL refuse one the user does not hold unless `--force` is given. Both SHALL refuse with a message that names the missing identity or capability.
- Q8 `tracker list` and `tracker get` SHALL show the assignee when an issue has one, `list` as a tab field after labels and before `blocked by`, and SHALL print as before when it has none.
- Q9 The file backend SHALL keep `assignee_ids` as read and SHALL NOT declare `assign`, so qrtx never writes a user id into the committed `sdd/issues.jsonl`. Each first-party plugin SHALL read the issue's assignees into `assignee_ids` and `assignee`, and write them: GitHub with `assignees`, Jira with the issue's assignee endpoint, Kaneo with its task assignee endpoint, Planka with card memberships.
- Q10 `qrtx change archive`, `finish-apply` and `qrtx sync claim` SHALL leave an issue's assignee as it is and make no tracker call for it.
- Q11 With no `identity.yaml` and no environment variable, every tracker command's output, apart from the added warnings and fields above, SHALL be as before, and `go test ./...` SHALL pass with golden changes only in added usage text and in tests that count the warnings of a start (`tracker_start_blocked_test.go`).

## Scenarios

- S1 (Q1) WHEN `identity.yaml` holds `github: a` and `kaneo@host/p: b` and `QRTX_ASSIGNEE_GITHUB=c` is set THEN the GitHub identity is `c`, a Kaneo place `host/p` gets `b`, and another Kaneo place gets none. WHEN a key is repeated THEN the command names the line. WHEN `.sdd.yaml` has an assignee key THEN it is ignored.
- S2 (Q2) WHEN an issue with `assignee_ids` and an unknown top-level key is read and written back THEN both survive. WHEN `assign` is not declared and a set is requested THEN qrtx fails with `unsupported` and sends nothing.
- S3 (Q3) WHEN the issue is held by `b` and the user is `a` THEN `start` exits non-zero naming `b` and both flags, and no change directory, manifest edit or outbox entry exists. WHEN `--force` is passed THEN the change exists and the assignee is still `b`. WHEN `--take` is passed THEN the change exists and the assignee becomes `a` once the outbox drains.
- S13 (Q3) WHEN the issue is held by `b` and blocked by an open issue THEN `--take` alone refuses naming the blockers, `--force` alone refuses nothing and leaves `b`, and nothing is created by the refusal. WHEN no identity is set, or the plugin cannot assign, THEN `start --take` exits non-zero before creating anything and says which is missing.
- S4 (Q4) WHEN the issue is unassigned THEN `start` queues the assignment after the `add_sdd` update and the transition, and after the drain the issue is held by `a`. WHEN it is already held by `a` THEN the outbox holds no assignment. WHEN someone else took it between the start and the send THEN the entry is dropped with a warning naming them, and the issue keeps them. WHEN `--take` queued it THEN the send replaces the holder without that check.
- S5 (Q5) WHEN no identity is set and the issue is held by `b` THEN `start` succeeds, assigns nothing, and warns on stderr naming `b` and the missing identity. WHEN no identity is set and the issue is unassigned THEN `start` prints nothing new. WHEN an identity is set and the plugin does not declare `assign` THEN the warning names the plugin. WHEN a plugin fills only `assignee` THEN the warning appears and no refusal.
- S6 (Q6) WHEN the backend answers `invalid` to the assignment THEN the entry is dropped with a warning, the change and the issue's transition stand, and the outbox shows no failed entry for the issue; WHEN it answers `unavailable` THEN the entry stays queued and a later drain sends it.
- S7 (Q7) WHEN `assign` runs on an unassigned issue THEN the returned issue shows `a` and the command prints it. WHEN the plugin returns the old assignee THEN it exits non-zero saying the backend did not store it. WHEN the issue is held by `b` THEN it refuses, and with `--take` it assigns `a`. WHEN `unassign` runs on an issue held by `b` THEN it refuses, and with `--force` it clears.
- S8 (Q8) WHEN an issue has an assignee THEN `get` prints `assignee: <name>` and `list` prints it before any `blocked by`; WHEN it has none THEN both outputs are unchanged.
- S9 (Q9) WHEN each of the four plugins is run through its API fake THEN reading returns the assignee ids, setting one stores it, setting an empty id clears it, and the conformance check passes with writes allowed. WHEN the file backend is asked to set an assignee THEN it fails `unsupported` and `sdd/issues.jsonl` gets no user id. WHEN GitHub answers 422 because the user cannot be assigned THEN the plugin returns `invalid`.
- S10 (Q10) WHEN a change linked to an assigned issue is archived, or `sync claim` takes or releases that issue's key, THEN the assignee is unchanged and the backend receives no assignee call from them.
- S11 (Q11) WHEN no identity is configured and the issue is unassigned THEN `start` queues the writes it queued before and prints what it printed before, and `go test ./...` passes.
- S12 (Q3,Q4) WHEN the user restarts, in a second change, an issue the user already holds THEN `start` is not refused and queues no assignment.

## Decisions

- D1 The identity is read from a user-level file and the environment, for now (the user's choice). Rejected: a key in `.sdd.yaml`, because the file is committed in a public repository; and asking the backend who the token belongs to, because the user plans a Google SSO plugin for that and wants this setting only until then.
- D2 Stable ids, not display names, are compared and written. Rejected: reusing `assignee`, because Jira's is a display name that two people can share and GitHub's login is the only backend where name and id coincide. `assignee` stays the shown name.
- D3 Writing is one new field, `set_assignee`, on the existing `update_issue`, announced by a capability flag. Rejected: new protocol operations, because titles, labels and parents were added the same way and older plugins keep working.
- D4 `set_assignee` makes one user the only assignee. Rejected: add and remove lists, because Kaneo and Jira hold one assignee, and a take on GitHub or Planka should not leave the previous holder on the issue.
- D5 Refusal names two flags, `--force` to start and leave the assignment and `--take` to reassign (the user's choice). Rejected: a terminal prompt, because agents run `start` with nobody to answer, and `--force` that also reassigns, because the user asked to decide.
- D6 `start` queues the assignment as the last entry, with a read-then-write send that is new code, and the send re-reads the issue. The drain marks an issue blocked after a failed entry (`tracker_outbox.go` `DrainOutbox`), so a failing assignment placed earlier would hold back the started transition. Rejected: a direct write at the start, because the outbox keeps the write when the backend is down; and an unconditional queued write, because a stale refusal check could overwrite someone who took the issue meanwhile. One request of window remains; a backend with no compare-and-set cannot close it.
- D7 `assign` and `unassign` are direct writes whose returned issue is checked (new here; `SetTitle` in `tracker_labels.go` does check, though `tracker title` only prints). Rejected: queueing, because the check of the result would run before the outbox drained.
- D8 Archive and `sync claim` do not touch assignees (the user's choice for archive). Rejected: unassigning on archive, because completed issues should keep who did the work; and checking the tracker in `sync claim`, because it is a local lock between sessions that also keys on `<slug>/<task id>`, runs from hooks, and must work offline, while `start` is where qrtx begins work on an issue.
- D9 An unknown identity or a plugin without `assign` only warns (Q5). Rejected: refusing, because a user who has not set the file would be stopped on every assigned issue, even their own.
- D10 The `assignee` filter of `list_issues` is unchanged, so it matches the name an issue shows. Rejected: filtering by id, because it would change what GitHub and Jira already match.

- D11 `--force` skips both refusals of `start` and `--take` only the assignee one. Rejected: a second flag for blockers, because `--force` already means "start anyway" and the refusal text names what it overrides.
- D12 An explicit `--take` fails when qrtx cannot assign. Rejected: warning and continuing as for a plain start, because the user asked for a change that would then not happen.

## Risks

- A person's user id or login sits in a file qrtx reads → it is a user-level file that qrtx only reads, and nothing writes an id into `.sdd.yaml`, a manifest or a commit.
- Between the read and the write someone else takes the issue → the send re-reads and drops its own write (Q4); the remaining window is one request.
- Kaneo and Planka user ids are hard to find by hand → `docs/providers.md` says where each id is shown; a helper that writes the file is Deferred with the SSO plugin.
- Planka's membership endpoints and the Kaneo name of an assignee were not checked against a live board by this plan → the phases for them start with a check against the tested versions (2.3.1 and 2.50.0) and record the result in Observed.
- A plugin from before this change ignores `set_assignee` → qrtx sends it only to a plugin that declares `assign`.
- GitHub reports several assignees and Jira and Kaneo one → `assignee_ids` holds all of them, a refusal counts any of them, and a take replaces them.

Deploy: release qrtx and the plugins together. A new qrtx works with an old plugin (no `assign`: warnings only), and a new plugin works with an old qrtx (the extra fields are ignored). Users set `identity.yaml` after the upgrade.

Rollback: remove `identity.yaml`, or downgrade; assignments already written stay on the issues and can be cleared with `unassign`. An old qrtx reads a queued entry's input without checking unknown keys, so it would send that update with no assignee (an empty update); drain the outbox (`qrtx tracker outbox` shows it empty) before downgrading.

## Observed

- `tracker/issue.go` `Issue` has `Assignee string` and `IssueFilter` has `Assignee`; `UpdateIssueInput` has `Title`, `Description`, `Labels`, `AddRefs`, `AddLinks`, `RemoveLinks`, `Priority`, `SetParent` and no assignee field, so no code path writes an assignee. `docs/tracker-protocol.md` and `docs/schema/tracker/v1/issue.json` list `assignee` as a read-only string and `capabilities` has no assignment flag.
- `tracker_file.go` `matchFilter` compares `Assignee`; the file backend stores the field and never sets it, and its store `sdd/issues.jsonl` is committed.
- `providers/github/github.go` reads only the singular `assignee` login (a multi-assignee issue shows its first) and has `whoami()` (GET `/user`) used only to find created issues; `providers/jira/jira.go` requests the `assignee` field and keeps its `displayName`; `providers/planka/planka.go` and `providers/kaneo/model.go` do not read assignees and say so in `matches` ("an assignee filter never matches"), as do the two provider sections of `docs/providers.md`.
- `tracker_lifecycle.go` `StartFromIssueWith` reads the issue, runs `checkBlockers` (refusing a `BlockedError` unless `StartOptions.Force`), writes the change, then queues `add_sdd` and the started transition; it never reads `is.Assignee`. `cli/tracker.go` passes `--force` only.
- `tracker_lifecycle.go` `queueArchiveTracker` queues a comment and a completion and nothing about assignees.
- `sync.go` `Claim` and `cli/sync.go` `sync claim` take a local lease by key (an issue ref or `<slug>/<task id>`) between sessions and make no tracker call.
- `tracker_labels.go` `SetTitle` is the pattern for a direct write confirmed by the returned issue. `tracker_outbox.go` `outboxUpdateArgs` carries an `UpdateIssueInput` that `sendEntry` decodes with `json.Unmarshal` (unknown keys ignored), so the write fits an existing entry but a guard flag needs a new args field. `DrainOutbox` marks an entry `Failed` on a non-retryable code, keeps it, and blocks the issue's later entries for the pass; only `errDropEntry` removes an entry, and it carries no warning text.
- Kaneo's own API description (`GET /api/openapi` on the local instance, read on 2026-12-01 with no credentials): `GET /api/user/me` returns the current user's `id`, `name` and `email`; a task has `userId` ("the assignee, if any"); `PUT /api/task/assignee/{id}` with `{"userId": <id>|null}` assigns or clears and returns the task. `kTask` in `providers/kaneo/model.go` does not decode `userId`.
- GitHub's `POST`/`PATCH` of `assignees` and Jira's `PUT /issue/{id}/assignee` take a login and an account id; Planka's card memberships are added and removed through its card endpoints. These are from the vendors' public API descriptions, not checked in this repository (Risks).
- Apply (2026-12-01): Kaneo's task detail also carries `assigneeId` and `assigneeName` (same OpenAPI description), so the plugin needs no member listing. The Planka card-membership routes, and Jira's assignee endpoint, were written from their API descriptions and the plugins' fakes; no live Planka or Jira was reached, and the live Kaneo board was not written to.
- Live Kaneo check (2026-12-03, task 3.3, read-only, local board at `localhost:5173`, qrtx 0.10.2): `qrtx tracker check --backend kaneo` exits 0 with `capabilities` and `list_issues` (5 issues) passing; no write operation ran. `qrtx tracker list --all --json` returned 184 issues and none carried an `assignee` or `assignee_ids`, so every task on the board is unassigned and no assigned task was read against a live board. `GET /api/user/me` and a member listing were not called (the plugin needs no member listing, see the Apply note above).
- `propose-context` for this slug shows no overlapping change. `tracker-domains` (planned) adds a `role: domain` ref and makes `tracker start` refuse a domain parent; both touch `StartFromIssueWith`, so whichever lands second rebases.

## Assumptions

- The first uses are GitHub and Kaneo; Jira has only been run against its API fake, so its phase is checked the same way.
- A user works under one identity per backend place, so a key per backend or `backend@scope` is enough.
- The Google SSO plugin will supply the identity later and replace `identity.yaml`; nothing here blocks it.
- "Someone else" means an assignee whose id is not the user's, whatever the issue's status.

## Non-goals

- Learning the user from the backend (`whoami`), and the Google SSO plugin: Deferred.
- Assigning on `sync claim`, unassigning on archive or on a claim release.
- Assigning several users, listing "my issues" (`--mine`), or changing the `assignee` filter.
- Assigning phase subtasks, which stay as `tracker-phase-subtasks` creates them.
- Writing the identity into a committed file, or editing `identity.yaml` from qrtx.

## Deferred

- `tracker-identity-sso`: the Google SSO plugin and a `whoami` operation that learns the user's id from the backend token, replacing `identity.yaml`, with a command that shows the identity qrtx will use.

## Tasks

### Phase assignee in the protocol and the identity file
{: id="phase-01" status="accepted" file="phases/01-protocol-identity.md"}

### Phase start checks and assigns
{: id="phase-02" status="accepted" file="phases/02-start-assign.md"}

### Phase GitHub and Kaneo
{: id="phase-03" status="accepted" file="phases/03-github-kaneo.md"}

### Phase Jira and Planka
{: id="phase-04" status="accepted" file="phases/04-jira-planka.md"}

## Validate

- [x] V1.1 `go test . ./tracker/ ./cli/ -run Assignee -count=1`. covers S1,S2,S3,S4,S5,S6,S7,S8,S10,S12
- [x] V1.2 `go test ./providers/... -count=1`, including `kittest` conformance with writes. covers S9
- [x] V1.3 `go test ./... -count=1` with no identity configured. covers S11
- [x] V1.4 waived by the user on 2026-12-03, not run: the manual write to the local Kaneo board (start a throwaway issue, check its assignee, `unassign`). S3, S4 and S7 stay covered by V1.1's fake-backed tests; the live assignee write is therefore unchecked (see the Live Kaneo check in Observed).

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is in the qrtx repo and passes `finish-propose` before any code; no production code is edited by it.

## Review

- R1 Q3,Q5,S5 refusing "when the user is none of them" would refuse with no identity → Q3 refuses only when the identity is known and ids are present.
- R2 Q4,Q5,S11 Q4 queued an assignment for every unassigned issue while Q5 says no identity means no write → Q4 queues only with an identity and `assign`.
- R3 Q4,D6 `sendEntry` has no read step → Q4 and D6 say the read-then-write branch is new code; task 2.2.
- R4 Q4,Q6 `errDropEntry` carries no warning and the entry has no take flag → Q4 adds a warning-carrying drop and a take field; task 2.2.
- R5 Q6,S6 non-retryable codes leave a `Failed` entry that blocks the issue's later entries → Q6 routes them to the drop path and S6 checks no failed entry remains; the assignment is queued last (D6).
- R6 Q3,D11 `--force` already skips blockers → D11 and Q3 say it now skips both refusals and `--force --take` does both; S13.
- R7 Q2,Q3,Q5 `--take` without `assign` → Q3 and D12 fail it before anything is created; S13.
- R8 Q11 a test counts the warnings of a start → Q11 allows updated warning counts in `tracker_start_blocked_test.go`.
- R9 K1,Q9 the file backend would write a user id into a committed file → Q9 keeps it read-only with no `assign`; S9; task 1.4.
- R10 D7 `tracker title` does not check the returned issue, `SetTitle` does → D7 reworded.
- R11 Q4,S4,D6 same cause as R3 → not a conflict because they agree once R3 is applied.
- R12 Rollback an old qrtx sends the entry's update without the assignee → not a conflict because Rollback says so and requires a drained outbox.
- R13 QRTX_SESSION `cli/sync.go:85` and `cli/telemetry.go:244` → not a conflict because the plan adds no session variable.
- R14 CLAUDE_ENV_FILE `cli/telemetry.go:241` → not a conflict because the plan does not write that file.
- R15 Q1 `QRTX_ASSIGNEE_<BACKEND>` → not a conflict because backend names allow only `[a-z0-9-]`, so mapping `-` to `_` is one to one.
- R16 D8 `scripts/telemetrybench/claude.go:22` lists `QRTX_SESSION` and `CLAUDE_ENV_FILE` as inherited variables to strip → not a conflict because D8 (archive and `sync claim` leave assignees alone) changes neither variable, and the bench only strips session variables.
