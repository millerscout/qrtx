```change
name: tracker-phase-subtasks
status: complete
packages: []
issues: []
```

## Why

An issue on the board does not show how far its change is: the phases and their tasks live only in the plan file. qrtx's issue schema has a `parent` field that nothing sets. This change lets qrtx set an issue's parent, and, when a repository asks for it, shows each phase of a change as a subtask of the change's issue, moving as the phase is worked.

## User request

"we need to enhance the integration, i noticed that blocked by, subtask, relations labels arent beign used we need to plan that." Asked what should become a subtask, the user answered: "phases are good start for us, also the domain we need to plan througly that". This change is the second of three, after `tracker-relations-labels`; domains are `tracker-domains`.

## Acceptance

- `qrtx tracker parent <ref> <parent-ref>` makes one issue a subtask of another on the file and Kaneo backends, and Kaneo shows it under Subtasks; a subtask made in Kaneo is read by qrtx.
- With `tracker.mirror: phases`, finishing a proposal creates one subtask per phase under the change's issue, finishing apply and archiving move them, and running again creates no duplicates.
- A tracker failure never stops a change command.
- Phase subtasks do not flood the backlog that qrtx shows.
- Repositories that do not turn mirroring on behave as before.

## Requirements

- Q1 `create_issue` SHALL accept `parent` and `update_issue` SHALL accept `set_parent` (an id, or empty to clear); `get_issue` and `list_issues` SHALL return `parent`. A plugin that supports this SHALL declare `parent` in its capabilities, and qrtx SHALL refuse a parent write to any other backend with `unsupported`, sending nothing.
- Q2 `qrtx tracker parent <ref> <parent-ref>|--none` and `tracker add --parent <ref>` SHALL check the returned issue, and refuse an issue as its own ancestor or a parent on another backend.
- Q3 Kaneo SHALL store a parent as a `subtask` relation whose source is the parent. Setting a parent SHALL remove the child's other `subtask` relations; when several exist the oldest SHALL be reported. The file backend SHALL store the field. A replayed create SHALL set a missing parent, and `updated_at` SHALL include a parent when there is one.
- Q4 With `tracker.mirror: phases` and a change that lists an issue, qrtx SHALL keep one subtask per roadmap phase under the first listed issue, found by its `sdd` ref (repository, change, role and phase id; the client ref is used only to create it) and carrying an `sdd` ref with `role: phase` and the phase id. A change with no issue SHALL mirror nothing and say so.
- Q5 A phase subtask SHALL be unstarted with no task checked, started with some checked and completed with all checked; its title SHALL follow the phase heading and its description the task list. A phase removed from the plan SHALL have its subtask canceled. Descriptions SHALL be compared as the backend normalizes them and status by category. A plan whose phases cannot be read SHALL change nothing.
- Q6 Mirroring SHALL run after `change finish-propose`, `finish-apply` and `archive`, and on `qrtx tracker mirror --change <slug>`. It SHALL write only what differs, warn on failure without failing the command, and complete on a later run. `tracker mirror` SHALL also read an archived change, and archive SHALL queue the final state of existing subtasks in the outbox ahead of the parent's completion.
- Q7 `tracker list`, the propose-context backlog and the sync poll SHALL leave out `role: phase` issues before applying any limit, unless `--all` or `--change` asks for them; blocker checks SHALL still see every open issue.
- Q8 A tracker copy SHALL set parents after creating the issues, and list each parent it could not set.
- Q9 Without `mirror: phases` (the default, `change`) no mirror request SHALL be made, and plugins without parent support SHALL behave as before. `tracker setup` SHALL keep a `mirror` value on a rerun.

## Scenarios

- S1 (Q1) WHEN a parent is set on a GitHub, Jira or Planka repository THEN the command fails with `unsupported` and the fake saw no write. WHEN the file and Kaneo backends set, read and clear a parent THEN get and list agree.
- S2 (Q2) WHEN a parent would create a cycle, or names another backend THEN the command fails and nothing changes.
- S3 (Q3) WHEN a child has two UI-made `subtask` relations THEN the oldest is reported; after `parent` sets a third only that one remains, and `blocks` relations are untouched. WHEN a create stored the task but not its parent THEN the replay sets it.
- S4 (Q4) WHEN a two-phase change linked to an issue finishes proposing, twice THEN the issue has exactly two subtasks. WHEN the change lists no issue THEN a note says mirroring was skipped and the exit status is 0. WHEN the subtasks came from a tracker copy THEN mirroring finds them and creates none.
- S5 (Q5) WHEN one task of phase 1 is checked, then all, then phase 2 is removed, each followed by `tracker mirror` THEN phase 1 is started then completed with the new checklist, and phase 2 is canceled. WHEN the plan file cannot be parsed into phases THEN no subtask changes. WHEN nothing differs after the backend normalizes text THEN no write is made.
- S6 (Q6) WHEN the backend is down during finish-propose THEN it exits 0 with a warning naming `tracker mirror`; running that after recovery creates the subtasks once. WHEN nothing changed THEN a mirror run makes no write. WHEN a change is archived THEN its subtasks reach their final state before its issue is completed. WHEN mirroring failed before an archive THEN `tracker mirror` on the archived change completes it.
- S7 (Q7) WHEN a project holds phase subtasks THEN `tracker list` and propose-context omit them, and `list --all` and `list --change` show them. WHEN 30 newer phase subtasks exist THEN the propose backlog still shows 20 other issues, and a blocker among subtasks still blocks.
- S8 (Q8) WHEN a file backlog with parents is copied to Kaneo THEN the parents match; copied to Planka, each parent is listed as not set.
- S9 (Q9) WHEN `go test ./...` runs, and a change finishes without `mirror: phases` THEN tests pass and the fake saw no mirror request. WHEN setup is rerun on a `mirror: phases` repository THEN the value stays.

## Decisions

- D1 Parent is a protocol field with a capability flag. Rejected: a fourth link type, because a parent is one value and the schema already has `parent`.
- D2 Only file and Kaneo implement it here. Rejected: GitHub, Jira and Planka now, because none is in use for this request; each can declare the capability later.
- D3 The reserved `tracker.mirror` key turns it on, default off. Rejected: always on, because every existing repository would grow new issues.
- D4 Mirroring writes directly and can be repeated, instead of using the outbox, except at archive, where existing subtasks already have ids and their final transitions are queued ahead of the parent's. Rejected: queueing every mirror write, because the transition of a new subtask needs the id its create returns.
- D5 The first listed issue is the parent. Rejected: one set of subtasks per linked issue, because that duplicates the same work.
- D6 Subtasks are per phase, with tasks as a checklist in the description. Rejected: one issue per task, because a plan has dozens and the user chose phases as the start.

## Risks

- Renumbering phase ids in a plan creates new subtasks and cancels the old ones → ids are kept when a phase is renamed; documented.
- Two worktrees with the same change slug mirror different states → the last run wins; one repository and slug is one change.
- Edits to a phase subtask made in Kaneo are overwritten → the description says qrtx maintains it.
- Many phases under the Kaneo rate limit slow finish-propose → only differences are written.

Deploy: upgrade every clone before any sets `mirror: phases`, because an older qrtx rejects the value and its tracker commands stop. Release `qrtx` with the plugins; a plugin that does not declare `parent` makes mirroring report `unsupported`.

Rollback: set `tracker.mirror` back to `change`; existing subtasks stay on the board and can be archived there.

## Observed

- `tracker/issue.go`: `Issue.Parent` exists; `CreateIssueInput`, `UpdateIssueInput` and `TrackerCaps` have no parent.
- `docs/tracker-protocol.md`: `mirror` is reserved and only `change` is implemented; `sdd` refs may carry `role`, `phase` and `tasks`.
- `finish.go` `FinishPropose` and `FinishApply` write nothing to a tracker; `tracker_lifecycle.go` `queueArchiveTracker` queues the archive writes.
- `roadmap.go` reads each phase's `id`, `status` and `file`.
- Kaneo 2.50.0: a `subtask` relation's source is the parent (`apps/api/src/task/controllers/get-task.ts`), and nothing limits a child to one parent.
- `providers/kaneo/` holds the Kaneo plugin; `tracker/`, `providers/kit/` and `tracker_exec.go` pass issue fields to plugins, with update arguments built by hand; `docs/schema/tracker/v1/issue.json` allows `role` only empty or `deferred`; `cli/setup.go` builds the new tracker block without `mirror`; `proposeBacklog` in `tracker_open.go` asks for 20 open issues and truncates to 20, with no filter by role.

## Assumptions

- Phase ids stay stable once a proposal is accepted.

## Non-goals

- One issue per task.
- Parents on GitHub, Jira and Planka.
- Reading progress back from the tracker into the plan.

## Deferred

- `tracker-domains`.
- Mirroring from the sync daemon as phase files change.

## Tasks

### Phase parent issues
{: id="phase-01" status="accepted" file="phases/01-parent.md"}

### Phase mirror phases
{: id="phase-02" status="accepted" file="phases/02-mirror.md"}

## Validate

- [x] V1.1 `go test ./tracker/ ./providers/kaneo/ -count=1`. covers S1,S3
- [x] V1.2 `go test . ./cli/ -run 'Parent|Mirror|Migrate' -count=1`. covers S1,S2,S4,S5,S6,S7,S8
- [x] V1.3 `go test ./... -count=1`. covers S9

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is in the qrtx repo.

## Review

- R1 S6,D4 vs archive draining first → archive queues subtask states first; mirror reads archived changes.
- R2 Q4,Q8 vs copy rewriting client refs → subtasks are found by sdd ref.
- R3 Q7 vs filtering after a limit → filter first; blockers unfiltered; sync leaves subtasks out.
- R4 Q9 vs older qrtx and setup rewriting config → Deploy order; setup keeps `mirror`.
- R5 Q1 vs hand-built update args and schemas → task 1.1 names them.
- R6 Q3 vs a half-finished create and `updated_at` → replay sets the parent; parent hashed.
- R7 Q5,Q6 vs normalized text and parse failures → normalized comparison; no change on a bad plan.
- R8 S4 hint omitempty `tracker/issue.go` `change` → not a conflict because phase refs always carry a change.
- R9 S4 hint omitempty `tracker/issue.go` `phase` → not a conflict because phase refs always carry a phase id.
- R10 S4 hint omitempty `tracker/issue.go` `change` in the filter → not a conflict because an empty filter means unfiltered.
