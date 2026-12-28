```change
name: update-list-no-skills-label
status: complete
packages: []
issues: ["kaneo:u1qcab098ywjclj05r3q3683"]
```

## Why

`qrtx update --list` marks a project "behind" when it has no project-level sdd skills, so a project that correctly uses the global skills looks stale. Two minutes after the project skills were removed from five projects, every one of them read "behind" and sent the user looking for a problem that was not there. The list should say the project uses the global skills.

## User request

{: id="user-request"}
Fix the `update --list` label for projects without skills.

`qrtx update --list` prints "behind" for every remembered project that has no project-level sdd skills (empty stamp), for example `/Users/aurora/projects/mimile/leben - behind`, although `qrtx update --all` says "no project sdd skills; the global ones apply" and `ProjectsBehind` skips them. Show such a project as using the global skills. Keep "behind" and "current" for projects that have skills, keep the stamp column format, and write nothing.

Tracker: `kaneo:u1qcab098ywjclj05r3q3683` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/u1qcab098ywjclj05r3q3683)

## Acceptance

- `qrtx update --list` prints `<path> - global` for a remembered project that holds none of the sdd skills, and never "behind" or "current" for it.
- A project with skills still prints `<path> <stamp> behind` or `<path> <stamp> current` as before, a dev build still shows none as behind, and the command writes nothing.

## Requirements

- Q1 `qrtx update --list` SHALL label a remembered project that has no project-level sdd skills `global`, with the stamp column `-`.
- Q2 `qrtx update --list` SHALL keep the `behind` and `current` labels, the stamp column and the read-only behaviour for a project that has skills.

## Scenarios

- S1 (Q1) WHEN a remembered project has no sdd skill folder under `.claude/skills` THEN `qrtx update --list` prints `<path> - global` for it.
- S2 (Q2) WHEN a remembered project has stale skills and the running qrtx is a release THEN the line is `<path> v0.1.0 behind`, with `current` for a dev build, and no file in the project changes (the existing `TestUpdateList` checks).
- S3 (Q1, Q2) WHEN one project has skills and another has none THEN each line carries its own label in the one run.

## Decisions

- D1 The no-skills test is `skills.Installed(<root>/.claude/skills)`, the same test `ProjectsBehind` uses, and the label is the single word `global`. Rejected: changing `StampBehind`, because it is also used by the `update` notice and by `ProjectsBehind`, which already skip projects without skills, so only the list needs the new label. Rejected: a longer label such as "uses global skills", because the line is `path stamp state` and a script can split it on spaces.

- D2 A remembered folder that no longer exists keeps its old label (`behind`), and a project with a leftover stamp file but no skill folders prints the stamp column as `-`. Rejected: labelling a missing folder `global`, because it suggests a project that uses the global skills when there is no project; found by the advisor while checking the assumption below, and covered in `TestUpdateListNoSkills`.

## Risks

- A script that parsed `behind` for these projects stops seeing it → none relies on it: `--list` is read-only output for people, and no other command reads it.

PRs: one for the change

Deploy: n/a (a label in a read-only listing; nothing persists).

Rollback: n/a (nothing persists).

## Observed

- `src/core/cli/update.go:530` `updateList` calls `qrtx.ProjectStamp` and prints `state` as `behind` when it reports behind; no skills check precedes it.
- `src/core/projects.go:132` `ProjectsBehind` skips a project when `!skills.Installed(filepath.Join(p, ".claude", "skills"))`; `ProjectStamp` returns an empty stamp for it, and `StampBehind("", running)` is true for a release, so the list disagrees with the notice.
- `qrtx update --list` on this machine (v0.11.105): `/Users/aurora/projects/mimile/leben - behind`, with the same for the four other projects that have no project skills; `qrtx update --all` prints "no project sdd skills; the global ones in /Users/aurora/.claude/skills apply" for each.
- `src/core/skills/refresh.go:112` `Installed` is true when any of the sdd skill names exists in the folder.
- `src/core/cli/update_test.go:310` `TestUpdateList` covers the behind and current lines for a project with skills, and no case for a project without them.

## Assumptions

- A project whose `.claude/skills` holds some but not all sdd skills still counts as having skills (`Installed` is true), as in `ProjectsBehind`.
- A remembered project whose folder no longer exists prints as before; this change does not touch it.

## Non-goals

- Changing `StampBehind`, `ProjectsBehind` or what `update --all` refreshes.
- Removing a project from the list (the file is edited by hand, as qrtx has no command for it).

## Deferred

None.

## Tasks

- [x] 1.1 `src/core/cli/update.go` `updateList`: when `skills.Installed(filepath.Join(p, ".claude", "skills"))` is false, print `<path> - global` instead of the stamp state; add `TestUpdateListNoSkills` (a project with skills beside one without) to `src/core/cli/update_test.go`, and the fragment `changelog.d/update-list-no-skills-label.md`. verify: `go test ./src/core/cli -run '^TestUpdateList' -short -count=1`, covers S1,S2,S3

## Validate

- [x] V1.1 `go test ./src/core/cli -run '^TestUpdateList' -short -count=1`, covers S1,S2,S3

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan was made with `/sdd-propose` and is built with `/sdd-apply`.
- C2 Rule 2 (plan, code and archive in one PR) → `PRs: one for the change`; the archive travels in the same PR.
- C3 Rule 3 (Validate lines are targeted) → V1.1 names one anchored `-run` filter.
- C4 Rule 7 (one go-ahead) → the go-ahead below names push, PR and the PR account; this change starts no other session.

## Review

- None: ran `review-packet` (no hints) and read its cited code, `updateList`, `ProjectsBehind`, `Installed` and `TestUpdateList`; `ProjectStamp` has two callers, `updateList` and `ProjectsBehind`, and D1 leaves `StampBehind` unchanged, so neither the update notice nor refresh is affected. The packet's uncited `.claude/skills` sites are install and refresh paths that do not read the list. No second reader was started: the change is one branch in one function.

## Gaps

- None: checked that every scenario is covered by 1.1 and V1.1, that the stamp column and read-only behaviour are kept by S2, and that no other command parses the list.
