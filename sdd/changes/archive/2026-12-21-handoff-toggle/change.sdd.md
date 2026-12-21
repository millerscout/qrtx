```change
name: handoff-toggle
status: complete
packages: []
issues: ["kaneo:wd1bprdskshb1v4t7ps7c7e4"]
```

## Why

Change `sessions-by-role` made `qrtx change handoff` print steps that start the next session from the Claude desktop app whenever `CLAUDE_CODE_ENTRYPOINT=claude-desktop`, and made the rotation lines point at those steps. Not every project wants an agent that starts and archives sessions on its own, so that behaviour must be a choice the project makes, not something the environment switches on. Chosen approach: a `handoff_in_app` key in `.sdd.yaml`, default off. Off, the handoff and the rotation lines are what they were before commit 370b088: the prompt and the launch lines, and "give the user the prompt, and stop". On, nothing changes from today.

## User request

{: id="user-request"}
Put the desktop-app handoff behind a feature toggle in `.sdd.yaml`, key `handoff_in_app` (true|false), default off. When off, `qrtx change handoff` behaves exactly as before commit 370b088: prompt and launch lines only, no `app` block and no steps, and the rotation lines keep the old ending (give the user the prompt, stop). `--role` may stay accepted. When on, today's behaviour. Agreed by the user to be a follow-up change to `sessions-by-role`, not part of its PR.

Tracker: `kaneo:wd1bprdskshb1v4t7ps7c7e4`

## Acceptance

- With `handoff_in_app` unset or false, `qrtx change handoff` prints the path, the prompt and the launch lines only, inside the desktop app too; `--json` has no `app` key.
- With it unset or false, the phase and ceiling rotation lines end "give the user the prompt it prints for a fresh session, and stop", as before 370b088.
- With `handoff_in_app: true`, the handoff and the rotation lines are what `sessions-by-role` made them.
- `--role build|validate` is accepted whatever the toggle says.
- The bundled skills read right with the toggle off, and docs, README and the changelog say how to turn it on.

## Requirements

- Q1 `qrtx change handoff` SHALL print no in-app steps and no `app` JSON key unless `handoff_in_app` is true in `.sdd.yaml`.
- Q2 `qrtx change handoff` SHALL print the in-app steps, inside the desktop app only, when `handoff_in_app` is true.
- Q3 The phase and ceiling rotation lines SHALL end with the pre-370b088 text unless `handoff_in_app` is true, and with the current text when it is.
- Q4 `handoff_in_app` SHALL read as on only for true (also yes, on); any other value, a value of the wrong type, or no key SHALL read as off, and no value SHALL make `.sdd.yaml` fail to load.
- Q5 `--role` SHALL stay accepted and keep its prompts whatever the toggle says.
- Q6 The skills, docs and README SHALL describe the toggle and read right with it off.

## Scenarios

- S1 (Q1) WHEN `CLAUDE_CODE_ENTRYPOINT=claude-desktop` and `.sdd.yaml` has no `handoff_in_app` (or `false`) THEN `qrtx change handoff` prints exactly the path, prompt and launch lines of a run outside the app, and `--json` has no `app` key.
- S2 (Q2) WHEN `CLAUDE_CODE_ENTRYPOINT=claude-desktop` and `handoff_in_app: true` THEN the output holds the steps block and the launch lines under their heading, and `--json` has `app`, as `sessions-by-role` S1 and S2.
- S3 (Q2) WHEN `handoff_in_app: true` and the entrypoint is unset or `cli` THEN no steps and no `app` key are printed.
- S4 (Q3) MODIFIES sessions-by-role/S6 WHEN the phase or ceiling line is due for a picked change and `handoff_in_app` is unset or false THEN it ends "give the user the prompt it prints for a fresh session, and stop." and does not contain "lists the steps"; WHEN `handoff_in_app: true` THEN it ends as `sessions-by-role` made it; the prepare, compacted and no-change lines are the same in both cases.
- S5 (Q4) WHEN the value is `yes`, `on` or `True` THEN the toggle is on; WHEN it is `no`, `off`, `0`, `maybe`, empty, a list or a map THEN it is off and `.sdd.yaml` still loads.
- S6 (Q5) WHEN `--role validate` is passed with the toggle off THEN the command exits 0 and the prompt is the validate prompt; an unknown role still fails as before.
- S7 (Q6) WHEN the bundled skills are installed THEN `sdd-apply` and `sdd-propose` say the steps for starting a session exist only when the project sets `handoff_in_app: true`, keep the "lists none" branch, and contain no host tool name.
- S8 (Q6) WHEN `docs/sync.md` and `README.md` are read THEN they name `handoff_in_app`, its default (off) and what it switches; `changelog.d/handoff-toggle.md` exists.

## Decisions

- D1 The toggle is a `handoff_in_app` key in `.sdd.yaml` read through a method of `RepoConfig` (`HandoffInApp()`), held as a `yaml.Node` like `session_rotate_at`. Rejected: a typed `bool` field because a value of another type would fail the whole load, and one wrong key must not stop every qrtx command.
- D2 `WriteHandoffRole` loads the config itself and sets `App` only when the toggle is on and the entrypoint is `claude-desktop`; an unreadable config reads as off. Rejected: a new parameter on every caller because there is one call path and its signature is used by the compaction hook too.
- D3 `RotationInput` gets a `InApp bool`; `RotationDecide` stays pure and picks the ending from it; `rotationAdvice` sets it from the config. Rejected: reading the config inside `RotationDecide` because it is documented to read no file.
- D4 The toggle does not test the entrypoint: with it on, the steps still need `claude-desktop`. Rejected: printing the steps whenever it is on because a terminal session has none of those tools; the rotation line says "when its output lists the steps", so it stays correct either way.
- D5 The skills keep one text for both states, adding a sentence that the steps exist only when the project turns the toggle on. Rejected: two skill texts because skills are installed once per user, not per project.
- D6 `--role` stays and the validate/build prompts do not change with the toggle. Rejected: hiding the flag when off because the user asked it may stay.

## Risks

- A project that relied on the in-app steps loses them after the update → the changelog says to set `handoff_in_app: true`; this repo's `.sdd.yaml` is left as is (off) because the user asked for default off.
- The skills tell an agent to run `--role validate` with the toggle off → the output lists no steps and the skill already says to go on in the same session; S7 keeps that branch.

PRs: one for the change

Deploy: n/a (no data format changes; the key is optional and an older qrtx ignores it)

Rollback: n/a (nothing persists; revert the commit)

## Observed

- `src/core/handoff.go` `WriteHandoffRole` sets `h.App` whenever `os.Getenv("CLAUDE_CODE_ENTRYPOINT") == handoffHostDesktop`; nothing reads config.
- `src/core/cli/cli.go` handoff case prints the steps block when `h.App != nil` and needs no change except help text; `--role` parse is unconditional.
- `src/core/rotation.go` lines 205 and 220 carry the new endings ("start the fresh session when its output lists the steps for that, otherwise ..."); the old ending was "give the user the prompt it prints for a fresh session, and stop." (git show 370b088).
- `src/core/cli/rotation.go:150` builds `RotationInput` from `LoadRepoConfig`; `src/core/repoconfig.go` `rotateSetting` shows the yaml.Node pattern that cannot fail the load.
- Tests that pin the new endings: `src/core/cli/rotation_test.go` lines 137, 540, 741, 957; handoff tests in `src/core/cli/handoff_test.go` (the "in the desktop app" subtest at 517 sets the entrypoint only); skills tests `TestSkillsMentionHandoff` and `TestSkillsByRole` in `src/core/skills/skills_test.go`.
- `.sdd.yaml` of this repo has no `handoff_in_app`.

## Assumptions

- The true values are true, yes, on (any case), as `rotateSetting` takes off/false/no/0 for off.
- The rotation prepare and compacted lines are unaffected, as the user named only the phase and ceiling endings.

## Non-goals

- No change to the steps text, the roles, or the sessions-by-role flow when on.
- No env var or CLI flag to turn the toggle on.

## Deferred

(none)

## Tasks

- [x] 1.1 Add `HandoffInAppOn()` to `RepoConfig` in `src/core/repoconfig.go` (yaml.Node key `handoff_in_app`) with a table test in `src/core/repoconfig_test.go`; covers S5. verify: `go test ./src/core -run HandoffInApp`
- [x] 1.2 `WriteHandoffRole` in `src/core/handoff.go` sets `App` only when the toggle is on and the entrypoint is `claude-desktop`; update handoff tests in `src/core/cli/handoff_test.go` for off (default), on, on outside the app, `--role` with toggle off; covers S1,S2,S3,S6. verify: `go test ./src/core/cli -run Handoff`
- [x] 1.3 `RotationInput.InApp`, old endings in `rotation.go` when off, `rotationAdvice` sets it; update rotation tests (default off asserts old ending, `handoff_in_app: true` asserts current); covers S4. verify: `go test ./src/core/cli -run 'Rotat|RotateHook'`
- [x] 1.4 `src/core/cli/cli.go`: help text for `handoff` names the toggle (usage error text); verify: `go test ./src/core/cli -run Handoff`
- [x] 1.5 Skills `src/core/skills/sdd-apply/SKILL.md` and `src/core/skills/sdd-propose/SKILL.md` say the steps exist only when `handoff_in_app: true`; update `skills_test.go`; covers S7. verify: `go test ./src/core/skills`
- [x] 1.6 `docs/sync.md`, `docs/config.md`, `README.md`, `changelog.d/handoff-toggle.md`; covers S8. verify: `grep -l handoff_in_app docs/sync.md README.md changelog.d/handoff-toggle.md`

## Validate

- [x] V1.1 `go test ./src/core ./src/core/cli ./src/core/skills -run 'HandoffInApp|Handoff|Rotat|RotateHook|Skills'` passes; covers S1,S2,S3,S4,S5,S6,S7
- [x] V1.2 manual: `grep -c handoff_in_app docs/sync.md README.md changelog.d/handoff-toggle.md` prints a non-zero count for each; covers S8

## Constitution

- C1 Rule 1 → planned with /sdd-propose, built with /sdd-apply, archived with /sdd-archive.
- C2 Rule 2 → plan, code and archive go in the one PR (`PRs: one for the change`).
- C3 Rule 3 → V1.1 names the tests of the three packages touched, not the whole suite.
- C4 Rule 4 → every edit uses the Edit tool; tests run as their own calls.
- C5 Rule 5 → the package test runs of task 1.2 and 1.3 go in the background when they pass 2 minutes.
- C6 Rule 7 → push and PR wait for the user's go-ahead naming both.
- C7 Rule 9 → sync-base before the PR, as this branch is rebased on `main` once PR for sessions-by-role lands.

## Review

- R1 S1 `app` is `omitempty` → not a conflict: S1 expects no `app` key when off, which is what a nil `App` gives; S2 expects it when on, where `App` is non-nil with steps.
- R2 D2 every caller of `WriteHandoffRole` → not a conflict: the only other caller is `WriteHandoff` in the same file, which the compaction hook uses; the config is loaded inside `WriteHandoffRole`, so both paths honour the toggle.

## Gaps

- G1 Tasks task 1.4 touches only help text → none: the handoff case in cli.go needs no behaviour change because the toggle is read inside WriteHandoffRole.
- G2 Scenarios the rotation compaction hook also writes handoff.md → none: it goes through WriteHandoff, covered by R2.
