```change
name: ci-skip-plans
status: complete
packages: []
issues: []
```

## Why

Every plan-only PR (proposing, accepting or archiving a change under `sdd/`) runs the whole CI: the test matrix on Ubuntu and macOS, race, fuzz and e2e. That takes minutes and proves nothing about the plan, since no Go test reads the repo's own `sdd/` folder. The approach: the `ci` workflow ignores pushes and PRs whose changed files are all under `sdd/`.

## User request

"for plans only we should skip CI, and auto-merge possible?", asked after archive PR #16, which held only plan files. The user chose to plan the CI skip; auto-merge is a separate decision about repository settings.

## Acceptance

- **Plan-only PRs skip CI:** a PR (or a push to `main`) that changes only files under `sdd/` starts no `ci` workflow run.
- **Everything else still runs it:** a PR that changes any file outside `sdd/`, alone or together with plan files, runs the full `ci` workflow as today.

## Requirements

- Q1 The `ci` workflow SHALL not run for a `pull_request` or a `push` to `main` whose changed files are all under `sdd/`.
- Q2 The `ci` workflow SHALL run as today when any changed file is outside `sdd/`, including a change to `.github/workflows/`.
- Q3 `nightly.yml` SHALL stay unchanged.

## Scenarios

- S1 (Q1) WHEN a PR changes only `sdd/changes/archive/**` and `sdd/changes/<slug>/**` THEN GitHub shows no `ci` run for it.
- S2 (Q2) WHEN a PR changes `sdd/changes/<slug>/change.sdd.md` and `cli/setup.go` THEN the full `ci` workflow runs.
- S3 (Q2, Q3) WHEN this change's own PR (which edits `.github/workflows/ci.yml` and adds a plan) is opened THEN `ci` runs, and `nightly.yml` is byte-identical to `main`.

## Decisions

- D1 Use `paths-ignore: ['sdd/**']` on both the `push` and `pull_request` triggers. Rejected: a "changes" job that always reports success, because `main` has no branch protection and no ruleset requiring checks (`branches/main/protection` answers 404, and `rulesets` and `rules/branches/main` answer `[]`), so a skipped workflow leaves nothing waiting.
- D2 The ignored path is all of `sdd/`, `sdd/constitution.md` included. Rejected: only `sdd/changes/**`, because the constitution is plan text too, and no test reads it from the repo.

## Risks

- Branch protection or a ruleset with required checks is added later → a skipped workflow would leave those checks pending forever. The workflow comment and Deferred name the fix: replace `paths-ignore` with a job-level filter that reports success.
- A future test reads the repo's own `sdd/` folder (for example the `RepoRoot()` dogfood tests finding a real slug or contract) → plan edits would no longer be covered by CI. The comment in `ci.yml` names those tests and says to remove the filter if that happens.

Deploy: n/a (a workflow file; it takes effect on the merge commit).

Rollback: n/a (revert the two `paths-ignore` lines).

## Observed

- `.github/workflows/ci.yml:3-6` triggers on `push` to `main` and on every `pull_request`, with no path filters. Its jobs are test (matrix), race, fuzz and e2e.
- No test depends on the repository's own `sdd/` folder today. Fixtures that mention it use temp dirs (`cli/setup_test.go:209,250`). Three dogfood tests resolve the real repo root through `RepoRoot()`: `change_validation_test.go:44` skips because its slug is absent, and `planning_test.go:10` and `graph_test.go:10` find no `contract.sdd.md` under `sdd/`. The only `go:embed` is `skills/sdd-*/SKILL.md` (`skills/skills.go:15`). The `example plan verifies` step reads `examples/tic-tac-toe/sdd/`, which `sdd/**` does not match.
- `gh api repos/millerscout/qrtx/branches/main/protection` → HTTP 404 "Branch not protected"; `gh api repos/millerscout/qrtx/rulesets` and `.../rules/branches/main` → `[]`; `allow_auto_merge` is false.
- PR #16 (archive of `tracker-planka`) changes only `sdd/changes/**`.
- Apply, 2026-11-29: V1.1. PR #17, this change's own PR, ran `ci` (S2, S3; its `race` job failed) and `git diff 3a526c5 8adc7f0 -- .github/workflows/nightly.yml` was empty. PR #23 at `3c2f3b9`, which changed only `sdd/changes/archive/**` and removed files under `sdd/changes/local-telemetry/`, got a `cla` run and no `ci` run (S1).

## Assumptions

- GitHub applies `paths-ignore` only when every changed file matches, which is its documented behaviour.

## Non-goals

- Enabling auto-merge or branch protection (repository settings, a separate decision).
- Skipping CI for docs-only changes.

## Deferred

- `ci-plan-check`: a fast workflow for plan-only PRs that runs `qrtx change verify` on changed active plans. It would also be the required check if auto-merge is turned on.

## Tasks

- [x] 1.1 Add `paths-ignore: ['sdd/**']` under both `push` and `pull_request` in `.github/workflows/ci.yml`, with a comment saying why and what to change if required checks are added. verify: `git diff origin/main -- .github/workflows/nightly.yml` is empty, and on this change's PR `ci` runs (it touches the workflow); after merge, PR #16 (plan files only) gets no new `ci` run when updated. covers S1,S2,S3

## Validate

- [x] V1.1 manual: this PR shows a `ci` run (S2/S3); after merge, push a no-op commit to PR #16's branch (or the next plan-only PR) and confirm no `ci` run starts (S1). covers S1,S2,S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this workflow change is planned at `sdd/changes/ci-skip-plans/` before `ci.yml` is edited.

## Review

- R1 D1, Observed vs rulesets, which the protection endpoint does not show → checked: `rulesets` and `rules/branches/main` answer `[]`, so nothing is required; D1, Observed and the risk now say so.
- R2 D2, Observed vs the three `RepoRoot()` dogfood tests → Observed names them as inert today (a skip, and no contract); the risk and the `ci.yml` comment count them as the trigger to remove the filter.
- R3 hint: `cli/cli.go:25` init writing `sdd/constitution.md` → not a conflict: `TestInit` runs in a temp repo, and the starter constitution comes from Go code, not the repo's file.
