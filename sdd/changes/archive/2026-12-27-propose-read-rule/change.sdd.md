```change
name: propose-read-rule
status: complete
packages: []
issues: ["kaneo:w6yyoxo4762tvib0zabe571q"]
```

## Why

Three faults found in a review of recent sessions. Planning sessions print whole source files into their context, because the read rule `/sdd-apply` got in `lean-build-sessions` is not in `/sdd-propose`. A leftover `sdd/changes/docs-page-ux/` on main is the only active change there, so it is likely what a handoff line picks in a session that works on no change. And `session_rotate_at_phase: 78`, written as a percentage, is read as 78 tokens, so handoff lines fire almost from the start.

## User request

{: id="user-request"}
Add the file-reading rule to `src/core/skills/sdd-propose/SKILL.md`, delete the leftover folder `sdd/changes/docs-page-ux/`, and fix the rotation settings so a percentage-looking value is not read as a token count.

Tracker: `kaneo:w6yyoxo4762tvib0zabe571q`

## Acceptance

- The installed `/sdd-propose` skill tells the session to read source by search and range, in the same words as `/sdd-apply`.
- `sdd/changes/` on the branch no longer holds `docs-page-ux`; its archived copy is untouched.
- A repository with `session_rotate_at_phase: 78` gets its prepare line from 78% of the compaction point, not from 78 tokens, without editing its `.sdd.yaml`.

## Requirements

- Q1 The propose skill SHALL carry the same source-reading sentence as the apply skill.
- Q2 The repository SHALL hold no active `docs-page-ux` change while keeping its archived record.
- Q3 A `session_rotate_at` or `session_rotate_at_phase` value from 1 to 100, with or without `%`, SHALL mean that share of the compaction point.
- Q4 Token counts above 100, `off` words and unreadable values SHALL keep their present meaning, and `0%` SHALL become a new off value like `0`.
- Q5 `qrtx config` SHALL show a share as a share.

## Scenarios

- S1 (Q1) WHEN `go test -run TestSkillsCarryReadRule ./src/core/skills` runs THEN it passes, and it fails if either skill loses or rewords the sentence.
- S2 (Q2) WHEN `sdd/changes/docs-page-ux` is listed after the change THEN it does not exist and `sdd/changes/archive/2026-12-07-docs-page-ux/change.sdd.md` still does.
- S3 (Q3) WHEN either key is `78` or `78%` and the point is 367000 THEN its limit is 286260; `100` gives the point itself.
- S4 (Q4) WHEN a key is `101`, `150000`, `off`, `0`, `0%`, `101%`, `-5` or `soon` THEN `101` and `150000` are token counts, `off`, `0` and `0%` silence, and `101%`, `-5` and `soon` count as unset.
- S5 (Q5) WHEN `qrtx config set session_rotate_at_phase 78` then `qrtx config get session_rotate_at_phase` run THEN `get` prints `78%`, and `set … 78%` is accepted.

## Decisions

- D1 Put the sentence in the Discover step of the propose skill, copied word for word. Rejected: a shared include because skills are installed as single files.
- D2 Delete the leftover folder. Rejected: archiving it because the archive already holds the completed copy.
- D3 State the rule in the skill only. Rejected: a hook that blocks large file prints because it acts on every session and the evidence is a few dumps per session; see Deferred.
- D4 Read 1 to 100 as a share of the compaction point. Rejected: refusing such values because existing files such as one with `78` would silently fall back to the default, and no token count that small is useful.
- D5 `config set` stores the value as typed. Rejected: rewriting it to `78%` because a binary without this change ignores `78%` but the file should hold what the user wrote; both forms read the same here.

## Risks

- A planner skips context it needed and plans on a guess → the sentence still allows reading short files whole and reading any range.
- Someone relied on a tiny token count to force a line → only tests do (`src/core/repoconfig_test.go` uses `5`), and 1% of the point still fires almost at once.
- PRs: one for the change.

Deploy: n/a (no data moves; a binary without this change keeps reading `78` as tokens and `78%` as unset until it updates)

Rollback: n/a (revert the commit)

## Observed

- `src/core/skills/sdd-apply/SKILL.md:21` has the sentence "Read source by search and range: …"; `src/core/skills/sdd-propose/SKILL.md` has no such sentence.
- `TestSkillApplyReadRules` in `src/core/skills/skills_test.go:244` pins most of the sentence in the apply skill; nothing checks the propose skill.
- Sessions started after the `lean-build-sessions` merge printed Go files with `cat`, more than 300 lines per command: one planning session did so 4 times (about 21k tokens), build sessions 1 to 3 times each. Approximate, from local transcripts on 2026-12-26.
- `git ls-files` shows `sdd/changes/docs-page-ux/change.sdd.md` (status `planning`, tasks unticked) and the completed archived copy.
- `rotateSetting` in `src/core/repoconfig.go:215` returns any positive integer as tokens. `rotateOption` in `src/core/config_options.go:80` accepts it in `config set` and calls `rotateSetting` with point 100 to show it.
- `leben/.sdd.yaml` (another repository on this machine) holds `session_rotate_at_phase: 78`, and a session there got a prepare line at 30% of the point.
- `docs/config.md:19` and `:20` describe both keys as "a token count, or `off`"; `docs/sync.md` describes the lines.

## Assumptions

- The leftover folder is why a handoff line named `docs-page-ux`; the picking code was not traced.
- The `78` in that other repository was meant as a percentage.

## Non-goals

- Changing the default shares (85% and 55%) or which lines exist.
- Editing other repositories' `.sdd.yaml`.
- Changing the apply skill or the builder agent.

## Deferred

- A hook that warns on large file prints, if build sessions keep doing it.

## Tasks

- [x] 1.1 Add the read-rule sentence to step 2 of `src/core/skills/sdd-propose/SKILL.md`, and add `TestSkillsCarryReadRule` to `src/core/skills/skills_test.go` checking the whole sentence in both skills; verify: `go test -run TestSkillsCarryReadRule ./src/core/skills`; covers S1
- [x] 1.2 `git rm -r sdd/changes/docs-page-ux`; verify: `manual: ls sdd/changes shows no docs-page-ux and the archived copy is present`; covers S2
- [x] 1.3 In `src/core/repoconfig.go` make `rotateSetting` read `1`–`100` and `N%` as that share of the point, and update the field comments and the rows of `src/core/repoconfig_test.go` (the `5` row changes meaning); verify: `go test -run TestRepoConfigSessionRotate ./src/core`; covers S3,S4
- [x] 1.4 In `src/core/config_options.go` accept `N%` in `rotateOption`, say shares in `Allowed` and the two questions, and show a share as `N%`; offer the share in the "type a number" row of `src/core/cli/wizard.go`, add the case to `src/core/config_values_test.go`, and update the "positive token count" expectations there and in `src/core/cli/wizard_test.go`; verify: `go test -run 'TestConfig|TestSetConfig|TestWizard' ./src/core ./src/core/cli`; covers S5
- [x] 1.5 Update the two rows in `docs/config.md` and the session-rotation section of `docs/sync.md`, and add `changelog.d/propose-read-rule.md` with `### Changed` and `### Fixed`; verify: `manual: changelog.d/propose-read-rule.md exists, scripts/changelog-collect.sh --check passes, and docs/config.md and docs/sync.md say what 1-100 means`

## Validate

- [x] V1.1 `go test -run TestSkillsCarryReadRule ./src/core/skills`; covers S1
- [x] V1.2 manual: `sdd/changes/docs-page-ux` is gone and `sdd/changes/archive/2026-12-07-docs-page-ux/change.sdd.md` exists; covers S2
- [x] V1.3 `go test -run 'TestRepoConfigSessionRotate|TestConfig|TestSetConfig|TestWizard' ./src/core ./src/core/cli`; covers S3,S4,S5

## Constitution

- C1 Rule 1 → this change is planned in `sdd/changes/propose-read-rule`.
- C2 Rule 2 → plan, code and archive go in one PR.
- C3 Rule 3 → each Validate line names its tests.
- C4 Rule 4 → edits use the Edit and Write tools; `git rm` in 1.2 removes files and edits none, and runs as its own call.
- C5 Rule 6 → the agent did not create `docs-page-ux`; 1.2 removes it because the user asked (D2). The `qrtx-propose-read-rule` worktree is removed when the work ends.
- C6 Rule 7 → one go-ahead covers build, push and PR.

## Review

- R1 task 1.3's `-run TestRotat` matched no test → it names `TestRepoConfigSessionRotate`.
- R2 V1.3 skipped that test → added.
- R3 rewording `Allowed` breaks `src/core/cli/wizard_test.go` → 1.4 names the file and runs `TestWizard`.
- R4 `TestConfig` missed the `TestSetConfig*` tests → added to the pattern.
- R5 `0%` is unreadable today but S4 silences it → Q4 names it as a new off value.
- R6 the changelog check passes with no fragment and no docs → 1.5 checks both.
- R7 the handoff notes deferred the rotation fix → notes rewritten and facts regenerated.
- R8 Rule 9 has no claim → not a conflict because `.sdd.yaml` sets no `pr_sync`, so the rule does not apply.
- R9 the wizard row says "type a number" → covered in 1.4.

## Gaps

- G1 Tasks installed skill copies change only on `qrtx install` or self-update → none: Deploy and Risks cover it.
- G2 Acceptance the `78` case is met in code only once that machine's qrtx updates → none: Deploy says so.
