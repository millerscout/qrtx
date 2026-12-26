```change
name: fewer-git-lookups
status: complete
packages: []
issues: ["kaneo:wuve39qstq34xn28uau46ysv"]
```

## Why

qrtx asks git where the repository is each time it touches its state folder, so one session hook starts five git processes and the sync daemon starts about two every second. On macOS, where `/usr/bin/git` is a slow wrapper, that is half of the time a hook adds to every prompt. The answer almost never changes, so qrtx should ask once and remember it, without ever guessing where locks and the outbox live.

## User request

{: id="user-request"}
The user asked for a "bounce on calls" that returns "a cached one": repeated calls should be answered from a cache. Start with `trackerStateDir` in `src/core/tracker_state.go`, which ran `git rev-parse --git-common-dir` 1,751 times in one `src/core` test run. The plan must cover worktrees, bare repositories, `GIT_DIR` and the other git discovery variables, `safe.directory` ownership refusals, git missing from PATH, a repository created or removed while a daemon runs, and symlinked paths. It must check whether other repeated calls are worth caching, and measure what real `qrtx` commands gain, not only the tests.

Tracker: `kaneo:wuve39qstq34xn28uau46ysv`

## Acceptance

- `qrtx sync inbox --hook`, `sync heartbeat --hook`, `sync status` and `sync claim` each start at most 2 git processes in a repository (5, 4, 4 and 5 today), and `tracker list` starts 1 (3 today).
- A sync daemon with one live session starts at most 15 git processes in 20 seconds (42 today).
- In every repository layout named in the request, the state folder is the one git's own answer gives, on the first call and on later ones; only a changed git setting that leaves no trace in the repository's entries may go unseen, for at most 30 seconds in one process.
- The one intended difference: a project root reached through a symlink to a subfolder of a plain repository uses that repository's state folder, where today it uses a folder beside the link, which mostly does not exist, so every sync command warns and keeps no state.

## Requirements

- Q1 qrtx SHALL start one git process for the common folder and the top level together, and SHALL answer later questions about the same root in the same process from memory.
- Q2 qrtx SHALL conclude without git only that a folder is outside any repository; every location inside a repository SHALL come from git.
- Q3 qrtx SHALL remember only an answer in which git named the common folder (with or without a work tree), never a refusal or a failure.
- Q4 A long-running process SHALL notice at once a repository that was created, removed or replaced anywhere between the root and the top of the file system, and within 30 seconds a git setting that leaves no trace in those entries.
- Q5 With a git discovery variable set, qrtx SHALL ask git each time, as today.
- Q6 The state folder SHALL be the repository's own when the root is reached through a symlink.
- Q7 Lookups from several goroutines SHALL be safe.

## Scenarios

- S1 (Q1) WHEN a root's state folder and top level are asked for ten times in one process THEN git starts once, in a plain checkout, a subfolder of it, a linked worktree and a bare repository.
- S2 (Q1) WHEN `sync inbox --hook` runs in a repository THEN it starts at most 2 git processes and prints what it prints today.
- S3 (Q2) WHEN no folder from the root's real path up holds a `.git` or `HEAD` entry THEN git does not start and the state folder is `<root>/.sdd`; WHEN a folder on the way up cannot be read, the root cannot be resolved, or `HEAD` is a dangling symlink in a bare repository, THEN git is asked.
- S4 (Q3) WHEN git refuses the repository because another user owns it (`safe.directory`) or git is not on PATH THEN the state folder is `<root>/.sdd`, as today, and the first call after the cause is gone returns the repository's folder.
- S5 (Q4) WHEN `git init` runs in a root that was outside git, or `.git` is removed, or a removed `.git` is made again, or `git init` runs in a folder between the root and the repository in use (also with a stray `HEAD` file in the root), THEN the next call in the same process returns what git says now.
- S6 (Q4) WHEN the common folder of a linked worktree, or its own folder under `.git/worktrees`, is gone THEN the remembered answer is dropped and git is asked.
- S7 (Q4) WHEN a remembered answer is older than 30 seconds THEN git is asked again.
- S8 (Q5) WHEN `GIT_DIR`, `GIT_COMMON_DIR`, `GIT_WORK_TREE`, `GIT_CEILING_DIRECTORIES` or `GIT_DISCOVERY_ACROSS_FILESYSTEM` is set, also to an empty value, THEN each call asks git and nothing is remembered.
- S9 (Q6) WHEN the root is a symlink, whose own parents are outside git, to a subfolder of a plain repository THEN the state folder is `<repository>/.git/sdd`; WHEN it leads to the top of a repository, or to a subfolder of a linked worktree or a submodule, THEN the path is the one returned today.
- S10 (Q7) WHEN 20 goroutines ask for two roots under the race detector THEN no race is reported and every answer is right.
- S11 (Q1, Q4) WHEN a daemon with one live session runs for 20 seconds THEN it starts at most 15 git processes, and it still exits by itself when its state folder is removed.

## Decisions

- D1 Remember git's own answer per root and process. Rejected: the prototype patch, which reads `.git` in Go and never asks git, because it returns `.git/sdd` where git refuses the repository or is missing, so two qrtx versions would keep locks in different folders.
- D2 The walk starts at the root's real path (`filepath.EvalSymlinks`, resolved on each call), uses `os.Lstat`, and proves only "outside git". It does so when every folder up to the top has neither `.git` nor `HEAD` and each check said "does not exist"; any other result, also a root that cannot be resolved, asks git. Rejected: always asking git, because most test folders and some real projects are outside git and nothing can be remembered for them safely.
- D3 A remembered answer is used only while all of these hold: every `.git` and `HEAD` entry from the real root to the top, present or absent, is as it was (same file and kind and, for a file, same time); the common folder still exists; for a `.git` file, the folder its `gitdir:` line names still exists; and the answer is under 30 seconds old. Rejected: checking only the nearest entry, because a stray `HEAD` file can sit below the repository git uses. Rejected: remembering for the whole process, because a daemon lives for hours and a changed git config leaves no trace in the entry. Rejected: clearing at each daemon tick only, because `sync watch` polls too.
- D4 A failure is never remembered. Rejected: remembering it for a short time, because a refusal that was just fixed would keep the outbox in `<root>/.sdd`.
- D5 One command, `git rev-parse --git-common-dir --show-toplevel`, answers both. Exit 0 with two lines gives both. A failure with one line (a bare repository, or a root inside `.git`) gives the common folder and "no work tree", and both are remembered as one answer. A failure with no output is a refusal or "outside git" and is not remembered. Anything else (a path with a line break) runs the two old commands and is not remembered. Rejected: two remembered commands, because every hook needs both.
- D6 A relative answer is joined to the root as given, as today, unless that names another folder than joining it to the root's real path; then the real path is used. Rejected: always the real path, because it would change printed paths on macOS, where temporary folders sit behind a symlink.
- D7 The memory is in the process only. Rejected: a file shared between commands, because it would need its own location, which is the thing being looked up.
- D8 Nothing else is cached. `git rev-parse --abbrev-ref HEAD` (branch) and `git worktree list` change while qrtx runs and are asked once per command or tick; `git remote get-url` is asked once per command; plugin `capabilities` is already remembered per command. Rejected: caching them, because the measured repeats are only the two lookups above.
- D9 The test keeps the old code as its reference: each layout is compared with what the old commands return, on the first and on the second call. The symlink to a subfolder of a plain repository has a fixed expected path instead, because there the old answer is the bug. Rejected: fixed expected paths only, because the promise is "the same as git".

## Risks

- A wrong answer splits locks between two folders → D1 to D4; every path inside a repository comes from git, and S1 to S9 compare with the old code.
- An older qrtx or daemon runs beside the new one → both compute the same folder, except for the symlinked subfolder of S9. There the old one has no working state, or, when the joined path happens to be another repository's `.git`, uses that repository's folder; entries queued there stay in it, and the changelog entry says to run `qrtx tracker outbox` before updating in that layout.
- A changed git setting goes unseen → at most 30 seconds (S7).
- Ownership changes while a daemon runs → same bound; the daemon already holds the folder it resolved at its start.

PRs: one for the change

Deploy: any order; the folder and the files in it keep their place and format, except in the symlinked-subfolder layout of S9, so old and new processes share them, and a running daemon keeps the old behaviour until it restarts

Rollback: install the previous version; no data is rewritten. In the symlinked-subfolder layout send the queued entries first (`qrtx tracker outbox` lists them), because the previous version does not look in that repository's folder; everywhere else the folder is the same

## Observed

- `src/core/tracker_state.go` `trackerStateDir` runs `git rev-parse --git-common-dir` on each of its 30 uses in `src/core`; `src/core/sync.go` `gitToplevel` runs `git rev-parse --show-toplevel` and is used by `ResolveSession`, `syncScope`, `src/core/handoff.go`, `src/core/tracker_migrate.go` and `src/core/sync_watch.go`. Both treat any failure as "outside git".
- `src/core/sync_daemon.go` `RunDaemon` keeps the folder it resolved at start; the per-root work of each tick (default 5s) looks it up again. `src/core/cli/sync.go` `sync watch` looks it up every 500 ms.
- `src/core/sync_claims.go` `scopeFromFiles` already walks up to `.git` for display only.
- Measured on 2026-12-26 at `3c9baa2`, macOS, `/usr/bin/git` wrapper, median of 12 runs, with a throwaway prototype of D1, D2 and D5 (no age limit):

| Command | git processes | Time |
| --- | --- | --- |
| `sync inbox --hook --brief` | 5 to 2 | 82 to 40 ms |
| `sync heartbeat --hook` | 4 to 2 | 54 to 39 ms |
| `sync status` | 4 to 2 | 69 to 40 ms |
| `sync claim` | 5 to 2 | 83 to 41 ms |
| `tracker list` | 3 to 1 | 54 to 26 ms |
| `tracker next` | 6 to 2 | 93 to 41 ms |
| `docs status` | 2 to 1 | 41 to 26 ms |
| daemon, one live session, 20s | 42 to 9 | not timed |

- A linked worktree gives the same numbers within 4 ms. `change list`, `change status`, `propose-context` and `constitution show` start no git process and gain nothing. Where git is not the macOS wrapper each process costs about 6 ms instead of 15 to 20, so the gain is about a third.
- The short suite with the prototype: 4,700 git calls instead of 10,587, all 1,249 tests of the two packages passing, 64s instead of 70s.
- `QRTX_REPO` set to a symlink to a subfolder: `sync heartbeat` prints `warning: mkdir <parent of the link>/.git/sdd: no such file or directory`, exit 0, no state. git answers `../.git`, relative to the real folder, and `filepath.Join` applies it to the link.
- git 2.50.1 in a bare repository prints the common folder, then `fatal: this operation must be run in a work tree`, exit 128. `GIT_TEST_ASSUME_DIFFERENT_OWNER=1` makes git refuse a repository as if another user owned it, with no output on stdout.
- A stub plugin counted `capabilities` once in each of `tracker list`, `tracker next`, `tracker start`, `change new` and `finish-propose`.

## Assumptions

- No command changes its own git discovery variables while it runs.
- 30 seconds is short enough for a changed git setting: the daemon polls trackers every 2 minutes.

## Non-goals

- A cache of branch, worktree list or remote (D8).
- Faster `git` itself, or a change to the order in which git finds a repository.
- Moving state that an older version left in another folder.

## Deferred

(None.)

## Tasks

- [x] 1.1 `src/core/git_places.go`, the lookup with its memory (D1 to D5, D7) behind a mutex, with the git call and the clock as package variables for tests; and `src/core/git_places_test.go`, a table of layouts (plain, subfolder, linked worktree and its subfolder, bare, bare with a dangling `HEAD` symlink, inside `.git`, submodule, `--separate-git-dir`, a path with a line break, outside git, missing root, each discovery variable set and empty, refused owner, no git on PATH) against the old commands kept as the reference, then the life-cycle cases of S4 to S7 and the goroutine case. covers S1,S3,S4,S5,S6,S7,S8,S10. verify: `go test -race ./src/core -run '^TestGitPlaces' -count=1 -v` prints `--- PASS` for `TestGitPlacesLayouts`, `TestGitPlacesLifeCycle` and `TestGitPlacesConcurrent`
- [x] 1.2 `src/core/tracker_state.go` `trackerStateDir` and `src/core/sync.go` `gitToplevel` use it, with the join of D6; `TestGitPlacesSymlinks` holds the links of S9. covers S9. verify: `go test ./src/core -run '^(TestGitPlaces|TestScope|TestSync|TestDaemon|TestTracker|TestWatch|TestPoll|TestMigrate|TestCompactPoint|TestEnsureStateDir)' -short -count=1`
- [x] 1.3 `.github/workflows/ci.yml`: the race job's filter for `src/core` also names `GitPlaces`. covers S10. verify: `grep -n 'Test(Sync|.*GitPlaces' .github/workflows/ci.yml` finds the line
- [x] 1.4 `src/core/cli/git_calls_test.go`: a stub `git` first on PATH counts the processes of the five commands in Acceptance and the inbox output is compared with a fixed text; a daemon with a 100 ms tick runs for at least five ticks (counted by its `worktree list` calls) and asks the combined lookup at most twice for its root; the file skips on Windows. covers S2,S11. verify: `go test ./src/core/cli -run '^TestGitCalls' -count=1 -v` prints `--- PASS` for each
- [x] 1.5 `docs/sync.md` (where the state lives) says when a running daemon notices a changed repository; `changelog.d/fewer-git-lookups.md` names the faster hooks and the symlinked subfolder. verify: `grep -n '30 seconds' docs/sync.md changelog.d/fewer-git-lookups.md` finds the first file, the second file exists, and `scripts/changelog-collect.sh --check` exits 0

## Validate

- [x] V1.1 `go test -race ./src/core -run '^TestGitPlaces' -count=1` covers S1,S3,S4,S5,S6,S7,S8,S9,S10
- [x] V1.2 `go test ./src/core/cli -run '^(TestGitCalls|TestDaemonDrains|TestDaemonTwoRoots|TestWatch|TestSyncScope.*)' -count=1` covers S2,S11
- [x] V1.3 `go test ./src/core -run '^(TestScope|TestSync|TestDaemon|TestWatch|TestPoll|TestMigrate|TestCompactPoint|TestEnsureStateDir)' -count=1` covers S11
- [x] V1.4 manual: time the seven commands of the table before and after on macOS, count the git processes of a daemon with the default tick over 20 seconds (at most 15), and put the numbers in the pull request covers S2,S11

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 name one package and a `-run` filter each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → Edit and Write, tests in separate calls.
- C5 Rule 5: Long test runs go in the background → the daemon case and the final `shorttest` run.
- C6 Rule 6: Leave no empty or useless folders → tests use `t.TempDir`; the worktree is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → asked once, naming build, push and PR.

## Review

- R1 D2,D3,S3,S9 a walk along the link's own parents would "prove" outside git for a link into a repository → the walk starts at the real path; S9 covers links to a plain repository, a worktree and a submodule.
- R2 D3,Q4,S5 the nearest entry is not always the one git used (a stray `HEAD` file) → D3 compares every entry up to the top; S5 has the case.
- R3 D3,Q4,S6 a worktree whose folder under `.git/worktrees` is gone kept its old answer → D3 and S6 check the `gitdir:` folder, and the Acceptance bullet names the 30 second bound.
- R4 D2,S3 a check that follows links misses a dangling `HEAD` → D2 names `os.Lstat`; S3 has the case.
- R5 S1,Q3,D4,D5 a bare repository would ask again for each top level → "no work tree" is part of the remembered answer.
- R6 D5 the line count alone misreads two cases and triples the cost of a refusal → D5 uses the exit code and the count.
- R7 S9 Deploy, Rollback and Risks disagreed about whether the folder moves → all three name the symlinked-subfolder layout.
- R8 S8,Q5 a variable set to an empty value changes git's answer → S8 and task 1.1.
- R9 D9,S9 checks that could not fail, and a scenario tested before its code → tasks 1.1 and 1.2 regrouped, their checks name the tests, D9 explains the fixed path.
- R10 Q1 the filters missed the watch, poll and migrate tests → task 1.2 and V1.3.
- R11 S2,S10 no lasting check of the inbox output, and CI never ran the goroutine test under the race detector → tasks 1.3 and 1.4.
- R12 the other files that use `QRTX_SESSION`, `sdd/changes` and `CLAUDE_ENV_FILE` → not a conflict because none of them computes the state folder or the top level, and the change alters neither.

## Gaps

- G1 Observed the timings come from a prototype without the checks of D3 → none: they add file checks that take microseconds, and V1.4 measures the final code.
- G2 Scope `scopeFromFiles` repeats part of the walk → none: it places claims for display and must not start git; merging the two would mix a guess with git's answer.
- G3 Scope the `sync watch` loop asks every 500 ms → applied: no extra work, D3 already covers it; it now asks git at most every 30 seconds.
- G4 Order the other planned change edits `src/core` tests too → none: this one starts after that one is merged and does not touch the same test files.
