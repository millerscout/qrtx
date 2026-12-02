```change
name: archive-in-pr
status: complete
packages: []
```

## Why

A change's archive (the move into `sdd/changes/archive/` plus the `## Behaviour` edits to package contracts) keeps landing as its own commit or PR after the work has merged, so the code ships while its plan still sits in `sdd/changes/` as active. Putting the archive in the implementing PR means one merge carries code, plan and promises together. Chosen approach: a constitution rule plus the two skill texts that tell the agent when to archive.

## User request

"We need to make sure the archive happens in the PR, not afterwards in a new commit." (Said after deciding to keep `sdd/` tracked, including `sdd/changes/archive/`.)

## Acceptance

- `sdd/constitution.md` has a rule saying a change is archived on the same branch and PR that implements it, before merge.
- `/sdd-apply` ends by telling the agent to archive before the PR is opened or merged, not after.
- `/sdd-archive` says to commit the archive move and contract edits on the branch that holds the code.
- Future change PRs contain the code, the archive move and the contract edits together.

## Requirements

- Q1 The constitution SHALL require a change to be archived on the same branch and PR as its implementation, before merge.
- Q2 The sdd-apply skill SHALL point the agent at `/sdd-archive` as part of finishing the implementing PR.
- Q3 The sdd-archive skill SHALL tell the agent to commit the archive on the implementing branch and say what to do when the change already merged unarchived.
- Q4 Existing rule text, other skill text and the skill installer SHALL keep working.

## Scenarios

- S1 (Q1) WHEN `qrtx constitution show` runs in this repo THEN it lists `Rule 2` next to `Rule 1`.
- S2 (Q1) WHEN a plan's `## Constitution` section cites `Rule 2` THEN `qrtx change finish-propose` accepts it.
- S3 (Q2) WHEN the embedded sdd-apply skill is read THEN its last step says to run `/sdd-archive <slug>` before opening or merging the PR.
- S4 (Q3) WHEN the embedded sdd-archive skill is read THEN it says to commit the archive move and contract edits on the implementing branch, and names the already-merged case.
- S5 (Q4) WHEN `go test ./skills/... ./ -run Constitution` runs THEN it passes with the new text.

## Decisions

- D1 State the rule in the constitution and in the skill texts. Rejected: a CLI check that fails when an unarchived change is merged, because the CLI cannot see merges and it widens the scope past the request.
- D2 A change already merged unarchived is archived in its own follow-up as the fallback. Rejected: forbidding it, because stuck old changes (e.g. the ones now active) still need a way out.
- D3 Archive runs after apply finishes and before the PR is opened for review. Rejected: archiving after review approval, because a late commit re-triggers CI and review.

## Risks

- Archive comments on and completes the linked tracker issue before the PR merges → accept it; archive says tracker failures never stop it, and the issue is closed by the same PR.
- A reviewer asks for changes after archive → re-run `qrtx change status`; the archived plan stays the record, edits go to code.

Deploy: n/a (text and docs only; no persisted data)

Rollback: n/a (revert the commit)

## Observed

- `sdd/constitution.md` has only `Rule 1: sdd plans with sdd`, which says changes are filed with `/sdd-archive` but not when.
- `skills/sdd-apply/SKILL.md` step 6 says "Suggest `/sdd-archive <slug>` when all tasks checked and status complete." It names no PR.
- `skills/sdd-archive/SKILL.md` says "Commit those contract edits with the archive move" but not on which branch.
- `git log` shows archive-only PRs after the work: `875da79 Archive task-route-hints and tracker-relations-labels (#40)` and `dc7e707 Archive telemetry-compare (#34)`.
- `skills/skills_test.go:131-140` checks the installer statuses (created, unchanged, skipped), not the skill text, so no golden to update.
- `qrtx change list` prints five active changes; `sdd/changes/archive/` holds 30.

## Assumptions

- Archive stays one `qrtx change archive` command; only the moment it runs moves.
- Rule numbering continues from Rule 1.

## Non-goals

- No CLI enforcement or CI check of the rule.
- No archiving of the five active changes now.

## Deferred

(none)

## Tasks

- [x] 1.1 Add `## Rule 2: archive in the implementing PR` to `sdd/constitution.md` (covers S1,S2). verify: `qrtx constitution show` lists Rule 2.
- [x] 1.2 Change sdd-apply step 6 to run `/sdd-archive <slug>` on the same branch before opening or merging the PR (covers S3). verify: `grep -n "before" skills/sdd-apply/SKILL.md`.
- [x] 1.3 Add to sdd-archive: commit the move and contract edits on the implementing branch; fallback for an already-merged change (covers S4). verify: `grep -n "branch" skills/sdd-archive/SKILL.md`.

## Validate

- [x] V1.1 `go test ./skills/... ./ -run 'Skill|Constitution'` covers S5
- [x] V1.2 `qrtx constitution show` covers S1,S2

## Constitution

- C1 Rule 1 → this plan is the sdd plan for the change, applied with /sdd-apply and archived in the same PR as the edits.
- C2 Rule 2 → this change is archived on the same branch as its edits: `/sdd-archive archive-in-pr` runs before the PR opens.

## Review

- None: read the three cited files and the two archive-only commits; no packet hints.
