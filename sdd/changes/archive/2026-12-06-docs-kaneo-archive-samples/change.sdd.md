```change
name: docs-kaneo-archive-samples
status: complete
packages: []
```

## Why

`examples/kaneo/README.md` tells a new user to delete Kaneo's onboarding sample tasks. A delete cannot be undone, and qrtx can already archive a task (`qrtx tracker close <ref> --canceled` moves it to Kaneo's Archived column, which `qrtx tracker list` hides). Archiving does the same job and can be reversed, so the README should say to archive.

## User request

Update the sample-tasks line in `examples/kaneo/README.md` to say archive, not delete.

## Acceptance

- The README line tells the reader to archive the sample tasks, names how (the Archived column or `qrtx tracker close <ref> --canceled`), and says archiving can be undone.
- The README no longer tells the reader to delete them.

## Requirements

- Q1 `examples/kaneo/README.md` SHALL tell a reader to archive Kaneo's sample tasks instead of deleting them, and SHALL name the Archived column and `qrtx tracker close <ref> --canceled` as the ways.

## Scenarios

- S1 (Q1) WHEN a reader reaches the sample-tasks line in step 2 of `examples/kaneo/README.md` THEN it says to archive the tasks, names both ways, says archiving can be undone, and the word "delete" no longer tells them to remove the tasks.

## Decisions

- D1 Archive through the existing `tracker close --canceled`. Rejected: adding a delete command to qrtx because deletion cannot be undone and the plugin protocol has no delete operation.

## Risks

- A reader skips archiving and sees the sample tasks in `qrtx tracker list` → the line says qrtx lists every active task, so archived ones drop out.

Deploy: n/a (docs only; nothing persists and no other process is involved)

Rollback: n/a (docs only; revert the commit)

## Observed

- `examples/kaneo/README.md` line 35 held the delete advice.
- The Archived row in the same README maps to the canceled category and names `qrtx tracker close --canceled`.
- On the local Kaneo board, `qrtx tracker close <ref> --canceled` archived the 5 sample tasks and `qrtx tracker list` then showed none of them.

## Assumptions

Wording is the author's.

## Non-goals

Any code change, and a delete command.

## Deferred

(none)

## Tasks

- [x] 1.1 Change the sample-tasks line in `examples/kaneo/README.md` to say archive. verify: manual: the line says archive, names both ways and says it can be undone, covers S1

## Validate

- [x] V1.1 manual: the sample-tasks line in examples/kaneo/README.md reads as S1 describes, covers S1

## Constitution

- C1 Rule 1 → this is the sdd plan for the edit; it is not a typo-only fix.
- C2 Rule 2 → a docs-only change is its own implementation; plan, edit and archive land in one PR.
- C3 Rule 4 → the edit was made with the Edit tool and nothing chains an edit with a test, commit or push.

## Review

- None: re-read the plan against the edited README line; no claim depends on code.
