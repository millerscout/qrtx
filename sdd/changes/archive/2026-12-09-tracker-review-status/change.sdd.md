```change
name: tracker-review-status
status: complete
packages: []
issues: ["kaneo:wsbm1q6qo2nohzvcgutcr78e"]
```

## Why

`.sdd.yaml` has no `tracker.review_status`, so when a change passes `finish-apply` its Kaneo card stays In Progress and `/sdd-archive` completes it before the PR merges. The owner wants the card to sit in In Review from `finish-apply` until the PR merges.

## User request

"Add review_status In Review": set `tracker.review_status: In Review` in `.sdd.yaml`, the one file this repository's tracker is configured in. The `qrtx-board` checkout had it before the tracker switch (`kaneo-local-tracker`), and the switch did not carry it over.

## Acceptance

- `.sdd.yaml` holds `tracker.review_status: In Review` and nothing else changes in it.
- `qrtx tracker check --json` reports a passing `review_status` row against the Kaneo project, because that project has an issue in In Review or the check can say it is not verified without failing.
- The docs table in `docs/providers.md` already describes the effect, so no doc changes.

## Requirements

- Q1 `.sdd.yaml` SHALL set `tracker.review_status` to `In Review`, and the Kaneo project SHALL have a status of that name.

## Scenarios

- S1 (Q1) WHEN `qrtx tracker check --json` runs against the configured Kaneo project after the edit THEN its `review_status` row is `ok` and no other row fails.

## Decisions

- D1 Set the key in the committed `.sdd.yaml` so every worktree and session gets it. Rejected: a user-level setting, because `tracker.review_status` is read from `.sdd.yaml` only.
- D2 Accept that archive then leaves each card in In Review until `qrtx tracker land` after the merge. Rejected: leave it unset, because that is the behaviour the owner is changing.

## Risks

- A card is left In Review after its PR merges if nobody runs `qrtx tracker land` → the cleanup step after each merge runs it; the board shows the stragglers.
- The Kaneo project has no status named `In Review` → S1 fails before the change is archived.

Deploy: n/a (one config key)

Rollback: n/a (remove the key; cards already In Review are moved with `qrtx tracker land` or `close`)

## Observed

- `.sdd.yaml` on main has `tracker.backend: kaneo`, the project and URL, `previous` and `applied`, and no `review_status` (`git show origin/main:.sdd.yaml`).
- `docs/providers.md` lines 448 and 456: `finish-apply` passing moves the card to `tracker.review_status`, `/sdd-archive` keeps it there when the key is set, and `qrtx tracker check` reports a `review_status` line (read-only: passes only when some issue already holds that status).
- An earlier `qrtx tracker check --json` against this project on 2026-12-07 reported `"In Review" is held by nkz6n78edckx9c5lu43scrhj`.

## Assumptions

- The Kaneo project still has an In Review column; S1 checks it.

## Non-goals

- Changing how `tracker land` works, or adding it to any hook.

## Tasks

- [x] 1.1 Add `review_status: In Review` under `tracker:` in `.sdd.yaml`; verify: `qrtx tracker check --json` shows the `review_status` row `ok`, covers S1

## Validate

- [x] V1.1 manual: `qrtx tracker check --json` has no failing row and a `review_status` row that is `ok`, covers S1

## Constitution

- C1 Rule 1 → this is the sdd plan for the config change.
- C2 Rule 2 → the config edit and the archive land in one PR; nothing is pushed before it is ready.
- C3 Rule 3 → Validate is one targeted manual check.
- C4 Rule 4 → the edit uses the Edit tool and is not chained with a test, commit or push.
- C5 Rule 6 → the worktree is removed after the merge.
- C6 Rule 7 → the request names one file and one check (the simple band), so there is no plan mode; the agent asks once, naming push and PR, before pushing.
- C7 Rule 8 → no credential is involved.

## Review

- None: the review packet had no hints; claims Q1, S1, D1, D2 and C1 to C7 were read against `docs/providers.md` lines 448 to 473 and `.sdd.yaml`, and no conflict was found.
