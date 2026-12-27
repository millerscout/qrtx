# Handoff: archive-confirmed-phases

Written by `qrtx change handoff` on 2026-12-27 for the session that continues this change. The facts below are regenerated on each run; the agent writes under Notes what the plan does not hold: what was decided or tried outside it, what failed, and the next step.

- Session: 434f5637-f545-46a4-a11d-b25e60d63426
- Branch: archive-confirmed-phases
- Commit: 44bc39c
- Worktree: /Users/aurora/projects/mimile/qrtx-archive-confirmed-phases

## Open tasks

(none)

## Uncommitted files

     M docs/config.md
     M docs/sync.md
     M sdd/changes/archive-confirmed-phases/change.sdd.md
     M sdd/changes/archive-confirmed-phases/phases/01-archive.md
     M src/core/cli/handoff_test.go
     M src/core/handoff.go
     M src/core/skills/sdd-apply/SKILL.md
     M src/core/skills/sdd-propose/SKILL.md
     M src/core/skills/skills_test.go
    ?? changelog.d/archive-confirmed-phases.md

## Notes

- This session is the root of this change and of the parked `reports-reach-root` (worktree `../qrtx-reports-reach-root`, plan reviewed, nothing committed, card `kaneo:al40n7y2310kvfso6q1s63se` still In Progress).
- 2026-12-27: the user chose to ship "Archive on confirmation" first and judge the report fixes after using it.
- Go-ahead given 2026-12-27 ("Yes, build it"). It named push, PR, starting build and validation sessions, archiving them, and the V1.3 throwaway session.
- V1.3 is NOT passed. 2026-12-27: a probe started with `use_worktree false` ran in `/Users/aurora/projects/mimile` (the root's app folder, not a git checkout), was archived, and this worktree's two scratch files stayed. It did not share this worktree, so it proves only the case where the session folder is not a worktree. A second probe with `cwd` set to this worktree was refused: the user has to name that place. Ask them before the PR.
- Child sessions start in `/Users/aurora/projects/mimile`: work in this worktree by absolute path.
- V1.3 is the root's to run, not a child's (a child starts no session).
- 2026-12-27 build: 1.1 to 1.3, V1.1 and V1.2 done, uncommitted. Outside the plan: `docs/config.md` added to task 1.3; with `pr_mode: phase` the child that handed back a PR stays open.
- One edit to `handoff_test.go` went through a Python script, against Rule 4; its diff was read.
- V1.3 passed 2026-12-27 (supersedes the "NOT passed" note): the user allowed a probe with `cwd` set to this worktree; after archiving it the worktree, commit c2c0c62, the untracked and the git-ignored scratch file were all still there. The worktree was made with `git worktree add`; one the app created itself was not tested.
- Next: validate (critic, `finish-apply`, archive, base sync, push, PR).
