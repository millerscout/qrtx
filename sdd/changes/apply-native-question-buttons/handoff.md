# Handoff: apply-native-question-buttons

Written by `qrtx change handoff` on 2026-12-28 for the session that continues this change. The facts below are regenerated on each run; the agent writes under Notes what the plan does not hold: what was decided or tried outside it, what failed, and the next step.

- Session: cdcd531f-8292-4e09-812f-ef12cd85a15b
- Branch: main
- Commit: 3d9c8ac
- Worktree: /Users/aurora/projects/mimile/sdd

## Open tasks

- 1.1 `src/core/skills/sdd-apply/SKILL.md` line 29: after "or ask once naming both" add that the question is asked with `…
- 1.2 `src/core/skills/skills_test.go`: add `TestSkillApplyNativeQuestions` next to the constitution-proposals test, asse…
- 1.3 `changelog.d/apply-native-question-buttons.md`: a `### Changed` fragment. covers S4. verify: `head -1 changelog.d/a…
- 1.4 Build the binary (`go build ./src/qrtx`), run `qrtx install`, then check the installed copy against the bundle. cov…
- 1.5 Archive the change with `/sdd-archive` (Rule 2), then run `qrtx change sync-base` before the PR (Rule 9). covers S4…

## Uncommitted files

     M .sdd.yaml
    ?? sdd/changes/apply-native-question-buttons/
    ?? sdd/changes/docs-page-ux/
    ?? sdd/changes/orca-orchestrator/
    ?? sdd/changes/orca-parallel-fanout/

## Notes

- Go-ahead given with the plan approval (2026-12-28): claim, scaffold, implement, push a branch from `main` and open the PR as `millerscout` (`pr_account`); no sessions started.
- Unblocked: `per-file-skill-size-limits` merged (#307), so `sdd-propose` and `sdd-apply` now have their own limits (27,500 B and 19,000 B; `sdd-apply` is about 16,200 B). `qrtx change wait` prints `no blockers open`. Raise no cap.
- Build in a worktree cut from `origin/main` (`git worktree add .claude/worktrees/apply-native-question-buttons -b apply-native-question-buttons origin/main`), copy the untracked plan folder in, and run the whole `go test ./src/core/skills/ -count=1 -short` package, not a filter.
- Files: `src/core/skills/sdd-apply/SKILL.md` lines 29, 30, 43; `src/core/skills/sdd-apply/references/handoff.md` line 17; `src/core/skills/skills_test.go` (add `TestSkillApplyNativeQuestions`, keep every pin). Add `changelog.d/apply-native-question-buttons.md` and name it in a task.
- Installed qrtx is v0.11.112 or later and has the PR 297 and #306 fixes. Build a scratch binary for `qrtx install --check` and the `diff`; delete the untracked plan copy in the main checkout after the merge.
