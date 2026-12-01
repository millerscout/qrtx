```change
name: tracker-relations-labels
status: complete
packages: []
issues: []
```

## Why

A repository moved to Kaneo and its board shows no relations and no labels: qrtx keeps `blocks` links in its own custom field, where Kaneo does not show them, and no qrtx command can add a label. This change stores blocking and related links as Kaneo's own task relations, reads the ones people draw in Kaneo, adds label commands to qrtx, and gives a command that moves existing links over.

## User request

"we need to enhance the integration, i noticed that blocked by, subtask, relations labels arent beign used we need to plan that." Answers given on 2026-11-30: links are two-way between qrtx and Kaneo; qrtx gets label commands; the plans are split, and this is the first (subtasks are `tracker-phase-subtasks`, domains are `tracker-domains`).

## Acceptance

- `qrtx tracker link A blocks B` on Kaneo shows "blocks" on A and "blocked by" on B in Kaneo's Relations section.
- A blocking relation drawn in Kaneo makes `qrtx tracker start` on the blocked issue refuse, unless forced.
- `qrtx tracker relink` turns the links qrtx already stored into Kaneo relations, and running it again changes nothing.
- `qrtx tracker add "x" --label ui` and `qrtx tracker label add <ref> ui` put the label on the issue, and Kaneo offers it in its label list.
- Opening or saving a task in Kaneo's editor does not by itself make qrtx see its description as changed in meaning.
- Other backends keep their behaviour and gain the label commands.

## Requirements

- Q1 The Kaneo plugin SHALL store a `blocks` link as a `blocks` relation whose source is the blocking task, and a `relates` link as a `related` relation. A `duplicates` link SHALL stay in the `qrtx` field.
- Q2 An issue's links SHALL be the union of its relations in the project (`blocks` where it is the source, `related` from either end) and the links still in the field, without repeats. `subtask` relations and relations to other projects SHALL be ignored.
- Q3 Adding a link SHALL read the relations first and create one only when no matching relation exists, then drop the same link from the field. Adding `A blocks B` while `B blocks A` exists SHALL fail with `invalid` naming it. A create refused as already existing SHALL count as success only when a re-read shows the wanted relation. The target SHALL be a task of the configured project, else the add fails with `invalid` and the field is kept. One `update_issue` SHALL read the relations once and make no request for a link already stored as wanted. Adding or removing a `related` link SHALL also clear it from the other task's field.
- Q4 Removing a link SHALL delete the matching relation (either direction for `related`) and the field entry, and succeed when neither exists.
- Q5 A listing SHALL read the project's relations once per page, and `updated_at` SHALL change when an issue's links change. Links SHALL enter its hash sorted and only when there are some, so an issue without links keeps its value across the upgrade.
- Q6 `qrtx tracker relink [--dry-run]` SHALL run only on a backend whose capabilities declare `native_links` (Kaneo here), list issues of every category and send each one's links back through `update_issue` `add_links`. It SHALL wait out `rate_limited` and retry; list links the backend refuses as `invalid` or `not_found` as skipped, leaving them where they are; and exit non-zero only when a link failed for another reason. It SHALL be safe to repeat.
- Q7 `qrtx tracker add --label <name>` (repeatable) and `qrtx tracker label add|remove <ref> <name>...` SHALL work on every backend that declares `update_issue`: read the issue, compute the new set ignoring case, send it, and fail if the returned issue does not hold it.
- Q8 The Kaneo plugin SHALL also create the workspace label of each label it adds, if missing, so Kaneo lists it. It SHALL never change or delete an existing workspace label. A workspace label SHALL be looked up ignoring case and its spelling reused.
- Q9 The Kaneo plugin SHALL ignore trailing spaces at line ends when reading a description and when computing `updated_at`.
- Q10 Other behaviour of the file, GitHub, Jira and Planka backends SHALL be unchanged.
- Q11 A tracker copy SHALL list a link the destination refuses as `invalid` or `not_found` as dropped, send the issue's other links, and finish.

## Scenarios

- S1 (Q1) MODIFIES tracker-kaneo/S4 WHEN `A blocks B`, `A relates C` and `A duplicates D` are added against the fake THEN it holds a `blocks` relation from A to B, a `related` relation between A and C, no other relation, and only the `duplicates` link in A's field.
- S2 (Q2) WHEN the fake holds a UI-made `blocks` relation from B to A, a `related` one, a `subtask` one, a cross-project one and a field-only `blocks` link THEN get and list report exactly the links Q2 names, each once, and `qrtx tracker start` on A refuses naming B.
- S3 (Q3) WHEN the same link is added twice, or added while it is only in the field THEN one relation exists and the field entry is gone. WHEN the reverse `blocks` exists THEN the error names it and nothing changes. WHEN the create answers 409 and no wanted relation exists THEN the add fails. WHEN the target is in another project THEN the add fails and the field is unchanged. WHEN a link is already a relation THEN the add makes no write.
- S4 (Q4) WHEN `A relates C` was drawn from C and is removed from A THEN the relation is gone. WHEN a missing link is removed THEN the command succeeds. WHEN B's field also holds `relates A` THEN removing it from A clears both.
- S5 (Q5) WHEN a relation is added or deleted between two lists THEN `updated_at` changes for the issues whose links changed and no other, and one list page makes one relations request. WHEN an issue has no links THEN its `updated_at` equals the value the previous plugin computed.
- S6 (Q6) WHEN `relink` runs on a project with 76 field links, one open and one closed issue among their owners, and the fake asks for a wait longer than the plugin deadline THEN 76 relations exist and no field holds a `blocks` link; a second run creates nothing and exits 0. WHEN one link's reverse already exists THEN it is listed as skipped and the exit status is 0. WHEN a write fails with `unavailable` THEN the rest are sent and the exit status is non-zero. WHEN `--dry-run` THEN no write is made; on a backend without `native_links` it refuses.
- S7 (Q7) WHEN `add --label ui --label Bug`, `label add <ref> bug api` and `label remove <ref> UI` run on the file backend and the Kaneo fake THEN the issue ends with `Bug` and `api`. WHEN a backend returns the old set THEN the command fails saying the labels were ignored.
- S8 (Q8) WHEN a new label is added twice THEN the fake holds one workspace label of that name and one task label per task; an existing workspace label keeps its color. WHEN `bug` is added where `Bug` exists THEN no second workspace label is made.
- S9 (Q9) MODIFIES tracker-kaneo/S9 WHEN a description differs only by trailing spaces at line ends THEN the description read and `updated_at` are equal.
- S10 (Q10) WHEN `go test ./...` runs THEN it passes, and golden changes are only added usage text.
- S11 (Q11) WHEN a file backlog holding `A blocks B` and `B blocks A` is copied to Kaneo THEN the copy finishes and lists one link as dropped.

## Decisions

- D1 Native relations own `blocks` and `related`; the field keeps `duplicates`, client ref and change refs. Rejected: keeping links in both places, because they drift apart; and mapping `duplicates` to `related`, because the meaning is lost.
- D2 Field links are still read until moved. Rejected: moving them during a read, because reads must not write.
- D3 `relink` is a generic core command over `update_issue`, gated on a new `native_links` capability so an older plugin cannot report success while moving nothing. Rejected: a Kaneo-only migration op, because it needs more protocol than a flag.
- D4 Labels use read, compute, send in the core. Rejected: new `add_labels` and `remove_labels` protocol fields, because older plugins would ignore them and every plugin would change; the outbox never replaces labels, so only a simultaneous edit elsewhere can be lost.
- D5 `related` is reported on both issues, so `link` and `unlink` work from either side. Rejected: reporting it on the source only, because a relation drawn from the other side would look missing.
- D6 This changes two things tracker-kaneo shipped: its Q4 kept all links in the field (now only `duplicates`), and listing labels in the workspace was one of its Non-goals (Q8 now does it). `docs/providers.md` changes with them. Rejected: leaving both, because the user asked for Kaneo's relations and labels to be used.

## Risks

- A person's label edit between the read and the write of `label add` is overwritten → the window is one command; documented.
- A blocking relation drawn by hand now stops `tracker start` → the error names the blocker and `--force` still works.
- `relink` and copies cost several requests per link under 100 a minute → the plugin waits within its timeout and `relink` can be repeated.
- A migration from Kaneo reports a `related` pair on both ends → adding it twice is a no-op under Q3 on Kaneo; other backends store it on both issues, which is accepted.
- A person on the old plugin stops seeing links once they are relations → everyone upgrades before `relink` runs.

Deploy: release `qrtx` and `qrtx-tracker-kaneo` together, have every person and clone that uses the board upgrade, then run `qrtx tracker relink` once in each Kaneo repository.

Rollback: an older plugin ignores relations, so links moved by `relink` stop showing in qrtx until the new plugin is back. Before rolling back, keep the export from `qrtx tracker list --all --json` taken before `relink`.

## Observed

- Kaneo 2.50.0 `apps/api/src/task-relation/`: types `subtask`, `blocks`, `related`; `POST /api/task-relation` with `sourceTaskId`, `targetTaskId`, `relationType`, refused with 409 when a relation of that type exists in either direction; `DELETE /api/task-relation/{id}`; `GET /api/task-relation/project/{projectId}` returns every relation inside the project, unpaged; `GET /api/task-relation/{taskId}`. The UI shows a `blocks` relation as "blocked by" on its target.
- `providers/kaneo/fields.go` keeps links in the field; `providers/kaneo/write.go` `setLabels` adds task labels only.
- `tracker_precedence.go` `SetLink` checks the returned issue, and `BlockerIndex` reads `blocks` links from open issues.
- `cli/tracker.go` `add` has no label flag and there is no label command.
- A copy of a few hundred issues into a real Kaneo on 2026-11-30 left all links in the field. One description saved by Kaneo's editor gained two trailing spaces per line.
- `providers/kaneo/` and `providers/kaneo/fakeapi` hold the plugin and its fake; `tracker.TrackerCaps` (`tracker/issue.go`) has no `native_links` flag yet; `copyIssues` in `tracker_migrate.go` stops at the first refused link; `docs/tracker-protocol.md` describes the protocol.
- `docs/providers.md` (Kaneo) says today that issue links live in the `qrtx` custom field and that labels are not added to the workspace's label list.

Apply, 2026-12-01:
- V1.4 ran on a throwaway local Kaneo 2.50.0, deleted afterwards. `TestRealKaneo` passed. Links made by the plugin at commit 6fa9ef7 stayed in the field with no relations; `relink --dry-run` named them, `relink` created the `blocks` and `related` relations, a second run left the relations as they were, and only the `duplicates` link stayed in a field. No link was lost; the `related` pair then showed on both ends.
- The project relations and workspace labels routes accepted an API key; a duplicate and a reverse relation answered 409, and `qrtx tracker link` of a reverse `blocks` failed naming the existing one. Workspace labels came back with `taskId` null.
- Kaneo showed "blocked by" on the target. A blocking relation drawn in its UI was read by `tracker list`, and `tracker start` on the blocked task refused. `label add` and `label remove` worked on real tasks.

## Assumptions

- The API key may create task relations and labels (member role or higher).

## Non-goals

- Parent issues and subtasks (`tracker-phase-subtasks`).
- Mapping Kaneo relations across projects.
- Renaming, coloring or deleting workspace labels.

## Deferred

- `tracker-phase-subtasks`, then `tracker-domains`.
- Adding labels and priority to an existing backlog from data in its titles and descriptions: setup in that repository, planned after `tracker-domains` settles which of those words are domains.

## Tasks

### Phase Kaneo relations
{: id="phase-01" status="accepted" file="phases/01-relations.md"}

### Phase relink command
{: id="phase-02" status="accepted" file="phases/02-relink.md"}

### Phase labels
{: id="phase-03" status="accepted" file="phases/03-labels.md"}

## Validate

- [x] V1.1 `go test ./providers/kaneo/... -count=1`. covers S1,S2,S3,S4,S5,S8,S9
- [x] V1.2 `go test ./cli/ -run 'TestTrackerRelink|TestTrackerLabel|TestTrackerKaneo' -count=1`. covers S2,S6,S7,S11
- [x] V1.3 `go test ./... -count=1`. covers S10
- [x] V1.4 manual: on a local Kaneo, `link`, a UI-drawn relation, `start` on the blocked issue, `relink` twice and `label add`; check the Relations section and the label list. covers S1,S2,S6,S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is in the qrtx repo; changes to a user's backlog data are Deferred setup.

## Review

- R1 Q3,Q6 vs the rate limit → one relations read per update, satisfied links cost nothing, relink waits and retries (S6).
- R2 Q3,Q6 vs backends allowing both directions → refused links are skipped by relink and dropped by copy (Q11, S11).
- R3 Q2,Q3 vs cross-project relations → target must be in the project.
- R4 Q4,D5 vs a `relates` held in both fields → both are cleared.
- R5 D3 vs old plugins → `native_links` capability, all categories, upgrade first.
- R6 Q5 vs tracker-kaneo Q9 → links hashed only when present.
- R7 Q8 vs case-sensitive Kaneo labels → case-insensitive lookup.
- R8 S2 hint omitempty `providers/kaneo/fields.go` `links` → not a conflict because that is field storage, where S1 wants links absent.
