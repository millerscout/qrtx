```change
name: constitution-plan-with-code
status: complete
packages: []
```

## Why

Plans have been committed, pushed and opened as pull requests on their own (`file-symbol-graph` as #138, and earlier plan-only PRs such as #117 and #122), then the code follows in a second PR. That splits one change across two reviews, lets a merged plan sit active in `sdd/changes/` while nothing implements it, and means Rule 2's archive step never has a plan PR to land in. The requester asked to update a rule so that only plan, code and archive together are committed.

## User request

{: id="user-request"}
"update a rule, we should avoid committing only the plan"

## Acceptance

- `sdd/constitution.md` Rule 2 says a change's plan, code and archive land together on one branch and in one pull request, and that a plan is not committed, pushed or opened as a PR on its own.
- Rule 2 names the exemption: a change whose whole content is the plan (a constitution edit, a docs-only change) is its own implementation.
- `qrtx constitution show` lists the renamed Rule 2 and no other rule changes.

## Requirements

- Q1 Rule 2 of `sdd/constitution.md` SHALL forbid committing, pushing or opening a pull request for a plan alone, and SHALL say the first push carries plan, code and archive.
- Q2 Rule 2 SHALL keep its existing archive paragraph, including the fallback for a change that merged unarchived, unchanged.

## Scenarios

- S1 (Q1) WHEN `qrtx constitution show` runs THEN it lists `Rule 2: plan, code and archive in one PR` and the file's Rule 2 text contains `Do not commit, push or open a PR that holds only the plan`.
- S2 (Q2) WHEN the file is diffed against `origin/main` THEN the only changed lines are inside Rule 2, and the paragraph beginning `A change is archived on the same branch` and the `Fallback:` paragraph are unchanged.

## Decisions

- D1 The rule is an edit of Rule 2, not a new Rule 7. Rejected: a new rule, because the requester said to update a rule and Rule 2 already governs where a plan and its archive land.
- D2 A plan whose whole change is the plan is exempt. Rejected: no exemption, because this very change and any docs-only change would then have no code to wait for and could never be pushed.

## Risks

- An active plan already pushed on its own (`file-symbol-graph`, #138) now breaks the rule → it is closed and reopened with its code, named in Deferred; the rule binds new plans from its merge.
- Other plans cite the old heading text in parentheses → they cite `Rule 2` by number, which still resolves.

Deploy: n/a (a text file in the repository; nothing persists outside git)

Rollback: `git revert` of the commit restores the old Rule 2 heading and text.

## Observed

- `sdd/constitution.md` holds Rules 1 to 6; Rule 2 is headed `Rule 2: archive in the implementing PR` and says a change is archived in the PR that implements it.
- `qrtx constitution accept` appends an accepted proposal as a new rule and says the edit must travel in an sdd plan (Rule 1); this plan is that plan.
- `sdd/changes/docs-gen-flow-layout/change.sdd.md:104` cites the old heading in parentheses next to `Rule 2`.

## Assumptions

- The rule starts to bind with its merge; plans already open are finished under the new rule or closed.

## Non-goals

- Closing or reopening #138 (the owner of that change decides).
- Any code change in `src/`.

## Deferred

- Whether `qrtx change finish-propose` should refuse a plan-only push; this change is the text rule only.

## Tasks

### Phase reword Rule 2
{: id="phase-01" status="accepted" file="phases/01-rule.md"}

## Validate

- [x] V1.1 `qrtx constitution show` lists `Rule 2: plan, code and archive in one PR` covers S1
- [x] V1.2 `git diff origin/main --stat -- sdd/constitution.md` shows one file and only Rule 2 lines covers S2

## Constitution

- C1 Rule 1: sdd plans with sdd → this edit is planned here and passes `finish-propose` before the file changes.
- C2 Rule 2: plan, code and archive in one PR → the plan, the rule edit and the archive land in one pull request, the exempt case Rule 2 now names.

## Review

- R1 Q1,D2 the exemption could swallow the rule → the exemption names only a change whose whole content is the plan, so a plan for code is never exempt.
- R2 Risks #138 breaks the new rule → not a conflict because the rule binds new plans from its merge and Non-goals leaves #138 to its owner.
