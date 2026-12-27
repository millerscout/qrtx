```change
name: orca-surface-chat
status: complete
packages: []
issues: ["kaneo:y9v6oka6ghkd23hk559cxj5z"]
```

## Why

`qrtx workspace start` starts its Claude agent with `orca agent launch` or `orca worktree create --agent claude` and passes no `--surface`, so Orca uses the user's own setting. With that setting on terminal, the agent opens in a terminal tab, and the tab shows a bare shell when the agent does not run there (seen as `acid-collection` in Orca: a worktree whose only tab is an empty `aurora@Aurora … %` prompt). The handoff path already pins `--surface chat` (`src/core/handoff.go:643`), so the two ways qrtx starts an agent in Orca disagree. The change pins the surface on both launches, so a qrtx-started agent is always a chat and no terminal tab is opened for it.

## User request

{: id="user-request"}
In Orca, a workspace showed an empty terminal. The user asked who opened it and how to stop those opening without need. Asked outcome: add `--surface chat` to what qrtx passes to `orca worktree create` and `orca agent launch` in `qrtx workspace start` (`createArgs` and `launchArgs` in `src/core/orca_start.go`), so the agent always starts as a chat, never in a terminal tab, whatever the user's Orca setting. Add tests for the argument lists, update `docs/orca.md`, add a `changelog.d` entry. The `orca.yaml` setup script still runs in a terminal, and the `terminal` outcome stays accepted for Orca hosts that fall back.

Tracker: `kaneo:y9v6oka6ghkd23hk559cxj5z`

## Acceptance

- `qrtx workspace start <slug> --dry-run` prints an `orca agent launch` line (existing checkout) or an `orca worktree create` line (new workspace) that holds `--surface chat`.
- A real start passes `--surface chat` to Orca, so the agent opens as a chat even when the user's Orca setting is terminal.
- When Orca answers `terminal` anyway (it falls back when it cannot open a chat), the start still succeeds and the output says that a terminal was opened, so nobody wonders why there is no chat.
- Nothing else about the start changes: the checkout choice, the refusals, the prompt, the model, the single launch.

## Requirements

- Q1 `qrtx workspace start` SHALL pass `--surface chat` on every Orca call that starts the agent, in an existing checkout and in a new workspace.
- Q2 `qrtx workspace start` SHALL keep a start that Orca answers with `terminal` a success and SHALL say in its output that the agent is in a terminal.
- Q3 `qrtx workspace start` SHALL keep every other argument, refusal and output line of the start as before, apart from the terminal line of Q2.

## Scenarios

- S1 (Q1) WHEN `workspace start` starts in an existing checkout THEN the one `orca agent launch` call holds `--surface chat`.
- S2 (Q1) WHEN `workspace start` makes a new workspace THEN the one `orca worktree create` call holds `--surface chat`, next to `--agent claude` and `--setup run`.
- S3 (Q1) WHEN `workspace start --dry-run` runs THEN the printed Orca lines hold `--surface chat` for the launch or create line and no Orca call is made.
- S4 (Q2) WHEN `agent launch` answers `{"outcome":{"kind":"terminal"}}` THEN the command exits 0, makes no second launch, and prints `started Claude in <checkout> (branch <slug>)` followed by a line saying it opened in a terminal, not a chat.
- S5 (Q2) WHEN `worktree create` answers `launch.outcome.kind` `terminal` THEN the command exits 0 and prints the started line and the same terminal line.
- S6 (Q2) WHEN the answer is `structured` THEN the output has no terminal line, exactly as before.
- S7 (Q3) WHEN Orca refuses the call (for example an Orca too old to know `--surface`, or a chat that cannot be opened) THEN the command fails with the existing error and its `orca agent list` check line, and does not repeat the launch.
- S8 (Q3) WHEN the model is set or empty THEN `--model` appears or not exactly as before, and `--prompt` stays last in the create line and `--focus` last in the launch line.

## Decisions

- D1 Pin `--surface chat` in both `launchArgs` and `createArgs`. Rejected: leave the surface to the user's Orca setting because that setting is what opened a terminal for an agent qrtx asked for; rejected: pin `terminal` because the handoff path and the chat rename already assume a chat.
- D2 Keep `orcaLaunched.started()` accepting `terminal`. Rejected: fail on `terminal` because `--surface chat` can still fall back to a terminal (`orca agent launch --help`: "If chat becomes unavailable after creating a workspace, Orca keeps the workspace, setup and default tabs, then opens a terminal"), the agent is already running there, and failing would invite a second launch.
- D3 Say `terminal` in one extra output line only when the answer's kind is `terminal`; stay silent for `structured`. Rejected: a warning on stderr because the start did succeed and the line is information; rejected: printing nothing because the user then sees a terminal and cannot tell it from the empty shell this change is about.
- D4 No capability probe for `--surface` (no `orca ... --help` call before the start). Rejected: probing because `--surface` is already in the handoff line with no probe, the installed Orca (1.4.304) lists it for both commands, and a refusal already ends the start with the check line (S7). The docs name it as a requirement of the CLI.
- D5 Leave the `orca.yaml` setup script alone: `--setup run` still runs it in a terminal tab, which is Orca's design, not a stray shell. Rejected: `--setup skip` because a new workspace needs `bin/qrtx` built.

## Risks

- An Orca older than the `--surface` flag rejects the start → the error is Orca's own and carries the check line; the docs name `--surface` as needed (D4). The installed Orca 1.4.304 was checked with `orca agent launch --help` and `orca worktree create --help`.
- `--surface chat` is refused for an agent that cannot open as a chat → the start fails with Orca's text and nothing is retried (S7); Claude opens as a chat today, as the handoff line relies on.
- A terminal tab with the setup script's output still appears in a new workspace → expected (D5), stated in the docs so it is not mistaken for the empty shell.
- PRs: one for the change.

Deploy: n/a (a local command; nothing persists in qrtx).

Rollback: n/a (nothing persists; revert the two argument lines).

## Observed

- `src/core/orca_start.go:346` `launchArgs` builds `agent launch --agent claude --worktree path:<checkout> [--model <id>] --prompt <p> --focus`, and `:354` `createArgs` builds `worktree create --repo … --name … --branch … --base-branch … --setup run --no-parent --agent claude [--model <id>] --prompt <p>`. Neither holds `--surface`.
- `src/core/orca_start.go:450` `orcaLaunched.started()` accepts `structured` and `terminal`; `create` also accepts an old host's `agentTerminalHandle` (`:480`).
- `src/core/handoff.go:643` appends ` --surface chat` to the handoff launch line, and `src/core/cli/handoff_test.go:1262` asserts it; `docs/sync.md:106` describes it.
- `orca agent launch --help` and `orca worktree create --help` (Orca 1.4.304, run here) both list `--surface chat|terminal` with "instead of your setting".
- In the user's Orca, `orca terminal list --json` showed `acid-collection` (project `leben`, branch `octo-p0d/acid-collection`, parent the `leben` main checkout) with one terminal whose preview is a bare shell prompt, and `orca worktree list` shows no qrtx name or branch for it, so that workspace did not come from qrtx; the surface is still the one place qrtx leaves to the user's setting.
- `src/core/orca_start_test.go:39` `newFakeOrca` answers each verb from a file and records each call as `|`-joined arguments; `f.called("agent|launch|")` and `f.called("worktree|create|")` read them (`:185`, `:301`). The fake answers `agent_launch` with `structured` by default.
- `docs/orca.md:44` "Start a change with `qrtx workspace start`" does not name the surface.

## Assumptions

- Claude can open as a chat in every Orca that has `--surface` (the handoff line already relies on it).
- A user who runs `workspace start` wants a chat; the terminal outcome is a fallback, not a choice.

## Non-goals

- Fixing or closing terminals that Orca or the user opens (`acid-collection`); qrtx does not own them.
- Changing the handoff steps, which already pin the surface.
- Adding `--effort` to `workspace start` (the card `orca-launch-surface-effort` covers the handoff line).
- Probing the Orca CLI for `--surface` before starting (D4).

## Deferred

None.

## Tasks

- [x] 1.1 `src/core/orca_start.go`: add `"--surface", "chat"` to `launchArgs` (before `--prompt`) and `createArgs` (before `--prompt`); keep `--focus` last in the launch line and `--prompt` last in the create line. covers S1,S2,S3,S8. verify: `go test ./src/core/ -run 'TestOrcaStart' -count=1`
- [x] 1.2 `src/core/orca_start.go`: add `Kind` to what `launch` and `create` read from the answer, and print `Orca opened it in a terminal, not a chat` after the started line when the kind is `terminal` (`create`: `made.Launch.Outcome.Kind`). Keep the started check as is. covers S4,S5,S6,S7. verify: `go test ./src/core/ -run 'TestOrcaStart' -count=1`
- [x] 1.3 `src/core/orca_start_test.go`: assert `--surface|chat|` in the launch call (S1, S8) and the create call (S2), in the dry-run lines (S3), the terminal line for a `terminal` answer of both calls (S4, S5), none for `structured` (S6), and that a refused call fails with the check line and one call only (S7). covers S1,S2,S3,S4,S5,S6,S7,S8. verify: `go test ./src/core/ -run 'TestOrcaStart' -count=1`
- [x] 1.4 Docs: in `docs/orca.md` "Start a change with `qrtx workspace start`", one paragraph that the agent always starts as a chat (`--surface chat`, needs an Orca CLI that has the flag), that a `terminal` fallback is reported in one line, and that the setup script's terminal tab in a new workspace is expected; `changelog.d/orca-surface-chat.md`. verify: `go test ./src/core/ -run TestOrcaDocs -count=1` and the changelog check script with `--check`

## Validate

- [x] V1.1 `go test ./src/core/ -run 'TestOrcaStart' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8
- [x] V1.2 manual: `qrtx workspace start orca-surface-chat --dry-run` prints `--surface chat` on its Orca line covers S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, finished with `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks.
- C3 Rule 3: Validate lines are targeted → V1.1 names one `-run` pattern.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → one file per edit, tests in separate calls.
- C5 Rule 5: Long test runs go in the background → every test here is a targeted `-run`; a whole-tree run goes in the background.
- C6 Rule 7: One go-ahead per change between plan and PR → one go-ahead after this plan.
- C7 Rule 9: Sync the base before the PR → the branch is synced with `origin/main` before the PR.
- C8 Rule 6: Leave no empty or useless folders → the change creates no folder beyond its own; its worktree is removed after the merge.

## Review

- R1 S8,src/core/handoff.go:46 the hint expects `model` in output but that struct is the handoff payload → not a conflict because S8 is about the Orca argument list built by `launchArgs` and `createArgs`, which append `--model` only when `s.Model` is non-empty (`src/core/orca_start.go:348`), and no struct is marshalled.
- R2 A4,Q3,Q2 "nothing else changes" against the new terminal line → Q3 now says "apart from the terminal line of Q2"; A4 lists the checkout choice, refusals, prompt, model and single launch, none of which the line touches.
- R3 D2,S5,src/core/orca_start.go:480 an old host answers `agentTerminalHandle` with no `launch` object → not a conflict because that host also predates `--surface` and S7 covers its refusal; if it accepts, `made.Launch` is nil and no terminal line prints (task 1.2 reads `made.Launch` only).
- R4 K3,D5 the setup terminal tab against "never in a terminal tab" in the request → not a conflict because the request names the agent only; D5 and the docs say the setup tab stays.
- R5 C1..C8 against the nine rules → Rule 8 (credentials) is not touched; Rules 1 to 7 and 9 each have a line.

## Gaps

- G1 Tasks task 1.3 must name the dry-run path (`Commands`) because the plan's S3 reads it → none: task 1.3 already says "the dry-run lines".
- G2 Opportunities the card `orca-launch-surface-effort` (P3) also asks for `--effort` → deferred: Non-goals names it; it stays on its own card.
- G3 Oversights the sdd-propose skill text and `docs/sync.md` mention terminal outcomes → none: `docs/sync.md:106` is about the handoff, which already pins chat.
