```change
name: handoff-session-model
status: complete
packages: []
issues: ["kaneo:vasphrwr0b2olqp08xjodiq8"]
```

## Why

`qrtx change handoff` starts the next session (the build session after a plan, the validate session after a build) but names no model, so the started session runs on the starting session's model. On 2026-12-21 a build session started on Fable and had to be corrected ("should be sonnet"). PR #242 listed this under "Open". The fix is to have the command name a model, Sonnet unless the project says otherwise, in every way it starts a session.

## User request

{: id="user-request"}
Make `qrtx change handoff` (in `src/core/handoff.go`) and the in-app steps and launch lines it prints for starting the build and validate sessions pass a model: Sonnet by default for both roles, configurable in `.sdd.yaml` (`handoff_model`). Today the steps pass no model, so a started session inherits the starting session's model (for example Fable). Decided by the user on 2026-12-21: both roles on Sonnet.

Tracker: `kaneo:vasphrwr0b2olqp08xjodiq8`.

## Acceptance

- With no setting, `qrtx change handoff` (build or `--role validate`) names `claude-sonnet-5-5` in the `claude` and `orca` launch lines, in the in-app start step when the in-app steps are on, and in `--json` as `model`.
- `handoff_model: <id>` in `.sdd.yaml` replaces that id in all three; `handoff_model: off` (or `inherit`) brings back today's output exactly, with no model anywhere.
- A malformed value never breaks the command or reaches a shell: the default is used.
- The handoff file, the prompts, the rotation lines and every other step are unchanged.

## Requirements

- Q1 `change handoff` SHALL name the handoff model in the in-app start step, the launch lines and the JSON, for both roles, Sonnet when `handoff_model` is unset.
- Q2 `handoff_model` SHALL replace the default, and `off` or `inherit` SHALL switch the model out of every place it appears.
- Q3 A `handoff_model` value that is not one plain model id SHALL leave the config loadable and the default in force, and SHALL never be placed in a launch line.
- Q4 `change handoff` SHALL leave what it did before the change alone: the handoff file, the prompts, the JSON keys other than `model`, and the other app steps.

## Scenarios

- S1 (Q1) WHEN `.sdd.yaml` has no `handoff_model` and `change handoff` runs for the build role and for `--role validate` THEN the text output and `--json` name `claude-sonnet-5-5`, each launch line holds `--model` and that id, and (with `handoff_in_app: true` inside the desktop app) step 1 names it.
- S2 (Q2) WHEN `handoff_model: claude-haiku-5-5` is set THEN the id is that one in the launch lines, the in-app step and the JSON.
- S3 (Q2) WHEN `handoff_model` is `off` or `inherit` in any case THEN the output has no `--model`, no model in step 1 and no `model` key in `--json` (same keys as before), and equals the output before this change.
- S4 (Q3) WHEN the value is a list, a map, empty, or holds a space, a quote, `;` or `$` THEN `LoadRepoConfig` succeeds, the default id is used, and the odd text appears nowhere in the output.
- S5 (Q4) WHEN the setting changes between runs THEN `handoff.md` is byte-identical whatever `handoff_model` is (the file holds no model) and keeps its Notes, and the prompt, the other app steps and the other JSON keys are unchanged.
- S6 (Q3) WHEN `LoadRepoConfig` fails (unparseable YAML) THEN `change handoff` still prints and the default model is named, as in S1; only an explicit `off` or `inherit` removes it.

## Decisions

- D1 One key, `handoff_model`, for both roles. Rejected: a key per role, because the user chose Sonnet for both and a second key can be added when a role needs another model.
- D2 The default is the full id `claude-sonnet-5-5`, held in one constant. Rejected: the alias `sonnet`, because the session tool asks for a model id and the Orca launcher takes a provider model id; the id goes stale when Sonnet moves on, so the config key and the one constant are the fix.
- D3 The model applies whether or not `handoff_in_app` is on, so it reaches the launch lines too. Rejected: the in-app step only, because the launch lines are the other way a build session starts and the Fable mistake can happen there.
- D4 `off` and `inherit` opt out. Rejected: treating an empty value as the opt-out, because an empty `handoff_model:` is also what a half-edited file looks like and should keep the safe default.
- D5 A bad value, or a config that fails to load, falls back to the default and the command goes on. Rejected: failing, because `handoff_in_app` and the other keys never fail the load and a handoff run at a ceiling must not stop on a typo; and dropping the model when the config is unreadable, because that is the Fable mistake again.
- D7 `Handoff.Model` is `omitempty`, so `off` leaves the JSON with the keys it has today. `WriteHandoffRole` resolves the model once and passes it to `handoffAppSteps` and `handoffLaunch`, which put `--model <id>` before the prompt. Rejected: each helper reading the config itself, because `handoffLaunch` has no repo root and a second read could disagree with the first.
- D6 No skill text changes. The skills already say to follow what `change handoff` prints, so the model rides in that output. Rejected: naming a model in the skills, because it would go stale and bypass the config key.

## Risks

- The id goes stale when a newer Sonnet ships → one constant and one config key; the docs say so.
- A session started from a model below Sonnet (Haiku): the app starts a model no higher than the caller's, so the successor runs on the caller's model → accepted, the same as today.
- Orca or `claude` rejects an unknown id → the launch lines are only for when the session could not be started, and `off` brings back the old lines.
- PRs: one for the change

Deploy: n/a (the command prints text; no data moves, nothing persists)

Rollback: n/a (nothing persists; revert the commit, or set `handoff_model: off`)

## Observed

- `src/core/handoff.go:120` `handoffAppSteps(slug, folder, prompt)` builds step 1 for `mcp__ccd_session__start_session` with `use_worktree`, `context` and the prompt, and no `model`.
- `src/core/handoff.go:298` `handoffLaunch(worktree, prompt)` builds `claude "<prompt>"` and `orca agent launch --agent claude ...` with no model flag.
- `src/core/handoff.go:190` and `:194` are the one place both are called, inside `WriteHandoffRole`, which both roles share; the in-app block is only set when `handoff_in_app` is on and `CLAUDE_CODE_ENTRYPOINT=claude-desktop`.
- `src/core/repoconfig.go:64` `HandoffInApp yaml.Node` and `HandoffInAppOn()` at `:228` read a key as a node so that no value fails the load; `handoff_model` follows the same way.
- `claude --help` lists `--model <model>`; `orca agent launch --help` lists `--model <id>`; the `mcp__ccd_session__start_session` tool schema has an optional `model` field for a "fresh" session ("a cheaper model id ... same family or cheaper than yours; anything higher is ignored"), so step 1 can pass it.
- `src/core/handoff.go:141` reads a failed `LoadRepoConfig` as "in-app off"; the model must not follow that and drop out.
- PR #242 "Open": "The steps pass no `model`, so a started session inherits the starting session's model."
- Tests that touch this: `src/core/cli/handoff_test.go` (`TestChangeHandoff`, helper `handoffProject`), `src/core/cli/rotation_test.go:735` (`TestRotationHandoffInApp`), `src/core/repoconfig_test.go:66` (`TestRepoConfigHandoffInApp`).
- `docs/config.md:21` is the row for `handoff_in_app`; `docs/sync.md:98-100` describes the in-app steps.

## Assumptions

- `claude-sonnet-5-5` is the id the user means by "Sonnet" today (it is the current Sonnet id).
- Validate runs on the same model as build, as the user decided.
- The app and both CLIs accept a full model id.

## Non-goals

- A model per role, or a model chosen from the change's size.
- Changing the effort of a started session.
- Pinning the model of sessions the user starts by hand.

## Deferred

- None.

## Tasks

- [x] 1.1 `src/core/repoconfig.go`: add `DefaultHandoffModel = "claude-sonnet-5-5"`, a `HandoffModel yaml.Node` field and `(RepoConfig).HandoffModelID() string` (default when unset or bad, empty string for `off` or `inherit`). covers S1,S2,S3,S4. verify: `go test ./src/core/ -run TestRepoConfigHandoffModel -count=1`
- [x] 1.2 `src/core/handoff.go` and its test `src/core/cli/handoff_test.go`: add `Model string` (`json:"model,omitempty"`) to `Handoff`; set it in `WriteHandoffRole` from the config (default when the config cannot be read); pass it to `handoffAppSteps` (step 1 says to pass `model <id>`) and `handoffLaunch` (`claude --model <id> "<prompt>"` and orca `--model <id>` before `--prompt`, quoted with `shellQuote`). covers S1,S2,S3,S5,S6. verify: `go test ./src/core/cli/ -run TestChangeHandoffModel -count=1`
- [x] 1.3 `src/core/cli/cli.go`: print a `Model: <id>` line in the text output when it is set. covers S1,S3. verify: `go test ./src/core/cli/ -run TestChangeHandoffModel -count=1`
- [x] 1.4 Docs: a `handoff_model` row in `docs/config.md`, a paragraph in `docs/sync.md` after the in-app steps, the `change handoff` row in `README.md`, and `changelog.d/handoff-session-model.md`. verify: `go test ./src/core/skills/ -run TestSkillsHandoffToggle -count=1` and `grep -c handoff_model docs/config.md docs/sync.md` prints a count above 0 for each

## Validate

- [x] V1.1 `go test ./src/core/ -run TestRepoConfigHandoffModel -count=1` covers S1,S2,S3,S4
- [x] V1.2 `go test ./src/core/cli/ -run TestChangeHandoffModel -count=1` covers S1,S2,S3,S5,S6
- [x] V1.3 `go test ./src/core/cli/ -run 'TestChangeHandoff$|TestRotationHandoffInApp' -count=1` covers S5

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, finished with `finish-propose` before any code.
- C2 Rule 2: plan, code and archive in one PR → PRs line in Risks; the archive is committed with the code.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 each name one test with `-run`.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → the tasks are edited one file at a time and verified in separate calls.
- C5 Rule 7: One go-ahead per change between plan and PR → one go-ahead after this plan.
- C6 Rule 9: Sync the base before the PR → task flow ends with the base sync; the branch is cut from `origin/main` v0.11.61.

## Review

- R1 S1,D5,Q3 an unreadable config would drop the model, as it does for in-app, against A3 → added S6, amended D5, task 1.2 resolves the default on a load error.
- R2 hint orca/claude `--model` flags → not a conflict because both flags exist; D7 and task 1.2 put `--model` before the prompt.
- R3 A1,S1,K2 whether `start_session` takes a model → not a conflict because its schema has an optional `model` for fresh sessions (Observed); K2 already covers the cap.
- R4 A2,S3 `--json` must keep its keys when off → D7 makes the field `omitempty`; S3 says same keys as before.
- R5 A1 the in-app step is conditional on `handoff_in_app` → A1 reworded.
- R6 S5 wording, and `handoff.md` never holds the model → S5 reworded to byte-identical.

## Gaps

- G1 Tasks a test for the exact launch-line text may be brittle against the orca path → none: the test checks `--model` and the id with `Contains`, as `TestChangeHandoff` does for other lines.
- G2 Docs `docs/sync.md` shows the step text → applied: task 1.4 already lists `docs/sync.md`; it must show the new step 1 wording.
- G3 Scope a per-role model or effort → deferred: Non-goals.
