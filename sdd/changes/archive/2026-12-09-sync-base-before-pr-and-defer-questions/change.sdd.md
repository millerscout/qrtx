```change
name: sync-base-before-pr-and-defer-questions
status: complete
packages: []
```

## Why

Two gaps in the sdd flow. First, nothing brings a branch up to date with the default branch before its PR opens, so the PR arrives with conflicts or a stale base and someone fixes them by hand afterwards. Second, when a skill needs an answer the agent stops and waits, even when the answer would change nothing it is about to do; the person has no way to say "ask me later" and keep the work moving.

The user decided (this session) that qrtx itself runs the rebase or merge, that the choice is a `.sdd.yaml` key, that conflicts are then fixed, and that a new constitution rule records the step.

## User request

Add a config to rebase or merge master onto the current branch before the PR, and fix the conflicts. Add a new constitution rule for it. Also, when a prompt needs an answer, offer the option to defer it to the tasklist.

## Acceptance

- With `pr_sync: rebase` or `pr_sync: merge` in `.sdd.yaml`, `qrtx change sync-base` brings the current branch up to date with the default branch, prints which mode it used and the result, and exits 0.
- When the sync conflicts, qrtx stops with git in the conflict state, prints each conflicted file and exits non-zero; after the conflicts are fixed and git continues, running `qrtx change sync-base` again says the branch is up to date and exits 0.
- With the key unset or `off`, `qrtx change sync-base` changes nothing and says so.
- `qrtx change defer --change <slug> "<question>"` adds an open `ask later:` task to the plan; `qrtx change status` lists it, and `finish-apply` and `archive` do not pass while it is open.
- The sdd skills tell the agent to offer that deferral whenever a question needs an answer, and `sdd-archive` runs `qrtx change sync-base` after the archive commit and before the PR.
- `sdd/constitution.md` has a Rule 9 that requires the sync before a PR.

## Requirements

- Q1 The `pr_sync` key SHALL accept `off`, `rebase` or `merge`, default `off`, and reject any other value.
- Q2 `qrtx change sync-base` SHALL bring the current branch up to date with the default branch using the configured mode.
- Q3 `qrtx change sync-base` SHALL leave a conflicted sync resumable and report the conflicted files.
- Q4 `qrtx change sync-base` SHALL refuse or skip, changing nothing, where the sync would lose work or has no meaning.
- Q5 `qrtx change defer` SHALL record a question as an open task that blocks completion until answered.
- Q6 The constitution and the skills SHALL require the sync before a PR and offer the deferral.

## Scenarios

- S1 (Q1) WHEN `.sdd.yaml` has `pr_sync: squash` THEN `qrtx change sync-base` exits non-zero with `pr_sync must be off, rebase or merge`.
- S2 (Q1) WHEN `pr_sync` is unset or `off` THEN `qrtx change sync-base` prints `pr_sync: off, nothing to do`, exits 0 and leaves the branch unchanged.
- S3 (Q2) WHEN `pr_sync: rebase` and the branch is behind the default branch with no overlap THEN the branch ends on top of the default branch, the change commits are kept, and the output says `rebased onto <ref>`.
- S4 (Q2) WHEN `pr_sync: merge` and the branch is behind THEN a merge commit is made and the output says `merged <ref>`.
- S5 (Q2) WHEN the branch already contains the default branch THEN nothing is rewritten, no commit is added and the output says `up to date with <ref>`.
- S6 (Q3) WHEN the sync conflicts THEN git is left mid-rebase or mid-merge, the output lists each conflicted file and the abort command, and the exit code is non-zero.
- S7 (Q3) WHEN the conflicts were fixed and git continued THEN `qrtx change sync-base` prints `up to date with <ref>` and exits 0.
- S8 (Q4) WHEN the working tree has uncommitted changes THEN `qrtx change sync-base` exits non-zero with `commit or stash first` and touches nothing.
- S9 (Q4) WHEN `pr_sync: rebase` and `origin/<current branch>` exists THEN it refuses with `branch already pushed; use pr_sync: merge` and touches nothing.
- S10 (Q4) WHEN the current branch is the default branch, or no default branch or git repository exists THEN it prints one `sync-base: skipped (<reason>)` line and exits 0.
- S14 (Q4) WHEN the fetch of origin fails (offline or no remote) THEN it prints `sync-base: skipped (fetch failed: <reason>; the base may be stale)`, changes nothing and exits 0.
- S11 (Q5) WHEN `qrtx change defer --change <slug> "<question>"` runs THEN the plan gains an unchecked `ask later:` task, `qrtx change status` lists it, and `finish-apply` exits non-zero while it is unchecked.
- S12 (Q5) WHEN the deferred task is ticked THEN `status` no longer lists it and `finish-apply` passes that check.
- S13 (Q6) WHEN `qrtx constitution show` runs THEN it lists Rule 9, and the installed `sdd-archive` skill names `qrtx change sync-base` and the `sdd-*` skills name `qrtx change defer`.

## Decisions

- D1 qrtx runs the rebase or merge in a new `qrtx change sync-base` command, not only in skill text. Rejected: config that only names the mode, because the user chose that qrtx runs it and a command can be tested.
- D2 The command resolves the base with the existing `defaultBranchRef`, not a hard-coded `master`. Rejected: `master`, because repositories name it `main` or `origin/HEAD`.
- D3 `pr_sync` defaults to `off`. Rejected: default `rebase`, because it would rewrite the history of every existing repository on upgrade, and an older qrtx ignores the key.
- D4 A conflict is left in git's own state, not aborted. Rejected: abort and report, because the user asked that conflicts be fixed, which needs the markers in place; the output prints the abort command.
- D5 `rebase` is refused once `origin/<current branch>` exists (pushed), since it needs a force push and Rule 2 makes the first push carry plan, code and archive. Rejected: force-push with lease, because it publishes a rewrite without asking.
- D6 Deferral is a task prefixed `ask later:`, not a new file or a `needs user:` task. Rejected: reuse `needs user:`, because `finish-propose` rejects it by design.
- D7 In propose a question may be deferred only when its answer changes no scenario, decision or task, and the default assumed goes into Assumptions. Rejected: defer any question, because the propose Clarify step forbids planning around a guess.

## Risks

- A rebase rewrites commits the user may have shared → D5 refuses it after the first push, and the output prints `git rebase --abort` while conflicted and `git reset --hard ORIG_HEAD` after.
- Skills tell an agent to resolve conflicts and it picks the wrong side → the sync stops with the files listed; the change is already archived at that point, so `finish-apply` cannot be re-run, and sdd-archive tells the agent to re-run the project test suite after fixing conflicts.
- A deferred question is forgotten → it is an unchecked task, so `finish-apply` and `archive` do not pass until it is answered.

Deploy: n/a (nothing persists; the new key is off by default and an older qrtx ignores it)

Rollback: n/a (no persisted data; a sync that went wrong is undone with `git rebase --abort` or `git reset --hard ORIG_HEAD`, which the command prints)

## Observed

- `src/core/diffcheck.go` `defaultBranchRef` resolves `origin/HEAD`, else `main`, `master`, `origin/main`, `origin/master`; `gitOut` is read-only, so the sync needs its own writing git call.
- `src/core/repoconfig.go` `RepoConfig` holds `DiffCheck string \`yaml:"diff_check"\``; `checkDiff` rejects other values with `diff_check must be warn, fail or off`. `pr_sync` copies this.
- `grep -rnE 'rebase|gh pr' src --include='*.go'` finds only `gh pr list` in `src/core/docs_pr.go`: qrtx has no rebase or merge code and does not open PRs itself outside docs.
- `src/core/cli/cli.go` `changeUsage` lists the `change` subcommands; `finish-apply` is at `case "finish-apply"`.
- `findPhaseFault` in `src/core/propose_phases.go` rejects only a `needs user:` task; an `ask later:` task passes propose.
- The skills are embedded from `src/core/skills/sdd-propose/SKILL.md`, `sdd-apply` and `sdd-archive`; `qrtx skills install` writes them.
- `docs/config.md` has the `.sdd.yaml` key table that gains the `pr_sync` row.
- `sdd/constitution.md` has Rules 1 to 6 when planned; the new one landed as Rule 9 after main added Rules 7 and 8. Rule 2 says archive lands before the PR opens.

## Assumptions

- The sync runs after the archive commit, so the working tree is clean when it runs.
- "master" in the request means the default branch.
- A branch is "already pushed" when `origin/<current branch>` exists, not when it has an upstream: a worktree branch created from origin/main tracks it without having been pushed.
- The base is the remote-tracking ref after a fetch; a failed fetch skips the sync (S14) rather than blocking offline work.

## Non-goals

- Opening the PR, pushing, or force-pushing.
- Resolving conflicts automatically; the agent or the person fixes them.
- Changing `docs.wiki.mode: pr`.
- Deferred questions in `phases/<nn>.md` files: `defer` and `status` read only the `## Tasks` section of `change.sdd.md` (no change in this repository uses phase files), and `docs/config.md` says so.

## Deferred

(none)

## Tasks

### Phase 1 Sync the base accepted

- [x] 1.1 In `src/core/repoconfig.go` add the PRSync field with the yaml key `pr_sync`; in the new `src/core/prsync.go` add SyncBase that checks the value, the clean tree, whether origin/<current branch> exists and the default branch with `defaultBranchRef`, fetches origin so the base is current and prefers the remote-tracking ref, then runs `git rebase` or `git merge`; verify: go test -run TestSyncBase ./src/core; covers S1,S2,S3,S4,S5,S8,S9,S10,S14
- [x] 1.2 In `src/core/prsync.go` on a conflict list the files git reports as unmerged, print the abort command and return an error; verify: go test -run TestSyncBaseConflict ./src/core; covers S6,S7
- [x] 1.3 In `src/core/cli/cli.go` add `sync-base` to `changeUsage` and the `change` switch, calling SyncBase; verify: go test -run TestChangeSyncBaseCLI ./src/core/cli; covers S1,S2

### Phase 2 Defer a question accepted

- [x] 2.1 In the new `src/core/defer.go` add DeferQuestion, which appends an unchecked `ask later:` task to the plan and numbers it; verify: go test -run TestDeferQuestion ./src/core; covers S11
- [x] 2.2 In `src/core/cli/cli.go` add `defer` to `changeUsage` and the `change` switch; make `change status` list open `ask later:` tasks through a Deferred field on the summary in `src/core/change.go`, test both in `src/core/cli/syncbase_test.go`, and in `src/core/finish.go` make FinishApply return an error while one is unchecked; verify: go test -run TestChangeDeferCLI ./src/core/cli; covers S11,S12

### Phase 3 Rule, skills and docs accepted

- [x] 3.1 In `sdd/constitution.md` add `## Rule 9: Sync the base before the PR` requiring `qrtx change sync-base` after the archive commit and before the PR when `pr_sync` is set, and check it in `src/core/constitution_rule7_test.go`; verify: go test -run TestConstitutionRule7 ./src/core; covers S13
- [x] 3.2 In `src/core/skills/sdd-archive/SKILL.md` add the sync step after the archive commit, with a re-run of the project test suite once conflicts are fixed, and in it and `src/core/skills/sdd-apply/SKILL.md` and `src/core/skills/sdd-propose/SKILL.md` add the offer to run `qrtx change defer` when a question needs an answer, checked in `src/core/skills/syncdefer_test.go`; verify: go test -run TestSkillsNameSyncBaseAndDefer ./src/core/skills; covers S13
- [x] 3.3 In `docs/config.md` add the `pr_sync` row and a section, and add a changelog fragment `changelog.d/sync-base-before-pr-and-defer-questions.md`; verify: qrtx change verify --change sync-base-before-pr-and-defer-questions; covers S1,S2

## Validate

- [x] V1.1 `go test -run 'TestSyncBase|TestSyncBaseConflict' ./src/core` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S14
- [x] V1.2 `go test -run 'TestChangeSyncBaseCLI|TestChangeDeferCLI' ./src/core/cli` covers S1,S2,S11,S12
- [x] V1.3 `go test -run 'TestDeferQuestion|TestConstitutionRule7' ./src/core` covers S11,S13
- [x] V1.4 `go test -run 'TestSkillsNameSyncBaseAndDefer' ./src/core/skills` covers S13

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/sync-base-before-pr-and-defer-questions/change.sdd.md`, written before any code.
- C2 Rule 2 → the plan, code and archive land in one PR; the plan stays uncommitted until the code is ready.
- C3 Rule 3 → every Validate line uses a `-run` filter and a package.
- C4 Rule 4 → edits use the Edit tool and no command chains an edit with a test or commit.
- C5 Rule 5 → the Validate runs are short targeted tests, run in the foreground only when they finish quickly.
- C7 Rule 9 → this change adds it; this repository's `.sdd.yaml` is absent, so `pr_sync` is unset here and the sync step does not apply to this PR.
- C6 Rule 6 → task 1.1 adds one file per feature and no empty folders.

## Review

- R1 A4,S11,K3 the plan assumes `finish-apply` already fails on an unchecked task, but `FinishApply` in `src/core/finish.go` only runs manifest verify, scenario coverage and the diff check → task 2.2 now adds the explicit check to `FinishApply`; `archive` already refuses unchecked tasks (`src/core/change.go`, "has unchecked tasks").
- R3 D2,S14 `defaultBranchRef` can return a local `main` that is behind `origin/main`, so the sync could report up to date against a stale base → task 1.1 fetches origin first and S14 covers a failed fetch.
- R4 M3,S9,D5 an upstream is set on worktree branches created from origin/main, so "has an upstream" would refuse every rebase → M3, S9 and D5 now test for `origin/<current branch>`.
- R5 K2,M1,3.2 `finish-apply` finds only active changes, and the sync runs after archive → K2 now says re-run the project test suite, and task 3.2 says so in sdd-archive.
- R2 M1,D5 the sync runs after the archive commit, but a rebase after the first push is refused and a plan not yet pushed has no upstream → not a conflict because Rule 2 makes the first push carry everything, so the sync always runs before it.
