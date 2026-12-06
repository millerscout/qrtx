```change
name: edit-tool-mass-edits
status: complete
packages: []
```

## Why

Rule 4 says agents edit with the Edit tool, but it names only "scripted find-and-replace heredocs". Mass edits and renames across many files are the case where an agent reaches for an ad-hoc `python3` or `sed` script, and they are the hardest to review. The rule should say which proper tool each of those jobs uses, so the habit holds for large changes as well as small ones.

## User request

The user said that editing and renaming many files should also use a proper tool, and that this belongs in the rules and the constitution, not only in memory: extend Rule 4 in `sdd/constitution.md` and keep `src/core/skills/sdd-apply/SKILL.md` and its test `src/core/skills/skills_test.go` in agreement.

## Acceptance

- `sdd/constitution.md` Rule 4 names the proper tool for a mass edit in one file, a file rename, a symbol rename across files, and a pattern change across many files.
- The `sdd-apply` skill says the same, and a test pins it, so the skill and the rule agree.
- An agent reading either one can tell which tool to use without asking.

## Requirements

- Q1 Rule 4 SHALL name the Edit tool with `replace_all` for many occurrences in one file, `git mv` for renames, `gopls rename` or `gofmt -r` for a symbol across files, and an exact-pattern `sed` over many files only as its own command followed by reading the diff.
- Q2 The `sdd-apply` skill SHALL carry the same guidance, and keep the existing Edit-tool, no-chain and background sentences that its test pins.
- Q3 No other text in the repository SHALL contradict the rule: a search of the shipped skills and docs for scripted find-and-replace advice finds none.

## Scenarios

- S1 (Q1) WHEN an agent reads Rule 4 THEN it finds one named tool for each of the four jobs, and the same no-chain sentence as before.
- S2 (Q2) WHEN `go test ./src/core/skills -run TestSkillApplyAgentHabits` runs THEN it passes and checks the mass-edit sentence as well as the three existing ones.
- S3 (Q3) WHEN the repository is searched for `find-and-replace` outside the plans under `sdd/changes` THEN the only hits are Rule 4, the `sdd-apply` skill and its test.

## Decisions

- D1 Name tools by job in Rule 4 and the skill. Rejected: forbid `sed` and `python3` outright, because an exact one-pattern `sed` over many files is the right tool when its diff is read, and a ban would be broken at once.
- D2 Put the guidance in the constitution and the `sdd-apply` skill only. Rejected: a new Rule 7, because it is the same habit as Rule 4 and a second rule would drift from it.

## Risks

- The skill text and the rule drift apart later → one test pins the skill sentence, and Rule 4 is the source it copies.

Deploy: n/a (text and one test; nothing persists and no other process is involved).

Rollback: n/a (revert the commit).

## Observed

- `sdd/constitution.md` Rule 4 is "Agents edit with the Edit tool and never chain an edit with a test, commit or push"; its body names only scripted find-and-replace heredocs.
- `src/core/skills/sdd-apply/SKILL.md` line 20 repeats that sentence, and `src/core/skills/skills_test.go` `TestSkillApplyAgentHabits` pins it with `Edit files with the Edit tool, not with scripted find-and-replace heredocs`.
- `grep -rnI 'find-and-replace' --exclude-dir=.git --exclude-dir=archive .` finds the rule, the skill and its test; the active plans cite Rule 4 by number only.

## Assumptions

- The tools named exist for the project's language, which is Go; a project in another language names its own equivalents.

## Non-goals

- Enforcing the rule by a hook or a lint. The rule stays advice that the plan's Constitution lines cite.
- Changing the user's private CLAUDE.md or any agent memory.

## Deferred

None.

## Tasks

- [x] 1.1 Extend Rule 4 in `sdd/constitution.md` with the four jobs and their tools. verify: `grep -c 'gopls rename' sdd/constitution.md` prints 1, covers S1
- [x] 1.2 Add the same guidance to `src/core/skills/sdd-apply/SKILL.md` below line 20, and extend `TestSkillApplyAgentHabits` in `src/core/skills/skills_test.go` with the new sentence. verify: `go test ./src/core/skills -run TestSkillApplyAgentHabits -count=1`, covers S2,S3

## Validate

- [x] V1.1 `go test ./src/core/skills -run TestSkillApplyAgentHabits -count=1` covers S2
- [x] V1.2 `grep -rnI 'find-and-replace' --exclude-dir=.git --exclude-dir=changes .` lists only the rule, the skill and its test covers S1,S3

## Constitution

- C1 Rule 1 → this change is planned in sdd and applied and archived in one PR.
- C2 Rule 2 → the change is archived in the same PR that implements it.
- C3 Rule 3 → both Validate lines are targeted: one test by `-run`, one grep.
- C4 Rule 4 → edits use the Edit tool and nothing is chained with a test, commit or push.
- C5 Rule 5 → the one test runs in seconds, so no background run is needed.

## Review

- None: the claims in Requirements were checked against the cited rule, skill and test; the packet had no hints.
