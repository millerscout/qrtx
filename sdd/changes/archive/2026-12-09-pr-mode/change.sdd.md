```change
name: pr-mode
status: complete
packages: []
issues: ["kaneo:qbq80h94os1bi5s4xwciytjo"]
```

## Why

`/sdd-apply` implements every accepted phase of a change on one branch and opens one pull request. A project with large, independent phases wants one PR per phase instead (smaller reviews, earlier merges), and another wants the single PR it has today. The choice belongs in `.sdd.yaml`, next to `diff_check`, so every session in a repository follows it and `/sdd-propose` can plan phases that suit it.

## User request

"You may have a configuration to work on all phases on a single PR or multiple via config." Add a `pr_mode` key to `.sdd.yaml` (`src/core/repoconfig.go`): `change` puts every phase in one PR, `phase` opens one PR per phase. `qrtx change propose-context` (`src/core/propose_context.go`) shows it, `/sdd-propose` plans for it (`src/core/skills/sdd-propose/SKILL.md`) and `/sdd-apply` follows it (`src/core/skills/sdd-apply/SKILL.md`). It is documented in `docs/config.md`.

## Acceptance

- With no `pr_mode` key, or `pr_mode: change`, nothing behaves differently from today: one branch, one PR for all phases.
- With `pr_mode: phase`, a plan written by `/sdd-propose` has phases that each pass their own checks without a later phase, and `/sdd-apply` pushes and opens one PR as each phase completes, with the archive in the last phase's PR.
- `qrtx change propose-context --change <slug>` prints `pr_mode: change` or `pr_mode: phase`, and a bad value gives a warning that names the value instead of failing the command.
- `docs/config.md` lists the key, its values and its default.

## Requirements

- Q1 `.sdd.yaml` SHALL accept `pr_mode` with the values `change` and `phase`, and SHALL treat a missing key as `change`.
- Q2 `qrtx change propose-context` SHALL report the resolved `pr_mode`, and SHALL warn, not fail, when the key holds another value.
- Q3 The `/sdd-propose` skill SHALL tell the agent to plan each phase to be mergeable alone when `pr_mode` is `phase`, and to record the mode on a `PRs:` line under Risks.
- Q4 The `/sdd-apply` skill SHALL tell the agent to push and open one PR per completed phase when `pr_mode` is `phase`, and to archive on the last phase's branch only.
- Q5 The skills SHALL keep working with a qrtx that does not print `pr_mode:`, by reading the key from `.sdd.yaml`.

## Scenarios

- S1 (Q1) WHEN `.sdd.yaml` has no `pr_mode`, or `pr_mode: change` THEN `propose-context` prints `pr_mode: change`.
- S2 (Q1) WHEN `.sdd.yaml` has `pr_mode: phase` THEN `propose-context` prints `pr_mode: phase` and `--json` holds `"pr_mode":"phase"`.
- S3 (Q2) WHEN `.sdd.yaml` has `pr_mode: per-phase` THEN `propose-context` exits 0, prints a warning naming `per-phase`, and prints no `pr_mode:` line.
- S4 (Q3) WHEN the bundled `sdd-propose` skill is read THEN it has a `PR split` bullet that names `pr_mode`, the phase-mergeable rule and the `PRs:` line.
- S5 (Q4) WHEN the bundled `sdd-apply` skill is read THEN it has a `PR split` bullet that names one PR per phase, the branch to cut from, and archive on the last phase.
- S6 (Q5) WHEN the `PR split` bullets are read THEN each says to read `pr_mode` from `.sdd.yaml` when `propose-context` prints no such line, and to treat no key as `change`.

## Decisions

- D1 One key, `pr_mode`, with the values `change` and `phase`. Rejected: a boolean such as `single_pr`, because a third grouping (for example by package) would need a second key.
- D2 The default is `change`. Rejected: `phase` as default, because every existing repository would change how it ships on the next skill refresh.
- D3 This repository records `pr_mode: change` in its `.sdd.yaml` (task 1.6). Rule 2 of the constitution puts a change's plan, code and archive in one PR, which `phase` mode would split. The setting is per repository, so the rule is met by not enabling it here; a repository without that rule may choose `phase`. Rejected: making the skills refuse `phase` here, because the skills do not know this constitution.
- D4 The mode is carried in the skills and in `propose-context`, and no Go code branches on it. Rejected: making `finish-apply` open the PRs, because PR creation is the agent's job today (Rule 7's go-ahead covers push and PR) and the change would add a GitHub dependency to core.
- D5 In `phase` mode the next phase's branch is cut from the default branch once the previous PR has merged, or from the previous phase's branch while it is open. Rejected: always stacking on the previous branch, because a merged and deleted base makes the next PR unreviewable.

## Risks

- A repository sets `pr_mode: phase` while its constitution demands one PR → D3 names the conflict, and the docs line for the key says a constitution rule can forbid it.
- An older qrtx prints no `pr_mode:` line, so a skill could default wrongly → S6: the skills read `.sdd.yaml` themselves.
- A phase that is not mergeable alone ships broken code → Q3 makes the plan state it, and each phase's own `verify:` lines must pass without later phases.

PRs: one for the change

Deploy: ship the qrtx build with the key first, then the skills (`qrtx skills refresh`, see `self-update-refresh`). An older binary ignores the unknown key and the new skills fall back to `.sdd.yaml`, so either order works.

Rollback: remove the `pr_mode` line from `.sdd.yaml` (an older qrtx ignores the key); the skills then behave as `change`.

## Observed

- `src/core/repoconfig.go`: `RepoConfig.PRMode` (`yaml:"pr_mode"`), constants `PRModeChange` and `PRModePhase`, and `ResolvePRMode()`, which returns `change` for an empty value and an error naming the value for any other. `LoadRepoConfig` uses a non-strict `yaml.Unmarshal`, so an older qrtx ignores the key.
- `src/core/propose_context.go`: `ProposeContextReport.PRMode` (`json:"pr_mode,omitempty"`) is set from `ResolvePRMode()`, a failure goes to `Warnings`, and `WriteProposeContextHuman` prints `pr_mode:` when it is set.
- `go test ./src/core -run 'PRMode|ProposeContext' -count=1` printed `ok github.com/millerscout/qrtx/src/core` after the change; `src/core/repoconfig_prmode_test.go` covers the values.
- `src/core/skills/sdd-propose/SKILL.md` has the `PR split` bullet under Discover, and `src/core/skills/sdd-apply/SKILL.md` has it before step 7. Both are already written, so the tasks below check them and the docs, and add the missing `propose-context` tests.
- `docs/config.md` has the `pr_mode` table row and a `### pr_mode` section; `changelog.d/pr-mode.md` exists.
- `sdd/constitution.md` Rule 2: plan, code and archive in one branch and one PR.

## Assumptions

- Nothing in core needs to know when a phase finishes; the agent running `/sdd-apply` does the push and PR.
- The synced copies of the skills in other checkouts (`qrtx-board`, `qrtx-product`, `Aurora`) are updated by their owners; they are outside this repository's change.

## Non-goals

- Opening pull requests from `qrtx` itself.
- Setting `pr_mode: phase` in this repository's `.sdd.yaml` (task 1.6 sets `change`).
- A per-change override of the mode.

## Tasks

- [x] 1.1 Add `propose-context` tests for S1, S2 and S3 in `src/core/propose_context_test.go`; verify: `go test ./src/core -run 'ProposeContextPRMode' -count=1`, covers S1,S2,S3
- [x] 1.2 Add a test that the bundled skills hold the `PR split` bullets with the fallback wording in `src/core/skills/skills_test.go`; verify: `go test ./src/core/skills -run 'PRSplit' -count=1`, covers S4,S5,S6
- [x] 1.3 Check `docs/config.md`, `changelog.d/pr-mode.md`, `src/core/repoconfig.go`, `src/core/propose_context.go` and `src/core/repoconfig_prmode_test.go` against the key's behaviour; verify: `scripts/changelog-collect.sh --check`
- [x] 1.4 Add the fallback sentence (read `pr_mode` from `.sdd.yaml` when `propose-context` prints no `pr_mode:` line; no key means `change`) to the `PR split` bullets in `src/core/skills/sdd-propose/SKILL.md` and `src/core/skills/sdd-apply/SKILL.md`; verify: `go test ./src/core/skills -run 'PRSplit' -count=1`, covers S6
- [x] 1.5 Add one sentence to the `pr_mode` section of `docs/config.md`: a repository whose constitution requires one PR per change keeps `change`; verify: `grep -n 'constitution' docs/config.md`, covers K1
- [x] 1.6 Record `pr_mode: change` in this repository's `.sdd.yaml` so `skills refresh` does not ask about it; verify: `go run ./src/qrtx change propose-context --change pr-mode | grep 'pr_mode: change'`, covers S1

## Validate

- [x] V1.1 `go test ./src/core -run 'ResolvePRMode|ProposeContextPRMode' -count=1`, covers S1,S2,S3
- [x] V1.2 `go test ./src/core/skills -run 'PRSplit' -count=1`, covers S4,S5,S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before the code is committed.
- C2 Rule 2: plan, code and archive in one PR → the plan, the code already in the worktree and the archive go in one PR; D3 keeps `pr_mode: change` here.
- C3 Rule 3: Validate lines are targeted → V1.1 and V1.2 use `-run` filters on one package each.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → tasks 1.1 and 1.2 are edited with the Edit tool and tested in a separate command.
- C5 Rule 7: One go-ahead per change between plan and PR → the skill text added here keeps the one go-ahead and extends it to every phase's push and PR.

## Review

- R1 C1 C3 C4 Rules 1, 3 and 4 → not a conflict because the skill text gives no chained edit-and-test instruction and the Validate lines are `-run` filtered.
- R2 C2 D3 A2 Rule 2 against `phase` mode → not a conflict because D3 records `pr_mode: change` here and `docs/config.md` presents `phase` as the per-repository exception.
- R3 C5 Q4 S5 Rule 7 → not a conflict because `sdd-apply/SKILL.md` says the one go-ahead covers push and PR for every phase.
- R4 Rules 5, 6 and 8 with no C claim → not a conflict because the change adds no long test run, makes no worktree or folder, and `pr_mode` holds a mode name, not a credential.
- R5 A1 Q1 S1 A3 Q2 S2 S3 against `src/core/repoconfig.go` and `src/core/propose_context.go` → not a conflict because a missing key resolves to `change`, and a bad value adds a warning naming it with no `pr_mode:` line.
- R6 A2 Q4 S5 D5 D4 against `sdd-apply/SKILL.md` and core → not a conflict because the bullet has per-phase push and PR, the branch rule and archive on the last phase, and core never branches on the value.
- R7 Q5 S6 K2 the `sdd/` source skill bullets lack the read-from-`.sdd.yaml` fallback (only the synced copies have it) → added task 1.4 to put it in both source skills, with a test.
- R8 K1 the docs have no constitution caveat → added task 1.5.
- R9 D3 `.sdd.yaml` has no `pr_mode` key, so `skills refresh` would keep asking → changed D3 and added task 1.6 to record `pr_mode: change`.
- R10 DP RB M1 M2 against `yaml.Unmarshal` without `KnownFields` → not a conflict because an older binary ignores the key and removing the line restores `change`.
