```change
name: remove-stale-flow-layout-plan
status: complete
packages: []
```

## Why

`docs-gen-flow-layout` was implemented in #118 and archived at `sdd/changes/archive/2026-12-05-docs-gen-flow-layout/` with `status: complete`. The active plan from #117 stayed behind at `sdd/changes/docs-gen-flow-layout/change.sdd.md` (status planning, no task ticked), so `qrtx change list` and `/sdd-apply` show finished work as open. Removing the leftover folder fixes that, and the archived copy keeps the record.

## User request

Remove the stale active copy `sdd/changes/docs-gen-flow-layout/change.sdd.md` of the already archived change `docs-gen-flow-layout`, so it no longer shows as active.

## Acceptance

- `qrtx change list` no longer lists `docs-gen-flow-layout`.
- The archived copy under `sdd/changes/archive/2026-12-05-docs-gen-flow-layout/` is unchanged.

## Requirements

- Q1 `sdd/changes/` SHALL hold no active copy of a change that is archived under `sdd/changes/archive/`, for `docs-gen-flow-layout`.

## Scenarios

- S1 (Q1) WHEN `qrtx change list` runs after the removal THEN its output does not contain `docs-gen-flow-layout`, and `sdd/changes/archive/2026-12-05-docs-gen-flow-layout/change.sdd.md` still exists with `status: complete`.

## Decisions

- D1 Delete the active folder and keep the archive. Rejected: archiving the stale plan again, because the change is already archived and a second archive entry would duplicate it.

## Risks

- The folder is removed while a session still holds a claim on it → no claim on `docs-gen-flow-layout` appeared in the sync inbox, and the work it describes already merged.

Deploy: n/a (docs only; nothing persists and no other process is involved)

Rollback: n/a (docs only; revert the commit to restore the folder)

## Observed

- `sdd/changes/docs-gen-flow-layout/change.sdd.md` is tracked and has `status: planning` with no ticked task; only commit `0736d31` (#117) touches it.
- `sdd/changes/archive/2026-12-05-docs-gen-flow-layout/change.sdd.md` has `status: complete`, and #118 (`12fa063`) shipped `flowOrder` and `flowSlot` in `src/core/docs_layout.go`.
- `qrtx change list` on `origin/main` printed `docs-gen-flow-layout`.

## Assumptions

Nobody is implementing the stale plan; the code it describes is on `main`.

## Non-goals

Fixing the defects a cold review found in the shipped layout (a spec of 5 to 12 nodes changes bytes, and a repeated step can put a badge off its wire). Those go on the board as separate cards.

## Deferred

(none)

## Tasks

- [x] 1.1 Remove `sdd/changes/docs-gen-flow-layout/change.sdd.md` and its folder. verify: manual: `qrtx change list` no longer lists `docs-gen-flow-layout` and the archived copy still exists, covers S1

## Validate

- [x] V1.1 manual: qrtx change list does not list docs-gen-flow-layout and the archived change.sdd.md still has status complete, covers S1

## Constitution

- C1 Rule 1 → this is the sdd plan for the removal; it is not a typo-only fix.
- C2 Rule 2 → a housekeeping-only change is its own implementation; plan, removal and archive land in one PR.
- C3 Rule 4 → each command runs on its own and nothing chains an edit with a test, commit or push.
- C4 Rule 6 → the change removes a useless folder and adds none.

## Review

- None: a second reader checked `docs-gen-flow-layout` against the shipped code and found it implemented; the removal itself depends on no code.
