```change
name: update-runs-install-check
status: complete
packages: []
issues: ["kaneo:bkx7itrolporcrg015o6dh5d"]
```

## Why

`qrtx update` now refreshes a complete global Claude Code install by running the same code as `qrtx install`, but it never says whether the result is whole: a part that `install` could not make right (a hook count that stays short, a missing permission rule, a stale skill) goes unnoticed until the user runs `qrtx install --check` by hand. The user asked that `update` run that check too, so one command both refreshes and proves the install.

## User request

{: id="user-request"}
"would be awesome if the update check the install --check as well". The user then chose: plan it as a small second change, implement and archive it on the same branch (`one-update`) and push to the open PR 229; a failing check makes the global install step fail.

Tracker: `kaneo:bkx7itrolporcrg015o6dh5d`

## Acceptance

- After `qrtx update` refreshes a complete global install, its global install line says the install was checked and found whole (`global install: updated hooks, checked (<dir>)` or `global install: unchanged, checked (<dir>)`), and `qrtx install --check` run afterwards agrees.
- When the check finds a part missing or stale, the global install line names each such part and `qrtx install --check`, the run exits non-zero, and the project and plugin steps still run.
- A config dir that is left alone, a temporary build and `--dry-run` run no check and change nothing, as before.

## Requirements

- Q1 `qrtx update` SHALL run the check that `qrtx install --check` runs after it refreshes a complete global install, and SHALL report the outcome on the global install line.
- Q2 A failed check, or a check that cannot read the install, SHALL fail the global install step without stopping the later steps.
- Q3 The check SHALL NOT run, and the config dir SHALL stay as it was, when the step is left alone, skipped for a temporary build, or run with `--dry-run`; the check SHALL write nothing.

## Scenarios

- S1 (Q1) WHEN `qrtx update` refreshes a complete install with five of six sync hooks THEN the line reads `global install: updated hooks, checked (<dir>)`, a second run reads `global install: unchanged, checked (<dir>)`, and `qrtx install --check` exits 0.
- S2 (Q2) WHEN the check after the refresh reports a part as missing or stale THEN the line reads `global install: failed: still not whole after the update: <part> <state>[, ...]; run: qrtx install --check`, the project and plugin steps still run, and the exit status is non-zero.
- S3 (Q2) WHEN the check cannot read `settings.json` after the refresh (the refresh itself did not fail) THEN the global step fails with the read error on its line and the later steps still run.
- S4 (Q3) WHEN the manifest is missing, opted out or partial, the build is temporary, or `--dry-run` is passed THEN no check runs and every file under the config dir is byte-identical to before.

## Decisions

- D1 The check is `install.CheckClaude` called in the same process with the manifest's `PlanWrites` and the hook command `installGlobal` used, the same inputs `qrtx install --check` uses. Rejected: starting `qrtx install --check` as a child, because the step then depends on whichever `qrtx` is on PATH and costs a process for what is one function call.
- D2 A failing check fails the global step (exit non-zero), as the user chose. Rejected: only printing a line, because a half-installed result would then exit 0.
- D3 No check in `--dry-run`. Rejected: checking the unchanged config dir, because it would report as broken the very parts the real run is about to repair.
- D4 The check runs after every refresh, also when the refresh changed nothing. Rejected: checking only after a change, because a second run is exactly where a problem the refresh cannot fix should surface.
- D5 An edited skill still counts as whole, as in `install --check`. Rejected: failing on it, because the user's edit is kept on purpose.

## Risks

- A check that is stricter than the refresh makes `update` exit non-zero for something the user chose, such as a removed permission rule → the check is the one `install --check` already runs, so the two agree, and the failure line names the part and the command that repeats it.
- A seam is needed to make the check fail in a test → one package variable in `src/core/cli/update.go` that defaults to `install.CheckClaude`.

PRs: one for the change (the same pull request as `one-update-command`, branch `one-update`)

Deploy: n/a (one binary; the check only reads the config dir).

Rollback: n/a (revert the commit; the check writes nothing).

## Observed

- `src/core/cli/update.go`: `updateGlobal` reads the manifest, skips unless `state.HoldsAll()`, skips a temporary build with `refusesTempBuild`, sets `env.PlanWrites = state.PlanWrites`, calls `installGlobal(env, dry, stderr)` and prints one line: `unchanged`, `would update ...` or `updated ...` plus a second line when hooks changed. It returns true when the step failed.
- `src/core/cli/install.go`: `runInstall --check` reads the manifest's `PlanWrites` into `env.PlanWrites`, calls `install.CheckClaude(env)`, prints the items and returns an error when `ok` is false; `installGlobal` replaces `env.QrtxCmd` with `hookCommand()` on a copy of `env` when not a dry run.
- `src/core/install/install.go`: `CheckClaude(env) (items, ok, err)` reports skills (`ok`, `edited` and `linked` are fine), hooks (`have` of `want`), permissions and the block, and writes nothing.
- Tests that exist: `TestUpdateGlobalInstall`, `TestUpdateBinaryStep` and `TestUpdateDryRun` in `src/core/cli/update_test.go` pin the present lines `global install: updated hooks`, `global install: unchanged`, `would update hooks` and `left alone`.
- `TestMain` in `src/core/cli/main_test.go` points `CLAUDE_CONFIG_DIR` at a temporary directory, and a full-suite run showed an earlier test leaves a complete install there, so a test of the global step sets its own config dir.

- `docs/config.md` holds the `qrtx update` section that describes the global install step (written by `one-update-command`), and `changelog.d/one-update-command.md` is that change's fragment.
- Process commands the tasks name: `qrtx change finish-apply`, `/sdd-archive`, `qrtx change sync-base`, `gh auth switch -u millerscout`, `scripts/changelog-collect.sh --check`.

## Assumptions

- The user's go-ahead covers this change: same branch, same PR (229), push to it; no merge.
- `install --check` text is not changed; only `update` gains the call.

## Non-goals

- Making `update` repair a part the refresh cannot repair, or refreshing a partial install (`update-partial-install` stays deferred in `one-update-command`).
- Running the check for the partial, opted-out or missing-manifest cases.

## Deferred

- `update-partial-install`: see `one-update-command`.

## Tasks

### Phase check-after-refresh
{: id="phase-01" status="accepted" file="phases/01-check-after-refresh.md"}

## Validate

- [ ] V1.1 `go test ./src/core/cli -run 'TestUpdateInstallCheck|TestUpdateGlobalInstall|TestUpdateDryRun' -count=1` covers S1,S2,S3,S4

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, written with `/sdd-propose` and passed through `finish-propose` before any code changes.
- C2 Rule 2: plan, code and archive in one PR → the plan stays uncommitted until the code is ready; task 1.3 commits plan, code and archive together on `one-update` and pushes to PR 229.
- C3 Rule 3: Validate lines are targeted → V1.1 names tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool, ticks with `qrtx change tick` and runs its verify command as its own call.
- C5 Rule 7: One go-ahead per change between plan and PR → the user's choice of "same PR, new plan" is the go-ahead; the roadmap line reads `accepted`.
- C6 Rule 9: Sync the base before the PR → task 1.3 runs `qrtx change sync-base` before the push.

## Review

- R1 S2,D1 the failure text must name each part with its state and the check must see the same `QrtxCmd` the install wrote → applied: S2 names the parts, D1 and task 1.1 reuse the `hookCommand()` value after `installGlobal`.
- R2 S4,D3 a dry run must not check → applied: D3 and task 1.1 skip the check when `dry` is true.

## Gaps

- G1 Acceptance the pull request's changelog fragment from `one-update-command` describes `update` without the check → applied: task 1.2 adds one sentence to `changelog.d/one-update-command.md` and the `qrtx update` section of `docs/config.md`.
- G2 Tasks the three existing tests that pin the old line text keep passing because the new text only adds `, checked` after the parts → none: the tests match by prefix.
