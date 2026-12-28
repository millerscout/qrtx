```change
name: orca-cli-contract-test
status: complete
packages: []
issues: ["kaneo:k28xr2btw1dol40fe2yqsshf"]
```

## Why

Every Orca path in qrtx (`workspace start`, `change handoff`, `change chain`, `change cleanup`, `init`) passes flags to the Orca CLI that nothing checks against Orca itself. The tests use a fake CLI, so a renamed or dropped flag (`--surface`, `--agent`, `--model`, `--effort`) shows up only when a user runs it. A contract test reads Orca's own help and fails when a flag qrtx passes is gone, and skips when Orca is not installed.

The tracker note says to parse the top-level `orca --help`. The installed Orca shows that is not enough: the top-level help omits `--surface` for `agent launch` (see Observed), while `orca agent launch --help` lists it. So the test reads both sources.

## User request

{: id="user-request"}
orca-cli-contract-test: parse orca --help and fail on flag drift (--surface, --agent, --model, --effort), skipped when Orca is absent

Orca 1.4.304 per-command help fails; the top-level help is the reference (docs/orca.md). Guards every Orca path.

Tracker: `kaneo:k28xr2btw1dol40fe2yqsshf` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/k28xr2btw1dol40fe2yqsshf)

## Acceptance

- `go test ./src/core -run TestOrcaCLIContract` fails and names the command and the flag when a flag that qrtx passes to Orca is missing from Orca's help.
- It passes against the installed Orca 1.4.304 for every flag qrtx passes, `--surface` included.
- It skips, with a message, and does not fail when no Orca CLI is found.
- It runs help only: it starts no agent, makes no workspace and changes nothing in Orca.
- `docs/orca.md` says what Orca's help really offers and names the test.

## Requirements

- Q1 The contract test SHALL fail, naming the Orca command and the flag, when a flag qrtx passes is in neither Orca's top-level help nor that command's own help.
- Q2 The contract test SHALL skip when no Orca CLI is found.
- Q3 The contract test SHALL call Orca with help requests only.
- Q4 The flags checked SHALL come from the argument builders qrtx runs, so a flag added to a builder is checked without editing the test; the commands qrtx calls with literal arguments, and the ones it only prints (`worktree set`, `automations create`), are in a table in the test.
- Q5 The contract test SHALL not fail when Orca's help is readable and every flag is present, whatever else the help lists.

## Scenarios

- S1 (Q1) WHEN the help of `agent launch` lacks `--surface` THEN the failure names `agent launch` and `--surface`.
- S2 (Q1) WHEN a flag is only in the command's own help and not in the top-level help THEN the test passes.
- S3 (Q2) WHEN `findOrcaCLI` finds no CLI THEN the test is skipped with a message and does not fail.
- S4 (Q3) WHEN the test runs against a recording fake CLI THEN every call it made is `--help`, `help` or the top-level help, and none is `agent launch`, `worktree create`, `worktree rm`, `chat rename` or `open`.
- S5 (Q4) WHEN a flag is added to `orcaLaunchArgs` THEN the contract checks it with no edit to the test table.
- S6 (Q5) WHEN the help lists extra flags qrtx never passes THEN the test passes.
- S7 (Q1) WHEN the installed Orca is run THEN every flag in the builders is found, `--surface` of `agent launch` and `worktree create` included.

## Decisions

- D1 A flag counts as present when it is in the top-level `orca --help` usage line for the command or in the command's own `--help` output. Rejected: the top-level help alone because it omits `--surface` for `agent launch` and `worktree create`, which are the flags the issue names first.
- D2 The flags come from the real argument builders (`orcaLaunchArgs`, `OrcaStart.launchArgs`, `OrcaStart.createArgs`, `orcaRepoAddArgs`, `orcaRepoShowArgs`), with the fixed commands (`agent list`, `chat rename`, `worktree rm`, `worktree show`, `repo list`, `status`, `open`) in a table in the test. Rejected: a hand-written list of flags because it drifts from the code it guards.
- D3 When Orca exists but a command's help cannot be read from either source, the test fails and says which command. Rejected: skipping that command because the guard would go quiet when Orca changes its help format.
- D4 The test never starts Orca (`open` is not called) and uses a short timeout for each help call. Rejected: `orca status` first because help does not need the app running.

## Risks

- A help format change in Orca breaks the parser → the failure names the command and prints the help it read, and D3 makes it loud.
- A flag that exists but is documented in neither help source fails the test although it works → the failure says so; add it to the table with a comment citing where Orca documents it.
- The test runs against whatever Orca the machine has, so CI without Orca skips it → it is a guard for a developer machine, and CI keeps the fake-CLI tests.

PRs: one for the change

Deploy: n/a (a test and a docs line; nothing persists)

Rollback: n/a (nothing persists; revert the commit)

## Observed

- `orca --version` prints `1.4.304`.
- `orca --help` line for `agent launch` reads `orca agent launch --agent <id> [--worktree <selector>] [--prompt <text>] [--model <id>] [--effort <level>] [--focus] [--json]`: no `--surface`. `orca --help | grep -n -i surface` printed nothing.
- `orca agent launch --help` prints `Usage: orca agent launch --agent <id> [--worktree <selector>] [--prompt <text>] [--model <id>] [--effort <level>] [--surface chat|terminal] [--focus] [--retry-launch <operationId>] [--json]`, and so does `orca help agent launch`.
- Per-command help works for every command qrtx calls (run from `/tmp`, each as separate words): `orca worktree rm --help` prints `Usage: orca worktree rm --worktree <selector> [--force] [--delete-branch] [--run-hooks] [--allow-failed-archive-hook] [--json]`, and `chat rename`, `agent list`, `repo add`, `repo set`, `worktree show` and `automations create` print their own `Usage:` line. An earlier check of this plan passed the command as one quoted argument by mistake and read `Unknown command` from it; that was wrong.
- The top-level `orca --help` has no usage line for `agent list`, `chat rename` or `automations`.
- `orca automations create --help` lists `--extra-agent-args=<args>` in its options list and not on its `Usage:` line, so the check also reads option lines of the command's own help (found when the first run of the test failed on it).
- `/Applications/Orca.app/Contents/Resources/app.asar.unpacked/out/cli/specs/agent-launch.js` and `worktree-create.js` list `surface` in `allowedFlags`.
- `docs/orca.md:13` says per-command help "fails with `Unknown command`" and that the top-level help lists every command with its flags: both are wrong for 1.4.304 (per-command help works, and the top-level help lacks `agent list`, `chat rename`, `automations` and `--surface`).
- qrtx's Orca calls: `src/core/orca_start.go` (`launchArgs` at 346, `createArgs` at 354, `orcaRepoAddArgs` at 334, `orcaRepoShowArgs` at 342, `repo list`, `status`, `open`, `agent list`), `src/core/handoff.go:659` (`orcaLaunchArgs`), `src/core/handoff_chain.go` (`agent list`, `chat rename`), and `worktree rm`/`worktree show` in the cleanup code.
- `findOrcaCLI` returns the CLI path or "" (`src/core/orca_cli.go:22-38`).
- Existing tests use a fake `orca` script on PATH (`src/core/cli/handoff_test.go:1231`).

## Assumptions

- A developer runs the test on a machine with Orca installed; CI skips it.
- Help calls do not need the Orca app to be running (the `agent launch --help` call above ran with the app up; not checked with it closed).
- The set of Orca commands qrtx calls is the one listed under Observed.

## Non-goals

- No check of Orca's answers (JSON shapes) or of behaviour, only of flags in help.
- No call that changes Orca state.
- No change to how qrtx runs Orca.

## Deferred

- None.

## Tasks

- [x] 1.1 Add `src/core/orca_contract_test.go`: a checker that reads the top-level help and each command's own help through `findOrcaCLI`, and a table of the fixed commands, with the flags of the argument builders added from `orcaLaunchArgs`, `OrcaStart.launchArgs`, `OrcaStart.createArgs`, `orcaRepoAddArgs` and `orcaRepoShowArgs`, plus the printed `worktree set` and `automations create`. verify: `go test ./src/core -run '^TestOrcaCLIContract$' -count=1`
- [x] 1.2 In the same file, add unit tests of the checker with a fake Orca CLI: a missing flag fails with the command and flag, a flag in either source passes, extra flags pass, no CLI skips, and only help calls are made. verify: `go test ./src/core -run '^TestOrcaContractChecker$' -count=1`
- [x] 1.3 Update `docs/orca.md` (the help paragraph at line 13, and a line naming the test) and `CHANGELOG.md`. verify: `go test ./src/core -run '^TestOrcaDocs$' -count=1`

## Validate

- [x] V1.1 `go test ./src/core -run '^TestOrcaCLIContract$' -count=1` covers S7
- [x] V1.2 `go test ./src/core -run '^TestOrcaContractChecker$' -count=1` covers S1,S2,S3,S4,S5,S6

## Constitution

- C1 Rule 1 → planned here with `/sdd-propose` before any code.
- C2 Rule 2 → plan, test and archive land in one PR (`PRs: one for the change`).
- C3 Rule 3 → Validate lines are `-run` filters on one package.
- C4 Rule 4 → edits go through the Edit tool, not chained with tests or git.
- C5 Rule 6 → the fake CLI of the unit test lives in `t.TempDir()`, so no folder is left behind.

## Review

- R1 Q4,D2 Q4 said every flag comes from a builder, but `worktree rm`, `worktree show`, `agent list`, `chat rename`, `repo list`, `status` and `open` are literal calls in the code → Q4 narrowed: builders feed the test, literal and printed commands are in a table, and a drift between table and code is a Risk of the table.
- R2 S7,V1.1 S7 needs an installed Orca, so V1.1 is skipped on a machine without it → not a conflict because S3 says that skip is the intended result and V1.2 proves the checker with a fake CLI.
- R3 D1,S2 A flag found only in the command's own help passes (`--surface`), and `agent list`, `chat rename` and `automations create` have usage only in their own help → not a conflict because D1 accepts either source and D3 fails only when neither source has the command.
- R4 packet The packet had no hints and no fresh-context reader was started (self-review only) → not a conflict because the reviewer step allows a re-read of the packet when no reader is started.

## Gaps

- G1 Tasks `worktree set` (`handoff.go:706`) and `automations create` are printed by qrtx and run by the user or agent, and no task covers their flags → applied: Q4 names them and task 1.1 adds them to the table.
- G2 Tasks CI has no Orca, so the guard never runs there → deferred: Risks says it is a developer-machine guard; a CI job with Orca is not part of this request.
- G3 Scenarios No scenario covers Orca help printing to stderr or exiting non-zero → none: D3 fails loudly with the command name, which S1's failure format already covers.
