```change
name: orca-automations
status: complete
packages: []
issues: ["kaneo:kxfx18plj8o1rs7peu888b4x"]
```

## Why

Orca can run an agent on a schedule (`orca automations create`), in an existing worktree, with a prompt, a model and an effort. qrtx has chores that only run when someone remembers: checking for a newer qrtx, a tracker outbox that did not drain, and the backlog's next ready issue. The card was filed as "low value", and the user asked to plan how qrtx integrates with Orca on this, not only to document a command. The plan is a `qrtx workspace automations` command that prints (and, on request, creates) a named set of read-only recipes for the open project. It is the next piece of the Orca integration after `workspace start` (#272), `orca.yaml` and `docs/orca.md` (#271) and the handoff steps (#273), and it follows their conventions: Orca commands live under `qrtx workspace`, the user runs them, and qrtx never starts one from a hook.

## User request

{: id="user-request"}
orca-automations: schedule qrtx sync and update --check through orca automations. `orca automations create` can run `qrtx sync` / `qrtx update --check` on a schedule. Low value now.

The user chose: "we may plan how integrate qrtx with orca on that": plan the integration, not only a docs page. The command goes in `src/core/cli/workspace.go` with its logic in a new `src/core/orca_automations.go`, built on `findOrcaCLI` and `runOrca` of `src/core/orca_cli.go`.

Re-planned on 2026-12-27 on top of `origin/main` at `5d1ee8f`, after the other Orca changes landed.

Tracker: `kaneo:kxfx18plj8o1rs7peu888b4x` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/kxfx18plj8o1rs7peu888b4x)

## Acceptance

- `qrtx workspace automations` in a project prints the `orca automations create` line for each recipe (`update`, `outbox`, `backlog`) and changes nothing.
- `qrtx workspace automations --apply` creates the recipes that Orca does not list yet, after a yes on a terminal (or `--yes`), and creates none twice.
- Every recipe is read-only: its prompt reports and never edits, commits, closes an issue or drops an outbox entry.
- The recipes run on the model and effort of `handoff_model` and `handoff_effort`, and name neither when `handoff_model` is `off` or `inherit` (S8).
- Without Orca (no CLI, or the app not answering) the print form still prints the lines, with the word `orca` for the CLI and a note on stderr that Orca was not found, exit 0; `--apply` exits non-zero and creates nothing.

## Requirements

- Q1 `qrtx workspace automations` SHALL print one create line per recipe for the open project and write nothing.
- Q2 `--apply` SHALL create a recipe only after a yes (terminal) or `--yes`, and only when no automation of that name exists.
- Q3 Recipe prompts SHALL be read-only.
- Q4 The command SHALL fail clearly, and change nothing, when Orca cannot be reached and `--apply` was asked, and when its list of automations cannot be read.
- Q5 Automations SHALL run in the project's main checkout with the model and effort qrtx names for handoffs.

## Scenarios

- S1 (Q1) WHEN `qrtx workspace automations` runs in a git project THEN stdout has three lines, one per recipe, each `<orca cli> automations create --name "qrtx <recipe> <project>" --trigger <preset> --prompt "<prompt>" --provider claude --workspace path:<main checkout> --model <id>`, and Orca is not called except to find the CLI; `<orca cli>` is what `findOrcaCLI` resolved, and the literal word `orca` when it finds none (then stderr says so and the exit code is still 0).
- S2 (Q1) WHEN `--recipe outbox` is passed THEN only that line prints; an unknown recipe name is an error that lists the three.
- S3 (Q2) WHEN `--apply` runs on a terminal and the user answers `y` THEN each recipe not in the answer of `orca automations list` is created and one line per recipe says `created` or `exists`.
- S4 (Q2) WHEN `--apply` runs twice THEN the second run creates nothing and prints `exists` for each.
- S5 (Q2) WHEN `--apply` runs without a terminal and without `--yes` THEN nothing is created and the error says to pass `--yes`.
- S6 (Q3) WHEN the prompts are read THEN none contains `commit`, `push`, `tracker close`, `--drop` or `change archive` as an instruction, and each says to report only.
- S7 (Q4) WHEN the Orca CLI is missing or `orca automations list` fails and `--apply` was passed THEN the exit code is non-zero, one line names the cause, and nothing was created.
- S8 (Q5) WHEN `handoff_model` is `off` or `inherit` THEN the lines carry no `--extra-agent-args`; WHEN `handoff_effort` is `high` and a model is named THEN each line carries `--extra-agent-args=--model <id> --effort high`; no line has a bare `--model` or `--effort` flag, which Orca rejects for a project automation (D10).
- S9 (Q1) WHEN run outside a qrtx project THEN the command exits non-zero with the usual not-a-project message.
- S10 (Q4) WHEN an entry of the list has no string `name` THEN `--apply` stops before it creates anything and says the list could not be read.
- S11 (Q1) WHEN the project is a linked worktree THEN the lines name the main checkout, which is the project Orca lists, and not the worktree.
- S12 (Q1) WHEN `qrtx workspace --help` runs THEN the usage text names `automations`.

## Decisions

- D1 A new subcommand `qrtx workspace automations`, print-only by default. Rejected: a docs page alone, because the user asked to plan the integration and the lines hold the project path, the model and the names that a page cannot fill; and a top-level `qrtx orca`, because the other Orca commands are `workspace` subcommands.
- D2 Three recipes: `update` (weekly, `qrtx update --check`), `outbox` (hourly, `qrtx tracker outbox`) and `backlog` (weekdays, `qrtx tracker next --count 3`). Rejected: scheduling `qrtx sync`, because `sync` is the per-session daemon and hook machinery, not a chore to run on a timer.
- D3 Automations run in the project's main checkout (`--workspace path:<main>`). Rejected: a new worktree per run, because three read-only chores do not need an isolated checkout and would pile up worktrees.
- D4 Recipes have no `--precheck`. Rejected: prechecks on exit codes, because `qrtx update --check` and `qrtx tracker outbox` exit 0 whether or not there is news (run here), so a precheck would never skip.
- D5 `--apply` is explicit and asks. Rejected: creating from `init`, because an automation runs agent sessions on a schedule and costs tokens each run, and `workspace start` is already "you run it yourself".
- D6 The model and effort come from `handoff_model` and `handoff_effort` (the model defaults to `DefaultHandoffModel`; the effort only with a model). Rejected: a new key, because the same cheaper model is wanted for these chores.
- D7 Recipe names are `qrtx <recipe> <project>` and existence is checked by name in the answer of `orca automations list`. Rejected: storing created ids in `.sdd.yaml`, because Orca is the one record.
- D8 `--apply` stops when any entry of the list has no string `name`. Rejected: treating it as absent, because a second creation of a recipe that exists is worse than creating none.
- D9 The command does not open Orca. Rejected: waiting for the app as `workspace start` does, because the print form needs no Orca and `--apply` can say "start Orca first".
- D10 The model and effort reach the claude CLI as one `--extra-agent-args="--model <id> --effort <lvl>"` flag. Rejected: `--model` and `--effort` flags on the create line, because Orca answers `--agent, --model and --effort need --bot; a project automation takes --provider` (run live while applying), and rejected: a `--bot` automation, because it has no `--workspace` and needs a bot the owner accepted in Orca, which is a different feature. Found while applying; the user asked for a better way that works with claude and Orca, and this was checked live: Orca stored `extraAgentArgs` as given.

## Risks

- A scheduled agent runs without a person → each prompt is read-only (S6) and says to report only; nothing is created until `--apply`.
- Hourly outbox runs cost tokens when nothing is pending → the user can pass `--recipe` to choose; the cost is not measured, and a precheck is rejected for now (D4) and Deferred until the commands have a quiet exit code.
- Orca changes the `automations create` flags or the list answer → a test reads `orca agent-context --json` when a CLI is found and checks the flags the lines use, and S10 stops on a list it cannot read.
- The shape of a listed automation was unobserved at plan time → S10 fails closed; a real entry was observed while applying (Observed) and `TestOrcaAutomationNames` now reads a trimmed copy of it.
- Every `qrtx tracker` command except `outbox` first retries the writes already queued in the outbox (`src/core/cli/tracker.go`, `drain()` before the switch), so the weekday `backlog` run may send writes that a person's session queued earlier, and adds none → the prompts still only report, the docs say so in one sentence, and `outbox` (read-only before the drain) is unaffected.
- D10's `--extra-agent-args` is stored by Orca (observed on `automations list`); a scheduled run using it was not observed → the PR body says so. `claude --effort` accepts the same levels as `HandoffEfforts` (run here).
- PRs: one for the change.

Deploy: n/a (a local command; nothing persists in qrtx).

Rollback: n/a (nothing persists in qrtx; created automations are removed with `orca automations remove`).

## Observed

- `orca automations create --help` (run here, Orca 1.4.304): `--name`, `--trigger` (presets `hourly`, `daily`, `weekdays`, `weekly`, with `--time` and `--day`, or cron), `--prompt`, `--provider`, `--workspace`, `--model`, `--effort`, `--precheck`, `--on`.
- `orca automations list --json` on this machine answers `{"ok":true,"result":{"automations":[],"items":[],"orphanCount":0}}`; no automation existed at plan time. Observed while applying: after a real create, an entry has a string `name` (the `--name` given), `id`, `enabled`, `agentId` and `extraAgentArgs`, so S10's assumption holds. `orca automations create --provider claude --model x` fails with `--agent, --model and --effort need --bot; a project automation takes --provider.` (D10); `--extra-agent-args="--model <id> --effort <lvl>"` is accepted and stored. Both test automations were removed with `orca automations remove`.
- `src/core/orca_cli.go` `findOrcaCLI()` and `runOrca(cli, timeout, args...)` (adds `--json`, returns the `result`); `src/core/orca_start.go` `orcaCallTimeout` (30 seconds) and `PlanOrcaStart`, which takes the main checkout from `listWorktrees`.
- `src/core/cli/workspace.go` `workspaceUsage` lists `import-orca` and `start`; `qrtx workspace` is where the Orca commands are.
- `qrtx update --check --quiet` and `qrtx tracker outbox` both exit 0 (`outbox empty`) when there is nothing to report, so an exit code does not mark "news".
- `qrtx tracker next --count 1` exits 0 and prints the next ready issue.
- `src/core/repoconfig.go` `HandoffModelID()`, `DefaultHandoffModel` and `HandoffEffortValue()`.
- `src/core/orca_start_test.go:39` `newFakeOrca(t, root)` and `f.answer(verb, result)`: the fake CLI this change's tests use.
- `src/core/cli/handoff_test.go` `TestChangeHandoffOrcaDrift` reads `orca agent-context --json` and checks flags, skipped without a CLI: the pattern for the drift test here.
- `docs/orca.md` has no section on automations.

## Assumptions

- Each listed automation has a string `name` that is the `--name` it was made with; S10 and D8 fail closed if not.
- A scheduled automation can use the main checkout while the user works in it; if it collides with a running session, Orca's own run history shows it.
- The prompts work with `--provider claude` and need no tracker login beyond the user's own.

## Non-goals

- Automations that edit, plan, build or archive anything.
- Event triggers (`--on "<source>.<event>"`), prechecks and per-run worktrees.
- Scheduling `qrtx sync`.
- Opening Orca, and running the command from any hook.

## Deferred

- A PR-event automation (CI failed, review requested) that wakes a session on its change: needs `--on` events and a write path; put it in the backlog with `qrtx tracker from-deferred --change orca-automations`.
- A precheck that skips a run when there is nothing to report: needs a quiet exit code in `update --check` and `tracker outbox`.

## Tasks

- [x] 1.1 `src/core/orca_automations.go`: `OrcaAutomationNames(cli)` runs `automations list` with `runOrca` and returns each `name`, or an error when an entry has none (S10); `OrcaAutomationCreate(cli, args)` runs the create. The test fixture is the answer shape above. covers S3,S4,S7,S10. verify: `go test ./src/core/ -run TestOrcaAutomationNames -count=1`
- [x] 1.2 `src/core/orca_automations.go`: the three recipes (name, trigger, prompt) and `OrcaAutomationLines(cli, main, project, model, effort)` that builds the lines; every prompt says to report only. covers S1,S2,S6,S8. verify: `go test ./src/core/ -run TestOrcaAutomationLines -count=1`
- [x] 1.3 `src/core/cli/workspace.go`: the `workspace automations [--recipe <name>] [--apply] [--yes]` subcommand and its lines in `workspaceUsage`: the main checkout as in `PlanOrcaStart` (S11), the model and effort from the config (S8), the terminal confirm of `init` for `--apply`, the failures of S5 and S7, the not-a-project error of S9. covers S1,S2,S3,S4,S5,S7,S9,S11,S12. verify: `go test ./src/core/cli/ -run TestWorkspaceAutomations -count=1`
- [x] 1.4 `src/core/cli/workspace_automations_test.go`: `TestWorkspaceAutomationsDrift` runs `orca agent-context --json` when a CLI is found and checks the flags the lines use (`name`, `trigger`, `prompt`, `provider`, `workspace`, `extra-agent-args`); skipped otherwise. covers S1. verify: `go test ./src/core/cli/ -run TestWorkspaceAutomationsDrift -count=1 -v`
- [x] 1.5 Docs: a section "Schedule chores with Orca automations" in `docs/orca.md` (the three recipes, what each prompt does, `--apply`, that qrtx never runs it from a hook), the `workspace` row of `README.md`, `changelog.d/orca-automations.md`. verify: `go test ./src/core/ -run TestOrcaDocs -count=1` and the changelog check script with `--check`

## Validate

- [x] V1.1 `go test ./src/core/ -run 'TestOrcaAutomation' -count=1` covers S1,S2,S3,S4,S6,S7,S8,S10
- [x] V1.2 `go test ./src/core/cli/ -run 'TestWorkspaceAutomations' -count=1` covers S2,S3,S4,S5,S7,S9,S11,S12
- [x] V1.3 manual: run `qrtx workspace automations`, then `--apply` on a terminal, then `orca automations list`, then `--apply` again; remove the three with `orca automations remove` covers S3,S4

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, finished with `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 name one test pattern each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → one file per edit, tests in separate calls.
- C5 Rule 5: Long test runs go in the background → every test here is a targeted `-run`; the whole-tree run goes in the background.
- C6 Rule 7: One go-ahead per change between plan and PR → one go-ahead after this plan.
- C7 Rule 8: Credentials are saved by reference, never by value → the recipes hold no credential; the prompts name commands that use the user's own login.
- C8 Rule 9: Sync the base before the PR → the branch is cut from `origin/main` and synced before the PR.
- C9 Rule 6: Leave no empty or useless folders → the change creates no folder beyond its own; the worktree it is built in is removed by `qrtx change cleanup` after the merge.

## Review

- R1 A5,S1,D9 the print form needs a CLI name when `findOrcaCLI` finds none → S1 and Acceptance print the literal `orca` then, with a note on stderr, exit 0.
- R2 A5,S1,D9 "says Orca could not be reached" against stdout holding the three lines → the note is on stderr; Acceptance now says so.
- R3 K2,D4 a precheck called Deferred and rejected → K2 says rejected for now and Deferred until a quiet exit code exists.
- R4 A4,S8,D6 the model clause against `off` and `inherit` → Acceptance names S8's exception.
- R5 Rule 6 had no C claim → C9 added.
- R6 `src/core/orca_cli.go` `findOrcaCLI` returns "" with the places it looked → covered by R1.
- R7 `src/core/cli/workspace.go` usage does not name `automations` yet → not a conflict because S12 and task 1.3 add it.
- R8 `src/core/repoconfig.go` `HandoffEffort` and `HandoffModelID` against D6 and S8 → not a conflict because they agree.
- R9 `src/core/orca_start_test.go` fake Orca → not a conflict because the plan only reuses it for tests.

## Gaps

- G1 Tasks the prompts are plain Go strings, so a later edit could add a write instruction → none: S6 and `TestOrcaAutomationLines` check every prompt for write words.
- G2 Oversights the recipes run in the main checkout while a session may edit it → none: they are read-only (S6); Assumptions records the case.
- G3 Improvements the `outbox` recipe runs hourly and may cost tokens when idle → deferred: Deferred (a precheck needs a quiet exit code); the user can pick `--recipe`.
- G4 Opportunities `--on` event automations for PR events → deferred: Deferred.
- G5 Gaps the shape of a listed automation is unobserved → applied: S10 and D8 fail closed, and Risks names it.
