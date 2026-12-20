```change
name: skills-refresh-home
status: complete
packages: []
issues: ["kaneo:cguwwohub6d2ma2zmzjbkdnc"]
```

## Why

With the default config dir the home directory's `.claude/skills` is the global Claude Code skills directory, which `qrtx install` and `qrtx update` own. `qrtx update` already treats that directory as no project (changes `one-update-command` and `home-not-remembered`), but `qrtx skills refresh`, `qrtx init` and `qrtx skills install` run there still treat it as a project: they rewrite the global skills and their stamp behind the back of `qrtx install`, and `init` and an answered `skills refresh` question also leave project files (`.sdd.yaml`, `sdd/constitution.md`) in the home directory. This change makes the three commands say that the directory is no project, name the command that owns the global skills, and write nothing.

## User request

{: id="user-request"}
do the skills-refresh-home deferred one

The deferred line in change `home-not-remembered` reads: `skills-refresh-home`: make `qrtx skills refresh` and `qrtx init` say that the home directory is no project instead of acting on the global skills.

Tracker: `kaneo:cguwwohub6d2ma2zmzjbkdnc` (http://localhost:5173/dashboard/workspace/Z0qy5G6a2TR5idns1vpSGElLQhc6vSkT/project/ku3moxj5q9g4xqo5dxavg9zn/task/cguwwohub6d2ma2zmzjbkdnc)
## Acceptance

- `qrtx skills refresh` in the home directory prints one line saying it is not a project and that `qrtx update` refreshes the global skills, asks nothing, writes nothing and exits 0.
- `qrtx init` in the home directory exits non-zero with the same reason and writes nothing: no skills, no stamp, no `.sdd.yaml`, no `sdd/constitution.md`, no tracker setup.
- `qrtx skills install` with no `--dir` in the home directory exits non-zero with the same reason and writes nothing.
- No qrtx command run in the home directory prints the note that says to run `qrtx skills refresh` there.
- In a real project, and in the home directory when `CLAUDE_CONFIG_DIR` points elsewhere, the three commands work as before.

## Requirements

- Q1 `qrtx skills refresh`, `qrtx init` and `qrtx skills install` SHALL NOT write under a root whose `.claude/skills` is the global skills directory, and SHALL say why and what to run instead.
- Q2 The three commands SHALL keep working as before in every other directory, and with the flags that do not target the project skills.

## Scenarios

- S1 (Q1) WHEN `qrtx skills refresh` runs in the home directory on a terminal THEN one line names the directory as not a project and names `qrtx update`, no question is asked, no file under the directory changes and the exit status is 0.
- S2 (Q1) WHEN `qrtx init` runs in the home directory THEN it exits non-zero with the not-a-project reason and `qrtx install`, and no file under the directory changes.
- S3 (Q1) WHEN `qrtx init --tracker file` runs in the home directory THEN it exits non-zero the same way before any tracker setup, and no file changes.
- S4 (Q1) WHEN `qrtx skills install` runs with no `--dir` in the home directory, with or without `--force` or `--hooks`, THEN it exits non-zero with the reason and no file changes.
- S5 (Q2) WHEN `CLAUDE_CONFIG_DIR` points outside the home directory THEN `qrtx skills install`, `qrtx skills refresh` and `qrtx init` there install and refresh project skills as in any project.
- S6 (Q2) WHEN `qrtx skills install --hooks --global` or `qrtx skills install --dir <path>` (with or without `--hooks`) runs in the home directory THEN it works as before.
- S7 (Q1) WHEN the global skills carry the stamp of another qrtx version and a qrtx command runs in the home directory THEN `staleSkillsNote` returns no note; in a real project with such a stamp it returns the note as before.

## Decisions

- D1 `skills refresh` exits 0 with the line; `init` and `skills install` exit non-zero. Rejected: one status for all three, because a refresh with nothing to refresh already exits 0 (no skills installed), and an older binary may chain to `skills refresh` after its self-update (the current one does not), while `init` and `skills install` are asked to create something they must not create.
- D2 `init` refuses the home directory whole, also with `--no-skills`. Rejected: letting `init --no-skills` write `sdd/constitution.md` and a tracker there, because `qrtx update` and the remembered list already treat the directory as no project, so a half-initialised one would never be refreshed or listed.
- D3 The test is `isGlobalSkillsRoot`, the one `qrtx update` uses, and the lines reuse its `notProject` text. Rejected: comparing with the home directory, because a user whose `CLAUDE_CONFIG_DIR` points elsewhere may keep a real project there (S5).
- D6 `staleSkillsNote` returns no note for such a root. Rejected: keeping the note, because it would send the user to a command that now only says the directory is no project; `qrtx update` and `qrtx install --check` already report a stale global install.
- D4 `skills install --dir <path>` is not checked, with or without `--hooks`: the directory was named on purpose. `--global` is unchanged; it installs hooks only. Rejected: refusing `--dir` that resolves to the global skills directory, because that is the documented low-level way to write skills to a named place.
- D5 The checks run before anything is written or asked: in `runInit` before `planSetup`, in `skills install` before `skills.Install`, in `runSkillsRefresh` before `refreshProject`. Rejected: checking inside `refreshProject`, because `qrtx update` already filters before calling it and prints its own lines.

## Risks

- A script runs `qrtx init` in the home directory on purpose → it now fails with a line naming `qrtx install`; the changelog lists it under Changed.
- An older binary's `self-update` may chain to `skills refresh` in the home directory → it gets exit 0 and the line (D1), so such a chain does not fail.
- `RepoRoot` walks up to the nearest `.sdd.yaml`, `go.mod` or `.git`, so a home directory holding one of them is the root for a plain subdirectory, and `QRTX_REPO` can name it → the check is on the resolved root, so `init` there is refused too; before, it wrote into the home directory.
- `claudeConfigDir` cannot be resolved → `isGlobalSkillsRoot` is false and the commands behave as before.

PRs: one for the change

Deploy: n/a (one binary; no stored format changes).

Rollback: n/a (revert the commit; the change only stops writes).

## Observed

- `src/core/cli/skills_refresh.go`: `runSkillsRefresh` takes the root from `RepoRoot`, calls `refreshProject` and then `rememberProject`; since `home-not-remembered`, `rememberProject` returns early for a root `isGlobalSkillsRoot` matches, but the refresh itself still runs. `staleSkillsNote` in the same file builds the "run: qrtx skills refresh" note from the stamp under `root/.claude/skills` with no test of the root.
- `src/core/cli/setup.go`: `runInit` calls `planSetup` when `--tracker` is given, then `skills.InstallKeep` and `skills.RecordStamp` on `root/.claude/skills` unless `--no-skills`, then writes the constitution and the merge driver.
- `src/core/cli/cli.go`: `skills install` with no `--dir` sets the directory to `root/.claude/skills` from `RepoRoot` and calls `skills.Install` and `skills.RecordStamp`; `--global` returns earlier through `installGlobalHooks`.
- `src/core/cli/update.go`: `isGlobalSkillsRoot` compares `root/.claude/skills` with the `skills` directory under `claudeConfigDir`; `notProject` is the text "not a project (its .claude is the global Claude Code config dir)".
- Tests to build on: `TestSkillsRefreshWithoutSkillsDoesNothing` in `src/core/cli/skills_refresh_test.go`, `TestInit` in `src/core/cli/setup_test.go`, `TestSkillsInstallCommand` in `src/core/cli/cli_test.go`, and the helpers `tree`, `withTerminal` and `staleProject` in `src/core/cli/update_test.go`.
- `docs/config.md` describes `skills refresh` and says which commands remember a project; `docs/install.md` describes `qrtx init`. The changelog entry is `changelog.d/skills-refresh-home.md`, with its lines under a `### Changed` heading.

## Assumptions

- Nobody relies on `qrtx init` in the home directory to get global skills; `qrtx install` is the documented way.

## Non-goals

- `skills install --dir` pointing at the global skills directory is not refused.
- Other commands run in the home directory (`change new`, `tracker`, `docs`) are not changed.

## Deferred

(none)

## Tasks

### Phase refuse-home
{: id="phase-01" status="accepted" file="phases/01-refuse-home.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'TestHomeIsNoProject' -count=1` covers S1,S2,S3,S4,S5,S6,S7
- [x] V1.2 `go test ./src/core/cli -run 'TestSkillsRefresh|TestInit|TestSkillsInstall|TestUpdate' -count=1` covers S5,S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any code changes.
- C2 Rule 2: plan, code and archive in one PR → task 1.4 commits the plan, the code and the archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool, ticks with `qrtx change tick`, and runs its verify command as its own call.
- C5 Rule 5: Long test runs go in the background → the verify commands run named tests in one package and take seconds.
- C6 Rule 6: Leave no empty or useless folders → the worktree `qrtx-refresh-home` is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → the user's request "do the skills-refresh-home deferred one" is the go-ahead for the phase; the push and the PR are asked for once the code is committed, because the PR needs a `gh` account switch the user approves each time.
- C8 Rule 9: Sync the base before the PR → task 1.4 runs `qrtx change sync-base` before the push.

## Review

- R1 D1 the reason for exit 0 claimed a current chain from self-update to `skills refresh`, but the current binary hands over to `update --no-binary` → D1 and the risk line now say an older binary may chain.
- R2 D5 `qrtx install`, `qrtx update`, the hooks and the background maintenance call none of the three guarded paths; `update` calls `refreshProject` behind its own filter → not a conflict because no internal caller passes the home directory to them.
- R3 S1 `staleSkillsNote` would keep telling the user to run `skills refresh` in the home directory → D6, S7 and task 1.2 make it return no note there.
- R4 D4 S6 `skills install --dir <path> --hooks` in the home directory still writes its settings file → S6 and D4 now say it is unchanged, since the directory was named on purpose.
- R5 S2 `RepoRoot` can resolve to the home directory from a subdirectory or through `QRTX_REPO` → a risk line says the check is on the resolved root; the tests set the root through `QRTX_REPO`.
- R6 S1 S5 the scenarios need a home directory whose `.claude` is the config dir → task 1.1 sets `CLAUDE_CONFIG_DIR` to it, and to another directory for S5.
- R7 D5 `qrtx install` does not call the three paths → not a conflict because the global install keeps its own code.
- R8 Constitution: Rule 8 is not touched → not a conflict because the change handles no credential.

## Gaps

- G1 Scenarios the stale-skills note was not covered → applied: S7, D6 and the test in task 1.1.
- G2 Tasks `docs/config.md` says `init`, `skills install` and `skills refresh` remember a project → applied: task 1.3 adds the home directory exception there.
- G3 Opportunities other commands run in the home directory (`change new`, `tracker`) → none: they do not touch the global skills; listed in Non-goals.
