```change
name: release-tag-version-heading
status: complete
packages: []
```

## Why

`scripts/release-tag.sh` reads only the first `## ` heading of `CHANGELOG.md`. A dating PR that keeps a fresh `## Unreleased` above `## vX.Y.Z — date` (as #96 did) is skipped with "the changelog top is Unreleased", so v0.11.0 had to be tagged by hand, while `CONTRIBUTING.md` tells authors to keep that heading.

## User request

"plan the release-tag.sh fix": make `release-tag` tag a dated version heading even when `## Unreleased` sits above it.

## Acceptance

- A commit that adds `## vX.Y.Z — date` beneath `## Unreleased` is tagged `vX.Y.Z` once, on that commit, as a dated top heading is today.
- Every case that skipped, tagged or failed before still does, except a dated heading beneath `## Unreleased`, which now tags; a changelog with only `## Unreleased` makes no tag.

## Requirements

- Q1 `scripts/release-tag.sh` SHALL take the first `## ` heading that is not `## Unreleased` as the heading that decides the version.
- Q2 The script SHALL keep every existing outcome for a changelog with no `## Unreleased` heading, and for one with only that heading.
- Q3 The skip, fail and tag rules for the chosen heading SHALL stay as they are: tag exists, not the introducing commit, malformed, not above the latest tag.

## Scenarios

- S1 (Q1) WHEN a commit puts `## v0.10.0 — 2026-12-01` under `## Unreleased` and v0.9.0 is the latest tag THEN the script tags v0.10.0 on that commit.
- S2 (Q1) WHEN a later commit adds a bullet under that Unreleased THEN the script skips, because that commit did not introduce the heading.
- S3 (Q2) WHEN the changelog has `## Unreleased` and then only already-tagged headings THEN the script prints `skip:` and makes no tag.
- S4 (Q2) WHEN the changelog has only `## Unreleased` and no other `## ` heading THEN the script prints `skip:` and makes no tag.
- S5 (Q3) WHEN the heading under `## Unreleased` is malformed, such as `## v0.10 — 2026-12-02`, on the commit that introduced it THEN the run fails naming that heading and makes no tag.
- S7 (Q1) WHEN the line above the dated heading is `## Unreleased` followed by trailing spaces THEN the script still tags the dated heading.
- S6 (Q2) WHEN a dated heading is on top with no `## Unreleased` above it THEN it tags exactly as before.

## Decisions

- D1 The chosen heading is the first `## ` line that is not exactly `## Unreleased` (trailing spaces, tabs and a carriage return ignored, as `scripts/release-cut.sh` does). Rejected: the first `## v` line because a malformed heading such as `## 0.10` must still fail, not be skipped past.
- D2 Only the heading choice changes; the later checks in `scripts/release-tag.sh` stay as they are. Rejected: also reading the heading from the pull request's diff because the `-S` search for the introducing commit already finds it.

## Risks

- A malformed older heading beneath Unreleased now gets checked on every ci run → the "introducing commit" check skips it for any commit that did not add it (S2).
- `scripts/release-cut.sh` skips a dated heading with no tag and says release-tag must tag it first → with this change that sentence is true for the introducing commit; when ci failed on that commit, a later commit is skipped as not introducing it, and the recovery is `gh workflow run release-tag.yml -f sha=<introducing sha>`, which CONTRIBUTING already names.

Deploy: n/a (a script in the repository; the next `ci` run on main uses it).

Rollback: n/a (revert the pull request; tags already pushed stay).

## Observed

- `scripts/release-tag.sh` lines 24-33: `heading=$(... grep -m1 '^## ' ...)`, then `skip: the changelog top is Unreleased` when it is `## Unreleased`; tags only the first-parent commit that introduced the heading.
- `release_tag_test.go` drives it with `relRepoWithRelease`, `commit` and `release`; its `commit` helper writes the top heading, a `- change` bullet, then `## v0.9.0 — 2026-11-01`, so a dated top is tested but a dated heading under `## Unreleased` is not.
- The #96 merge run printed `skip: the changelog top is Unreleased` and made no tag (`gh run view` log of the `release-tag` run on 8ce75d4); v0.11.0 was tagged by hand.
- `CONTRIBUTING.md`, Releasing, tells authors to keep `## Unreleased` above a hand-dated heading.

## Assumptions

- The workflow in `.github/workflows/release-tag.yml` needs no change.

## Non-goals

- Changing how `scripts/release-cut.sh` counts versions.

## Deferred

(None.)

## Tasks

### Phase heading choice
{: id="phase-01" status="accepted" file="phases/01-heading.md"}

## Validate

- [x] V1.1 `go test . -run ReleaseTag` covers S1,S2,S3,S4,S5,S6,S7

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned under `sdd/changes/release-tag-version-heading/`.
- C2 Rule 2: archive in the implementing PR → task 1.3 archives it in the same PR.
- C3 Rule 3: Validate lines are targeted → V1.1 names one test pattern and its scenarios.

## Review

- R1 K2 the cut dead-ends when ci failed on the introducing commit → the risk now names the `workflow_dispatch` recovery with that sha.
- R2 A2,A1 a dated heading under Unreleased skipped before and now tags → A2 is reworded to except that case.
- R3 D1 release-cut tolerates trailing spaces in `## Unreleased` and D1 did not → D1 and S7 use the same tolerance.
- R4 hint after a release-cut commit → not a conflict because the new heading's tag already exists, so release-tag prints `skip: tag vX exists` first.
- R5 hint Unreleased over an old tagged heading → not a conflict because the tag-exists skip fires first, and an untagged old heading is skipped unless the sha introduced it (S3).
- R6 hint the `-S` search with Unreleased above → not a conflict because a bullet or a new Unreleased heading does not change the count of the dated heading string.
- R7 hint tag step and cut step in one run → not a conflict because the cut skips an already-tagged sha.
