```change
name: orca-projects-repos
status: complete
packages: []
issues: ["kaneo:qo4lrcgj131r0nb9hri5p6g3"]
```

## Why

The user's Orca goal had two halves: control over sessions, and "use the projects to better have the repositories". `session-rotation` built the first. Since then `qrtx workspace start` (PR #272) registers the project in Orca the first time a change is started there (`OrcaStart.register` in `src/core/orca_start.go`), `docs/orca.md` says how to organise several repositories as one Orca project by hand, and `qrtx workspace import-orca` reads a task folder's members. What is still missing is the setup step: `qrtx init` is where a project is set up, and it never mentions Orca, so a project reaches Orca only on its first `workspace start`, which a user who works from Orca's own "new workspace" button never runs. `init` already asks questions on a terminal, so it can offer the same registration, never doing it without a yes, and share the code `workspace start` uses so the two cannot drift.

## User request

{: id="user-request"}
orca-projects-repos: register qrtx projects as Orca repos/projects. Original half of the session-rotation goal, left out of that change. qrtx install/init could `orca repo add` an unregistered qrtx project; map workspace hub (workspace-constitution-hub) to Orca projects. Needs a design choice first.

The user chose: ask on a terminal; suggest only when there is no terminal. The offer goes in `runInit` in `src/core/cli/setup.go`. The registration it makes is the one `register` in `src/core/orca_start.go` already makes, taken out into a function both call.

Re-planned on 2026-12-27 on top of `origin/main` at `5d1ee8f`, after `workspace start` landed.

Tracker: `kaneo:qo4lrcgj131r0nb9hri5p6g3` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/qo4lrcgj131r0nb9hri5p6g3)

## Acceptance

- `qrtx init` in a git project that Orca does not list asks, on a terminal, whether to add it to Orca, and adds it, and shows its outside checkouts, only on a yes.
- A project Orca already lists, a missing Orca, a stopped Orca, a project that is not a git repository and a refusal all leave `init` exactly as it is today, with exit 0.
- Without a terminal, `init` registers nothing and prints the command to run.
- `qrtx workspace start` registers a project exactly as before: it and `init` share one function.

## Requirements

- Q1 `qrtx init` SHALL ask whether to add the project to Orca when the Orca CLI answers and the project's main checkout is not listed.
- Q2 `init` SHALL write to Orca only after an explicit yes typed or chosen by the user.
- Q3 `init` SHALL not change for a project Orca lists, for a root that is not a git repository, or when the Orca CLI is missing or not answering.
- Q4 A failed Orca call SHALL not fail `init`.
- Q5 `qrtx workspace start` SHALL register as it does today.
- Q6 Running `init` again SHALL not add the project twice.

## Scenarios

- S1 (Q1) WHEN `init` runs on a terminal at the top level of a git repository, the Orca CLI is found, `orca repo list` answers and no `repos[].path` equals the main checkout after symlinks are resolved THEN it asks `Add <main checkout> to Orca? [y/N]`.
- S2 (Q2) WHEN the answer is `y` THEN `orca repo add --path <main> --kind git` and then `orca repo set --repo path:<main> --external-worktree-visibility show` run, and `added <main> to Orca` is printed; WHEN the answer is anything else THEN nothing runs in Orca.
- S3 (Q3) WHEN a listed path equals the main checkout THEN no question is asked and nothing is printed about Orca.
- S4 (Q2) WHEN there is no terminal THEN nothing is added and one line prints `orca repo add --path <main> --kind git` as a suggestion.
- S5 (Q3) WHEN the Orca CLI is not found, or `repo list` fails or does not answer within 5 seconds, THEN `init` prints nothing about Orca and exits as before.
- S6 (Q4) WHEN `repo add` exits non-zero THEN `init` prints a warning with the command to retry and exits 0; WHEN only the `repo set` call fails THEN the project is still added and the warning is the one `workspace start` prints.
- S7 (Q6) WHEN `init` runs twice and the first run added the project THEN the second run asks nothing (S3).
- S8 (Q1) WHEN the setup wizard is active THEN the question goes through the wizard's confirm step, as the credentials binding does, and not as a second prompt, and the summary (`initSummary` in `src/core/cli/wizard.go`) says the project will be added to Orca, because that write is outside the project root.
- S9 (Q3) WHEN the root is not the top level of a git repository (no repository, or a subdirectory of one) THEN `init` asks nothing and prints nothing about Orca.
- S10 (Q1) WHEN `init` runs in a linked worktree THEN the question names the main checkout, the folder Orca registers a project by, and not the worktree.
- S11 (Q5) WHEN `workspace start` runs with an unregistered project THEN it adds it as before: the same three calls in the same order, the same line `added <main> to Orca`, and the existing `workspace start` tests pass unchanged.
- S12 (Q1) WHEN `qrtx init --help` runs THEN the usage text names the Orca offer.

## Decisions

- D1 Ask on a terminal, suggest otherwise. Rejected: register automatically, because the user chose to be asked and Orca's registry is theirs.
- D2 Only `init` offers it. Rejected: `install`, because it installs skills for tools across projects and has no project root; and `update`, because it would ask again for every project it refreshes.
- D3 The registration is one function, `OrcaRegister(cli, main, probe, out, warn)`, taken out of `OrcaStart.register` and called by both commands; the `repo list` probe's time limit is its parameter, so `workspace start` passes `orcaCallTimeout` as before and `init` passes 5 seconds (D5). Rejected: a second implementation in `init`, because the two would drift, and the `workspace start` tests already pin the sequence.
- D4 `init` registers a project only when its root is the top level of a git repository (the root equals `git rev-parse --show-toplevel`, the check `PlanOrcaStart` makes), with `--kind git` as `workspace start` does. Rejected: `--kind folder` for any other root, a subdirectory of a repository included, because a folder project is the multi-repo case that `docs/orca.md` says to set up by hand in Orca's app.
- D5 A 5-second limit on the `repo list` probe of `init`, and the 30-second `orcaCallTimeout` for the add. Rejected: the 30 seconds for the probe, because a stuck Orca must not hold a setup command for half a minute.
- D6 `init` does not open Orca. Rejected: waiting for the app as `workspace start` does, because `init` must work for people who do not use Orca at all; a stopped Orca means no offer.
- D7 No state is kept about the answer. Rejected: remembering a "no" in `.sdd.yaml`, because `init` runs rarely and a stored refusal would hide the offer for good.
- D8 The workspace hub (`workspace-constitution-hub`, `docs/workspace-lock.md`) is not mapped here. Rejected: doing it in this change, because `docs/orca.md` and `workspace import-orca` already cover the multi-repo task folder from Orca's side and the qrtx side needs its own design.

## Risks

- Moving the body of `register` breaks `workspace start` → S11 and the existing tests in `src/core/orca_start_test.go` run unchanged after the move, and the move is its own task with its own check before `init` uses it.
- Orca's answer shape changes → the parse is the one `register` has (`repos[].path` of the `result`), an unreadable answer counts as "not answering" (S5).
- `init` runs inside a test suite or CI on a machine with Orca → there is no terminal there (S4), and the tests point the CLI at a fake.
- PRs: one for the change.

Deploy: n/a (a prompt in a local command and a function moved inside one package; nothing persists in qrtx).

Rollback: n/a (nothing persists in qrtx; a project added to Orca is removed with `orca repo hide`).

## Observed

- `src/core/orca_start.go:532-560` `(s *OrcaStart) register(cli, out, warn)` runs `repo list` (`orcaCallTimeout`), reads `repos[].path`, compares `canonicalRoot(path)` with `s.Main`, then runs `s.repoAddArgs()` (`repo add --path <main> --kind git`) and `s.repoShowArgs()` (`repo set --repo path:<main> --external-worktree-visibility show`), printing `added <main> to Orca`; a failed `repo set` is a warning.
- `src/core/orca_start.go:35-60` `PlanOrcaStart` sets `s.Main = canonicalRoot(list[0].Path)` from `listWorktrees`, so Orca registers the main checkout, not a linked worktree.
- `src/core/orca_cli.go` `findOrcaCLI()` (`orca`, `orca-ide` on Linux, the macOS bundle) and `runOrca(cli, timeout, args...)`, which adds `--json` and returns the answer's `result`.
- `src/core/orca_start_test.go:39` `newFakeOrca(t, root)` points `OrcaBundleCLI` at a script that answers each verb from a file; `f.answer(verb, result)`.
- `src/core/cli/setup.go:901` `runInit(args, stdout, stderr)`; the confirm pattern is at `src/core/cli/setup.go:255-270` (`--yes`, the active wizard, `isTerminal()` with `ask(...)`, else `errors.New(noTerminal)`); `isTerminal`, `promptIn` and `promptReader` are vars that tests replace (`src/core/cli/setup_picker_test.go:25`).
- `src/core/cli/wizard.go:486` `initSummary(root, args, res)` lists what `init` will write; `src/core/cli/cli.go:36` `initUsage` has no `--yes` of its own.
- `docs/orca.md` "Start a change with `qrtx workspace start`" says the command adds the repository on first use and that "You run it yourself"; "Organise several repositories as one project" is the by-hand multi-repo route.
- `orca repo list --json` (run here) answers `{"ok":true,"result":{"repos":[{"id":…,"path":…,"kind":"folder"|"git",…}]}}`; `mimile` is registered as a folder, `qrtx` as a git repository.

## Assumptions

- A second `repo add` of the same path is not tested; S3 is the only guard.
- Orca answers `repo list` when the app is running and fails fast when it is not.
- `init` is run from the project root, as `runInit` already requires (`RepoRoot`).

## Non-goals

- Registering anything without a yes, and any Orca change for a project that is listed.
- Registering a folder or multi-repo project, and removing or hiding projects.
- Opening or waiting for Orca.
- `install` or `update` registering projects, and mapping the workspace hub.

## Deferred

- Mapping the workspace hub (`workspace-constitution-hub`) to an Orca folder project: put it in the backlog with `qrtx tracker from-deferred --change orca-projects-repos`.

## Tasks

- [x] 1.1 `src/core/orca_start.go`: take the body of `(s *OrcaStart) register` out into `OrcaRegister(cli, main string, probe time.Duration, out, warn io.Writer) (added bool, err error)` and have `register` call it with `orcaCallTimeout`; behaviour and output stay the same. covers S11. verify: `go test ./src/core/ -run 'TestOrcaStart' -count=1`
- [x] 1.2 `src/core/orca_start.go`: add `OrcaListed(cli, main string, timeout time.Duration) (bool, error)`, which runs `repo list` and says whether `main` is there, so `init` can ask before it writes; `OrcaRegister` uses it with its `probe` limit. covers S1,S3,S5. verify: `go test ./src/core/ -run 'TestOrcaListed' -count=1` (with the fake Orca of `src/core/orca_start_test.go`, including a script that sleeps past the limit)
- [x] 1.3 `src/core/cli/setup.go`: after the work `runInit` does today, call `offerOrca(root, stdout)`: stop for a root that is not the top level of a git repository (S9), a missing CLI or a probe that fails (S5), a listed project (S3); suggest without a terminal (S4); ask through the wizard or the terminal (S1, S8, S10); on yes call `OrcaRegister` (S2); warn on failure (S6). The offer lives in `src/core/cli/setup_orca.go`, its root check in `src/core/orca_start.go` (`OrcaUnlisted`), its tests in `src/core/cli/setup_orca_test.go`; `src/core/cli/main_test.go` keeps other tests away from the real Orca, and `src/core/orca_start_test.go` holds `TestOrcaListed`. covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10. verify: `go test ./src/core/cli/ -run 'TestInitOrca' -count=1`
- [x] 1.4 `src/core/cli/wizard.go` and `src/core/cli/cli.go`: one line in `initSummary` for the Orca add, and one line in `initUsage` naming the offer. covers S8,S12. verify: `go test ./src/core/cli/ -run 'TestInitOrcaSummary|TestInitUsageOrca' -count=1`
- [x] 1.5 Docs: `docs/orca.md` (what `init` offers, next to `workspace start`), `changelog.d/orca-projects-repos.md`. verify: `go test ./src/core/ -run TestOrcaDocs -count=1` and the changelog check script with `--check`

## Validate

- [x] V1.1 `go test ./src/core/ -run 'TestOrcaStart|TestOrcaListed' -count=1` covers S1,S3,S5,S11
- [x] V1.2 `go test ./src/core/cli/ -run 'TestInitOrca|TestInitUsageOrca' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S12
- [x] V1.3 manual: in a scratch git repository that Orca does not list, run `qrtx init` on a terminal and answer n, then y, and check `orca repo list` after each; run it again covers S2,S7

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, finished with `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name one test pattern each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → one file per edit, tests in separate calls.
- C5 Rule 5: Long test runs go in the background → every test here is a targeted `-run`; the whole-tree run goes in the background.
- C6 Rule 7: One go-ahead per change between plan and PR → one go-ahead after this plan.
- C7 Rule 8: Credentials are saved by reference, never by value → the change handles no credential; Orca is called through its local CLI only.
- C8 Rule 9: Sync the base before the PR → the branch is cut from `origin/main` and synced before the PR.
- C9 Rule 6: Leave no empty or useless folders → the change creates no folder beyond its own; the worktree it is built in is removed by `qrtx change cleanup` after the merge.

## Review

- R1 D3,D5,S11 `register` probes with `orcaCallTimeout`, so `init` could not get its 5 seconds from the same function → D3 makes the probe limit a parameter; `workspace start` passes the old value, tasks 1.1 and 1.2 say so.
- R2 D4,S9,S1 "git project" was defined two ways (a `.git` folder, or any directory in a repository) while `PlanOrcaStart` needs the repository top level → D4, S1 and S9 now say the root equals `git rev-parse --show-toplevel`.
- R3 RB `orca repo hide` unverified → not a conflict because the Orca help lists `repo hide` ("Hide a project from Orca's sidebar"); it hides and does not delete, and the Rollback line says so.
- R4 `register` parse of `repos[].path` of the result against S5 → not a conflict because they agree.
- R5 hint `.claude/skills` sites (`skills_refresh.go`, `update.go`, `docs_workflow.go`, `projects.go`, `cli.go`, `wizard.go`) → not a conflict because the change writes nothing under `.claude`; S8 and S12 add one line each to `initSummary` and `initUsage`.
- R6 hint `sdd/changes` sites (`change.go`, `compact.go`, `evidence.go`, `rotate.go`, `tracker.go`, `diffcheck.go`, the bench scripts) → not a conflict because the change touches no change folder.
- R8 D8 hint: the bench scripts (`scripts/buildbench`, `editguardcount`, `rotationbench`, `telemetrybench`) and 28 more sites use `.claude/skills`, `sdd/changes` and `CLAUDE_CONFIG_DIR`; do they read or write what this change touches, and does D8 hold when they run → not a conflict because the change writes none of those paths: it calls the Orca CLI and prints, and D8 only says the workspace hub is left alone, which no script depends on.
- R7 hint `CLAUDE_CONFIG_DIR` sites (`install.go` and the bench scripts) → not a conflict because the change reads no Claude config dir, and D2 leaves `install` alone.

## Gaps

- G1 Gaps nothing tests the probe limit of 5 seconds (S5) → applied: task 1.2 names a fake CLI script that sleeps past the limit.
- G2 Oversights `workspace start` could print a different line if the move changes the output → applied: S11 and task 1.1 keep the existing `TestOrcaStart` tests unchanged as the check.
- G3 Opportunities offering the same from `workspace start --dry-run` or from `update` → deferred: Non-goals; one place to ask is enough.
- G4 Oversights a project registered as a folder (the multi-repo case) is seen as "not listed" by a git check → none: `init` asks only at a repository top level and the folder case is the by-hand route of `docs/orca.md`.
