```change
name: tracker-domains
status: planning
packages: []
issues: []
```

## Why

A backlog of a few hundred issues is a flat list. The project already says what its areas are, in its code layout, its documents and the words in its issue titles. This change lets qrtx propose those areas as domains, lets the user edit the list, and groups the board as domain, then issue, then phase subtask.

## User request

"phases are good start for us, also the domain we need to plan througly that", then "qrtx should have that line of planning based on the project`s context". Asked to confirm that qrtx reads the project's context, proposes its areas, the user edits them, and each issue and change belongs to one, the user chose "Yes, as parent tasks". This change is the third of three, after `tracker-phase-subtasks`.

## Acceptance

- `qrtx domain propose` suggests domains from the project's own context and writes nothing the user did not ask for; the user edits the result.
- Each change shows its domain in `propose-context`, and each issue can be assigned to one.
- On Kaneo, each domain is a parent task whose subtasks are its issues, and their phases sit below them.
- Assigning an existing backlog is previewed first, never moves an issue that already has a parent, and can be repeated.
- A project with no domains file behaves as before.

## Requirements

- Q1 Domains SHALL live in the committed file `sdd/domains.yaml`: for each, an `id` slug, a `title`, optional `paths` and optional `match` words.
- Q2 `qrtx domain propose` SHALL build candidates from top-level code directories, package contracts, bracketed tags in issue titles and issue labels, with the evidence and issue count for each, without calling a model or the network beyond listing issues. It SHALL print them, write the file only with `--write` when none exists, and never overwrite one.
- Q3 With a domains file, a change's domain id SHALL be the manifest's `domain:` field, else the single domain whose `paths` cover the files the request or Observed names, else none; `propose-context` SHALL show it as `domain_id`, leaving `domain` (a directory) as it is. An unknown id SHALL fail `finish-propose` and only warn in `verify`, `finish-apply` and `archive`.
- Q4 `qrtx tracker domain <ref> <id>` SHALL make the issue a subtask of the domain's parent issue, creating that issue once, identified by a client ref from repository and domain id and carrying an `sdd` ref with `role: domain` and a new `domain` field holding the id. An existing parent SHALL be found by role, repository and domain id. It SHALL require a backend with parent support.
- Q5 `qrtx domain apply` SHALL list, for each open issue without a parent and without role `domain` or `phase`, the one domain whose `match` words appear in its title or equal one of its labels (ignoring case), and name issues matching none or several. It SHALL write only with `--yes`, skip issues that have a parent, report failures, and be safe to repeat.
- Q6 A domain parent SHALL be left out of `tracker list` without `--all` and of the propose backlog before any limit, and `tracker start` SHALL refuse it, whether or not the domains file exists.
- Q7 A change started from an issue under a domain SHALL get that domain in its manifest when it has none.
- Q8 Without `sdd/domains.yaml` and without domain parents on the board, `propose-context`, `change verify` and tracker commands SHALL behave as before.

## Scenarios

- S1 (Q1) WHEN the file has a repeated id, a bad slug or an unknown key THEN commands that read it fail naming the line.
- S2 (Q2) WHEN propose runs on a fixture with two code directories and issues tagged `[A]` and labelled `B` THEN it prints those candidates with evidence and writes nothing; with `--write` it creates the file; run again it refuses to overwrite.
- S3 (Q3) WHEN a request names a file under one domain's path THEN `propose-context` shows it as `domain_id` and `domain` is still the directory; under two, no `domain_id`; with a `domain:` field, the field; with an unknown id, `finish-propose` fails naming it while `finish-apply` and `archive` warn.
- S4 (Q4) WHEN two issues are assigned to a new domain THEN one parent issue exists with both as subtasks. WHEN the backend has no parent support THEN the command fails with `unsupported` and creates nothing. WHEN the parent came from a tracker copy THEN no second parent is made.
- S5 (Q5) WHEN apply runs without `--yes` THEN it prints the assignments, unmatched and ambiguous issues and writes nothing; with `--yes` it assigns them, leaves an issue with a parent alone, and a second run writes nothing. WHEN an issue's title lacks a domain's match word but a label equals it THEN apply lists it under that domain. WHEN a domain parent's title holds its own match word THEN apply leaves it and any phase subtask alone.
- S6 (Q6) WHEN domain parents exist THEN `tracker list` and the propose backlog omit them, and `tracker start` on one fails saying it is a domain. WHEN the domains file is then deleted THEN the same holds.
- S7 (Q7) WHEN a change starts from an issue under domain `a` THEN its manifest says `domain: a`; an existing field is kept.
- S8 (Q8) WHEN no domains file and no domain parent exist THEN `propose-context` prints no `domain_id` and `go test ./...` passes with golden changes only in added usage text.

## Decisions

- D1 qrtx proposes from deterministic evidence and the user, or their agent with them, edits the file. Rejected: calling a model from qrtx, because qrtx starts no model.
- D2 The id is a new `domain_id` beside the `domain:` directory line. Rejected: replacing the directory, because the propose bench and `inDomain` read it as a path.
- D3 A domain is a parent issue (the user's choice). Rejected: labels, which the user was offered and did not choose.
- D4 An issue belongs to one domain; ambiguous matches are left for the user. Rejected: first match wins, because order would silently decide.
- D5 Domain parents stay in the backlog status. Rejected: deriving their status from children, because nothing needs it yet.

## Risks

- Title tags and labels often name overlapping or repeated areas → propose shows counts and evidence, and the user merges them before anything is assigned.
- Assigning a few hundred issues under a rate limit takes minutes → apply is previewed, resumable and skips what is done.
- Three levels of subtasks may be hard to read on a board → check on a local Kaneo before accepting (V1.3).
- A domain removed from the file leaves its parent issue → apply and verify name unknown domains; qrtx deletes nothing.

Deploy: after `tracker-phase-subtasks` is released.

Rollback: delete `sdd/domains.yaml`; clear parents with `qrtx tracker parent <ref> --none`. Until the domain parents are archived they stay filtered and cannot be started.

## Observed

- `propose_score.go` `proposeDomain` returns the directory of the first path in the request, Observed or code hits, else `(none)`; `propose_context.go` prints it.
- `change.go` `ChangeManifest` has no domain field.
- The first repository to use this has several hundred issues, every title carrying bracketed tags, some of them repeats of each other, and no parents.

## Assumptions

- Bracketed title tags and labels are useful hints of areas (`tracker-title-tags` turns one into the other); a project with neither gets candidates from its code only.

## Non-goals

- Deriving domains with a model.
- Domains spanning several repositories.
- An issue in two domains.

## Deferred

- Writing the domains file for a particular repository, and assigning its backlog (labels from title tags are `tracker-title-tags`): setup in that repository after release.

## Tasks

### Phase domains file and propose
{: id="phase-01" status="accepted" file="phases/01-file.md"}

### Phase tracker grouping
{: id="phase-02" status="accepted" file="phases/02-grouping.md"}

## Validate

- [ ] V1.1 `go test . ./cli/ -run Domain -count=1`. covers S1,S2,S3,S4,S5,S6,S7
- [ ] V1.2 `go test ./... -count=1`. covers S8
- [ ] V1.3 manual: on a local Kaneo, apply two domains to a few issues with phase subtasks and check the board reads well. covers S4,S5

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is in the qrtx repo; any repository's own domains are Deferred setup.

## Review

- R1 Q4,Q7 vs nothing mapping a parent to a domain → new `domain` field on the sdd ref.
- R2 Q4 vs copy rewriting client refs → parents found by role, repository and id.
- R3 Q5 vs parents matching their own words → roles excluded.
- R4 Q6 vs the backlog limit → filter first.
- R5 D2 vs the bench reading `domain` as a path → separate `domain_id`, so no earlier promise changes.
- R6 Q3 vs blocking archive after a rename → fail only at finish-propose.
- R7 Q6,Q8 vs a deleted file → filtering stays; Q8 and Rollback say so.
- R8 task 2.1 lacking a manifest writer → named in the phase file.
- R9 Q2,Q5 reading titles only vs `tracker-title-tags` removing the tags → both read labels too.
