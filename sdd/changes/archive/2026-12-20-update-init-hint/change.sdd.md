```change
name: update-init-hint
status: complete
packages: []
issues: ["kaneo:sa2k93jbxglcanuy2ocbpca8"]
```

## Why

`qrtx update` and `qrtx skills refresh` end with "run: qrtx init" for a directory that holds no project sdd skills. On a machine with a global qrtx install the sdd skills already reach that directory from the Claude config dir, so the hint is wrong: `qrtx init` would only add a second, project copy of skills the user already has. The fix names the global skills when they are there and keeps the init hint for a machine without them.

## User request

{: id="user-request"}
Fix the misleading "run: qrtx init" message that `qrtx update` prints for a directory that relies on the global skills.

Started from qrtx change `update-init-hint`.

Tracker: `kaneo:sa2k93jbxglcanuy2ocbpca8`

## Acceptance

- With the global sdd skills installed, `qrtx update` run in a directory without project skills says the global skills apply there and does not tell the user to run `qrtx init`.
- With the global sdd skills installed, `qrtx skills refresh` in such a directory says the same.
- Without global sdd skills, both commands still print the `run: qrtx init` hint as before.
- `qrtx update <dir>` naming such a directory keeps its `run: qrtx init` hint and its failure, as `sync-projects` S13 promised.

## Requirements

- Q1 `qrtx update` and `qrtx skills refresh` SHALL, for a directory with no project sdd skills while the Claude config dir holds bundled sdd skills, say the global skills apply and print no `qrtx init` hint.
- Q2 Both commands SHALL keep the `run: qrtx init` hint when the Claude config dir holds no bundled sdd skill, and `update <dir>` SHALL keep the hint and its failure for a named directory either way.
- Q3 The commands SHALL keep writing nothing and remembering no project for a directory without project skills, with or without global skills.

## Scenarios

- S1 (Q1) WHEN the config dir holds the sdd skills and `qrtx update --no-binary --no-install --no-plugins` runs in a directory without project skills THEN it prints `<dir>: no project sdd skills; the global ones in <config>/skills apply, nothing to refresh here`, no `qrtx init`, and exits 0.
- S2 (Q1) WHEN the same holds and `qrtx skills refresh` runs there THEN it prints `no project sdd skills in <dir>; the global ones in <config>/skills apply, nothing to refresh here` and exits 0.
- S3 (Q1) WHEN the same holds and `qrtx update --all` reaches the directory through a projects file that lists it THEN it prints the global line for it and exits 0.
- S4 (Q2) WHEN the config dir holds no sdd skill THEN `update` in the directory and `skills refresh` print the old `run: qrtx init` lines.
- S6 (Q2) WHEN `qrtx update <dir>` names the directory, with or without global skills THEN it prints `<dir>: no sdd skills installed; run: qrtx init` and exits non-zero, as `sync-projects` S13 promised.
- S5 (Q3) WHEN any of S1 to S4 or S6 runs THEN the directory tree is unchanged and the projects list is the one the test started with.

## Decisions

- D1 Test for the global skills on disk with `skills.Installed(<config>/skills)`, the same test `refreshProject` uses for a project. Rejected: reading the install manifest because skills copied by hand, or by an older `qrtx install`, also reach every directory and the manifest would miss them.
- D2 A directory named in `qrtx update <dir>` keeps the init hint and the failure even when global skills exist: naming a project asks for its project skills. Rejected: exit 0 with the global line because it changes `sync-projects` S13, and a user who names a project they forgot to `init` would get success.
- D3 One helper, `globalSkillsDir()`, returns the config skills dir when it holds a bundled skill, else empty; both commands use it. Rejected: two inline checks because the two messages must agree on when the global skills count.
- D4 Both lines end "nothing to refresh here" and name no command that refreshes the global skills. Rejected: "refreshed by: qrtx update" because `update` refreshes the config dir only when its manifest records a complete install, so for hand-copied or partial global skills (which D1 counts) it would be false; and in `update` itself it would tell the user to run the command already running.

## Risks

- A config dir with only some of the bundled skills counts as covering the directory → the same "at least one" rule `refreshProject` uses for projects; `qrtx install --check` reports the missing ones.
- The old no-skills tests use the one config dir `main_test.go` shares across the package, which stays empty only while no earlier test writes skills there → task 1.1 gives `TestUpdateRejectsBadInput` and `TestSkillsRefreshWithoutSkillsDoesNothing` their own empty `CLAUDE_CONFIG_DIR`, and every case of the new test sets its own.

Deploy: n/a (a message and an exit code in the CLI; nothing persists)

Rollback: n/a (nothing persists; revert the commit)

PRs: one for the change

## Observed

- `qrtx update --no-prompt` run from an empty scratch dir on this machine (global install complete, `qrtx install --check` all ok) printed `<scratch>: no sdd skills installed here, nothing to refresh; run: qrtx init`.
- `qrtx skills refresh --no-prompt` in the same dir printed `no sdd skills installed in <scratch>; run: qrtx init` and exit 0.
- The lines come from `src/core/cli/update.go:250` (implicit current dir), `src/core/cli/update.go:253` (named or remembered dir; `failed++` only when named) and `src/core/cli/skills_refresh.go:215`.
- `refreshProject` in `src/core/cli/skills_refresh.go` sets `NoSkills` when `skills.Installed(dir)` is false; `skills.Installed` in `src/core/skills/refresh.go` is true when the dir holds at least one bundled skill.
- `claudeConfigDir()` in `src/core/cli/cli.go` returns `$CLAUDE_CONFIG_DIR` or `~/.claude`; `isGlobalSkillsRoot` in `src/core/cli/update.go` compares against `<config>/skills`, and the home directory is filtered before these lines.
- `runInit` in `src/core/cli/setup.go` installs project skills with `skills.InstallKeep`, so `init` in a covered directory adds a second copy.
- `src/core/cli/main_test.go` sets `CLAUDE_CONFIG_DIR` to an empty temp dir; `TestUpdateRejectsBadInput` (`update_test.go`) asserts `<empty>: no sdd skills installed; run: qrtx init` and a failure, `TestSkillsRefreshWithoutSkillsDoesNothing` asserts `no sdd skills installed`.
- `sdd/changes/archive/2026-12-10-sync-projects/change.sdd.md` S13 promises that `update <dir>` naming a directory without project skills prints `<dir>: no sdd skills installed; run: qrtx init` and exits non-zero; `TestUpdateRejectsBadInput` tests it with a `release(t, …)` stub.
- `changelog.d/README.md` asks for one fragment per change, named after it: here `changelog.d/update-init-hint.md`, under a heading such as `### Fixed`.
- `docs/config.md:83` describes `update` outside a project and says a named directory with no skills is a failure.

## Assumptions

- "Global skills" means the bundled sdd skills in the Claude config dir, wherever `CLAUDE_CONFIG_DIR` points.

## Non-goals

- Changing what `qrtx init` does, or other commands' hints.
- The message for the home directory (handled by `notProject`).

## Deferred

- `providers-init-refresh-doc`: `docs/providers.md` still says "Re-run `qrtx init` to refresh the wording", which `qrtx skills refresh` replaced.

## Tasks

### Phase global-hint
{: id="phase-01" status="accepted" file="phases/01-global-hint.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'TestNoSkillsHint' -count=1` covers S1,S2,S3,S4,S5,S6
- [x] V1.2 `go test ./src/core/cli -run 'TestUpdate|TestSkillsRefresh|TestHomeIsNoProject' -count=1` covers S4,S5,S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan passes `finish-propose` before any code changes.
- C2 Rule 2: plan, code and archive in one PR → task 1.4 commits the plan, code and archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its verify command as its own call.
- C5 Rule 5: Long test runs go in the background → the verify commands run named tests in one package and take seconds.
- C6 Rule 6: Leave no empty or useless folders → the worktree `qrtx-update-hint` is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → the user is asked once for the plan, the push and the PR; the PR also needs the `gh` account switch the user approves each time.
- C8 Rule 9: Sync the base before the PR → task 1.4 runs `qrtx change sync-base` before the push.

## Review

- R1 D1 S2 A2 "refreshed by: qrtx update" is false for hand-copied or partial global skills, which `update` leaves alone when the manifest records no complete install → D4, S2 and Acceptance now end both lines with "nothing to refresh here" and name no command.
- R2 V1.2 the old no-skills tests rely on the package-wide config dir staying empty → a risk line and task 1.1 give both tests their own empty `CLAUDE_CONFIG_DIR`.
- R3 S3 S5 a no-skills directory is never remembered by the CLI, so `--all` reaches it only through a seeded projects file → S3, S5 and task 1.1 seed the file and compare the list with the seeded one.
- R4 hint `src/core/docs_workflow.go:132` → not a conflict because it is a comment on where skills live and decides nothing.
- R5 hint `src/core/projects.go:137` → not a conflict because `ProjectStamp` and `ProjectsBehind` read only project skills dirs and print no init hint.
- R6 hint `init` text in `src/core/cli/setup.go` and `src/core/cli/cli.go` → not a conflict because it is `init` itself, kept by Non-goals.
- R7 hint the `sdd/changes` hits (`src/core/change.go`, `src/core/cli/evidence.go`, `src/core/cli/tracker.go`, `src/core/diffcheck.go`, `src/core/doc.go`, `src/core/docs_bdd.go`, `src/core/docs_handspec.go`, `scripts/telemetrybench/smoke.go`) → not a conflict because none reads skills or prints an init hint.
- R8 hint `CLAUDE_CONFIG_DIR` in `scripts/telemetrybench/guard.go` and `src/core/cli/install.go` → not a conflict because both use the same env-or-`~/.claude` rule as `claudeConfigDir()`.
- R9 hint `skillsDir` in `src/core/cli/skills_refresh.go` → not a conflict because its "outside the project" skip returns before `NoSkills`, so it never reaches the new line.

## Gaps

- G1 Observed the other `skills.Installed` callers (`src/core/projects.go`, `src/core/install/install.go`, `staleSkillsNote`) → none: none prints the init hint, and the global skills never count a project as behind.
- G2 Tasks `docs/install.md` and `README.md` describe `qrtx init` itself, not the hint → none: only `docs/config.md` describes the no-skills case, already in task 1.3.
- G3 Opportunities `docs/providers.md` still says "Re-run `qrtx init` to refresh the wording", which `qrtx skills refresh` replaced → deferred: `providers-init-refresh-doc` in Deferred.
- G4 Decisions D2 first made a covered named directory exit 0, which changed `sync-projects` S13 beyond the message fix asked for → applied: D2, Q2, S3 and S6 keep the named-directory failure and hint.
- G5 Tasks the update cases could run `go install` or the global install step → applied: task 1.1 passes `--no-binary --no-install --no-plugins` and stubs the release.
