```change
name: faster-test-suite
status: complete
packages: []
issues: ["kaneo:qxb1a5lhmlibsyl12n1odpbf"]
```

## Why

Running the suite on the developer's machine hangs it. The quickest safe fix is to stop doing that: the local check runs only the tests a change touches, under a load cap, and CI keeps running everything. CI then reports which tests are slow, so the next change optimizes measured tests instead of guessed ones. One cost is already measured and is fixed here first: the change cleanup tests rebuild the same git repositories for every case, which is about three quarters of their time.

## User request

{: id="user-request"}
"how we optimize the suite, it is way bad": running the Go test suite hangs the user's PC and takes far too long. Plan only, then ask before building. Never run the full suite, or a whole `src/core` or `src/core/cli` package, on this machine. Options to weigh: find the slowest tests first, split the two big packages, make tests parallel-safe, reuse git repo fixtures, fake clocks instead of sleeps, a local runner for changed packages with capped parallelism, and the constitution and skill steps that ask for a whole-suite run.

Tracker: `kaneo:qxb1a5lhmlibsyl12n1odpbf`

## Acceptance

- The everyday local check, `go run ./scripts/shorttest`, never runs the whole suite or a whole big package, keeps the machine usable, and on macOS and Linux runs only one at a time across worktrees.
- A passing local check says what it did not cover, so it is not read as a full pass.
- Every pull request's CI log and summary name the slowest tests with their times.
- The constitution, `CONTRIBUTING.md` and the sdd-apply and sdd-archive skills no longer ask for a whole-suite run on the developer's machine in this repository.
- CI still runs every test.
- A Mac developer can check in one line whether their terminal pays the new-script cost, and reads which setting removes it and what it gives up.
- The change cleanup tests build each distinct git fixture once per test run and copy it for every other case, with their times before and after recorded.

## Requirements

- Q1 The local check SHALL select only the tests of what differs from the base branch.
- Q2 The local check SHALL cap the load it puts on the machine.
- Q3 The local check SHALL say what it left to CI, including tests skipped by `-short`, and SHALL fail when the size limit stops it from running a package it selected.
- Q4 CI SHALL run every test as before and SHALL report the slowest ones.
- Q5 The written rules SHALL send the whole suite to CI.
- Q6 The change cleanup tests SHALL copy a fixture built once instead of building it per case, without changing what each test proves.
- Q7 The contributor docs SHALL explain the macOS new-script cost, the per-developer setting and how to check it.

## Scenarios

- S1 (Q1) WHEN `src/core/sync.go` differs from the merge base with `origin/main` (committed, staged, unstaged or untracked) THEN `go run ./scripts/shorttest -n` prints a `-run` command for `./src/core` naming the tests of `sync_test.go` and `sync_*_test.go`, without those of a longer source stem such as `sync_daemon.go`.
- S2 (Q1) WHEN only a `_test.go` file of a big package differs THEN the selected names are the tests of that file.
- S3 (Q1) WHEN a package other than `src/core` and `src/core/cli` differs THEN that package runs whole and packages that did not change do not run.
- S4 (Q1) WHEN nothing differs, or only files under `sdd/` or Markdown outside a Go package, that no package embeds and that is not under `testdata`, THEN it prints `nothing to test` and exits 0.
- S5 (Q2) WHEN tests run THEN each `go test` gets `-short -p 2`, `GOMAXPROCS=2` and, where `nice` exists, a lower priority, and the `go test` commands run one after another.
- S6 (Q2) WHEN a second run starts on macOS or Linux while one holds the lock THEN it prints that it is waiting and starts after the first ends, also when the first was killed.
- S7 (Q3) WHEN a changed Go file (test and helper files included) yields no test or is excluded by build constraints (such as `src/core/e2e` or a Windows file), or a changed file such as `go.mod` maps to no package, THEN the output lists it under `left to CI` and no empty `-run` is issued.
- S13 (Q1) WHEN a changed file is embedded by a package (such as a `src/core/skills` `SKILL.md`) or lies under its `testdata` THEN a small owning package runs whole, a big one is listed under `left to CI`, and no folder under `testdata` is run as a package.
- S14 (Q3) WHEN a run passes THEN its last line says that only selected tests ran, with `-short`, and that the rest is left to CI.
- S8 (Q3) WHEN more than 300 tests of a big package are selected THEN only the tests of its changed test files run; WHEN those are also over 300 THEN that package is not run, the output says so and the exit code is 1.
- S15 (Q6) WHEN two tests ask for a fixture with the same folder, branch, manifest and merge state THEN git builds it once, and each test gets a copy in its own temporary folder whose remotes and worktree links point inside that copy.
- S16 (Q6) WHEN a test commits, pushes or removes a worktree in its copy THEN the fixture and every other copy are unchanged.
- S17 (Q7) WHEN a developer runs the documented one-line check in their own terminal THEN it prints the time to run a new script, and the text beside it says what a covered and an uncovered terminal show, which setting to change, that the app must be restarted, and that the setting loosens a macOS security check for programs that app starts.
- S9 (Q3) WHEN a selected test fails or a package does not compile THEN its output is shown and the exit code is 1.
- S10 (Q4) WHEN CI's test step runs on a passing tree THEN the log holds one line per package and a table of the 30 slowest tests, the same table is in the job summary, and the step passes.
- S11 (Q4) WHEN a test fails, a package does not build, or a test binary panics or times out THEN the log holds that output and the step fails.
- S12 (Q5) WHEN an agent reads the sdd-apply or sdd-archive skill THEN it is told to run the project's local check as the constitution or contributor docs name it, and not a whole suite the project leaves to CI.

## Decisions

- D1 Make `go run ./scripts/shorttest` run changed tests by default and keep today's whole run behind `-all`. Rejected: a second script, because agents and people would keep typing the command that hangs the machine.
- D2 In the two big packages select by file: tests of changed test files, plus `<stem>_test.go` and `<stem>_*_test.go` of changed sources, the longest source stem winning. Rejected: whole changed packages, because the user ruled them out. Rejected: a call-graph selection, because it is much more code, and CI catches what names miss.
- D3 Cap with `-p 2`, `GOMAXPROCS=2`, `nice -n 10` and one machine-wide `flock` (no lock on Windows). Rejected: fewer `-workers` only, because other packages and other worktree sessions still run beside it.
- D4 Time tests in CI with a small stdlib script reading `go test -json`. Rejected: `gotestsum`, because it adds an external tool to CI. Rejected: local profiling, because it runs the whole packages.
- D5 The one speed-up of tests in this change is the copied git fixtures of the change cleanup tests (D13); the rest waits for the CI table. Rejected: speeding up other tests now, because only these have been measured. Rejected: sharing fake scripts now, because it helps only a Mac terminal without the Developer Tools exemption.
- D13 A test helper in `src/core` builds a fixture (project, bare origin, second clone and worktree under one root) once per test process, then copies the files and replaces the template's path in every file outside the object folders. `TestMain` removes the templates. On Windows the fixture is built as today. Rejected: git settings, because turning off fsync and auto maintenance did not make a push faster. Rejected: `git worktree repair` and `git remote set-url`, because they start git again for every copy. Rejected: a fixture committed to the repository, because it would go stale silently.
- D14 Tests that need the branch already merged ask for the merged fixture in one call; `mergePR` stays for tests that change something first. Rejected: having `mergePR` swap in a merged copy by itself, because it could drop what the test changed before.
- D15 Document the setting and the one-line check in `CONTRIBUTING.md`, and do not change it from code. Rejected: a script that detects and warns, because the one line is enough.
- D6 Do not split `src/core` and `src/core/cli`. Rejected: splitting, because it is a large move across 295 test files, packages then run side by side and raise the load, and D2 already avoids running them whole.
- D7 Do not add `t.Parallel`. Rejected: adding it, because 525 `t.Setenv` calls and swapped package globals must be rewritten first, and it raises the load on the machine.
- D8 No new fake clocks, and no git fixtures beyond D13, yet. Rejected: doing them by guess, because the long waits were kept on purpose (`leaner-slow-tests` D8) and already skip with `-short`; the CI table decides.
- D9 Amend constitution Rule 3: in `src/core` and `src/core/cli` a Validate line needs a `-run` filter, and the whole suite runs in CI only. Rejected: a guard in `TestMain` that refuses unfiltered local runs, because it would also stop other contributors.
- D10 Take each package's files from `go list -e` (Go, test, embedded and ignored files), checked before the Markdown rule. Rejected: walking folders and parsing every file, because it misses embedded files and build constraints, and would select tests that do not exist on this system.
- D11 Children of the check inherit the lock file, so a killed parent does not free it while tests still run. Rejected: releasing it with the parent alone, because `go test` runs in its own process group.
- D12 `testtimes` prints `build-output` events and non-JSON lines, flushes unfinished test output when a package fails or input ends, and reads lines of any length. Rejected: printing only `fail` events, because build errors, panics and timeouts have none per test.

## Risks

- A change breaks a test the file names do not select, such as a `src/core/cli` test of a `src/core` function → CI runs everything on the pull request, and S7 and S14 say the local pass is partial. A change to `TestMain` or a test helper runs only that file's own tests locally.
- The JSON step hides a failure → `pipefail` keeps the exit code of `go test`, and S11 covers build failures and panics.
- A timing test fails under the cap → the output shows the test, and it can be rerun alone.
- A copy still points at the template, so tests change each other → S15 and S16 check the copy's paths and that the template stays unchanged.
- The fixtures gain less than the estimate (one traced subtest) → task 1.1 times the group before and after and reports it before going on.

PRs: one for the change

Deploy: n/a (test tooling, CI and documents; nothing persists. Installed skills change with the next release.)

Rollback: n/a (nothing persists; revert the commit)

## Observed

CI run logs, pull request runs 52197395337, 52181791628 and 52193967903 (`gh run view <id> --log`), `go test ./...`:

| Job | `src/core` | `src/core/cli` | Test step |
| --- | --- | --- | --- |
| Ubuntu (cgo 0 and 1) | 117 to 168s | 134 to 162s | about 2.5 to 3.5 min |
| macOS | 381 to 439s | 216 to 241s | about 7 to 8 min |

The next slowest package is `scripts/telemetrybench` at 19 to 33s.

- CI logs hold no per-test times: `.github/workflows/ci.yml` runs `go test ./...` without `-v` or `-json`.
- `src/core` has 1081 `Test` functions in 214 files, `src/core/cli` 374 in 81. Neither calls `t.Parallel`; they call `t.Setenv` 195 and 330 times.
- `scripts/shorttest/main.go` runs both big packages in `NumCPU/2` processes while one `go test` runs the other packages beside them, so it always runs everything.
- Measured in an earlier session on this Mac (reported, not re-run here): executing a new shell script costs about 360 ms, against about 4 ms for one already run, a symlink or hardlink to one already run, or `sh file`. That macOS scanning new executables is the cause is inferred. Global git config has no gpgsign, fsmonitor, hooks or credential helper, so it is not the cause.
- 32 test files hold `#!/bin/sh` fakes (`grep -rl '#!/bin/sh' --include='*_test.go' .`), most in `src/core` and `src/core/cli`. Some are only looked up on `PATH` and never run (`src/core/cli/handoff_test.go`), so the file count does not give the cost. A search of the tests for hook names found no git hook a test writes itself.
- Reported by an earlier session: after Terminal and Orca were added under System Settings > Privacy & Security > Developer Tools, a new script in a restarted Terminal takes 3.7 ms.
- Measured in this Orca session on 2026-12-28, with the Mac booted 2026-12-27 23:32 and Orca's daemon host started 23:34: new empty scripts took 1.06, 0.20, 0.18 and later 0.15 s (`/usr/bin/time -p`), a rerun 0.00 s. So this Orca session still pays the cost. The daemon host is its own app, `Orca Agents.app`; that it needs its own entry is an inference.
- The one-line check: `f=$(mktemp) && printf '#!/bin/sh\n' >"$f" && chmod +x "$f" && /usr/bin/time -p "$f"; rm -f "$f"`.
- Measured by the user: `go test ./src/core -run 'TestOrchestrate|TestChain'` takes 4.7 s in Terminal (exemption on) and 13.6 s in an Orca shell without it, about 3x. For these tests the new-executable check is most of the time (one run each reported; the two shells are assumed to differ only in the exemption).
- `TestOrchestrate*` was on branch `orca-orchestrator`, whose work was later dropped (PR #284 closed); `TestChain*` is here. `newFakeOrca` in `src/core/orca_start_test.go` writes a new fake `orca` script on every call, and `src/core/handoff_chain_test.go` uses it.
- `newCleanupEnv` runs `newLandEnv`, which makes a repository, a bare origin and a second clone, then adds a worktree and two commits; `mergePR` adds pushes, pulls and a merge. Their paths are absolute in the git config files and the worktree links. `newCleanupEnv`, `newLandEnv` and `mergedOrcaEnv` are also called from `src/core/change_cleanup_faults_test.go` and `src/core/tracker_autoland_test.go`.
- On 2026-12-28 `origin/main` moved to v0.11.95 (#285), which changes `src/core/skills/sdd-apply/SKILL.md`, `src/core/skills/skills_test.go` and two test files; this branch does not have it yet.
- On 2026-12-28, at the user's request, one `go test -count=1 -json ./...` from this Orca session (no exemption) was stopped after 60 s. 26 packages had ended, three of them only because of the stop (`src/core`, `src/core/cli`, `src/qrtx-wiki-github`); no test had failed. `src/core` finished 17 tests in about 54 s of test time, `src/core/cli` 74 in about 43 s. Slowest: `TestChangeCleanupPlanRefuses` 23.2 s, `TestDocsAnimateConfigPublish` 11.1 s, `TestDocsAnimateConfigGen` 10.5 s, `scripts/shorttest` `TestRun` 9.1 s, `TestChangeCleanupStacked` 8.5 s. The machine was already busy (load 9.5 before, 25.6 at the peak, 10 CPUs), so these times are inflated. `src/core/change_cleanup_test.go` calls `newFakeOrca` for each test environment.
- A second run the same day, also at the user's request, stopped after 120 s: load 6.9 before and 11.5 at the peak, no other test process, no test failed. `src/core` finished 180 tests (117.2 s of test time), of which 22 `TestChangeCleanup*` tests took 108.7 s and the other 158 took 8.5 s. `src/core/cli` finished 244 tests in 94.9 s. `TestChangeCleanupPlanRefuses` took 22.3 s, about as in the busier first run.
- One subtest, `TestChangeCleanupPlanRefuses/uncommitted`, run alone with `GIT_TRACE2_EVENT` on 2026-12-28: 1.02 s, of which 0.70 s in 65 top-level git calls (135 git processes). Building the fixture (`newCleanupEnv` and `mergePR`) ended 0.75 s after the first git call; the code under test ran in the last quarter. The tests already use the real git (`testgit`). In a throwaway repo, turning off fsync and auto maintenance left a push at about 50 ms, and copying a built repo, origin and clone (184 files) took about 55 ms.
- In the same Orca shell that day a new script then ran in 0.00 s, so it now seems to be exempt; when that changed, and whether the capped runs paid the cost, is not known.
- Task 1.1, `-run '^TestChangeCleanup'` (22 tests, all passed), old and new test binaries in turn on 2026-12-28 while another build loaded the Mac (load 6 to 100): old 135.0 s then new 111.2 s; old 225.7 s then new 74.3 s. The new code was faster in both pairs, by between 1.2 and 3 times; the load was too uneven to say more. `TestChangeCleanupStacked`, which builds its own history after the fixture, gained nothing in the run compared.
- Later the same day, `-run '^(TestGitFixture|TestChangeCleanup|TestAutoLand)'` passed in 58.9 s of package time with the new fixtures (load 27 to 62).
- One more pair with the other build finished (load about 4 to 5): old 92 s wall, new 45 s wall, both passed. About half the time, less than the estimate under Assumptions.
- How much of a whole run the script cost accounts for is not measured.
- That the hang comes from this load, multiplied by concurrent worktree sessions, is not measured (see Assumptions).
- Of the last 30 commits, the 27 that touched Go sources in the two big packages all touched test files there too. 149 of their 216 source files have a test file with the same stem.
- Earlier changes in `sdd/changes/archive/` already added `-short` skips, `scripts/shorttest`, the real git for tests (`internal/testgit/testgit.go`), cached git lookups and shared fixtures. `faster-short-suite` measured 925 `src/core` tests adding to 161s.
- Whole-suite instructions: `CONTRIBUTING.md` (Local test loop) asks for `shorttest` before a commit; `src/core/skills/sdd-apply/SKILL.md` step 4 asks for `go test -short ./...`; `src/core/skills/sdd-archive/SKILL.md` step 3 asks to run the project's test suite; `sdd/constitution.md` Rule 3 allows a whole big package.
- `src/core/skills/skills_test.go` `TestSkillApplyAgentHabits` pins the phrase `once, in the background, after the last code edit`.

## Assumptions

- The pain to fix first is the developer's machine; CI time (about 8 minutes on macOS) may drop with D13, but no amount is promised.
- The machine hangs from the number of processes at once, not from one test. The new-script check may add to it; that is not measured.
- Copying fixtures takes a cleanup subtest from about 1.0 s to about 0.35 s. This is an estimate from one traced subtest and one copy trial.

## Non-goals

- Changing production code (the embedded skill texts are the only shipped change).
- Removing tests, or running fewer of them in CI.
- A CI time target, or new CI jobs, in this change.

## Deferred

- `speed-up-slow-tests`: share fake scripts (write each distinct script once per process and link to it, measured in a terminal without the exemption first); from the CI table, fix the slowest tests (more git fixtures, clocks, parallel-safe tests), and weigh running the big packages in parallel processes or jobs in CI, and have the Validate lint reject a whole big package.

## Tasks

- [x] 1.1 `src/core/gitfixture_test.go` (the helper and its tests, D13), `src/core/change_cleanup_test.go`, `src/core/change_cleanup_faults_test.go`, `src/core/tracker_autoland_test.go`, `src/core/diffcheck_test.go` (`initRepoT`) and `src/core/propose_score_test.go` (`TestMain` removes the templates): build cleanup fixtures through the helper. Ask the user before the first local run; time `-run '^TestChangeCleanup'` before and after, write both under Observed, and tell the user if the group is not clearly faster. covers S15,S16. verify: `go test ./src/core -run '^(TestGitFixture|TestChangeCleanup|TestAutoLand)' -count=1`
- [x] 1.2 `scripts/shorttest/changed.go` and `scripts/shorttest/changed_test.go`: find the changed files against the merge base (`-base`, default `origin/main`) and map them to packages and test names with `go/parser`. covers S1,S2,S3,S4,S7,S8,S13. verify: `go test ./scripts/shorttest -run '^TestChanged' -count=1`
- [x] 1.3 `scripts/shorttest/main.go`, `group_unix.go`, `group_windows.go`: changed mode by default, `-all` for the old run, `-n` to print the commands, load caps, the inherited lock and the closing line. covers S5,S6,S9,S14. verify: `go test ./scripts/shorttest -count=1`
- [x] 1.4 `scripts/testtimes/main.go` and `main_test.go`: print package lines, failure output and the 30 slowest tests from `go test -json`, with tests for a build failure, a panic and a timeout. covers S10,S11. verify: `go test ./scripts/testtimes -count=1`
- [x] 1.5 `.github/workflows/ci.yml`: the test step runs `go test -json ./... | go run ./scripts/testtimes`. covers S10. verify: the pull request's test jobs show the table (`gh run view <id> --log`)
- [x] 1.6 `src/core/skills/sdd-apply/SKILL.md`, `src/core/skills/sdd-archive/SKILL.md` and `src/core/skills/skills_test.go`: run the project's local check, not a suite it leaves to CI. covers S12. verify: `go test ./src/core/skills -run '^TestSkill(Apply|Archive)' -count=1`
- [x] 1.7 `sdd/constitution.md` Rule 3, `CONTRIBUTING.md` (the `Develop` commands, which list `go test ./...`, and the Local test loop, which also documents `-all`), `docs/testing.md`, `changelog.d/faster-test-suite.md`. `CONTRIBUTING.md` also gets the Developer Tools setting and the one-line check of D15. covers S17. verify: the changelog job's fragment check exits 0, and the documented line, copied from `CONTRIBUTING.md`, prints a `real` time

## Validate

- [x] V1.1 `go test ./scripts/shorttest -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S13,S14
- [x] V1.2 `go test ./scripts/testtimes -count=1` covers S10,S11
- [x] V1.3 `go test ./src/core/skills -run '^TestSkill(Apply|Archive)' -count=1` covers S12
- [x] V1.4 `go test ./src/core -run '^(TestGitFixture|TestChangeCleanup|TestAutoLand)' -count=1` covers S15,S16
- [x] V1.5 manual: run the one-line check from `CONTRIBUTING.md` in a terminal and read the text beside it covers S17

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → the PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.4 name small packages or a `-run` filter; D9 tightens the rule.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → Edit and Write, tests in separate calls.
- C5 Rule 5: Long test runs go in the background → any check over a minute runs in the background.
- C6 Rule 6: Leave no empty or useless folders → tests use `t.TempDir`; the lock is one file in the cache folder.
- C7 Rule 7: One go-ahead per change between plan and PR → asked once, naming push, PR and the PR account.

## Review

- R1 S4,S7 embedded Markdown would count as docs and go untested → D10, S13, S4 reworded.
- R2 S4,S7 `testdata` had no mapping → S13.
- R3 S3 `src/core/e2e` and `hookshim/main.go` have no buildable files → D10, S7; the embedded one is covered by S13.
- R4 D2,S7 Windows-only files would select tests that do not exist → D10, S7.
- R5 S2,S7 helper-only test files were dropped silently → S7 reworded, Risks.
- R6 S5,Q3,A2 `-short` skips were not reported → S14, Q3 reworded.
- R7 S11,K2,D4 `-json` can drop build errors and panics → D12, task 1.4.
- R8 A1,S6,D3 no lock on Windows → A1 and S6 name macOS and Linux.
- R9 A1,S6 a killed parent freed the lock while tests ran → D11.
- R10 PATH `scripts/telemetrybench/claude.go:47` → not a conflict because it is the bench's own PATH entry.
- R11 PATH `src/core/adapter.go:36` → not a conflict because it is an error message.
- R12 PATH `src/core/cli/cli.go:1020` → not a conflict because it is an install message.
- R13 PATH `src/core/cli/hookcmd_windows.go:31` → not a conflict because it is a comment; selection falls under R4.
- R14 PATH `src/core/cli/install.go:185` → not a conflict because it is an error message.
- R15 PATH `src/core/cli/plugin.go:73` → not a conflict because it is listing output.
- R16 PATH `src/core/cli/sync.go:690` → not a conflict because it is a comment about shell commands.
- R17 PATH `src/core/cli/telemetry.go:112` → not a conflict because selected tests still run under `go test`.
- R18 QRTX_SESSION `scripts/telemetrybench/claude.go:22` → not a conflict because the bench is not changed.
- R19 QRTX_SESSION `src/core/cli/sync.go:1162` → not a conflict because no session handling is added.
- R20 QRTX_SESSION `src/core/cli/telemetry.go:245` → not a conflict because `shorttest` neither reads nor writes that file.
- R21 PATH `src/core/cli/tracker.go:792`, `src/core/cli/update.go:412`, `src/core/docs_pr.go:195`, `src/core/handoff.go:498`, `src/core/login_flow.go:444`, `src/core/orca_cli.go:17`, `src/core/plugin_install.go:342`, `src/core/repoconfig.go:150` → not a conflict because they are messages, comments and an environment list in production code, which D13 does not change.

## Gaps

- G1 Tasks `CONTRIBUTING.md` also lists `go test ./...` under `Develop`, not only in the local loop → applied: task 1.7.
- G2 Decisions `qrtx` itself still accepts a whole big package in a Validate line → deferred: `speed-up-slow-tests`; D9 covers it as a rule.
- G3 Acceptance no CI time is promised → none: stated in Non-goals and asked at the go-ahead.
- G4 Decisions nothing stops a later test from writing a fresh fake again → deferred: `speed-up-slow-tests`.
- G5 Observed fakes that are not `#!/bin/sh` text, such as built plugin binaries, may pay the same first-run cost; not measured → deferred: `speed-up-slow-tests`.
