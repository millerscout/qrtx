# Handoff: session-flow-fixes

Written by `qrtx change handoff` on 2026-12-27 for the session that continues this change. The facts below are regenerated on each run; the agent writes under Notes what the plan does not hold: what was decided or tried outside it, what failed, and the next step.

- Session: b3437013-1440-46b1-aa0e-24fb7e02423a
- Branch: session-flow-fixes
- Commit: d8a530d
- Worktree: /Users/aurora/projects/mimile/qrtx-session-flow-fixes

## Open tasks

- 3.1 In the new `src/core/change_cleanup.go` add `PlanCleanup(root, slug, branch, who)`, which writes nothing but the fe…
- 3.2 In `src/core/change_cleanup.go` add `RunCleanup`: read the manifest's issues from origin's ref and queue the landin…
- 3.3 In `src/core/cli/cli.go` add `change cleanup <slug> [--branch <name>] [--dry-run]` with its usage text, and list it…
- 3.4 Make it the one cleanup procedure: `handoffDelegateSteps` in `src/core/handoff.go` with its pinned text in `src/cor…
- 4.1 In `src/core/config_options.go` and `src/core/repoconfig.go` add `pr_account`, a GitHub login (letters, digits and …
- 4.2 In `src/core/skills/sdd-propose/SKILL.md` (step 10) and `src/core/skills/sdd-apply/SKILL.md` (go-ahead rule, PR ste…
- 4.3 In `src/core/skills/sdd-apply/SKILL.md` (test-run rule, critic step, **Hand-back** Child) and `handoffChildBrief` i…
- 4.4 Set `pr_account: millerscout` in this repository's `.sdd.yaml` and add both items to `changelog.d/session-flow-fixe…

## Uncommitted files

     M docs/sync.md
     M scripts/rotationbench/main.go
     M scripts/rotationbench/main_test.go
     M src/core/cli/compact.go
     M src/core/cli/rotate.go
     M src/core/cli/rotation.go
     M src/core/cli/rotation_iterations_test.go
     M src/core/cli/rotation_test.go
     M src/core/cli/sync.go
     M src/core/compactpoint.go
… and 9 more: run git status

## Notes

- Go-ahead given by the user on 2026-12-26. It named: build, push, open the PR as `millerscout`, start a session per phase and one for validation, and archive those sessions when they finish. Merging stays with the user.
- Use the account for one command only: `t=$(gh auth token -u millerscout) && GH_TOKEN="$t" gh …`. Do not run `gh auth switch`.
- The installed qrtx still has the bug this change fixes: rotation lines may count against about 313k, 260k or 255k (seen in phase 2), or name `docs-page-ux`. Never hand off `docs-page-ux`. The real compaction limit is about 367k.
- Work only in `/Users/aurora/projects/mimile/qrtx-session-flow-fixes`. The plan is uncommitted. Edit with the Edit tool, and do not chain edits with tests or commits.
- Phases 1 and 2 are built and uncommitted. Next: phase 3, task 3.1. Phases run one at a time; stop after each and report to the root.
- Added the missing `{: id/status/file}` line under each roadmap heading; without them `change status` showed no open phase.
- `recordCompaction` still runs before the change is picked (`SessionChange` in `src/core/handoff.go`); keep it so.
- Beyond the 2.x tasks: `isIssueKey` split out of `claimKey` (`src/core/sync.go`); `rotationAdviceFor` in `cli/rotation.go` reuses the edit hook's pick. An issue claim linked by no change is skipped for an older claim, and then blocks the only-active fallback.
- Phase 3 looks at: `originDefaultRef`, `fetchDefaultBranch`, `refArchives`, `projectWorktreeRoots` in `src/core/tracker_autoland.go`; `QueueLand` in `tracker_review.go`; `handoffDelegateSteps` in `handoff.go`; `cli/cli.go`. Claim readers to reuse: `readSyncStateRO`.
- Critic, `finish-apply` and V1.x are left to the validation session. Never run the new binary on this repo: its state folder is the shared git dir.
