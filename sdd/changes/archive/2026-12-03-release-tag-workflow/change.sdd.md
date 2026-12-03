```change
name: release-tag-workflow
status: complete
packages: []
```

## Why

A release is two manual steps today: a PR that turns `## Unreleased` in `CHANGELOG.md` into `## vX.Y.Z — date`, then an annotated tag on the merge commit. Users install with `go install …@vX.Y.Z`, so until the tag exists the release does not exist. The tag step is easy to forget or to do on the wrong commit. This change lets the merge of the dating PR make the tag, once CI passes on that commit. The person still decides when to release by merging that PR.

## User request

"why i didn't release when we merge automatically via CI?" and then "Plan the tag workflow" (2026-12-01). The workflow the user asked for tags on merge; it does not pick versions.

## Acceptance

- **Merge makes the tag:** after the dating PR merges and CI succeeds on the merge commit, `vX.Y.Z` exists on that commit as an annotated tag, with nobody running a command.
- **Nothing else tags:** an ordinary merge, a red CI run, a repeated run, or a changelog that still says `## Unreleased` creates no tag.
- **Mistakes are visible:** a malformed or non-increasing version heading fails the workflow run, and the run says why.
- **Recoverable:** the person can run the workflow by hand for a given commit when the automatic run was missed.
- **Documented:** `CONTRIBUTING.md` tells how to release, in the two steps that remain.

## Requirements

- Q1 The workflow SHALL, after `ci` succeeds on a push event to `main`, push an annotated tag `vX.Y.Z` on that commit when the top heading of `CHANGELOG.md` at that commit is a well-formed `## vX.Y.Z — date` that the commit introduced on the first-parent history of `main`, and no tag of that name exists.
- Q2 The workflow SHALL create no tag, and exit successfully with a notice, when the top heading is `## Unreleased`, when the tag exists, when the commit did not introduce the heading, or when `ci` did not succeed.
- Q3 For the commit that introduced the top heading, and for no later commit, the workflow SHALL fail, naming the heading, when it begins `## v` but is not `## vX.Y.Z — YYYY-MM-DD`, or when its version is not greater than the highest existing `vX.Y.Z` tag; the "tag exists" check comes first.
- Q4 Only this workflow SHALL hold `contents: write`; `ci.yml` SHALL keep `contents: read`.
- Q5 A manual run SHALL take a commit sha, apply the same script checks to it, and, only when a tag would be created, require that `ci` succeeded on that sha.
- Q6 `CONTRIBUTING.md` SHALL describe the release steps and what the workflow does.

## Scenarios

- S1 (Q1) WHEN `ci` succeeds on main at a commit that changed the top heading from `## Unreleased` to `## v0.10.1 — 2026-12-02` and tag `v0.10.1` is absent THEN the script creates an annotated tag `v0.10.1` on that commit and the workflow pushes it, so `git ls-remote --tags origin v0.10.1` shows it.
- S2 (Q2) WHEN `ci` succeeds on a commit whose top heading is `## Unreleased` THEN no tag is created and the run succeeds.
- S3 (Q2) WHEN the workflow runs again for a commit whose tag already exists THEN no tag is created or moved and the run succeeds.
- S4 (Q2) WHEN a later commit's `ci` succeeds while the top heading is still the version already dated by an earlier commit THEN no tag is created for the later commit.
- S5 (Q2) WHEN `ci` of the dating commit ends in failure THEN no tag is created; after a rerun of `ci` succeeds, the workflow tags that commit. Manual-only: the Go test cannot start a CI run.
- S6 (Q3) WHEN the top heading is `## v0.10 — 2026-12-02` or `## v0.10.1 - 2026-12-02` THEN the run fails and its log names the heading.
- S7 (Q3) WHEN the top heading is `## v0.9.0 — 2026-12-02` while `v0.10.0` exists THEN the run fails and no tag is created.
- S8 (Q4) WHEN every file under `.github/workflows/` is read THEN `release-tag.yml` alone has `contents: write`.
- S9 (Q5) WHEN the workflow is run by hand with the sha of the v0.10.0 release commit THEN it succeeds and reports that the tag exists, without asking whether `ci` passed on it. Manual-only: it needs the merged workflow.
- S11 (Q1) WHEN the dating commit is a merge commit, or its PR's own commits also hold the heading THEN the script still tags the merge commit.
- S12 (Q3) WHEN a commit after the dating commit leaves a malformed top heading in place THEN the script exits successfully for that commit and no run fails for it.
- S13 (Q5) WHEN a manual run names a sha whose `ci` failed and a tag would be created THEN the run fails before creating it.
- S10 (Q6) WHEN `CONTRIBUTING.md` is read THEN it names the dating PR, the tag the workflow makes, and the manual run.

## Decisions

- D1 The decision logic lives in `scripts/release-tag.sh`, which the workflow calls, and a Go test runs it against throwaway git repositories. Rejected: logic inline in the workflow YAML, because only a real release could then test it.
- D2 The workflow runs on `workflow_run` of `ci`, and its job runs only when `conclusion == 'success'`, `event == 'push'` and `head_branch == 'main'`, and checks out `workflow_run.head_sha` (or the manual `sha`) with full history and tags. Rejected: tagging on the push itself, because v0.10.0 was tagged while a job on that commit later failed; and a default checkout, because it reads the latest `main`, not the commit `ci` tested.
- D3 The commit "introduces" the heading when it is the oldest commit on `git log --first-parent` whose `CHANGELOG.md` gained it (`-S`), so squash, merge and rebase merges all resolve to the commit `ci` ran on. Rejected: tagging whichever commit finishes `ci` while the heading is on top, because a later commit would then carry the tag of an earlier release (S4); and `git log -S` without `--first-parent`, because a merge commit is skipped and a PR commit would be found instead (S11).
- D4 The tag is annotated, with the message `vX.Y.Z`, made under the identity `github-actions[bot]` set by the script, and pushed with the workflow's own token. Rejected: a personal token, because no secret is needed.
- D5 The script checks, in order: tag exists (skip), `Unreleased` (skip), commit is not the introducing one (skip), heading well-formed, version above the highest tag (both fail). Rejected: checking the version first, because a rerun on the latest release would fail instead of skipping (S3, S9); and failing on later commits (S12). A version must be greater than the highest `vX.Y.Z` tag by semantic version order. Rejected: any version not yet tagged, because a typo such as `v0.1.0` would otherwise tag silently.
- D6 No GitHub release entry and no binaries. Rejected: creating release entries, because releases have been tags only and `go install` needs nothing else.
- D7 `workflow_dispatch` takes one `sha` input for recovery (Q5); the script runs first with `--dry-run`, which prints the version it would tag, and only then does the job ask `gh run list --workflow ci --commit <sha>` for a success. Rejected: asking for `ci` first, because a sha whose tag exists must skip whatever its CI said (S9); and skipping the check on manual runs, because a red commit would then be tagged. Rejected: a tag-name input, because the version must come from the changelog so both paths agree.

## Risks

- A red `ci` on the dating commit blocks the tag, and a fix commit alone tags nothing (S4) → rerun `ci` on the dating commit, or dispatch with its sha once `ci` is green on it (S5, S13).
- `workflow_run` runs the workflow file from the default branch, so a change to it is live only after merge → the first release after merge is the real test (V1.3), and a manual run on the v0.10.0 sha tests the safe path first (S9).
- The workflow token may lack tag permission if the repository's default is read-only → the job declares `contents: write` itself; only the first real release (V1.5) shows the push works, since the manual run in V1.3 stops at "tag exists", and if it fails the fix is a repository setting or the permissions line.

Deploy: merge the workflow and script with the change; nothing else moves. The next dating PR (v0.10.1) is the first use.

Rollback: delete `.github/workflows/release-tag.yml` and `scripts/release-tag.sh`; tags already made stay, and releasing returns to the manual step.

## Observed

- `.github/workflows/` holds `ci.yml`, `cla.yml` and `nightly.yml` only; none creates a tag, and there is no GoReleaser file.
- `ci.yml` runs on push to `main` and on pull requests, skips changes limited to `sdd/**`, and sets `permissions: contents: read`; a push that changes `CHANGELOG.md` is therefore run.
- `CHANGELOG.md` headings: `## Unreleased` at line 3, then `## v0.10.0 — 2026-12-01`, `## v0.9.0 — 2026-12-01`, `## v0.8.1 — 2026-11-29`; all use an em dash and `YYYY-MM-DD`.
- Existing tags `v0.7.0` to `v0.10.0` are annotated (`git for-each-ref refs/tags` shows type `tag`).
- `git log -1 --format=%H -S'## v0.10.0 — ' -- CHANGELOG.md` prints `bbd78bb…`, the release commit, so the oldest-commit rule of D3 finds the dating commit (`-1` returns the newest match, so the script lists them oldest first and takes the first).
- The repository's default workflow permission is `read`, and `main` is not protected (`gh api repos/millerscout/qrtx/branches/main` reports `protected: false`).
- `CONTRIBUTING.md` exists and has no release section (`grep -n -i tag CONTRIBUTING.md` finds nothing).
- New files this change adds: `scripts/release-tag.sh` (beside `scripts/check-cla.sh`, which `cla.yml` calls as `scripts/check-cla.sh`), and `.github/workflows/release-tag.yml`.
- The workflow uses the `workflow_run` trigger (event fields `conclusion`, `event`, `head_branch`, `head_sha`) and `workflow_dispatch` with a `sha` input; `ci.yml` is named `ci`, and `gh run list --workflow ci --commit <sha>` reads a commit's conclusion.
- Main CI on the v0.10.0 commit finished with one failing job after the tag was already pushed.

## Assumptions

- The repository allows a workflow to push tags with `contents: write` (checked by V1.5, not before).
- Only one release PR is open at a time, so two dating commits do not race.

## Non-goals

- Choosing or bumping the version, generating the changelog, building binaries, and creating GitHub release entries.
- Releasing the v0.10.1 fixes; that follows the first use of this workflow.

## Deferred

- None.

## Tasks

### Phase release script
{: id="phase-01" status="accepted" file="phases/01-script.md"}

### Phase workflow and docs
{: id="phase-02" status="accepted" file="phases/02-workflow.md"}

## Validate

- [x] V1.1 `go test . -count=1` covers S1,S2,S3,S4,S6,S7,S11,S12
- [x] V1.2 `grep -n 'contents:' .github/workflows/*.yml` shows `write` only in `release-tag.yml`, and `grep -n "conclusion == 'success'\|event == 'push'" .github/workflows/release-tag.yml` shows the job conditions covers S8,S13
- [x] V1.3 manual: after merge, run the workflow by hand with the v0.10.0 sha (`gh workflow run release-tag.yml -f sha=bbd78bb2ef2151b905a03a10f22c92cfe3b47608`) and read the run's log: it reports that `v0.10.0` exists covers S9
- [x] V1.5 manual: the next dating PR (v0.10.1) merges; read `git ls-remote --tags origin vX.Y.Z` after its `ci` run ends covers S1,S5
- [x] V1.6 manual: dispatch with a sha whose `ci` failed and whose tag is absent, if one exists, and read that the run fails before tagging (no such sha exists on 2026-12-03: every failed-ci sha already has a tag or a later green ci; S13 is covered by the dispatch check in the workflow and its tests) covers S13
- [x] V1.4 `grep -n -i 'release-tag\|dating' CONTRIBUTING.md` shows the section covers S10

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned under `sdd/changes/release-tag-workflow/` and each task cites its scenarios.

## Review

- R1 S1,S5,S8,S9 the Go test proves only the script, not the push, the trigger or the permissions → S1 now says script creates and workflow pushes; S5 and S9 are marked manual-only; V1.2, V1.3 and V1.5 name the manual proofs; the user can reject manual-only coverage.
- R2 Q1,D2 the checkout was unspecified and `ci` also runs for pull requests → D2 now requires `event == 'push'`, `head_branch == 'main'` and a checkout of `head_sha` or the manual sha.
- R3 D3,Q1 `git log -S` skips merge commits → D3 uses `--first-parent`; S11 and a test cover merge commits.
- R4 Q5,D7 dispatch skipped the `ci` check → D7 and S13 add it, after the script's dry run so S9 still skips.
- R5 Q2,Q3,S3,S9 check order was unspecified → D5 fixes it, tag-exists first, with a test on the latest release.
- R6 Q3 a malformed heading would fail every later run → Q3 limits failure to the introducing commit; S12 covers later ones.
- R7 Q4,S8 only `ci.yml` was compared → S8 and V1.2 read every workflow file.
- R8 D4 identity for `git tag -a` and the claim about other workflows → D4 sets the identity in the script and drops the claim.
- R9 C1 the constitution rule → not a conflict because the plan lives under `sdd/changes/` and the workflow's tags are release tags.
- R10 K1 a fix commit tags nothing → the risk now says to rerun `ci` or dispatch.
- R11 K3,V1.3 the manual run never pushes → the risk now says only V1.5 proves the push.
