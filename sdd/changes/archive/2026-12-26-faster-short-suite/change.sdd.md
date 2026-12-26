```change
name: faster-short-suite
status: complete
packages: []
issues: ["kaneo:pg6bpoqs3el5jxejtbh8o02m"]
```

## Why

`go test -short ./...` is the check every change runs before it is archived, and it takes about two and a half minutes, because `src/core` (about 150s) and `src/core/cli` (about 138s) each run their tests one at a time and start thousands of git processes. On macOS `/usr/bin/git` is a wrapper that costs three times what the real binary does. Two test-only changes remove most of the wait: the tests reach the real git, and a runner splits the two slow packages into parallel processes.

## User request

{: id="user-request"}
"now profile the 150s src/core short suite", then, after the profile, "Plan and build it": use the real git binary in tests and split the suite into parallel processes, for both `src/core` and `src/core/cli`, with no production code change.

Tracker: `kaneo:pg6bpoqs3el5jxejtbh8o02m`

## Acceptance

- `go run ./scripts/shorttest` runs every test that `go test -short ./...` runs and finishes in under 90s on the machine where that command takes about 150s.
- It exits 0 when everything passes, and exits 1 naming the package and showing the failing test's output when something fails.
- On macOS, plain `go test` of `src/core` and `src/core/cli` also uses the real git, with no flag.
- `go test ./...` stays the CI command and behaves as before on Linux.

## Requirements

- Q1 The runner SHALL run each test, example and fuzz seed of the split packages exactly once, under the flags, folder and PATH that `go test -short` gives them, and every other package through `go test -short`.
- Q2 The runner SHALL report a failure of any kind (test, crash, early exit, build, vet) with its output and a non-zero exit.
- Q3 The runner SHALL remove its temporary folder when it ends, also on interrupt.
- Q4 On macOS the test processes of `src/core` and `src/core/cli` SHALL call the real git when the git on PATH is the `/usr/bin/git` wrapper, except in a test that sets its own PATH, and SHALL expose no other tool of that toolchain.
- Q5 Where the wrapper is not in use (another OS, another git first on PATH, `xcrun` missing) the tests SHALL run with PATH unchanged.

## Scenarios

- S1 (Q1) WHEN the names listed by a test binary are split into batches THEN every test, example and fuzz target is in exactly one batch and no benchmark is.
- S2 (Q1) WHEN `go run ./scripts/shorttest` runs on a passing tree THEN it prints one `ok` line for each split package with the number of tests it ran, prints the other packages' `go test` lines, and exits 0.
- S3 (Q2) WHEN a split package holds a failing test THEN the output holds `FAIL` with the package path and that test's own message, and the exit code is 1.
- S4 (Q2) WHEN a split package does not compile THEN the output holds the compiler message and the exit code is 1.
- S5 (Q3) WHEN the runner ends THEN its `go-build-shorttest-*` folder is gone from the temp directory.
- S6 (Q4) WHEN PATH finds `/usr/bin/git` on macOS THEN after `testgit.Use` git resolves inside a folder that holds only `git`, `git --exec-path` works, and `git init` succeeds.
- S7 (Q5) WHEN another git is first on PATH THEN `testgit.Use` leaves PATH unchanged.

## Decisions

- D1 Split into processes, not `t.Parallel()`. Rejected: `t.Parallel()`, because 41 files of `src/core` alone set environment variables or change directory (169 sites) and many tests swap package globals.
- D2 Workers take small batches from a queue. Rejected: fixed shards balanced by recorded times, because a timing file goes stale and must be kept in git.
- D3 Test binaries are built in a temp folder named `go-build-shorttest-*`. Rejected: a cache folder that survives the run, because three `cli` tests assert that the test binary counts as a temporary build, and `isTempBuild` accepts only the temp directory or a path with `/go-build`.
- D4 The real git is exposed through a private prefix with `bin/git`, `libexec` and `share` as symlinks. Rejected: putting the toolchain's `bin` on PATH, because it also holds `clang` and `python3` and 20 `cli` tests failed with it. Rejected: a shell wrapper, because it gives back about half the gain. Rejected: a lone symlink, because git then looks for its helpers in Xcode's folder.
- D5 The helper is `internal/testgit` at the repository root, called from the two `TestMain` functions and by the runner, so a plain `go test` gains too; children inherit PATH, so it does its work once per run. Rejected: `src/core/internal/testgit`, because Go does not let `scripts/shorttest` import it. Rejected: setting PATH in the runner only, because a targeted `go test` would stay slow.
- D6 The runner has no vet step of its own. Rejected: `go vet` on the split packages, because `go test -c` already runs the vet checks of `go test` (a `TestRun` case pins this) and `go vet` is stricter.
- D9 Split binaries run with `-test.short`, `-test.timeout=10m` and `-test.paniconexit0`, in their package folder, with `$GOROOT/bin` first on PATH. Rejected: the binary's own defaults, because a hung test would never end and an `os.Exit(0)` in a test would hide the rest of its batch.
- D10 Both split packages share one queue, and the other packages' `go test` runs alongside it. Rejected: one package after the other, because the two alone would take most of the 90s.
- D11 `testgit.Use` removes its folders older than a day before it makes a new one. Rejected: one fixed folder per user, because two runs would rewrite it under each other.
- D7 The runner's split packages are never cached by `go test`. Rejected: keeping the cache with one `go test -run` per batch, because each would link the test binary again.
- D8 Default workers: half the CPUs, at least 2; `-workers` overrides. Rejected: all CPUs, because daemon tests time out under load.

## Risks

- A test that depends on an earlier test in the same process fails or passes differently when split → both packages were run split in this session with no failure; CI still runs them whole.
- Load makes timing tests flaky → D8, and the runner prints the exact rerun command for a failed package.
- A future `git` layout breaks the prefix → `testgit.Use` checks that `git --exec-path` names an existing folder inside the prefix and leaves PATH alone when it does not.

PRs: one for the change

Deploy: n/a (test code and a developer script only; nothing persists)

Rollback: n/a (nothing persists; revert the commit)

## Observed

- `go test -short ./src/core -count=1 -json` on main: 162s, 925 top-level tests whose times add up to 161s; no file in `src/core` or `src/core/cli` calls `t.Parallel()`. 3,898 git calls, 1,751 of them `git rev-parse --git-common-dir` from `src/core/tracker_state.go:25`.
- Four processes over the same prebuilt binary: 53s, all passing; with the real git, 38s.
- `/usr/bin/git` 17 to 27 ms per `rev-parse`, the real binary (`xcrun -f git`) about 6 ms, the private prefix about 7 ms, a shell wrapper 16 to 24 ms.
- `src/core/cli`, 318 tests in 5 processes: 47s with the wrapper, 35s with the private prefix, all passing. The whole package took 138s with `go test -short ./...`.
- From a binary outside a `go-build` folder, `TestUpdateGlobalInstall`, `TestUpdateInstallCheck` and `TestHooksGlobalRefusals` fail; `src/core/cli/cli.go` `isTempBuild` accepts a path that contains `/go-build`.
- `TestMain` exists in `src/core/propose_score_test.go` (which first calls `runTestHelper` for re-executed children) and `src/core/cli/main_test.go`.
- `.github/workflows/ci.yml:83` runs `go test ./...`; `CONTRIBUTING.md` (Local test loop) names `go test -short ./...` as the check before a commit.

## Assumptions

- The wrapper cost is specific to macOS; no CI gain is promised.
- The 90s bound leaves room for compile time and a busy machine over the 40s to 50s measured for each split package.

## Non-goals

- Changing production code, including the repeated `--git-common-dir` lookup.
- Changing the CI command.
- Removing or rewriting tests.

## Deferred

- Audit the tests of `src/core` and `src/core/cli`: which guard qrtx behaviour, and which spend time re-testing another tool (git, image encoders).
- Debounce and cache repeated calls, starting with the `git rev-parse --git-common-dir` lookup in `trackerStateDir`.

## Tasks

- [x] 1.1 `internal/testgit/testgit.go` and `internal/testgit/testgit_test.go`: `Use() (cleanup func())` builds the private prefix and puts its `bin` first on PATH when `git` resolves to `/usr/bin/git` on macOS. covers S6,S7. verify: `go test ./internal/testgit -count=1`
- [x] 1.2 `src/core/propose_score_test.go` and `src/core/cli/main_test.go`: call `testgit.Use` in `TestMain` (after `runTestHelper` in `src/core`) and clean up before exit. verify: `go test -short ./src/core -run '^TestSyncBase$' -count=1`
- [x] 1.3 `scripts/shorttest/main.go`, `scripts/shorttest/group_unix.go`, `scripts/shorttest/group_windows.go` and `scripts/shorttest/main_test.go`: the runner; an interrupt, SIGTERM or SIGHUP stops the whole process group of each child. covers S1,S2,S3,S4,S5. verify: `go test ./scripts/shorttest -count=1`
- [x] 1.4 `CONTRIBUTING.md` (Local test loop) names `go run ./scripts/shorttest` as the check before a commit; `changelog.d/faster-short-suite.md`. verify: `scripts/changelog-collect.sh --check` exits 0

## Validate

- [x] V1.1 `go test ./internal/testgit -count=1` covers S6,S7
- [x] V1.2 `go test ./scripts/shorttest -count=1` covers S1,S2,S3,S4,S5
- [x] V1.3 manual: `time go run ./scripts/shorttest` exits 0 in under 90s and its test counts equal the `-test.list` counts (run once, in the background) covers S2

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name one small package each; the whole run is a manual line.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → Edit and Write, tests in separate calls.
- C5 Rule 5: Long test runs go in the background → V1.3.
- C6 Rule 6: Leave no empty or useless folders → Q3 and S5 for the runner; the worktree is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → "Plan and build it" covers the scope; push and PR are asked once, naming both.

## Review

- R1 Q1,A1,S2 no claim passed `-test.short` to the split binaries → Q1 and D9.
- R2 A1,Q2,S3 a binary run directly has no timeout and lets `os.Exit(0)` pass → D9, and a `TestRun` case.
- R3 A1,Q1 `go test` runs in the package folder with `$GOROOT/bin` first on PATH → D9.
- R4 D6,A2 `go vet` is stricter than the vet of `go test` → D6 changed; the build runs the right set.
- R5 D3 `isTempBuild` accepts the whole temp directory → D3 reworded.
- R6 D4,S6 `git --exec-path` succeeds even without helpers → the check also requires the folder to exist inside the prefix.
- R7 C6,Q3,D5 a killed `go test` leaves the git folder behind → D11.
- R8 Q4 some tests set PATH to `/usr/bin:/bin` → Q4 names the exception.
- R9 A1,D8 no claim said how the packages overlap → D10.
- R10 other code using `.claude/skills`, `sdd/changes` and `CLAUDE_CONFIG_DIR` → not a conflict because the plan changes no production code and only keeps the existing `TestMain` settings.

## Gaps

- G1 Acceptance the runner's own test compiles small modules and adds a few seconds to the suite → none: it runs beside the split packages.
- G2 Scope git lookups and tests of little value remain → deferred: Deferred, both asked for by the user as the next work.
