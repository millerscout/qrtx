```change
name: auto-card-all-backends
status: complete
packages: []
```

## Why

The To Do → In Progress → In Review → Done flow only starts if someone runs `qrtx tracker card <slug>`. Nothing in `change new` or `finish-propose` calls it, so a change begun without that step has no card and never moves (no In Progress, no In Review at `finish-apply`, no Done at `land`). Projects work around it with hand-written rules in AGENTS.md. The flow was also proven on Kaneo only; Planka, Jira and GitHub share the core path but their native status handling differs, and GitHub silently turns `review_status` into plain "started".

## User request

"the auto-create cards, settle then on inprogress, doing review and done is not working properly yet", then "will it work on any project that uses qrtx?" and "yes, include the per-backend tests". Make the card automatic from the change's start, and prove the flow on each backend qrtx ships a tracker plugin for. For GitHub the user chose to reject `review_status` instead of mapping it.

## Acceptance

- On a project with a hosted tracker, `qrtx change new <slug>` leaves one card for the change, In Progress, linked under `issues:`, with no extra command.
- A project on the `file` backend, with `tracker.auto_card: false`, or whose change already links an issue, gets no new card and no error.
- A tracker that is down, or a failed create, never makes `change new` or `finish-propose` fail; the next `finish-propose` creates the missing card, once.
- For Kaneo, Planka and Jira the sequence create, start, review move, land reaches the board's In Review and Done statuses in a test against each provider's fake API; GitHub reaches started and closed.
- A GitHub repo whose `.sdd.yaml` sets `tracker.review_status` (hand-edited, or carried over by a same-place `tracker setup`) is refused by `tracker setup` and `tracker check` with a message saying why, instead of silently acting as "started".

## Requirements

- Q1 `change new` SHALL create and start a card for the change when the tracker is hosted and `tracker.auto_card` is on, and report the card ref.
- Q2 `change new` and `finish-propose` SHALL never fail, and never create a second card, because of the tracker: file backend, auto_card off, an existing `issues:` link, a finished card of a reused slug, an unreachable tracker and a retry each leave the change usable.
- Q3 `finish-propose` SHALL create the card for a change that still has none, so a change scaffolded by hand or before the upgrade gets one.
- Q4 For each of Kaneo, Planka and Jira, the sequence core sends (create unstarted, start, move to `review_status`, complete) SHALL end on the board's matching statuses; a `review_status` the board or workflow lacks SHALL fail as `invalid_transition` naming the missing status, not stay queued forever.
- Q5 `qrtx tracker setup` and `qrtx tracker check` SHALL refuse a `tracker.review_status` set on the GitHub backend, because GitHub issues have no status to hold it; the guard sits where the config is validated and in `check` before `checkReviewStatus`, so it covers a hand-edited file and a carried-over value.
- Q6 The GitHub flow SHALL still reach started (label) and closed without `review_status`.

## Scenarios

- S1 (Q1) WHEN `qrtx change new x` runs on a repo whose tracker is hosted (helper plugin) with auto_card on THEN stdout names a card, `change.sdd.md` has `issues:` with that ref, and the tracker holds one issue for slug `x` in category started.
- S2 (Q2) WHEN the backend is `file`, or `tracker.auto_card: false`, or the change already links an issue THEN `change new` prints no card line, creates no issue and exits 0.
- S3 (Q2) WHEN the tracker is unreachable during `change new` THEN the change is created, the command exits 0 with a warning that says to run `qrtx tracker card <slug>`, and the next `finish-propose` creates exactly one card.
- S12 (Q2) WHEN the card is created but starting it fails (the change has no `issues:` link yet) THEN `change new` exits 0, and the next `finish-propose` finds the open card by its change tag and links and starts it without creating a second one.
- S4 (Q2) WHEN `change new` is run for a slug whose earlier card is finished THEN no card is made and the output names the old card and the `tracker start` override.
- S5 (Q3) WHEN a change has no `issues:` link and `finish-propose` runs THEN a card is created and started, and running it again creates nothing.
- S6 (Q4) WHEN the Kaneo provider runs create (unstarted), start, `In Review`, complete against its fake API THEN the issue shows To Do, In Progress, In Review and Done, in that order, and the slug form `in-review` also lands on In Review.
- S7 (Q4) WHEN the same sequence runs against the Planka provider with `"lists":{"started":"In Progress"}` and a fake board with lists To do, In Progress, In Review (an active list added with `AddList`) and Done THEN the card ends in each list in order.
- S8 (Q4) WHEN the same sequence runs against the Jira provider and its fake workflow (transitions to In Progress, In Review, Done) THEN the issue passes through those statuses and ends done.
- S9 (Q4) WHEN `review_status` names a status the board or workflow does not have (Kaneo column, Planka list, Jira transition) THEN the provider answers `invalid_transition` with the allowed names (for Jira the test sets the fake's transitions without "In Review", as `jira_test.go` does), and the core drain drops the review move, only that move, with a warning naming `tracker.review_status`.
- S10 (Q5) WHEN `qrtx tracker setup github …` or `qrtx tracker check` runs on a GitHub repo whose `.sdd.yaml` already sets `tracker.review_status` THEN it exits non-zero with a message that GitHub has no review status, and writes nothing; with `review_status` unset both work as before.
- S11 (Q6) WHEN the GitHub provider runs create, start, complete against its fake API without `review_status` THEN the issue is open with the started label after start, and closed (completed) with the label cleared after complete.

## Decisions

- D1 `change new` calls `EnsureCard` from the CLI layer (`src/core/cli/cli.go`, the `new` case), after the scaffold, and then opens the tracker and drains the outbox (`DrainOutbox`, as the archive path does) so the start move is sent now, not left queued; `FinishPropose` calls the same best-effort wrapper as a backstop, on the path of `ReviewAfterApply` (warning only, never an error). An open or drain failure is a warning and leaves the move queued. `finish-propose` tests on a fake-backed repo therefore expect the extra card. Rejected: calling it inside `NewChange`, because tests and other callers of the library function would start making network calls; and only at `finish-propose`, because the card should show In Progress when work begins, not after planning.
- D2 One idempotent function, `EnsureCard`, serves `tracker card`, `change new` and `finish-propose`; its deterministic `client_ref` and finished-card guard (already in `tracker_review.go`) are what keep it single. Rejected: a second creation path, because two paths would drift and could double-create.
- D3 The card title at `change new` is the humanised slug (existing behaviour); `tracker title <ref>` or `--title` changes it. Rejected: waiting for a title from the manifest, because the manifest is still TBD at that point.
- D4 Per-backend proofs are provider-level tests that send the exact calls core sends (`CreateIssue` unstarted, `TransitionIssue` started, native `review_status`, completed) against each provider's own fake API, plus one core test with the helper plugin for the auto-card behaviour. Rejected: building every plugin binary inside core tests, because it is slow, hits Rule 5, and the core guards are already covered by `tracker_review_test.go`.
- D5 GitHub refuses `review_status` (`setup` and `check`) and its docs row says the review stage is unsupported there. Rejected: mapping it to an `in-review` label, chosen by the user, because it adds provider behaviour and config for a stage GitHub cannot show natively; revisit as its own change.
- D6 Jira, Kaneo and Planka are tested through their existing fake APIs. Jira and Kaneo already model In Progress, In Review and Done, so their fakes do not change; the Planka test binds `lists.started` to "In Progress" and adds an active "In Review" list with `AddList`, so its fake does not change either. Rejected: a live Jira or Planka, because no such instance is available and the fakes already model the protocol.

- D7 The `/sdd-propose` skill and the `docs/providers.md` board-flow row change from "run `tracker card <slug>` before `change new`" to "run `change new <slug>`; it makes the card", and `tracker card <slug>` stays as the retry and as the way to start a card for a change scaffolded earlier (it reuses an existing change). Rejected: keeping the old order, because `tracker card` first scaffolds the change and a later `change new` then fails with "already exists".
- D8 `tracker setup --config review_status=…` is not special-cased: that flag feeds the provider config, not `tracker.review_status`, so the GitHub guard covers the repo setting only (S10). Rejected: refusing `--config review_status=` on GitHub too, because that key reaches only the provider's own config, where an unknown key is already ignored, so refusing it would guard nothing.

## Risks

- A card made at `change new` for a throwaway or mistyped slug clutters the board → the card is created once per slug, `tracker close <ref> --canceled` archives it, and the output prints the ref.
- `change new` becomes slower on a hosted tracker → the call is best effort with the tracker's existing timeout, and a failure is a warning, never an error.
- Behaviour change for projects that already run `tracker card` by hand → the second call is a no-op (existing link), so nothing is created twice.
- The fake APIs may not model a status the plan assumes (Planka In Review list, Jira transition) → extend the fake in the same task and say so in the diff.

Deploy: n/a (a core release; a project that updates gets automatic cards, one that does not keeps the manual command; plugins are unchanged except the GitHub refusal, which lives in core).

Rollback: n/a (nothing persists beyond cards the tracker already holds; revert the commit and the old manual flow returns).

## Observed

- `EnsureCard` is called from one place only: `src/core/cli/tracker.go:471` (the `card` subcommand). `src/core/change.go:65` `NewChange` and `src/core/cli/cli.go:230` (`new`) and `src/core/finish.go:16` `FinishPropose` never call it. Command run: `grep -n "EnsureCard\|AutoCard()" -r src --include=*.go | grep -v _test` listed only `tracker_review.go:251` and `cli/tracker.go:471`.
- `EnsureCard` (`src/core/tracker_review.go:251`) already skips when auto_card is off, when the change links an issue, and for a finished card of a reused slug, and sets a deterministic `client_ref`.
- `ReviewAfterApply` (`src/core/tracker_review.go:90`) is the best-effort pattern to copy: it never fails and prints `tracker: <n> pending`.
- `src/core/tracker_review_test.go` has `TestEnsureCard`, `TestEnsureCardOffAndDown` and the review-flow tests using the helper plugin (`src/core/tracker_helper_test.go`).
- GitHub: `src/qrtx-tracker-github/provider/github.go:431` `TransitionIssue` ignores `native` for every category except canceled, so a `review_status` becomes started plus the label with no error.
- Jira: `src/qrtx-tracker-jira/provider/jira.go:434` picks the transition whose target name equals `native`, else returns `invalid_transition` with the allowed names. Its fake workflow has In Progress, In Review and Done (`fakeapi/fakeapi.go:66-68`).
- Planka: `src/qrtx-tracker-planka/provider/planka.go:523` `target` picks the list named by `native`, else `invalid_transition` listing the lists.
- Kaneo: its fake has columns In Progress, In Review, Done (`fakeapi/fakeapi.go:131-133`); the flow was run against a real local Kaneo earlier in this work.
- `src/core/tracker_setup.go:31` writes `review_status` for any backend.

## Assumptions

- `StartFromIssueWith` links an issue to a change that already exists (the `tracker card` path is documented to work after `change new`). To confirm in task 1.1 by test S1.
- The Planka and Jira fakes can be given the In Review list or transition without changing the existing tests' expectations.
- The core helper plugin (`tracker_helper_test.go`) is enough to model a hosted backend for S1 to S5.

## Non-goals

- A GitHub review label (D5).
- Changing how `land` is run or wiring it into dss CI.
- Changing the card title from the manifest after `change new`.
- Any live-tracker test on Jira or Planka.

## Deferred

- `tracker-next-task` (card kaneo:u3wfqls9mhgagusvepdu390o on the qrtx board): ask what task is next from the tracker.
- `kaneo-iap-key-proxy` (card kaneo:yy1paawja5qu4a4hxhuvhgau): Kaneo behind IAP without a per-person key.

## Tasks

- [x] 1.1 In `src/core/tracker_review.go` add `EnsureCardAfter(repoRoot, slug, stderr)`, a best-effort wrapper of `EnsureCard` that opens the tracker, prints `card <ref> started for <slug>` or the skip reason, warns on failure and never returns an error. verify: `go test ./src/core -run 'TestEnsureCard'`
- [x] 1.2 Call it from the `new` case in `src/core/cli/cli.go` after `NewChange`, with an `OpenTracker` and `DrainOutbox` so the start move is sent, and from `FinishPropose` in `src/core/finish.go` when the manifest has no `issues:`. verify: `go test ./src/core/cli -run 'TestChangeNewCard'`
- [x] 1.3 In `src/core/tracker_config.go` (`validateTrackerConfig`, which `OpenTracker` runs for `setup`, `check` and every other tracker command) refuse a `review_status` on the `github` backend with the message from S10. verify: `go test ./src/core -run 'TestReviewStatusGitHub'`
- [x] 1.4 Add `src/core/tracker_autocard_test.go` and `src/core/cli/change_card_test.go` for S1 to S5 with the helper plugin. verify: `go test ./src/core/... -run 'TestAutoCard|TestChangeNewCard'`
- [x] 1.5 Add `src/qrtx-tracker-kaneo/provider/flow_test.go` for S6 and the Kaneo half of S9. verify: `go test ./src/qrtx-tracker-kaneo/provider -run 'TestFlow'`
- [x] 1.6 Add `src/qrtx-tracker-planka/provider/flow_test.go` for S7 and the Planka half of S9; the test adds the In Review list itself, so the fake API does not change. verify: `go test ./src/qrtx-tracker-planka/provider -run 'TestFlow'`
- [x] 1.7 Add `src/qrtx-tracker-jira/provider/flow_test.go` for S8 and the Jira half of S9. verify: `go test ./src/qrtx-tracker-jira/provider -run 'TestFlow'`
- [x] 1.8 Add `src/qrtx-tracker-github/provider/flow_test.go` for S11. verify: `go test ./src/qrtx-tracker-github/provider -run 'TestFlow'`
- [x] 1.9 Update `src/core/skills/sdd-propose/SKILL.md` and the board-flow section of `docs/providers.md` per D7 (card is automatic from `change new`; `tracker card` is the retry), with a backend support table where GitHub review is unsupported. verify: `go test ./src/core -run 'TestDocs'`

- [x] 1.10 Keep two existing tests on the behaviour they prove now that `change new` and `finish-propose` make a card: `src/core/cli/tracker_scoped_test.go` scaffolds its change with `NewChange`, and `src/core/cli/tracker_mirror_test.go` (`TestMirrorNoIssue`) sets `auto_card: false`. verify: `go test ./src/core/cli -run 'TestMirrorNoIssue|TestTrackerSetupScopedOldUnreadable'`

## Validate

- [x] V1.1 `go test ./src/core -run 'TestEnsureCard|TestAutoCard|TestReviewStatusGitHub'` covers S1,S2,S3,S4,S5,S10,S12
- [x] V1.2 `go test ./src/core/cli -run 'TestChangeNewCard'` covers S1,S2,S3
- [x] V1.3 `go test ./src/qrtx-tracker-kaneo/provider ./src/qrtx-tracker-planka/provider ./src/qrtx-tracker-jira/provider ./src/qrtx-tracker-github/provider -run 'TestFlow'` covers S6,S7,S8,S9,S11

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan is `sdd/changes/auto-card-all-backends/`, passed through `finish-propose` before code.
- C2 Rule 2 (plan, code and archive in one PR) → apply ends with `/sdd-archive auto-card-all-backends` on the implementing branch before the PR is opened.
- C3 Rule 3 (Validate lines are targeted) → V1.1 to V1.3 name tests by `-run` and package; no full-suite line.
- C4 Rule 4 (Edit tool, no chaining) and Rule 5 (long tests in the background) → edits use Edit or Write and each command runs alone; the provider runs are single-package `-run` runs, so none is long.
- C5 Rule 6 (no empty or useless folders) → the only new files are tests next to the code they test; the skill and docs are edits to existing files (task 1.9).

## Review

- R1 A1,S1,D1 `EnsureCard` only queues the start move, and `change new` had no drain, so the card would stay To Do → D1 now opens the tracker and drains the outbox after `EnsureCard`; failures are warnings (task 1.2).
- R2 S10,Q5,A5 `tracker setup` has no `review_status` flag (`--config` feeds provider config), and `check` would pass on GitHub because its transition ignores `native` → S10, Q5 and A5 now cover a repo that already sets `tracker.review_status`; the guard is in config validation and in `check` before `checkReviewStatus` (task 1.3); D8 leaves `--config review_status=` alone.
- R3 S7,D6 the Planka fake has no "In Progress" or "In Review" list by default → S7 and D6 say the test binds `lists.started` to "In Progress" and adds an active "In Review" list with `AddList`; no fake change.
- R4 D1,C1 the skill and `providers.md` say to run `tracker card` before `change new`, which a new `change new` card breaks ("already exists") → D7 and task 1.9 update both; C5 allows edits to those existing files.
- R5 M1,S3 an unreachable tracker is not the only partial failure → not a conflict because `EnsureCard` finds an open card by its change tag and reuses it; S12 adds the case create ok, start fails, retry makes no second card.
- R6 S9,Q4 for Jira "status missing" and "not reachable from here" are the same `invalid_transition`, and only the review move is dropped, not the start → not a conflict because the warning names `tracker.review_status` and lists the allowed names; S9 now says the Jira test removes "In Review" from the fake's transitions and that only the review move is dropped.
- R7 A4,S6,S8,D6 Kaneo and Jira fakes already model the stages → not a conflict because D6 now says those two fakes do not change.
- R8 D1 a `finish-propose` backstop makes a library function reach the tracker → not a conflict because it is gated by `auto_card` (off on the file backend); D1 now says it takes the `ReviewAfterApply` path and that fake-backed `finish-propose` tests expect the extra card.
- R9 C1-C5 the plan touches `SKILL.md` and `providers.md`, which no C line covered → C5 now names them; no rule is broken.
