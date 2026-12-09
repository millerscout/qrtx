```change
name: secrets-sdd-prs
status: complete
packages: []
issues: ["kaneo:yofc9n45qbqij4rcjpb915ev"]
```

## Why

`ci.yml` skips every pull request that touches only `sdd/**` (change `ci-skip-plans`), and the gitleaks scan from change `kaneo-iap-key-proxy` was a job of that workflow. So a plan-only pull request was never scanned, although a plan file can hold a key as easily as code can (Rule 8). The scan moves to its own workflow with no path filter. Alternatives are in Decisions.

## User request

{: id="user-request"}
The gitleaks scan in CI must also cover pull requests that change only `sdd/` files: "do 1, the sdd-only PRs should still get scanned". The work was done before this plan existed (commit a556c79 on branch `ci-secrets-sdd-only`); this plan is written afterwards and its tasks are marked done where the work exists.

Tracker: `kaneo:yofc9n45qbqij4rcjpb915ev`

## Acceptance

- A pull request that changes only files under `sdd/` runs the secret scan, and a key in such a file fails the check.
- A pull request that changes only files under `sdd/` still does not run the test jobs of `ci`.
- The scan itself is unchanged: the same pinned gitleaks release, the same `.gitleaks.toml`, the same commit range for a pull request and for a push to main.
- `release-tag` is not changed and still waits for `ci` only.

## Requirements

- Q1 The `secrets` workflow SHALL run on every pull request and every push to main, whatever paths changed.
- Q2 The `ci` workflow SHALL keep skipping pull requests that change only `sdd/**`.
- Q3 The scan SHALL use the same scanner release, config and commit range as before the move.
- Q4 `release-tag` SHALL keep its trigger and its gate on `ci`.

## Scenarios

- S1 (Q1) WHEN a pull request changes only a file under `sdd/` and the file holds a real-looking key THEN the `secrets` workflow runs and fails, and its log shows a redacted finding.
- S2 (Q1) WHEN a pull request changes only files under `sdd/` and holds no key THEN the `secrets` workflow runs and passes.
- S3 (Q2) WHEN a pull request changes only files under `sdd/` THEN `ci` does not run and `secrets` does.
- S4 (Q3) WHEN a commit is pushed to main THEN `secrets` scans `before..sha` with gitleaks v8.30.1 and the repository's `.gitleaks.toml`.
- S5 (Q4) WHEN `ci` succeeds on a push to main THEN `release-tag` still runs, whatever `secrets` reports.

## Decisions

- D1 Move the scan to `.github/workflows/secrets.yml` with no path filter. Rejected: dropping `paths-ignore` from `ci.yml` and filtering each other job, because that makes every test job report success or skip by hand, and the `ci-skip-plans` comment already warns about it.
- D2 Leave `release-tag` waiting for `ci` only. Rejected: making it wait for `secrets` too, because a plan-only merge never runs `ci` and would then never gate a release, and the finding is already caught at the pull request.
- D4 No throwaway plan-only pull request is opened to prove S2 and S3; V1.4 reads the workflow files and the first real plan-only pull request after merge confirms it. S1 is proved locally by V1.3. Rejected: a throwaway pull request with a `ghp_` token, because that puts a key-shaped string on the remote, and one with a harmless file, because Rule 2 forbids a plan-only pull request and Rule 7's go-ahead did not cover an extra push.
- D3 Keep `go run ...@v8.30.1` as the scanner. Rejected: `gitleaks-action`, because that is a separate follow-up and the pinned module version is already checked against the sum database.

## Risks

- A finding on a push to main blocks nothing, because `secrets` is not a required check and `release-tag` does not wait for it → the pull request is where it fails; making it required is a repository setting, out of scope here.
- A pull request with a very long history makes the scan slow → unchanged from before the move.

Deploy: n/a (two workflow files; GitHub reads them from the merged commit and nothing persists).

Rollback: n/a (revert the commit; nothing persists).

## Observed

- `.github/workflows/ci.yml:14` and `:16` hold `paths-ignore: ['sdd/**']` for `push` and `pull_request` (`grep -n paths-ignore .github/workflows/*.yml`); `secrets.yml` has no such line.
- The old `secrets` job sat in `ci.yml`, so it was skipped with the rest; `.github/workflows/release-tag.yml:10-11` waits for workflow `ci` only.
- `actionlint .github/workflows/*.yml` exits 0 on the branch.
- `gitleaks detect --no-git --config .gitleaks.toml` over a scratch folder holding `sdd/changes/x/change.sdd.md` with a `ghp_` token reports `leaks found: 1`, so the config does not exempt `sdd/` paths.
- `gitleaks detect --log-opts=origin/main..HEAD` on the branch reports `no leaks found`.
- `src/core/ci_changelog_test.go:19-41` reads `ci.yml` and asserts only the `changelog` job.
- Already done: commit a556c79 holds `.github/workflows/secrets.yml`, the removal from `ci.yml` and `changelog.d/secrets-sdd-prs.md`.

## Assumptions

- GitHub runs a workflow that has no `paths` filter for every pull request, including one that changes only `sdd/**`; this is documented behaviour and is confirmed on the first real pull request (V1.2).
- `secrets` is not a required check on `millerscout/qrtx` today; this cannot be read from the repo, so it is checked in the repository rulesets before the pull request (R8).
- The branch `ci-secrets-sdd-only` tracks `origin/main`; the first push sets its own upstream explicitly (`git push -u origin ci-secrets-sdd-only`), never a bare `git push` (R1).

## Non-goals

- Making `secrets` a required check.
- Replacing `go run ...@v8.30.1` with `gitleaks-action` or a release binary.
- Scanning the working tree instead of the commit range.

## Deferred

None as a slug. The first pull request that changes only `sdd/` after this merges is the live confirmation of S2 and S3: check that `secrets` ran and `ci` did not. No throwaway pull request is opened for it (D4).

## Tasks

- [x] 1.1 Add `.github/workflows/secrets.yml` with the scan, no path filter. verify: `actionlint .github/workflows/secrets.yml`, covers S1,S2,S4
- [x] 1.2 Remove the `secrets` job from `ci.yml` and leave a comment that points to `secrets.yml`; keep `paths-ignore`. verify: `grep -n paths-ignore .github/workflows/ci.yml` still shows lines 14 and 16, covers S3,S5
- [x] 1.3 Add `changelog.d/secrets-sdd-prs.md`. verify: `scripts/changelog-collect.sh --check`

## Validate

- [x] V1.1 `actionlint .github/workflows/*.yml` exits 0 and `scripts/changelog-collect.sh --check` exits 0
- [x] V1.2 `git diff origin/main --stat -- .github/workflows/release-tag.yml .gitleaks.toml` prints nothing, and the `go run ...gitleaks/v8@v8.30.1 detect` line and the range lines in `secrets.yml` equal the removed ones in `git show origin/main:.github/workflows/ci.yml`, covers S4,S5
- [x] V1.3 a scratch folder with a `ghp_` token in `sdd/changes/x/change.sdd.md` makes `gitleaks detect --no-git --config .gitleaks.toml` report `leaks found: 1`, covers S1
- [x] V1.4 manual, run by reading the workflow files because a plan-only pull request cannot be shown before this one merges: `secrets.yml` has no `paths` or `paths-ignore` line and `ci.yml:14,16` keeps `paths-ignore: ['sdd/**']`, covers S2,S3

## Constitution

- C1 Rule 1 → this plan is the change plan, written with `qrtx change` and `finish-propose`.
- C2 Rule 2 → the plan, the workflow change and the archive go in one pull request; the plan stays uncommitted or in an unpushed local commit until then.
- C3 Rule 3 → Validate names `actionlint` and the changelog check, no `go test ./...`.
- C4 Rule 4 → this plan was written with the Write and Edit tools.
- C5 Rule 7 → one go-ahead covers push and PR; it has not been given yet.
- C6 Rule 8 → this change widens the secret scan to plan files, which is the rule's own enforcement.

## Review

- R1 C2 Rule 2 → not a conflict because nothing is pushed and the plan is untracked; the archive lands in the same pull request, and the first push names its upstream (Assumptions).
- R2 V1.2 old, C5 Rule 2, Rule 7, Rule 8 → a throwaway pull request with a `ghp_` token would be a plan-only pull request holding a key-shaped value → fixed: D4, V1.3 proves S1 locally, and V1.4 reads the workflow files instead of opening a throwaway pull request.
- R3 V1.1 old covered S3-S5 but could not test them → changed: V1.1 covers none, V1.2 covers S4,S5 by diff, V1.3 covers S1, V1.4 covers S2,S3.
- R4 S5, Q4 → not a conflict because `release-tag` waits on workflow `ci` and runs only after a push-to-main `ci`; a main commit that touches only `sdd/` never runs `ci` and so never triggers it, which S5 does not claim.
- R5 A3, Q3, S4 → not a conflict because the scanner version, config and range logic equal the old ones (V1.2).
- R6 D1, A1, A2, S1-S3 → not a conflict because `secrets.yml` has no path filter and `ci.yml:14,16` keeps `paths-ignore`.
- R7 A4, Q4 → not a conflict because `release-tag.yml` is untouched.
- R8 K1, M2 → not a conflict with the files; the required-check state is outside the repo, so it is checked in the rulesets before the pull request (Assumptions).
- R9 Rules 5, 6 and the changelog fragment → not a conflict because the change makes no folder, runs no suite, and the fragment belongs to this change.
