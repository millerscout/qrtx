```change
name: auto-release-on-merge
status: planning
packages: []
```

## Why

Releasing costs a separate dating PR (#82, #96) after the real work merges, and releases get missed (v0.10.1 to v0.11.0 sat unreleased across five merges). The user chose to auto-release every merge: when `ci` passes on a main merge whose changelog has an Unreleased entry, the workflow dates it, tags it and leaves a fresh Unreleased heading.

## User request

"update so we can update the changelog when merging the PR so it works nicely": the user chose "Auto-release every merge", so a merged PR that added a changelog entry is released without a second PR.

## Acceptance

- Merging a PR that adds a bullet under `## Unreleased` in `CHANGELOG.md`, once `ci` passes on main, leaves main with a `## vX.Y.Z — <date>` heading (next patch above the latest tag), a fresh empty `## Unreleased` above it, and the annotated tag `vX.Y.Z` on that commit.
- A merge that leaves Unreleased empty, a red `ci`, or a repeat run changes nothing.
- A hand-dated heading (a manual release PR, as #96) still tags exactly as before.
- `CONTRIBUTING.md` describes the new flow and how to cut a minor or major by hand.

## Requirements

- Q1 The release cut SHALL date the changelog, add a fresh Unreleased heading, commit that to main and tag the commit when ci passed on the main tip and Unreleased has a bullet.
- Q2 The cut SHALL leave everyday merges alone: empty Unreleased, a main tip that moved past the tested commit, an unsuccessful ci run or a repeat run.
- Q3 The existing manual dating path SHALL tag as before.
- Q4 A failed cut SHALL leave main and the tags unchanged and the run red, and a later run SHALL recover it.

## Scenarios

- S1 (Q1) WHEN main's tip is the tested commit and Unreleased holds a bullet, with latest tag v0.10.1 THEN the cut commits `Release v0.10.2` that turns the top into `## Unreleased`, a blank line, `## v0.10.2 — <today>` over the old entries, and tags that commit `v0.10.2`.
- S2 (Q2) WHEN Unreleased has a heading and no bullet THEN the script prints `skip:` and creates no commit or tag.
- S3 (Q2) WHEN origin/main has moved past the tested sha THEN the script prints `skip:` and creates nothing.
- S4 (Q2) WHEN the script runs again after S1 THEN it skips because Unreleased is empty.
- S5 (Q3) WHEN a commit dates the changelog by hand THEN `scripts/release-tag.sh` tags it as before, and the cut step does nothing because Unreleased is empty or absent.
- S6 (Q4) WHEN the atomic push of main and the tag is rejected, because main moved or the tag push fails, THEN the run exits non-zero and neither main nor the tags changed, and the next ci success on main cuts the release.
- S7 (Q2) WHEN the ci run was not a success, was not a push to main, or the job was started by `workflow_dispatch` THEN the cut step does not run and nothing is committed or pushed.
- S9 (Q2) WHEN the changelog has no `## Unreleased` heading THEN the script prints `skip:` naming it and creates nothing.
- S8 (Q1) WHEN the changelog has no version heading at all THEN the cut skips with a message naming the problem instead of inventing v0.0.1.

## Decisions

- D1 The cut is a new `scripts/release-cut.sh` that works in a clone and never pushes; the workflow pushes main and the tag together with `git push --atomic origin HEAD:main refs/tags/vX.Y.Z`, so a half-done release cannot exist. Rejected: pushing main then the tag, because a failed tag push would leave a release commit with no tag and an empty Unreleased that nothing recovers. Rejected also: putting the cut in `release-tag.sh` because that script's contract is "dated commit, tag only" and its tests and manual path (S5) rely on it.
- D2 The version is always the next patch above the highest `vX.Y.Z` tag. Rejected: guessing minor from `### Added` because it is a guess; a minor or major is cut by a dating PR, which the manual path keeps.
- D3 The cut runs only when origin/main's tip equals the ci-tested sha. Rejected: cutting from whatever main is then, because an untested commit could ride into the release.
- D4 The release commit changes only `CHANGELOG.md`, and is pushed with the workflow token, so ci does not rerun on it. Rejected: a PR for the release commit because that is the second PR this change removes.
- D5 "Has an entry" means a line starting `- ` between `## Unreleased` and the next `## `. Rejected: any non-blank line because sub-headings like `### Added` alone must not release.
- D6 The cut step runs after the existing tag step in the same job and under the same `release-tag` concurrency group, only for `workflow_run` events; it fetches origin/main itself before comparing the tip. Rejected: running it on `workflow_dispatch` because that path has no tested-tip guarantee. Rejected: a second workflow because two workflows could race on main.

## Risks

- The release commit is not itself ci-tested → it changes only the changelog, and the tested sha is its parent (D3, D4).
- Two merges land close together → the later ci success finds the tip equal to its sha and cuts for both; the earlier skips (S3) or is cancelled by the concurrency group, which is harmless for cuts.
- A hand-dated release PR drops the Unreleased heading → S9 skips safely, and CONTRIBUTING tells authors to keep `## Unreleased` above the dated heading.
- A failed cut recovers only at the next ci success on main (a re-run of the old sha skips once main moved) → CONTRIBUTING says to date the changelog by hand in that case.
- main is unprotected now; if it is protected later, the push fails and the run goes red (S6) → CONTRIBUTING notes the workflow needs to be allowed to push.

Deploy: merge the change; the next merge to main with an Unreleased entry cuts the first automatic release. Nothing else must move first.

Rollback: revert the PR; a release it already cut stays a normal tag and commit.

## Observed

- `.github/workflows/release-tag.yml` runs on `workflow_run` of `ci` for main pushes, has `contents: write`, group `release-tag`, and pushes only the tag after `scripts/release-tag.sh`.
- `scripts/release-tag.sh` tags only the commit that introduced the top `## vX.Y.Z — date` heading, and skips `## Unreleased`; `release_tag_test.go` drives it in a temp git repo (`newRelRepo`, `commit`, `release`).
- `gh api repos/millerscout/qrtx/branches/main/protection` returns 404 "Branch not protected", and `gh api repos/millerscout/qrtx/rulesets` returns `[]`, so a workflow push to main is allowed.
- `gh run list` shows `release-tag` succeeded on the #95 merge and made no tag because the changelog top was `## Unreleased`; `git tag` latest is v0.10.1.
- `CONTRIBUTING.md` section Releasing describes the dating PR flow.

- Planned new files: `scripts/release-cut.sh` (the cut) and `release_cut_test.go` (its tests, named `TestReleaseCut*` beside the existing `TestReleaseTag*`); edited: `.github/workflows/release-tag.yml`, `CONTRIBUTING.md`, `CHANGELOG.md`. The push is `git push --atomic origin HEAD:main refs/tags/$tag`.

## Assumptions

- The workflow token may push to main (no protection today).
- A commit pushed with the workflow token does not start `ci` or `release-tag` runs.
- Patch-only bumps are acceptable pre-1.0 (the user chose "Auto-release every merge").

## Non-goals

- Choosing minor or major automatically; label-driven bumps.
- Generating changelog text from commits.

## Deferred

(None.)

## Tasks

### Phase release cut script
{: id="phase-01" status="review" file="phases/01-script.md"}

### Phase workflow and docs
{: id="phase-02" status="review" file="phases/02-workflow.md"}

## Validate

- [ ] V1.1 `go test . -run ReleaseCut` covers S1,S2,S3,S4,S5,S8,S9
- [ ] V1.2 `go test . -run ReleaseTag` still passes, so the manual dating path is unchanged, covers S5
- [ ] V1.3 manual: after merge, `gh run view` of the release-tag run shows the commit, push and tag steps; `git ls-remote --tags origin` lists the new tag, covers S1,S6,S7

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned under `sdd/changes/auto-release-on-merge/`.
- C2 Rule 2: archive in the implementing PR → task 2.3 archives the change in the same PR.
- C3 Rule 3: Validate lines are targeted → each V line names one test pattern or a manual check and its scenarios.

## Review

- R1 Q4,S6,D1 pushing main then the tag could leave a release commit without a tag that nothing recovers → D1 now pushes both with `git push --atomic`; S6 covers a rejected tag push.
- R2 S6,Q4 recovery needs a later merge → S6 says the next ci success on main; the risk list names the manual dating fallback.
- R3 S7,D6 the dispatch path has no ci guard for the cut → D6 and S7 run the cut on `workflow_run` only.
- R4 S5,S2 no Unreleased heading after a hand-dated release → S9 added; the risk list and task 2.2 tell authors to keep the heading.
- R5 hint same sha for tag and cut steps → not a conflict because both take `workflow_run.head_sha`; D6 makes the cut fetch origin/main itself.
- R6 hint rewrite versus the first-parent heading search → not a conflict because the cut tags directly and never hands its commit to `release-tag.sh`.
- R7 hint a `workflow_run` job pushing with the workflow token → not a conflict because `contents: write` is declared and such pushes start no runs (M1, M2); K3 covers a later branch protection.
- R8 K2,D6 the concurrency group may cancel the earlier pending run → K2 now says so; harmless for cuts.
- R9 C1-C3 not checked by the reader (sdd/ was off limits) → not a conflict because each rule is cited to a task or decision.
