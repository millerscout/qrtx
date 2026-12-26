# Handoff: lean-build-sessions

Written by `qrtx change handoff` on 2026-12-26 for the session that continues this change. The facts below are regenerated on each run; the agent writes under Notes what the plan does not hold: what was decided or tried outside it, what failed, and the next step.

- Session: a18651aa-1a07-4918-8b33-d4ea0d2b869b
- Branch: lean-build-sessions
- Commit: 446eaa0
- Worktree: /Users/aurora/projects/mimile/qrtx-lean-build-sessions

## Open tasks

- 5.1 Add `scripts/buildbench/main.go` with `scripts/buildbench/main_test.go` and fixtures under `scripts/buildbench/testdata`: `buildbench [--dir <transcript folder>] --change <slug>` reads the transcr…
- 5.2 Run `go run ./scripts/buildbench --change global-tracker-defaults` and copy its rows, as numbers only, into a new section **Builder per phase** of `docs/routing-evidence.md`, with the date, the co…
- 5.3 Add `lean-builder-trial` and the bench rerun to the backlog with `qrtx tracker from-deferred --change lean-build-sessions`. verify: `qrtx tracker list` shows a card for the trial

## Uncommitted files

(none)

## Notes

- The user accepted the plan on 2026-12-26 ("Accept, go ahead" to "Accept the plan and give the go-ahead to build, push and open the PR?"). Approved: build, push, open the PR. Not named: merging, archiving any session. Every roadmap line is `accepted`.
- Changed after acceptance, told to the user: a hook call that holds `agent_id` gives no rotation line (S2, tasks 1.1 and 1.2), so an inner agent cannot take it from the main conversation.
- Overlap: `parent-handback` is being built in `/Users/aurora/projects/mimile/qrtx-parent-handback` and edits `src/core/handoff.go` and the three `SKILL.md` files. It changes plan-to-build handoffs so the parent archives the child ("archiving each child that hands back"). If it reaches `main` first, sync the base and write task 3.4's sentence in those words; that changes D12, so tell the user. Do not edit that worktree.
- The base already holds `main` at 98b1fa9 (global tracker rules, v0.11.65); line numbers in the plan were read before it.
- Build on Sonnet: start the build session with `claude-sonnet-5-6`, not the `claude-sonnet-5-5` this command still prints (phase 02 fixes that default).
- This worktree's `.sdd.yaml` is the one from `origin/main`: `handoff_in_app` is not set here, so the handoff lists no in-app steps and the user starts the next session. The two lines `handoff_in_app: true` and `handoff_model: claude-sonnet-5-6` exist only uncommitted in the `qrtx-global-tracker-defaults` worktree.
- Decided while planning, and recorded as Decisions: no plan-trimming subcommand (D4, about 2.6k tokens saved), the 85% ceiling stays (D2), the builder ships off by default and its trial is the deferred change `lean-builder-trial` (D7, D10).
- The measurements under Observed were read from the transcripts of the two build sessions of `global-tracker-defaults` with ad-hoc scripts; phase 05 turns that into `scripts/buildbench`.
- Opening the PR needs the `millerscout` gh account; ask the user before switching, and switch back after.

### After the first build session (2026-12-26, phases 1-4 built, ticked and committed, tip 446eaa0)

- **`parent-handback` reached `origin/main`** (197a115, #251) after phase 4. Sync the base first (`git merge origin/main`; expect conflicts in `sdd-apply/SKILL.md`, `skills_test.go`, `cli.go`, `handoff_test.go`, maybe `CHANGELOG.md`), then rewrite task 3.4's sentence in its words ("archiving each child that hands back"; read its go-ahead text) and update `TestSkillApplyReadRules` to match. That changes D12: tell the user.
- A2 checked: a headless `claude -p` run showed a main-conversation `Write` sends no `agent_id` to PostToolUse.
- Choices the plan does not record: `Env.NoNewAgent` (set by `update` and `Heal`) keeps an absent agent file absent; `Survey.Agent` reports it without counting toward `Whole`; `update`'s post-check ignores a missing agent; install items use the name `agent`. Also edited for phase 4: `src/core/cli/update.go`, `install/heal.go`, the two wizard test files (one more keypress per option).
- Not run yet: the critic, `go test -short ./...`, the Validate lines, `finish-apply`, `/sdd-archive`.
- Rule 4 slips to report to the user: one test appended with a shell heredoc, and the two wizard test files edited with `perl -pi` (diff reviewed, tests pass). Use the Edit tool only.
- Phase 5 touches: new `scripts/buildbench/{main.go,main_test.go,testdata/}` (model it on `scripts/rotationbench/main.go`: `defaultDir`, `entry`, `block`, `replayFile`), `docs/routing-evidence.md`, then `qrtx tracker from-deferred`.
- Phase 5 traps: match `change tick --change <slug>` only in Bash `tool_use` commands with the exact slug (skill and plan text hold the string too); dedupe by request id and keep the final `output_tokens` of repeats; check which project folders the worktree sessions of `global-tracker-defaults` are stored under; compare with Observed (first request 74k/75k, peaks 289k/300k) and explain a third session's row; the bench rerun already has card `kaneo:di9aktb9y2werz6wh9rn5m7x`, so do not duplicate it.

- Where to look (from planning): `src/core/cli/rotate.go` (`runRotate`, `midTurnLine`), `src/core/cli/rotation_test.go` (`TestRotateHook`), `scripts/rotationbench/main.go:359-365`, `src/core/repoconfig.go:248`, `src/core/skills/sdd-apply/SKILL.md` (step 3 bullets, lines 41-45), `src/core/skills/skills.go` (`Install`, `InstallKeep`), `src/core/install/install.go` (`installSkills`, `removeSkills`, `skillStates`, `CheckClaude`, `Inventory`), `src/core/config_options.go` (`enumOption`, `ConfigOptions`).
