```change
name: diff-vs-tasks
status: complete
packages: []
```

## Why

A task can be ticked with no code change behind it, and code can change files that no task names. qrtx trusts the checkboxes, so a finished change can pass `finish-apply` and `archive` while its diff and its task list disagree. This change makes `finish-apply` compare the two, in both directions, and report the differences. It starts as a warning so real changes show how noisy it is before anything fails.

## User request

A user reported that qrtx does not check the diff against the tasks. The maintainer asked for that to be checked and planned (2026-12-02). Asked which mismatch to catch, the maintainer answered: both, a ticked task whose files the diff leaves alone and a changed file that no task names.

## Acceptance

- **Claimed but untouched:** `qrtx change finish-apply` names each ticked task that cites a file the diff does not change.
- **Changed but unclaimed:** it names each changed file that no task or phase cites, leaving out `sdd/` and the other files Q4 lists.
- **Quiet when right:** a change whose diff and tasks agree prints nothing new and exits as before.
- **Off the hook for fail:** by default the findings are warnings and the exit code is unchanged; a repository can make them fail or switch the check off.
- **Not a repository:** outside git, or with no base to compare to, `finish-apply` says the check was skipped and carries on.

## Requirements

- Q1 `finish-apply` SHALL read the files the change touched as the files that differ from the merge-base of `HEAD` and the repository's default branch, plus uncommitted and untracked files, and SHALL work from a git worktree.
- Q2 `finish-apply` SHALL read the claims of the change as the repository-relative paths named in every task line of Tasks and `phases/*.md`, ticked or not, and SHALL treat an item's indented and `{:` lines as part of it.
- Q3 `finish-apply` SHALL report as "claimed but not changed" each ticked task that names a path outside the touched files, and as "changed but not claimed" each touched file that no task names, with the task or file named in the message.
- Q4 The unclaimed check SHALL leave out `sdd/`, `contract.sdd.md`, `CHANGELOG.md`, `go.sum`, anything under `testdata/`, and a `_test.go` file whose non-test sibling is claimed.
- Q5 `.sdd.yaml` SHALL accept `diff_check: warn|fail|off`, with `warn` when absent; `warn` prints findings and keeps the exit code, `fail` returns an error when there is a finding, and `off` runs no git command of the diff check.
- Q6 A task SHALL be able to opt out of the claimed check with a `{: nodiff}` line, and a task that names no path SHALL not be checked.
- Q7 `finish-apply` SHALL print one skip line, and no findings, when the folder is not a git repository, the default branch cannot be found, or the touched files are empty.
- Q8 The check SHALL leave the rest of `finish-apply` as it was: the same steps in the same order, the same exit code when the check finds nothing, and no git write.
- Q9 `skills/sdd-apply/SKILL.md`, which `skills/skills.go` embeds, SHALL say what the check does and how to answer a finding, and `docs/config.md` SHALL describe `diff_check`.

## Scenarios

- S1 (Q1) WHEN a branch has a committed change, an uncommitted edit and an untracked new file THEN all three are in the touched files; WHEN the run is in a linked worktree THEN the same files are found.
- S2 (Q1) WHEN `HEAD` is on the default branch with a clean tree THEN the touched files are empty and S9 applies.
- S3 (Q2) WHEN a task names `a/b.go` in backticks, in plain text, or with a `:12-30` suffix THEN `a/b.go` is a claim; WHEN a path sits in an indented line under the task THEN it counts for that task.
- S4 (Q3) WHEN a ticked task names `a.go` and `a.go` is not touched THEN the output names that task and `a.go` as claimed but not changed; WHEN the task is unticked THEN it is not reported.
- S5 (Q3) WHEN `b.go` is touched and no task or phase file names it THEN the output names `b.go` as changed but not claimed; WHEN an unticked task names it THEN it is not reported.
- S6 (Q4) WHEN the diff holds `sdd/changes/x/change.sdd.md`, a `contract.sdd.md`, `CHANGELOG.md`, `go.sum` and `testdata/g.json` THEN none is reported; WHEN `a_test.go` is touched and `a.go` is claimed THEN `a_test.go` is not reported, and WHEN `a.go` and `a_test.go` are touched and `a.go` is not claimed THEN both are reported.
- S7 (Q5) WHEN `diff_check` is absent or `warn` and there is a finding THEN `finish-apply` prints it on stderr and exits 0; WHEN it is `fail` THEN it exits non-zero with the finding in the error; WHEN it is `off` THEN the diff check runs no git command (tests turn tracker mirroring off).
- S8 (Q6) WHEN a ticked task has a `{: nodiff}` line THEN its paths are not checked as claimed but still count as claims for S5; WHEN a ticked task names no path THEN it is not reported.
- S9 (Q7) WHEN the folder is not a git repository, no default branch exists, or the touched files are empty THEN one line says the diff check was skipped and why, with no finding and exit status as before.
- S10 (Q8) WHEN the diff and the tasks agree THEN the output of `finish-apply` is the same as before this change, and a repository's files and refs are the same before and after.
- S11 (Q9) WHEN the embedded `sdd-apply` skill is read THEN it names the diff check and `diff_check`, and `docs/config.md` lists `diff_check` with its three values.

## Decisions

- D1 The base is `git merge-base HEAD <default>` where `<default>` is `origin/HEAD`'s target, else `main`, else `master`; the committed, staged and edited files come from `git --no-optional-locks diff --name-only -z --no-renames --relative <base>` and the untracked ones from `git ls-files --others --exclude-standard -z`, so a rename counts as a delete and an add, a new file in a new directory is listed, and the index is not rewritten. Rejected: `HEAD~1` because a change usually spans several commits; `origin/main` fixed because other repositories name their default branch differently.
- D2 A claim matches a touched file by its exact repository-relative path, or by every touched file whose path ends in the claim at a folder boundary (a bare name, or a path written from a subfolder such as `measure/results.md`). Rejected: any substring because `a.go` would match `data.go`, which the folder boundary rules out; directories as claims because a directory names no file that must change.
- D3 Paths are read with a new pattern for any repository-relative token that ends in a file extension (`.md` and `.sdd.md` included, which `reviewPathRE` leaves out), with the `:12-30` suffix dropped, from checked and unchecked items in Tasks and `phases/*.md`, using the item boundaries of `checkedScenarioCitations`. Rejected: `reviewPathRE` as it is because its extension list has no `md`, so every changed doc and skill would be reported as unclaimed; reading Decisions and Observed because those cite code that is read, not code that changes.
- D4 The default is `warn`. Rejected: `fail` first because the signal's noise is not measured, and a repository's first run would block it.
- D5 An empty touched set is a skip, not a finding per task. Rejected: reporting every ticked task because a finished, merged change would be flagged on a rerun.
- D6 The check runs in `finish-apply` only. Rejected: running it in `archive` because the skill requires `finish-apply` before the archive and a second run would repeat each finding.
- D7 The opt-out is a `{: nodiff}` attribute line, kept with its item. Rejected: a text marker in the task line because a marker could appear in a path or quote.

## Risks

- Tasks that name no path produce no claims, so most existing manifests would show many "changed but not claimed" lines → `warn` is the default (D4), the lines name the file so one edit to a task silences it, and the skill says to cite files.
- A change of one file group (generated files, vendored folders) is flagged on every run → Q4 lists the repository's own exclusions; a later change may make that list configurable.
- Git state is read while the user edits → the check only reads; S10 says no write.

Deploy: ship the check with `warn` as the default, so no repository changes behaviour on upgrade; repositories raise it to `fail` in `.sdd.yaml` when ready. An older qrtx ignores the unknown `diff_check` key, so one `.sdd.yaml` works with both.

Rollback: set `diff_check: off`, or install the previous qrtx; nothing persists.

## Observed

- `FinishApply` (finish.go:106) runs the manifest check, `checkScenarioCoverage`, `VerifyAST` and `RunValidateTasks`; none of them reads the diff. It ends with `MirrorAfterChange`, which runs git (`RepoName`, tracker_mirror.go:264) when `tracker.mirror` is `phases`.
- `ArchiveChange` (change.go:338) requires `status: complete` and that `ChangeProgress` shows every box ticked; it reads no diff.
- `VerifyPackage` (verify.go:32) compares contract exports with Go exports, not tasks with files.
- The only `exec.Command("git", …)` calls outside tests are `sync_watch.go:33`, `sync.go:432`, `tracker_lifecycle.go:15,47` and `tracker_state.go:16`; none finds a default branch.
- `citedPaths` (review.go:195) reads paths only from Observed, Assumptions, Decisions, Risks, Scenarios and Acceptance, never Tasks or `phases/*.md`; `reviewPathRE` (review.go:62) is the path pattern.
- `checkedScenarioCitations` (apply_coverage.go:17) already splits checked items from unchecked ones in Validate, Tasks and phase files, and keeps indented and `{:` lines with their item.
- `LoadRepoConfig` decodes `.sdd.yaml` with `yaml.Unmarshal` (repoconfig.go:104), not strict, so an unknown key is ignored by an older qrtx.
- On this base `skills/sdd-apply/SKILL.md` step 6 suggests `/sdd-archive <slug>` once the change is complete, so `sdd/` (the change folder or its archive move) is in the diff of a finished change; `sdd/constitution.md` on this base holds Rule 1 only.
- `skills/skills.go:15` embeds `sdd-*/SKILL.md` directly, so the skill the repository ships is the file itself; `reviewPathRE` (review.go:62) lists `go|py|ts|tsx|vue|js|sh|json|yaml|yml|toml` and no `md`.
- `scripts/telemetrybench/route_task_test.go:174` (`TestRouteTaskSkillCopy`) requires `scripts/telemetrybench/testdata/route-task/start/.claude/skills/sdd-apply/SKILL.md` to equal the shipped skill, so editing the skill means copying it there too (found while applying, after the review).
- `docs/config.md` documents the `.sdd.yaml` keys; `CHANGELOG.md` records each released change; `cmd/qrtx/main.go` is the command's entry point, so `go run ./cmd/qrtx` builds this branch.

## Assumptions

- The report concerns `finish-apply` (and so `archive`), not the propose-time review packet.
- The check reads paths the tasks name; it does not infer intent from file contents.
- Tasks that name backticked repository-relative paths are the convention to encourage; a task that names none is allowed.

## Non-goals

- Checking in `archive`, or in the propose-time review packet.
- Reading file contents or judging whether the change in a file matches the task's words.
- A `change status --json` field for the findings.
- Making the exclusion list configurable.

## Deferred

- A configurable exclusion list and a `change status --json` field, once the warning's noise is known from real use.

## Tasks

### Phase diff and claims
{: id="phase-01" status="accepted" file="phases/01-diff-and-claims.md"}

### Phase wire finish-apply
{: id="phase-02" status="accepted" file="phases/02-wire-finish-apply.md"}

## Validate

- [x] V1.1 `go test . -run 'TestTouchedFiles|TestTaskClaims|TestDiffCompare' -v` covers S1,S2,S3,S4,S5,S6,S8,S9
- [x] V1.2 `go test . ./skills -run 'TestFinishApplyDiff|TestSkillDiffCheck' -v` covers S7,S10,S11

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned in `sdd/changes/diff-vs-tasks/`, passes `finish-propose` before code, is applied with `/sdd-apply` and filed with `/sdd-archive` (task 2.3); the unclaimed check leaves out `sdd/` (Q4, S6) because the change folder, or its archive move, is in the same diff.

## Review

- R1 Q2,D3,S8 task 1.2 would reuse a closure that returns only S-ids, and named a file no task changes → task 1.2 copies the boundary rule and leaves `checkedScenarioCitations` alone.
- R2 C2,Observed Rule 2 is not in this base's constitution (it exists only on `archive-in-pr`) → C2 and its Observed bullet removed; C1 and Observed cite Rule 1 and skill step 6.
- R3 Q1,D1,S1,D2 `git status --porcelain` collapses an untracked directory → D1 lists untracked files with `git ls-files --others`.
- R4 Q8,K3,S10 a git read may rewrite the index → D1 runs every git command with `--no-optional-locks`.
- R5 Observed,S7 `finish-apply` already runs git through `MirrorAfterChange` when `tracker.mirror` is `phases` → Observed and S7 limit "no git command" to the diff check, and task 2.1 tests with mirroring off.
- R6 S6 a finding needs `a.go` touched → S6 states both files are touched.
- R7 task 2.3,S10 the installed binary lacks the check → task 2.3 runs `go run ./cmd/qrtx`.
- R11 Q3,D2 a path written from a subfolder (`measure/results.md`) would never match its touched file and a ticked task would be reported → D2 matches at a folder boundary; `TestDiffCompareSuffixPath`.
- R12 Observed the step 6 wording cited came from another branch → Observed restates step 6 as on this base.
- R10 Q9,S11 the plan said no second copy of the skill exists → apply found one in the bench task, guarded by `TestRouteTaskSkillCopy`; task 2.2 now copies the skill there and names that file.
- R8 C1 Rule 1 → not a conflict because it is what Rule 1 asks for.
- R9 cli/cli.go:217, cli/tracker.go:434, cmd/qrtx/main.go:1, doc.go:2, propose_context.go:101, living.go:13, roadmap.go:186, scripts/telemetrybench/routes.go:200, cli/sync.go:85, cli/telemetry.go:244, scripts/telemetrybench/claude.go:22 → not a conflict because each is a message, comment or read of the changes folder that the plan does not change; `archive` does not call `FinishApply`, so D6 holds.
