```change
name: auto-land-merged
status: complete
packages: []
issues: ["kaneo:uhz1evorqpk30t46vmz1avxb"]
```

## Why

After a pull request merges, its card stays In Review until someone runs `qrtx tracker land`, and on this board nobody does. The sync daemon already works on an interval, so it can see which of those changes are archived on the default branch and close the cards.

## User request

{: id="user-request"}
"can we make like when merged we identify and close the card in kaneo?" Then "Yes, plan it" for: when a session starts, qrtx fetches and moves to Done any card still in review whose archived change is on origin's default branch.

## Acceptance

- After a PR merges, its In Review card moves to Done without a command: shortly after a session starts, or within one poll interval while a session is live.
- A card whose change is archived only on a branch that has not merged stays In Review.
- Cards linked before a tracker migration close too.
- Session start is no slower, and an unreachable git remote or tracker only delays the close.

## Requirements

- Q1 qrtx SHALL move an In Review card to Done when every change the card links, in any repository, can be shown archived on this repository's origin default branch.
- Q2 qrtx SHALL leave a card alone when its merge cannot be shown: not merged, not linked to a change of this repository, or still being worked.
- Q3 The check SHALL run in the sync daemon, and a failed fetch or tracker call SHALL only delay it.
- Q4 qrtx SHALL close a given card for a given set of archived changes once, however many sessions or worktrees run.
- Q5 A user SHALL see what was closed and SHALL be able to turn the behaviour off.

## Scenarios

- S1 (Q1) WHEN the archive of the card's change is on `origin/main` (squash merge included) and the local checkout has not pulled, THEN the card moves to Done.
- S2 (Q1) WHEN the card's ID differs from the one in the archived manifest because the tracker was migrated, THEN the card still moves to Done.
- S3 (Q2) WHEN the change is archived on the current branch only, THEN the card stays In Review.
- S4 (Q2) WHEN the card also links a change that is not archived on `origin/main`, THEN it stays In Review.
- S5 (Q2) WHEN a card links a change of another repository or another subproject (even next to a merged one), or no change, or only refs with a role (phase, deferred, domain), THEN it is not moved.
- S6 (Q2) WHEN a checkout that already holds the archive has a new active change with the same slug, THEN the card stays In Review.
- S7 (Q3) WHEN the daemon is disabled (`CI`, `--no-daemon`, `QRTX_NO_DAEMON=1`), the repository has no `origin`, the tracker is the file backend or `tracker.review_status` is unset, THEN nothing is fetched or moved.
- S8 (Q3) WHEN the fetch fails, THEN the last known `origin` ref is used; WHEN the tracker is unreachable, THEN the next interval tries again, and `sync begin --hook` returns without waiting for either.
- S9 (Q4) WHEN someone moves a card back to In Review after qrtx closed it, THEN it stays In Review.
- S10 (Q4) WHEN two worktrees are live at once, THEN one transition is sent.
- S11 (Q5) WHEN a card is closed, THEN `qrtx sync inbox` shows a line naming the card and the change.
- S12 (Q5) WHEN `.sdd.yaml` of any worktree has `tracker.auto_land: false`, THEN nothing is moved, a tracker setup or migration keeps the key, and `qrtx tracker land` works as before.
- S13 (Q2) WHEN an active manifest in any worktree links the card, its slug not yet archived on `origin/main`, THEN the card stays In Review.
- S14 (Q2) WHEN the card links a change whose slug has a later archive in a worktree that `origin/main` lacks, THEN it stays In Review.
- S15 (Q4) WHEN the card has left In Review before qrtx writes, THEN qrtx does not move it; a failed write is retried at the next interval and announces nothing.

## Decisions

- D1 The check is daemon work beside `pollRoot`, with its own last-run stamp. `sync begin --hook` already starts the daemon, whose first tick runs it. Rejected: doing it inside the SessionStart hook because a fetch and tracker calls would delay every start, resume and compaction. Rejected: a second detached process because the daemon already has locking, logging and an off switch.
- D2 A card is matched by its own change links (`sdd` entries with an empty role), not by the IDs in archived manifests. Every such link must be shown merged here: a link to another `repo` holds the card. In a project below the git top level, or with `project` configured, the link's `project` must match too. A card linked by an active manifest in any worktree is held, unless that slug is archived on the remote ref and the worktree does not yet hold that archive. Rejected: manifest `issues:` alone because migrated cards have new IDs and the old ones answer 404.
- D3 Merged means `git ls-tree origin/<default>`, run at the project root, shows `sdd/changes/archive/<date>-<slug>/change.sdd.md` for every linked change. A worktree with an archive of that slug which the ref lacks, by folder name or by manifest content, or with an active folder of it next to the ref's archive, holds the card; such an unmerged archive also holds the cards its manifest links. The live checkout is always among the worktrees read. Rejected: the GitHub API because it needs a token and another login; rejected: the working tree because a feature branch holds the archive before the merge.
- D4 Only a remote-tracking ref counts (`origin/HEAD`, else `origin/main`, else `origin/master`). Rejected: `defaultBranchRef` because it can return a local `main` with unpushed archives.
- D5 Closed cards are recorded in a state file keyed by card ref and the dated archive folder names. Rejected: closing whatever is in review each time because a card reopened by hand would be closed again.
- D6 On by default wherever `tracker.review_status` is set and the backend is not `file`. Rejected: opt-in because the user asked for it to happen; rejected: the file backend because a daemon would edit tracked files in the working tree.
- D7 Manual `tracker land` is unchanged. Rejected: rewriting it here because its promise is about the local archive.
- D8 The pass re-reads each card, requires `tracker.review_status`, transitions it directly, and records and announces only on success. Rejected: the outbox because it is per worktree, a removed worktree strands the write, and a late write could move a card that has left review.
- D9 The pass lists the cards of every category that is not final itself, following the cursor, keeps those whose status is `tracker.review_status` (a board may file that column as unstarted), and stamps its last run on every attempt. It runs in its own daemon goroutine, so a hanging remote does not hold the outbox, watch or poll. Rejected: reusing the list of `pollRoot` because it stops at 200 cards and stamps only on success.
- D10 `auto_land: false` in any worktree of the project turns it off for all, and the pass checks `daemonDisabled` itself. Rejected: each worktree's own setting because an older branch would keep closing cards.

## Risks

- A card closes before its work is really done → S3 to S6, S13 and S14 hold it.
- The first run closes a backlog at once (18 cards on this board today) → that is the intent; each is reported in the inbox and `sync.log`, and a card can be moved back and stays (S9).
- A fetch hangs the daemon → timeout, `GIT_TERMINAL_PROMPT=0`, and ssh in batch mode unless the user set `GIT_SSH_COMMAND`.
- Tests reach the live board → the pass checks `daemonDisabled`; tests use a temporary repository, a bare `origin` and a fake tracker.
- PRs: one for the change.

Deploy: ship the binary; hooks are unchanged, and an already running daemon picks the behaviour up when it next starts (`qrtx sync stop` to hurry).

Rollback: set `tracker.auto_land: false`, or install the previous release; move a wrongly closed card back by hand, and it stays.

## Observed

- `src/core/tracker_review.go` `QueueLand` reads archives from the working tree and resolves manifest refs; with no slug it moves only cards whose status is `tracker.review_status`, and it skips cards another active change links.
- `qrtx tracker get kaneo:hypbksmt13yq4n3r3x3irj8e` returns HTTP 404, while card `tvixvjpcdi4kaap1jp96se8a` (client_ref `migrate:kaneo@localhost:5173/…:hypbksmt13yq4n3r3x3irj8e`, change `init-and-config-options`) is In Review. So `tracker land` cannot close it.
- `qrtx tracker list --status started --json` on 2026-12-26: 19 cards In Review, 18 of them with every linked change archived on `origin/main` (not `orca-project-setup`); 2 In Progress.
- `src/core/sync_daemon.go` runs `daemonRootWork` for every live root each tick and checks `daemonDisabled` only when starting a daemon; `src/core/sync_watch.go` registers `watchRoot` and `pollRoot`, and `pollRoot` lists up to 200 issues and stamps only on success.
- `src/core/tracker/issue.go` `SDDRef` has `repo`, `project`, `change` and `role`; `IssueFilter` has `categories` and `cursor`; `src/core/tracker_lifecycle.go` adds a ref with `RepoName(repoRoot)` when a change starts.
- `src/core/repoconfig.go`, `src/core/tracker_config.go`, `src/core/tracker_applied.go`, `src/core/tracker_defaults.go`, `src/core/tracker_setup.go` and `src/core/tracker_migrate.go` carry `auto_card`, the model for a new tracker toggle; `src/core/sync.go` holds the event kinds.
- New files: `src/core/tracker_autoland.go`, `src/core/tracker_autoland_test.go`, `changelog.d/auto-land-merged.md`. The switch, `auto_land`, is documented in `docs/config.md`.

## Assumptions

- A change that is archived on the default branch has shipped (constitution Rule 2 puts plan, code and archive in one PR; with `pr_mode: phase` the archive is in the last PR).

## Non-goals

- Closing cards at the instant of the merge (no webhook or CI job).
- Cards with no change link; `qrtx tracker land` stays the way to close those.
- A reused slug whose new work exists in no local worktree.
- A daemon already running for another session is not stopped by a later session's `--no-daemon` or `CI`.

## Deferred

- `qrtx tracker land` still skips migrated cards, because it matches manifest IDs.

## Tasks

### Phase Close merged cards
{: id="phase-01" status="accepted" file="phases/01-close-merged.md"}

## Validate

- [ ] V1.1 `go test ./src/core -run AutoLand -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S12,S13,S14,S15
- [ ] V1.2 `go test ./src/core -run 'TrackerConfig|TrackerDefaults|Review|Land' -count=1` covers S12

## Constitution

- C1 Rule 1 → planned with sdd before any code.
- C2 Rule 2 → plan, code, changelog and archive go in one PR.
- C3 Rule 3 → V1.x run named tests only.
- C4 Rule 8 → no new credential; the daemon uses the saved tracker login and git's own.
- C5 Rule 9 → `pr_sync` is unset; the branch starts from current `origin/main`.

## Review

- R1 S3,S6,D3,D5 a reopened slug matched an old archive → D3 and D5 use dated folders and worktree holds (S14); the no-worktree case is a Non-goal.
- R2 Q1,D2 another repository's unfinished link was ignored → any such link holds the card (S5).
- R3 Q4,D5 a queued close is not a close → D8 writes directly (S15).
- R4 Q2,D2 the other-active-change guard was dropped → D2 keeps it (S13).
- R5 D2,D3 monorepo slugs collide → D2 compares `project` there; D3 reads from the project root.
- R6 S12 two files copy `auto_card` by field, and S11 needs `src/core/sync.go` → added to tasks 1.2 and 1.3.
- R7 S12 a stale worktree kept closing → D10.
- R8 S7 `daemonDisabled` is checked only at start → D10 and Non-goals.
- R9 S12 V1.2 matched no review test → filter widened.
- R10 S8 success-only stamp retries every tick → D9.
- R11 Q1,S11 the poll list stops at 200 → D9; the poll may add its own `remote_change` line, which is accepted.
- R12 uncited writers of `sdd/changes` → not a conflict because D3 reads the remote tree, and the local cases are R1 and R4.

## Gaps

- G1 Scenarios S10 one transition across two worktrees needs the record shared by the project, not by root → applied: task 1.2 says the record and stamp live in the project's state folder, under the state lock.
- G2 Risks an already running daemon keeps the old binary until it restarts → none: stated on the `Deploy:` line.
- G3 Deferred manual `tracker land` misses migrated cards → deferred: listed under Deferred.
- G4 Tasks `README.md` has no tracker-land text to change that this plan relies on → none: `docs/config.md` documents the switch.
