```change
name: home-not-remembered
status: complete
packages: []
issues: ["kaneo:yuwnkkv9gdpx0vkm68d44psq"]
```

## Why

The home directory is not a project: with the default config dir its `.claude/skills` is the global Claude Code skills directory, which `qrtx install` owns. Change `one-update-command` made a bare `qrtx update` skip it, but only when it is the current directory. A home directory that an older qrtx already put on the remembered list is still treated as a project by `qrtx update --all`, is counted in the "other projects have older sdd skills" line, and can be put back on the list by the commands that remember a project. The fix applies the same test everywhere `update` meets a root, takes the entry off the list, and stops it being remembered again.

## User request

{: id="user-request"}
fix the home directory gap

Context from the thread: after `qrtx update --all` on a machine whose remembered list holds the home directory, the run printed a project line for the home directory (`updated 0, unchanged 3, kept 0, options set 0, unset 0`) and `qrtx update --list` shows it as a project. The plan of `one-update-command` said the home directory is skipped.

Tracker: `kaneo:yuwnkkv9gdpx0vkm68d44psq` (http://localhost:5173/dashboard/workspace/Z0qy5G6a2TR5idns1vpSGElLQhc6vSkT/project/ku3moxj5q9g4xqo5dxavg9zn/task/yuwnkkv9gdpx0vkm68d44psq)
## Acceptance

- `qrtx update --all` on a machine whose remembered list holds the home directory says once that it is not a project and was removed from the list, changes nothing under it, and `qrtx update --list` no longer shows it.
- A bare `qrtx update` in another project removes the same entry and does not count it among the other projects that are behind.
- `qrtx update --all --dry-run` says the entry would be removed and leaves the list as it was.
- No qrtx command puts the home directory back on the list.
- Naming the home directory (`qrtx update <home>`) prints the not-a-project line and exits non-zero, with no file under it written; a remembered entry for it is still removed from the list.

## Requirements

- Q1 `qrtx update` SHALL treat a root whose `.claude/skills` is the global skills directory as no project in every mode, and take a remembered one off the list.
- Q2 The commands that remember a project SHALL NOT remember such a root.
- Q3 `qrtx update` SHALL keep refreshing and remembering every real project as before, and report a named non-project root as a failure.

## Scenarios

- S1 (Q1) WHEN the list holds the home directory and one real project and `qrtx update --all` runs THEN one line names the home directory as not a project and removed from the list, the files under it are unchanged, the real project gets its summary line, the list holds only the real project and the exit status is 0.
- S2 (Q1) WHEN the same list is used with `qrtx update --all --dry-run` THEN the line says the entry would be removed, and the list file is unchanged.
- S3 (Q1) WHEN the list holds the home directory with skills older than the running release and a bare `qrtx update` runs in a current project THEN the home directory is removed from the list and no "other project has older sdd skills" line is printed.
- S4 (Q2) WHEN `rememberProject` is called with the home directory THEN the list stays as it was and nothing is printed.
- S5 (Q3) WHEN `qrtx update <home>` runs THEN the not-a-project line is printed, nothing under the home directory changes and the exit status is non-zero.
- S6 (Q3) WHEN `CLAUDE_CONFIG_DIR` points outside the home directory and the home directory holds project sdd skills THEN `qrtx update --all` refreshes it and keeps it on the list.

## Decisions

- D1 `runUpdate` removes a remembered global-skills root from the list at the start of the project step, in every mode that writes (bare, named directories, `--all`), with one line. It reads the list itself (a bare run reads none today), forgets the stored strings of the entries that `isGlobalSkillsRoot` matches, not the canonical form, and runs before the targets are built and before `ProjectsBehind` counts, also when the current directory is the home directory. A list that cannot be read is left alone here without a line. Rejected: removing it only under `--all`, because a bare `qrtx update` would keep counting it in the "other projects" line until someone ran `--all`.
- D2 The guard against remembering goes in the cli helper `rememberProject`, which every remembering command calls. Rejected: a guard in `RememberProject` of the core package, because the config dir lookup (`claudeConfigDir`) lives in the cli package and the core function is also the test helper for building lists.
- D3 A home directory named as an argument counts as a failure, like a named directory with no sdd skills. Rejected: exit 0, because the user asked for a refresh that cannot happen.
- D4 `qrtx update --list` is unchanged: it writes nothing and shows the entry until an `update` run removes it. Rejected: hiding the entry in `--list`, because the list would then disagree with the file.
- D5 `--dry-run` removes nothing; under `--all` it prints that the entry would be removed. A bare `--dry-run` does not mention it. Rejected: a line in every dry run, because a bare dry run lists no other remembered entry either.

## Risks

- The test for "global skills root" depends on `CLAUDE_CONFIG_DIR`; a user who points it elsewhere and keeps project skills in the home directory must keep that project → S6 covers it; `isGlobalSkillsRoot` compares the two skills paths, not the home directory.
- A bare `--dry-run` in another project can still count a remembered home directory as behind → accepted; the first real run removes it (Non-goals).
- The list file is invalid → a bare or named run skips the removal and goes on; `--all` stops with its existing "left as it was" error as today.

PRs: one for the change

Deploy: n/a (one binary; the list file format does not change, and an older binary reads a list without the entry as any other list).

Rollback: n/a (revert the commit; the only data change is one entry removed from the remembered list, which holds no project there).

## Observed

- `src/core/cli/update.go`: in `runUpdate` the skip is `if t.implicit && isGlobalSkillsRoot(t.root)`; a target from `--all` or from an argument has `implicit` false, so it reaches `refreshProject`. `isGlobalSkillsRoot` compares `root/.claude/skills` with the `skills` directory under `claudeConfigDir`.
- `src/core/cli/update.go`: entries that no longer exist are collected in `gone` and removed with `ForgetProjects` after the loop; `ProjectsBehind` in `src/core/projects.go` counts every remembered root except the current one.
- `src/core/cli/skills_refresh.go`: `rememberProject` calls `RememberProject` with no test of the root; its callers are `runSkillsRefresh`, `src/core/cli/cli.go` and `src/core/cli/setup.go`, besides `runUpdate`.
- `src/core/cli/update_test.go`: `TestUpdateHomeDirectory` covers only the bare run started in the home directory; `TestUpdateSkillsDirOutsideAndWorktree` covers a config dir outside the project.
- On a machine with release v0.11.50, `qrtx update --all --no-prompt` printed `<home>: updated 0, unchanged 3, kept 0, options set 0, unset 0` and `qrtx update --list` printed `<home> v0.11.50 current`, exit 0 both.
- `changelog.d/` holds one file per change; the entry for this one is `changelog.d/home-not-remembered.md`, with its line under a `### Fixed` heading.

## Assumptions

- The home directory got on the list through an older `qrtx self-update` or `qrtx skills refresh` run there; no current path needs it on the list.

## Non-goals

- `qrtx skills refresh` and `qrtx init` run in the home directory still act on its `.claude/skills`; only remembering is stopped here.
- A bare `qrtx update --dry-run` may still count a remembered home directory in the "other projects" line.
- `qrtx update --list` does not hide or remove the entry.

## Deferred

- `skills-refresh-home`: make `qrtx skills refresh` and `qrtx init` say that the home directory is no project instead of acting on the global skills.

## Tasks

### Phase home-skip
{: id="phase-01" status="accepted" file="phases/01-home-skip.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'TestUpdateHomeRemembered|TestRememberSkipsHome' -count=1` covers S1,S2,S3,S4,S5,S6
- [x] V1.2 `go test ./src/core/cli -run 'TestUpdate' -count=1` covers S1,S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code changes.
- C2 Rule 2: plan, code and archive in one PR → task 1.4 pushes the plan, the code and the archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool, ticks with `qrtx change tick`, and runs its verify command as its own call.
- C8 Rule 5: Long test runs go in the background → the verify commands run a few named tests in one package and take seconds; no long run is planned.
- C5 Rule 6: Leave no empty or useless folders → the worktree `qrtx-home-skip` is removed after the merge.
- C6 Rule 7: One go-ahead per change between plan and PR → the user's request "fix the home directory gap" is the go-ahead for the one phase, the push and the PR; the roadmap line reads `accepted`.
- C7 Rule 9: Sync the base before the PR → task 1.4 runs `qrtx change sync-base` before the push.

## Review

- R1 D1 S1 `ForgetProjects` matches the stored string while `runUpdate` works on canonical paths, so a non-canonical entry would not be forgotten → D1 now forgets the stored strings of the matching entries.
- R2 D1 S5 the acceptance line for a named home directory said nothing is written, while D1 removes a remembered entry in that mode → the line now says no file under it is written and the entry is still removed.
- R3 D1 S3 a bare run reads no list today, and the current-directory skip removes nothing → D1 names the new read, its place before the targets and before `ProjectsBehind`, and the current-directory case.
- R4 D1 the risk line claimed a `note:` and a continuing run for an invalid list, but `--all` stops before any removal → the risk line now separates bare and named runs from `--all`.
- R5 D2 S4 every remembering caller goes through `rememberProject` (`src/core/cli/cli.go`, `src/core/cli/setup.go`, `src/core/cli/skills_refresh.go`, `src/core/cli/update.go`) → not a conflict because the plan only claims remembering; the commands still acting on the home directory are in Non-goals and Deferred.
- R6 S6 `isGlobalSkillsRoot` compares canonical skills paths and is false when `CLAUDE_CONFIG_DIR` points elsewhere → not a conflict because S6 is what the code already does.
- R7 D5 S2 the gone entries already print a would-be-removed line in a dry run → not a conflict because the same pattern is reused.
- R8 D2 hint uncited-callers: `src/core/cli/install.go` and `src/core/cli/telemetry.go` only read `claudeConfigDir()` for their own use → not a conflict because neither remembers a project.
- R9 Constitution: Rule 5 had no line → C8 added.

## Gaps

- G1 Scenarios S5 did not say what happens to a remembered entry when the home directory is named → none: the acceptance line and D1 now say it is removed; the test of task 1.1 checks it.
- G2 Tasks no doc names the remembered list rule → none: `docs/` does not describe which roots are remembered, so the changelog line is the only user-facing text.
- G3 Opportunities `qrtx skills refresh` and `qrtx init` in the home directory → deferred: `skills-refresh-home` in Deferred.
