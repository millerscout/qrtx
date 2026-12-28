```change
name: profile-skipped-paths
status: complete
packages: []
issues: ["kaneo:x3pxdgqwstkmqrig4sb8uxw4"]
```

## Why

The performance pass of 2026-12-28 (`perf-hot-paths`, `perf-second-round`) timed and fixed the paths a session hits most. Four paths were left unmeasured, or measured once without a look at where the time goes: the daemon's remote poll, `change finish-apply`, `change finish-propose` (1.0 s) and `sync compact --hook` (109 ms). This change measures them the way the earlier ones were measured, records the numbers, and files a card for each one that is slow enough to fix. It fixes none of them: a fix is its own plan, with its own check.

## User request

{: id="user-request"}
Check later: profile the paths the 2026-12-28 performance pass skipped

Not profiled: the daemon's remote poll (sync_watch.go pollRoot), change finish-apply, finish-propose (1.0 s; goes through finish.go:43 and :186, may compute review hints more than once), and sync compact --hook (109 ms, runs only before compaction).

Tracker: `kaneo:x3pxdgqwstkmqrig4sb8uxw4`

## Acceptance

- Each of the four paths has a measured median in milliseconds, with the command, the number of runs and the binary it ran, recorded in this plan's Observed section.
- Each path whose median is over 250 ms (the poll's own work over 50 ms, since it runs in the background every tick) has a backlog card labelled `performance` that names the path, the number and the place in the code the time goes.
- The measuring leaves no file in the repository besides the plan and its archive, and never writes to the project's real tracker.

## Requirements

- Q1 The measuring SHALL time each of the four paths with at least 9 alternated runs and report the median.
- Q2 The measuring SHALL turn each path over its threshold into a backlog card, and SHALL NOT fix it in this change.
- Q3 The measuring SHALL run against a throwaway clone with the file backend, and SHALL leave no script, benchmark or output in the repository.
- Q4 The measuring SHALL record a path under its threshold as measured and left alone, with its number.

## Scenarios

- S1 (Q1) WHEN `finish-propose`, `finish-apply` and `sync compact --hook` are each run 9 times on the clone THEN Observed holds each command, the binary's version and the median in ms.
- S2 (Q1) WHEN the poll's own work is timed with a fake tracker that lists 200 issues THEN Observed holds the median of `pollRoot` in ms, and says the network time of a real tracker is not part of it.
- S3 (Q2) WHEN a median is over its threshold THEN `qrtx tracker list` shows a new backlog card labelled `performance` whose text holds the path, the median and the code location.
- S4 (Q4) WHEN a median is under its threshold THEN Observed says `under threshold, left alone` with the number and no card is made for it.
- S5 (Q3) WHEN the work is done THEN `git status --short` shows no file other than `sdd/changes/` entries and the card's archive, and the real tracker holds no issue or move made by the measuring other than the cards of S3.

## Decisions

- D1 The thresholds are 250 ms for a command a session runs between steps and 50 ms for one tick of the daemon's poll. Rejected: a single threshold for all four, because the poll runs in the background where 250 ms costs nobody a wait and 50 ms every tick is still wasteful.
- D2 The commands are timed on a throwaway clone of this repository in the scratchpad, with `tracker.backend: file`, and with the binary built from `main`. Rejected: timing in this checkout, because `finish-apply` and `finish-propose` move cards and mirror to the tracker.
- D3 The poll is timed with a temporary test file in `src/core` that uses the fake tracker, deleted before the archive. Rejected: a committed benchmark, because nothing here asks to keep timing it and Rule 6 leaves out files that serve nobody.
- D4 The cards are made with `qrtx tracker add`, one per path, and the plan fixes nothing. Rejected: fixing what is slow here, because each fix needs its own scenario and a before-and-after check.

## Risks

- A timing on a busy machine is noisy → alternate runs, take the median of 9 and say how many runs were slow outliers.
- The file backend leaves out the network time of `finish-propose` (mirror, card) → say so in Observed; the Kaneo reads have their own cards.
- A measuring file is left behind → S5 checks `git status --short` before the archive.

PRs: one for the change

Deploy: n/a (nothing persists and no other process is involved)

Rollback: n/a (nothing persists; the cards are closed with `qrtx tracker close`)

## Observed

- The earlier passes timed commands the same way: `sdd/changes/archive/2026-12-28-perf-second-round/change.sdd.md` records 9 alternated runs of the old and new binary and the medians.
- `src/core/sync_watch.go:234` `pollRoot` returns at once when the last poll is younger than the interval, opens the tracker, lists up to 200 issues with `listWithoutPhases`, and writes the sync state under `withSync` when it ran. With the file backend and no host tracker it returns before the list, so the poll's own work needs a fake tracker.
- `src/core/finish.go:23` `FinishPropose` calls `ProposeContext`, `proposeFaults` and `ScoreChangeManifest` (line 48), which runs the manifest check (`manifest_quality.go:70`); `finish.go:191` runs `ValidateChangeManifest` again inside `proposeFaults`. Whether that runs the review hints twice is not measured.
- `src/core/cli/compact.go:19` `runCompact` writes the handoff facts and prints one line; the 109 ms in the card is the figure from the earlier pass, not a repeat.
- The card gave 1.0 s for `finish-propose`; no figure existed for `finish-apply` or for the poll.

### Measured

All on a clone of this repository (207 archived plans, `tracker.backend: file`), `qrtx v0.11.100+dirty` built from `main` (`9ca145f`), a 11-task finished plan as the change, 9 alternated runs through a script in the scratchpad (not committed), exit 0 each time:

- `qrtx change finish-propose --change wb`: median 1086 ms (min 851, max 1539) → over 250 ms, card `kaneo:c7448aq8uuvim34xqvsr3a67`.
- `qrtx change finish-apply --change wb`: median 383 ms (min 316, max 540) → over 250 ms, card `kaneo:d4rsctk0ymfxagmkin5d2x4f`.
- `qrtx sync compact --hook`: median 148 ms (min 109, max 191) → under threshold, left alone. It runs once before a compaction.
- `pollRoot` against the fake tracker plugin with 200 issues (a temporary test in `src/core`, deleted), 10 runs in each of 3 sessions: median 72 to 75 ms in total. Of that, `OpenTracker` is 0.2 to 0.3 ms, the `withSync` write of 200 entries 0.3 to 0.4 ms, and the plugin's list call (process start and 200 issues over the plugin protocol) 58 to 86 ms. The poll's own work is about 1 ms → under the 50 ms threshold, left alone; the list call belongs to the plugin and the Kaneo reads have their own cards. The poll runs once per interval (2 minutes by default).
- Where `finish-propose` spends it (CPU profile of 12 in-process runs, file backend): `allReviewHints` is 2170 of 5980 ms and both callers pay it, `ScoreChangeManifest` → `computeSpecDepth` 1170 ms and `proposeFaults` → `manifestFaults` 1020 ms, so the hints are computed twice per run. `reviewShare.cachedHints` (`src/core/review_share.go:107`) only keeps them while a `shareReviewScan` is open, and each caller opens its own. `ProposeContext` → `componentsFor` → `ScanGoPackages` adds 1110 ms (19%) for a change with `packages: []`.
- Where `finish-apply` spends it (12 runs): 97% is `ValidateChangeManifest` → `allReviewHints` → `reviewTouches`, one computation, of which `goDefs` parsing the Go sources is 33% and loading them 22%.
- Nothing remained in the repository: `git status --short` showed only `.sdd.yaml` (the local edit that was there before) besides `sdd/changes/`; the real tracker got the two cards and no other issue or move.

## Assumptions

- The clone of this repository with the file backend is a fair load: its 200 archived plans are what made the earlier passes slow.
- 9 alternated runs give a stable median on this machine, as they did in `perf-second-round`.

## Non-goals

- Fixing a slow path.
- Timing the network of a real tracker (the Kaneo reads have `thmeqlmr29rjg7qhblun29c4` and `wjneqrmexsxnfce81czg7mlc`).
- Keeping a benchmark in the repository.

## Deferred

- Each path over its threshold becomes its own card (S3), and its fix its own slug.

## Tasks

- [x] 1.1 In the scratchpad: build `qrtx` from `main`, clone this repository, set `tracker.backend: file`, and make a finished-looking change on the clone; time `change finish-propose` and `change finish-apply` 9 alternated times each and `sync compact --hook` 9 times; note the medians and outliers. No repository file changes. covers S1. verify: the medians are written under Observed with the command and the binary's `qrtx version`.
- [x] 1.2 Add a temporary `src/core/sync_poll_profile_test.go` that runs `pollRoot` 9 times against the fake tracker with 200 issues, print the median, and delete the file. covers S2. verify: `git status --short src/core` lists no file after the delete.
- [x] 1.3 For each path over its threshold run `qrtx tracker add "<path>: <median> ms" --label performance --priority 3 --description "<command, median, where the time goes>"`; for each under it write `under threshold, left alone` and the number under Observed. covers S3,S4. verify: `qrtx tracker list --status backlog` shows one new `performance` card per path over its threshold and none for the others.
- [x] 1.4 Check the repository and the tracker are as the plan promises. covers S5. verify: `git status --short` shows only `sdd/changes/` entries (and the local `.sdd.yaml` edit that was there before), and `qrtx tracker list` shows no card the measuring made other than those of 1.3.

## Validate

- [x] V1.1 `manual:` Observed holds a median for each of the four paths, covers S1,S2
- [x] V1.2 `manual:` each path over its threshold has a card, each under it says so, covers S3,S4
- [x] V1.3 `git status --short` lists no file but `sdd/changes/` entries and `.sdd.yaml` covers S5

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan, passed through `finish-propose` before any measuring.
- C2 Rule 2: plan, code and archive in one PR → the change is the plan and its measurements, which Rule 2 exempts from needing code; the PR holds the plan and the archive together.
- C3 Rule 3: Validate lines are targeted → V1.1 to V1.3 are manual or one `git status`.
- C4 Rule 4: Edit tool, no chained edit and test → the temporary test file is written and deleted with the Write and shell tools, and each run is its own command.
- C5 Rule 5: long test runs in the background → the 9-run timings go in the background.
- C6 Rule 6: no empty or useless folders → D3 and S5 keep the measuring files out of the repository.
- C7 Rule 7: one go-ahead per change → one go-ahead covers the cards, push and PR.
- C8 Rule 9: sync the base before the PR → `qrtx change sync-base` before the PR.

## Review

- None: read the packet and the cited code (`sync_watch.go`, `finish.go`, `compact.go`) here; this session is non-interactive and cannot start a separate reader.

## Gaps

- None: each Acceptance bullet has a task and a scenario; whether `finish-propose` computes the hints twice is left to the measuring, not guessed.
