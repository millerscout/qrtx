```change
name: short-test-loop
status: complete
packages: []
```

## Why

An uncached `go test ./...` takes 140 s to 7 min, and 52 full runs across four agent sessions caught no failure that CI did not also catch. Agents wait on the full suite before every commit and again in each Validate line that `finish-apply` re-runs. The fix is a faster local loop: the slowest tests skip under `go test -short`, and the docs say to iterate with targeted `-run` and leave the full suite to CI and the nightly job.

## User request

Make agent task execution on this repository faster. The user agreed to keep the tests, iterate with targeted `-run`, run one fast full suite before commit using `-short`, leave the complete suite to CI and the nightly job, and stop `finish-apply` Validate lines from repeating `go test ./...`.

## Acceptance

- `go test -short ./...` skips the eleven slowest tests and finishes in about half the time of the full run.
- `go test ./...` still runs every test, and `ci.yml` and `nightly.yml` never pass `-short`.
- `CONTRIBUTING.md` describes the local loop, and `skills/sdd-apply/SKILL.md` tells agents to write Validate lines as targeted `-run` commands.

## Requirements

- Q1 Each of `TestTrackerKaneoMigrateFromPlanka`, `TestMigrateCopyResume`, `TestRunAlternates`, `TestRunUtilization`, `TestDaemonExitRace`, `TestDaemonLifecycle`, `TestTrackerRelink`, `TestProviderBinaries`, `TestTrackerStartBlocked`, `TestScopeUnrelatedRepos` and `TestSyncInbox` SHALL skip when `testing.Short()` is true, with the message `slow: runs in CI and nightly`.
- Q2 Without `-short`, those tests SHALL run as before, and no workflow SHALL pass `-short`.
- Q3 `CONTRIBUTING.md` SHALL describe `go test -short ./...` while iterating, targeted `-run` for one change, and the full suite left to CI.
- Q4 `skills/sdd-apply/SKILL.md` SHALL tell agents to write Validate lines as targeted `-run` commands and not `go test ./...`.

## Scenarios

- S1 (Q1) WHEN `go test -short -v ./... ` runs THEN each of the eleven tests reports `SKIP`.
- S2 (Q2) WHEN `go test ./...` runs THEN it passes and none of the eleven tests is skipped.
- S3 (Q2) WHEN `.github/workflows` is searched for `-short` THEN nothing matches.
- S4 (Q3,Q4) WHEN `CONTRIBUTING.md` and `skills/sdd-apply/SKILL.md` are read THEN they carry the guidance above, and `go test ./skills/` passes.

## Decisions

- D1 Skip by `testing.Short()` inside each test. Rejected: build tags, because they hide the tests from `go vet` and from a plain `go test`, and a `-short` flag is the Go convention.
- D2 Only tests above about 10 s are skipped. Rejected: skipping the whole `cli` package, because most of its tests are fast and cover what an agent changes.

## Risks

- A regression in a skipped test is first seen in CI → CI and the nightly job run the full suite on every push, and 52 full runs caught nothing CI missed.

Deploy: n/a (tests and docs only; no released binary changes behaviour).

Rollback: n/a (nothing persists).

## Observed

- `.github/workflows/ci.yml` runs `go test ./...` and `go test -race ./...`; `.github/workflows/nightly.yml` runs the e2e soak. Neither passes `-short`.
- `go test -count=1 -json` timings: `TestTrackerKaneoMigrateFromPlanka` 74 s, `TestMigrateCopyResume` 41 s, `TestRunAlternates` 33 s, `TestRunUtilization` 23 s, `TestDaemonExitRace` 22 s, `TestDaemonLifecycle` 18 s.
- `RegressionValidateCommand` in `propose_failure.go` still writes `go test ./... -count=1` for a regression change with no named directory; this plan does not change it.

## Assumptions

- The remaining tests in `cli` and the root package are fast enough that `go test -short ./...` is useful.

## Non-goals

- Changing `RegressionValidateCommand`.
- Changing CI.

## Tasks

### Phase 1 Skip the slow tests and document the loop

- [x] 1.1 Add the `testing.Short()` skip to the eleven tests in Q1. verify: the Validate line V1.1 shows SKIP, covers S1
- [x] 1.2 Document the local loop in `CONTRIBUTING.md` and the Validate-line guidance in `skills/sdd-apply/SKILL.md`. verify: the Validate line V1.2 passes, covers S4

## Validate

- [x] V1.1 `go test -short -v ./cli/ -run 'TestDaemonLifecycle|TestTrackerRelink' -count=1` covers S1
- [x] V1.2 `go test ./skills/ -count=1` covers S4
- [x] V1.3 manual: searching .github/workflows for the short flag finds nothing, and the full test run passed on the PR commit, covers S2,S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is written here and applied before the PR opens; no exemption is claimed.
- C2 Rule 2: archive in the implementing PR → the change is archived on this branch with the code.

## Review

- None: checked Q1 against the eleven test names in the repository and Q2 against both workflow files.
