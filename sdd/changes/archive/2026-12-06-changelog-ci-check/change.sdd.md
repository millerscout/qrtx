```change
name: changelog-ci-check
status: complete
packages: []
```

## Why

A changelog fragment that `scripts/changelog-collect.sh` rejects (empty, no `### ` heading, a `## ` line, no bullet) stops `scripts/release-cut.sh` after the merge, so the release of main waits until someone repairs the fragment by hand. The collector has a `--check` mode that finds this without writing anything, and `changelog.d/README.md` tells contributors to run it, but nothing runs it on a pull request. A `changelog` job in `ci` runs it on every pull request, so the author sees the file name and the reason before the merge, and a red `ci` already stops the release.

## User request

"Plan the changelog CI check", after the list of next steps that offered "a PR step that runs `scripts/changelog-collect.sh --check`, so a malformed fragment fails on the pull request and not at release time".

## Acceptance

- A pull request that adds a fragment the collector rejects shows a failed `changelog` check whose log names the file and the reason.
- A pull request with valid fragments, with only `README.md`, or with no fragment at all passes the check.
- The check changes nothing in the repository: no fragment is deleted and `CHANGELOG.md` is not edited.
- A failed check makes `ci` fail, so a malformed fragment on main cannot be released.
- `CONTRIBUTING.md` and `changelog.d/README.md` say the pull request runs the check.

## Requirements

- Q1 `.github/workflows/ci.yml` SHALL have a job `changelog` that checks out the repository and runs `scripts/changelog-collect.sh --check`, on every event for which `ci` already runs, with no Go toolchain and no dependency on another job.
- Q2 The job SHALL fail, with the collector's message naming the file, for each kind of fragment the collector rejects, and SHALL pass when every fragment is valid or there is none.
- Q3 The job SHALL write nothing: `--check` leaves the fragments and `CHANGELOG.md` as they were.
- Q4 A red `changelog` job SHALL make the `ci` workflow fail, so `release-tag` (which waits for `ci`) cuts nothing.
- Q5 A test SHALL fail when `ci.yml` no longer runs the check in a job that is not limited to pushes, and the contributor docs SHALL say a pull request runs it.

## Scenarios

- S1 (Q1) WHEN `ci.yml` is read THEN a job `changelog` has a checkout step and a step running `scripts/changelog-collect.sh --check`, the job has no `needs` and no `if` that limits it to pushes, and `TestCIChecksChangelogFragments` fails when the step or the job is removed.
- S2 (Q2) WHEN a fragment is empty, starts with no `### ` heading that has text, holds a `## ` line, or has no bullet THEN `--check` exits 1 and names the file, as `TestChangelogCollectBadFragment` already proves.
- S3 (Q2) WHEN `changelog.d` holds only `README.md`, or holds no fragment THEN `--check` exits 0.
- S4 (Q3) WHEN `--check` runs on a valid fragment and on an invalid one THEN every fragment and `CHANGELOG.md` keep their bytes.
- S5 (Q2,Q4) WHEN a pull request of this repository holds a malformed fragment THEN the `changelog` check is red and names the file, and removing the fragment makes it green again.
- S6 (Q5) WHEN `CONTRIBUTING.md` and `changelog.d/README.md` are read THEN each says that a pull request runs `scripts/changelog-collect.sh --check`.

## Decisions

- D1 The check is a job of the `ci` workflow. Rejected: a separate workflow because `release-tag` waits only for the workflow named `ci`, so a red separate workflow would not stop a release; and a Go test over the repository's own `changelog.d` because it would run in five matrix cells and show a collector message as a Go test failure.
- D2 The job checks that fragments are valid, not that a pull request has one. Rejected: failing a pull request that adds no fragment because plan-only, CI-only and docs-only changes have none and a bypass label adds a process nobody asked for.
- D3 The job runs on `ubuntu-latest` with plain `bash` and no `setup-go`. Rejected: a step in the `test` job because it would run in every matrix cell and wait for the Go tools.
- D4 A Go test reads `ci.yml` and fails when the check is gone. Rejected: trusting the file, because `ci.yml` has been edited several times and a trimmed job would drop the step without a test failing.

## Risks

- A malformed fragment that is already on main turns every open pull request red → the message names the file, and the fix is a one-line edit; the same fragment would have stopped the release anyway.
- The `paths-ignore: ['sdd/**']` filter skips `ci` for a pull request that touches only `sdd/` → fragments live in `changelog.d`, so a pull request that adds one is never skipped.
- A branch protection rule that requires checks could leave a skipped `ci` pending → unchanged by this change; the comment at the top of `ci.yml` already says how to handle it.

Deploy: merge the pull request; the job runs on pull requests opened or updated after the merge, and nothing else moves.

Rollback: revert the commit, or delete the job; the fragments, the collector and the release flow are not touched.

## Observed

- `.github/workflows/ci.yml` runs on `push` to main and on `pull_request`, both with `paths-ignore: ['sdd/**']`, and has the jobs `test`, `race`, `fuzz` and `e2e`; `race` and `fuzz` have `if: github.event_name == 'push'`, and `test` and `e2e` have a matrix.
- `scripts/changelog-collect.sh` has `--check`: it validates every `changelog.d/*.md` except `README.md`, prints `changelog-collect: <file> ...` to stderr and exits 1 for an empty fragment, a missing `### ` heading, a `## ` line or no bullet, and exits 0 before writing anything when there is none.
- `src/core/changelog_collect_test.go` has `TestChangelogCollectBadFragment`, which runs the script with no argument and with `--check` on bad fragments and checks that `--check` removes nothing, and `TestChangelogCollectLineEndingsAndNoFragment`.
- `.github/workflows/release-tag.yml` runs on `workflow_run` of the workflow `ci` for main, and its job runs only when `github.event.workflow_run.conclusion == 'success'` (or on a manual `workflow_dispatch`), so a failed job of `ci` stops the tag; `CONTRIBUTING.md` says a red `ci` releases nothing.
- No test under `src/` reads a file of `.github/workflows`.
- `changelog.d/` holds only `README.md` on main, and `changelog.d/README.md` tells contributors to run `scripts/changelog-collect.sh --check` before pushing.
- Names this change adds, not yet in the repository: the job `changelog` and `TestCIChecksChangelogFragments`.

## Assumptions

- `ubuntu-latest` has `bash` and `awk`, as the release jobs already rely on.
- The check name `changelog` is free: no job or required check uses it.

## Non-goals

- Failing a pull request that has no fragment.
- Deduplicating fragment entries, or checking that a fragment names a real change.
- Running the check on macOS or Windows.
- Changing the collector or the release scripts.

## Deferred

- None.

## Tasks

### Phase 1 A changelog job in ci accepted

- [x] 1.1 In the new file `src/core/ci_changelog_test.go` add `TestCIChecksChangelogFragments`, which reads `.github/workflows/ci.yml` through `testroot.Dir` and fails unless a job `changelog` has a checkout step and a step with `scripts/changelog-collect.sh --check`, and has no `needs` or `if`; verify: `go test -run TestCIChecksChangelogFragments ./src/core` fails before 1.2 and passes after; covers S1
- [x] 1.2 In `.github/workflows/ci.yml` add the job `changelog` on `ubuntu-latest` with `actions/checkout@v4` and a step `scripts/changelog-collect.sh --check`; verify: `go test -run TestCIChecksChangelogFragments ./src/core`; covers S1
- [x] 1.3 Extend `src/core/changelog_collect_test.go` with a case that `--check` exits 0 for a folder that holds only `README.md` and for no folder, and that it keeps the bytes of a valid and an invalid fragment; verify: `go test -run TestChangelogCollect ./src/core`; covers S3,S4
- [x] 1.4 In `CONTRIBUTING.md` and `changelog.d/README.md` say that a pull request runs `scripts/changelog-collect.sh --check`, and add the fragment `changelog.d/changelog-ci-check.md`; verify: `grep -c 'changelog-collect.sh --check' CONTRIBUTING.md changelog.d/README.md` prints a count above 0 for both files; covers S6
- [x] 1.5 On the implementing pull request, push a commit with a malformed fragment, see the `changelog` check red with the file named, then push a commit that removes it and see it green; verify: manual: the check goes red, then green; covers S2,S5
{: nodiff}

## Validate

- [x] V1.1 `go test -run 'TestCIChecksChangelogFragments|TestChangelogCollect' ./src/core` covers S1,S2,S3,S4
- [x] V1.2 `grep -c 'changelog-collect.sh --check' CONTRIBUTING.md changelog.d/README.md` covers S6
- [x] V1.3 manual: the `changelog` check of the implementing pull request is red with a malformed fragment and green without it; covers S5. Seen on pull request 155: job 146064876933 of run 47644074914 (commit 89de313, a fragment with no heading) failed in 6s, and the `changelog` job of run 47644123072 (commit 7934c57, fragment removed) passed in 4s. The file name in the red log was not read from GitHub, whose log is served after the whole run; the same script on the same fragment prints `changelog-collect: changelog.d/zz-bad-fragment.md must start with a "### <Heading>" line` and exits 1.

## Constitution

- C1 Rule 1 → this plan is under `sdd/changes/changelog-ci-check`.
- C2 Rule 2 → the implementing PR carries the job, the test, the docs and the archive.
- C3 Rule 3 → Validate names the tests of this change and one manual check, not the suite.
- C4 Rule 4 → the Edit tool, nothing chained with a test, commit or push.
- C5 Rule 5 → the short suite runs in the background.
- C6 Rule 6 → the change adds no folder.

## Review

- R1 Q4,Q5 built: the critic found the test accepted `continue-on-error` or a step `if`, which would leave a red `changelog` without a red `ci` → the test fails on both, and on a check that runs before the checkout.
- None otherwise: a second reader checked every claim against `ci.yml`, `release-tag.yml`, `scripts/changelog-collect.sh`, `changelog_collect_test.go`, `CONTRIBUTING.md` and `changelog.d/README.md` and found no conflict; the packet had no hints. Facts it confirmed: `--check` exits before writing, `release-tag` needs `conclusion == 'success'`, no job is named `changelog`, and a `paths-ignore` skip needs every changed path under `sdd/`.
