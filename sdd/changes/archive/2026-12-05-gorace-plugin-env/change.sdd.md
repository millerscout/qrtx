```change
name: gorace-plugin-env
status: complete
packages: []
```

## Why

`main` fails its `race` CI job since #114. The allowlist that #114 added for plugin environments (`pluginBaseEnv` in `tracker_exec.go`) drops `GORACE`. In CI the root package's test binary re-runs itself as the fake plugin, and a race-built binary with no `GORACE=atexit_sleep_ms=0` sleeps one second at every exit. That pushes `go test -race .` past its 10 minute limit. Approach: add `GORACE` to the base set. It tunes the race detector and holds no secret.

## User request

`main` is red on the `race` job after the OIDC credentials merge (#114), and the release tag is skipped. Fix it in `tracker_exec.go` by letting `GORACE` through the plugin allowlist.

## Acceptance

- `go test -race ./...` in CI (the `race` job) finishes inside its limit and `TestTrackerExec/plugin_reports_its_own_deadline` passes again.
- A plugin whose host has no `token_command` binding still does not see `GODEBUG`, `GOFLAGS`, `ACTIONS_ID_TOKEN_REQUEST_TOKEN` or any other variable that is not allowlisted (a `token_command` host keeps the full environment, as documented).
- `docs/tracker-protocol.md` and CHANGELOG list `GORACE` in the plugin allowlist.

## Requirements

- Q1 Core SHALL pass `GORACE` to a plugin by default and, for a host with no `token_command` binding, SHALL keep every other variable outside the allowlist hidden from it.

## Scenarios

- S1 (Q1) WHEN core's environment holds `GORACE`, `GODEBUG`, `GOFLAGS` and no host is bound with `token_command` THEN a plugin sees `GORACE` and neither of the other two.
- S2 (Q1) WHEN the root package is tested with `-race` THEN a plugin process built with `-race` exits without the one second sleep, so `TestTrackerExec` passes.

## Decisions

- D1 Allow `GORACE` in `pluginBaseEnv`. Rejected: set `GORACE` only inside the tests, because the test binary is started by core's `runPlugin` and any test that starts a plugin would have to remember it. Rejected: allow every `GO*` variable, because `GODEBUG` and `GOFLAGS` change runtime behaviour a plugin should not inherit.

## Risks

- A user sets `GORACE` to something unusual → it only affects race-built binaries, and a plugin built with `-race` is a developer's own build.

Deploy: n/a (one allowlist entry, nothing persists).

Rollback: n/a (revert the commit; nothing persists).

## Observed

- CI run 47494971957, job `race`, step `go test -race ./...`: `--- FAIL: TestTrackerExec/plugin_reports_its_own_deadline` with `timed out after 2s`, then `panic: test timed out after 10m0s` in package `github.com/millerscout/qrtx` (read with `gh run view 47494971957 --job 145595904146 --log-failed`). The same job fails on the run for the merge commit on `main` (47495031670), and the `release-tag` run after it was skipped.
- `tracker_exec.go:496-510` `pluginBaseEnv` lists `PATH`, `HOME`, proxy variables and the `XDG_`, `LC_`, `SSL_CERT_`, `QRTX_` prefixes; it has no `GORACE`.
- The writer session that applied #114 reproduced the slowdown locally with targeted `-race` runs and measured the one second exit sleep; its fix is commit `d4bc33a` on `plan-credentials-federated`.

## Assumptions

- None: `.github/workflows/ci.yml:74` sets `GORACE: atexit_sleep_ms=0` for the `race` job (read in this plan).

## Non-goals

- Changing any other allowlist rule, `env_allow`, or the OIDC code.

## Tasks

- [x] 1.1 In `tracker_exec.go` add `GORACE` to the `case` list of `pluginBaseEnv`, update its doc comment to name the race-detector setting, and add `tracker_goenv_test.go` with `TestPluginEnvGoRace`. Add `GORACE` to the allowlist lists in `docs/tracker-protocol.md` and the CHANGELOG entry. verify: `go test . -run 'TestPluginEnvGoRace|TestPluginEnv'` passes; covers S1
{: id="task-1"}
- [x] 1.2 Run the race check in the background. verify: `go test -race . -run TestTrackerExec` passes; covers S2
{: id="task-1"}

## Validate

- [x] V1.1 `go test . -run 'TestPluginEnvGoRace|TestPluginEnv'` covers S1
- [x] V1.2 `go test -race . -run 'TestTrackerExec'` covers S2

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned here before the code.
- C2 Rule 2: archive in the implementing PR → task 1.1's PR also archives the change.
- C3 Rule 3: Validate lines are targeted → both lines use `-run` filters.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → the edit and each test run are separate commands.
- C5 Rule 5: Long test runs go in the background → the `-race` run goes in the background.

## Review

- R1 Q1,S1 hidden-variable promise broken by the `token_command` full-environment branch → Q1, S1 and Acceptance scoped to hosts with no `token_command`.
- R2 Acceptance the CI job runs `go test -race ./...` → Acceptance names `./...`.
- R3 ci.yml:74 packet excerpt stale → not a conflict because the plan cites the file's own line 74.
- R4 D1 GORACE reaches a race-built plugin → not a conflict because `pluginEnviron` filters through `pluginBaseEnv`.
- R5 Q1 GODEBUG and GOFLAGS stay hidden on the default path → not a conflict (see R1 for the exception).
- R6 existing tests asserting GORACE hidden → not a conflict because none exist.
- R7 docs and CHANGELOG list the allowlist → task 1.1 adds `GORACE` to `docs/tracker-protocol.md` and the CHANGELOG.
- R8 `pluginBaseEnv` doc comment → task 1.1 updates it.
- R9 C1 rule 1 planning first → not a conflict because the plan directory exists before any code.
- R10 C2 rule 2 archive → not a conflict because the change is archived in the implementing PR.
- R11 C3 rule 3 targeted lines → not a conflict because both Validate lines use `-run`.
- R12 C4 rule 4 Edit tool → not a conflict because edits and test runs are separate commands.
- R13 C5 rule 5 background → not a conflict because the `-race` run goes in the background.
- R14 K1 risk → not a conflict because only the race runtime reads `GORACE`.
- R15 S2 race exit → not a conflict because the plugin reads `GORACE` from the environment core passes.
- R16 DP,RB deploy and rollback → not a conflict because nothing persists.
