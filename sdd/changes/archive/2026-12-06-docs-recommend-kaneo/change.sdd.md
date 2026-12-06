```change
name: docs-recommend-kaneo
status: complete
packages: []
```

## Why

Kaneo is the only provider where qrtx moves a card through the whole life of a change (To Do, In Progress, In Review, Done, since #130 and #135). The docs still present the five providers as equals, so a reader choosing a board does not learn which one gives the full flow. The fix is a recommendation in the README and in `docs/providers.md`. The `file` backend stays the default: a hosted tracker needs a URL, a project and an API key, and `qrtx init` cannot guess them.

## User request

Update `README.md` and `docs/providers.md` so qrtx recommends Kaneo as the board, while the file backend stays the default and `qrtx init` never picks a hosted tracker.

## Acceptance

- The README points a reader who wants the To Do to Done board to Kaneo and to its board-flow section, and says the default is still the `file` backend.
- `docs/providers.md` opens with a recommendation of Kaneo and says why the `file` backend stays the default.
- The links the new text adds resolve to existing headings.

## Requirements

- Q1 The README SHALL recommend Kaneo for the full board flow and SHALL state that the default backend is `file`.
- Q2 `docs/providers.md` SHALL recommend Kaneo and SHALL say that `qrtx init` never picks a hosted tracker.
- Q3 Every link the change adds SHALL point at a heading that exists.

## Scenarios

- S1 (Q1) WHEN a reader opens the README section on `qrtx init` THEN it names Kaneo, links to the Kaneo and board-flow sections, and states that the default stays the `file` backend.
- S2 (Q2) WHEN a reader opens `docs/providers.md` THEN the paragraph under the title recommends Kaneo and says `qrtx init` never picks a hosted tracker for you.
- S3 (Q3) WHEN each added link's anchor is compared with the headings of `docs/providers.md` THEN `#kaneo` and `#board-flow-to-do--in-progress--in-review--done` both match a heading.

## Decisions

- D1 Recommend Kaneo in the docs only. Rejected: making `qrtx init` default to Kaneo because setup needs a URL, a project and an API key that it refuses to guess, and the tests and offline use assume `file`.

## Risks

- A reader reads "recommended" as "required" and skips the `file` backend → the text says in the same sentence that `file` stays the default and needs no server.
- The anchor for the board-flow heading changes if the heading is renamed → S3 compares the anchors with the headings.

Deploy: n/a (docs only; nothing persists and no other process is involved)

Rollback: n/a (docs only; revert the commit)

## Observed

- `README.md` line 21 is the `qrtx init` paragraph that now carries the recommendation.
- `docs/providers.md` opens with the provider table and has a `## Kaneo` section and a `### Board flow: To Do → In Progress → In Review → Done` heading, added by #130.
- `src/core/cli/setup.go` handles `qrtx init --tracker <backend>`; the tracker step runs only when that flag is given, so `qrtx init` alone keeps the `file` backend.

## Assumptions

The wording is the author's. The `file` backend stays the default, as the user said.

## Non-goals

Changing `qrtx init`, the default backend, or any code.

## Deferred

(none)

## Tasks

- [x] 1.1 Add the Kaneo recommendation to `README.md` and `docs/providers.md`, with anchors that match headings. verify: manual: both files name Kaneo and say `file` stays the default, and both anchors match headings, covers S1,S2,S3

## Validate

- [x] V1.1 manual: README.md and docs/providers.md read as S1 and S2 describe and both anchors match headings, covers S1,S2,S3

## Constitution

- C1 Rule 1 → this change is the sdd plan for the docs edit; it is not a typo-only edit.
- C2 Rule 2 → a docs-only change is its own implementation (Rule 2's exemption); the plan, the edit and the archive land in one PR.
- C3 Rule 4 → the doc edits were made with the Edit tool and nothing chains an edit with a test, commit or push.

## Review

- None: re-read the plan against the two edited files; no claim depends on code.
