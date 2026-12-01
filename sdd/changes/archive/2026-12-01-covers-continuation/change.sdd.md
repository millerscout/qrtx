```change
name: covers-continuation
status: complete
packages: []
```

## Why

A task or Validate line that wraps its `covers S1` onto an indented continuation line passes `qrtx change verify` and `finish-propose`, then fails `finish-apply` with "scenarios not covered by a checked task" even though the line is checked. It happened while applying `tracker-planka`, where the `covers` note sat in an indented `verify:` paragraph and the plan had to be reworded to get past `finish-apply`. The fix reads a checked item's continuation lines as part of the item.

## User request

Fix the qrtx bug where `finish-apply` (its scenario check in `apply_coverage.go`) misses `covers` notes inside indented continuation lines, such as an indented `verify:` paragraph, of a checked task.

## Acceptance

- A checked task or Validate line whose `covers S<n>` sits on an indented continuation line counts as covering S<n> in `finish-apply`.
- An unchecked item with the same continuation line still leaves S<n> uncovered.
- Nothing else about verify, finish-propose or run-validate changes.

## Requirements

- Q1 finish-apply SHALL count scenario ids on the indented continuation lines of a checked checkbox item as cited by that item.
- Q2 finish-apply SHALL NOT count scenario ids on continuation lines of an unchecked item, nor let a nested checkbox inherit its parent's check.
- Q3 run-validate SHALL keep extracting the command from the checkbox line only, so a continuation line never becomes part of a command it runs.

## Scenarios

- S1 (Q1) WHEN a phase file has `- [x] 1.1 …`, indented sub-bullets, a blank line, then an indented `  verify: … covers S1,S2` paragraph and a `{: id=…}` line (the `tracker-planka` layout) THEN `finish-apply` does not report S1 or S2 as uncovered.
- S2 (Q1) WHEN the same continuation sits under a checked `V1.1` line in Validate THEN `finish-apply` counts it the same way.
- S3 (Q2) WHEN the item is `- [ ]` with the same continuation line THEN `finish-apply` fails with `scenarios not covered by a checked task: S1`.
- S4 (Q2) WHEN a checked parent has a nested `  - [ ] 1.1a … covers S3` child, or `covers S3` sits on an unindented line after the parent THEN S3 stays uncovered.
- S5 (Q3) WHEN a checked `V1.1 \`go test ./...\`` line has a continuation `  covers S1` THEN run-validate runs exactly `go test ./...`.

## Decisions

- D1 A checkbox item runs from its checkbox line through every following line that is blank, indented, or a `{:` attribute line; it ends at the next unindented line (a top-level bullet, checkbox, heading or prose) or at a nested checkbox, which starts its own item. Plain nested bullets and indented paragraphs after a blank line belong to the item, because that is how this repo's phase files write `verify:` (`tracker-planka/phases/01-provider.md`, `tracker-providers/phases/02-provider-kit.md`, `regression-suite/phases/02-e2e.md`). Rejected: ending at the first blank line because the usual layout puts `verify: … covers` after one, so the bug would stay.
- D2 Propose-time citation (`scenarioCitations`) stays as it is, counting any S-id in Validate, Tasks and phase files. Rejected: making it item-based too because it is a superset of the apply rule already, and narrowing it could fail verify on active plans in other worktrees that cite scenarios in prose.

## Risks

- A plan that relied on a checked item's continuation text not counting → none known; the change only adds citations for checked items, so no plan that passed `finish-apply` before can fail it now.

Deploy: n/a (a CLI check; nothing persists)

Rollback: n/a (nothing persists; revert the commit)

## Observed

- Reproduced with `ci-skip-plans` copied into a scratch repo and both `covers S1,S2,S3` moved onto indented continuation lines: `qrtx change verify --change ci-skip-plans` prints `OK`, and `qrtx change finish-apply --change ci-skip-plans` exits 1 with `qrtx: scenario coverage: scenarios not covered by a checked task: S1`.
- `apply_coverage.go` `checkedScenarioCitations` trims each line, matches `sddCheckboxRE` (`change_validation.go:10`), and reads S-ids only from the checkbox line's text (`m[2]`); other lines are skipped.
- `spec_sections.go` `scenarioCitations` runs `scenarioCiteRE` over the whole Validate, Tasks and phase-file text, so continuation lines count at propose time.
- Because `checkedScenarioCitations` trims before matching, an indented `  - [x]` child is already its own item, so nesting does not inherit today.
- Phase files in `sdd/changes/archive/2026-11-29-tracker-planka/phases/01-provider.md` write a task as the checkbox line, indented sub-bullets, a blank line, an indented `verify:` paragraph and a `{: id=…}` line.
- `finish.go` `parseValidateCheckboxes` and `extractValidateCommand` read only the checkbox line, so continuation lines never reach a command (S5 is a guard, not a fix).

## Assumptions

- Plans indent continuation lines with spaces or tabs, as Markdown list continuations do.

## Non-goals

- Changing propose-time citation or the `covers` syntax.

## Tasks

- [x] 1.1 In `apply_coverage.go`, collect each checkbox item's continuation lines (D1) and read S-ids from the checkbox line plus its continuation when checked; add `TestFinishApplyScenarioContinuation` in `apply_coverage_test.go` with the S1–S4 fixtures and a run-validate case for S5. verify: `go test ./... -run 'TestFinishApply|TestExtractValidateCommand|TestRunValidate'` passes. covers S1,S2,S3,S4,S5

## Validate

- [x] V1.1 `go test ./...` covers S1,S2,S3,S4,S5

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is `sdd/changes/covers-continuation/` in the qrtx repo.

## Review

- R1 D1, S1, S4 vs the phase-file layout (verify paragraph after a blank line) → D1 now runs an item through blank lines, indented lines and `{:` lines up to the next unindented line or nested checkbox; S1 uses the `tracker-planka` layout, S4 the two ends.
- R2 hint: other readers of checkbox lines (`parseValidateCheckboxes`) → not a conflict because it reads Validate command text only and is unchanged; D2 keeps propose as the superset.
- R3 hint: run-validate → not a conflict because `extractValidateCommand` already reads the checkbox line only; S5 is a guard.
- R4 task 1.1 reaches every THEN → not a conflict; the fixtures follow the revised D1.
- R5 C1 vs Rule 1 → not a conflict.
- R6 K1 only adds citations for checked items → not a conflict.
- R7 Non-goals vs propose-time checks → not a conflict; `scenarioCitations` is unchanged.
