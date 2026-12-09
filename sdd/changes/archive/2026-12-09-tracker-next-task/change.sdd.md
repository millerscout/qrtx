```change
name: tracker-next-task
status: complete
packages: []
issues: ["kaneo:u3wfqls9mhgagusvepdu390o"]
```

## Why

Choosing the next task means reading `qrtx tracker list` by eye and guessing which line is free: the list shows blocked, assigned and in-progress issues beside the ready ones, and nothing says whether another session already holds one. `/sdd-propose` with no argument has no input to plan from, so it asks the user for a slug even when the board already knows the answer. A read-only `qrtx tracker next` answers "what is free and most important", and the skill offers that item.

## User request

{: id="user-request"}
tracker-next-task: ask what task is next from the board (tracker next, /sdd-propose with no arg)

Tracker: `kaneo:u3wfqls9mhgagusvepdu390o` (http://localhost:5173/dashboard/workspace/cCwA2zUnh7xwkbq38mY7aX854quHWXse/project/ntirw5678bfjp7za5rq4577o/task/u3wfqls9mhgagusvepdu390o)

## Acceptance

- `qrtx tracker next` prints the open issue to do next: not started, not a phase or domain parent, not blocked by an open issue, not assigned, not held by another live session; lowest priority number first, no priority last, ties in tracker order. It adds no write of its own: no claim, card, assignment, status move or file. (Like every `tracker` subcommand it first sends writes already queued in the outbox.)
- `qrtx tracker next --count <n>` prints the first n such issues, `--session <id>` names the caller so its own claim does not hide an issue, and `--json` prints them in the shape of `tracker list --json`; when none is ready it prints nothing to stdout (`[]` with `--json`), says so on stderr and exits 0.
- When the tracker cannot be opened or read (a clone without the Kaneo login gets an `auth` error), `tracker next` exits non-zero with that error and makes no claim, card or change.
- `/sdd-propose` with no argument runs `qrtx tracker next`, offers the top issue to the user in one question, and on yes continues as for an issue ref (`qrtx sync claim`, then `qrtx tracker start`); when `next` fails or finds nothing it asks the user for a slug or description instead.

## Requirements

- Q1 `qrtx tracker next` SHALL choose from open issues of the configured tracker that are not started, ordered by priority.
- Q2 `qrtx tracker next` SHALL leave out an issue another party is working or waiting on: a phase or domain parent, an issue blocked by an open issue, an assigned issue, and an issue claimed by another live sync session.
- Q3 `qrtx tracker next` SHALL add no write of its own and SHALL treat its choice only as advice: taking the issue stays the job of `qrtx sync claim`.
- Q4 `qrtx tracker next` SHALL report an empty queue and a tracker failure differently.
- Q5 `qrtx tracker next --json` SHALL print issues in the `tracker list --json` shape.
- Q6 The `/sdd-propose` skill SHALL, with no argument, offer the top issue from `qrtx tracker next` and take it through the existing issue-ref path only after the user agrees.

## Scenarios

- S1 (Q1) WHEN the board holds backlog issues with priorities 3, 1 and none, an unstarted one with priority 2, and a started one with priority 1 THEN `tracker next --count 4` prints the P1 backlog issue, the P2, the P3 and the one with no priority, in that order, and not the started one.
- S2 (Q1) WHEN two ready issues have the same priority THEN `tracker next` prints the one `tracker list` prints first.
- S3 (Q2) WHEN the top issue is blocked by an open issue THEN `next` skips it; WHEN the blocker is done (not in the open listing) THEN `next` offers it.
- S4 (Q2) WHEN the top issue has an assignee, or is a phase subtask or a domain parent, THEN `next` skips it.
- S5 (Q2) WHEN another session whose lease is live holds `sync claim` on the top issue (in this or another worktree of the repo) THEN `next` skips it; WHEN the claim is by the calling session (`--session <id>` or `QRTX_SESSION` names the same id), or the holder's lease has expired, or sync never ran here, THEN `next` offers it.
- S11 (Q2) WHEN neither `--session` nor `QRTX_SESSION` is given and the top issue has a live claim made by an earlier invocation of the same person THEN `next` skips it, because its session id is `<worktree>:<ppid>` and differs per run; this is accepted (D4).
- S12 (Q2) WHEN a claim is keyed on an older ref of an issue that has since moved THEN `next` still skips the issue under its current ref.
- S13 (Q2) WHEN the sync state file cannot be read THEN `next` warns on stderr, treats the claims as none and still prints the ranked issue, exit 0.
- S15 (Q2) WHEN the top issue is claimed by live session `A`, THEN `next --session A` offers it, `next --session B` skips it, and `next` with `QRTX_SESSION=A` and no flag offers it; WHEN both the flag and `QRTX_SESSION` are set THEN the flag wins.
- S14 (Q2) WHEN a live session holds a claim on the same ref in another sync scope of the repo (a different subproject) THEN `next` does not skip the issue.
- S6 (Q3) WHEN `next` runs with an empty outbox THEN the issue stays in its category, `qrtx sync status` shows the same claims, no change directory appears, `git status` is unchanged and stderr is empty.
- S7 (Q4) WHEN no issue is ready THEN stdout is empty, stderr says `no ready task`, `--json` prints `[]` (not `null`), and the exit code is 0.
- S8 (Q4) WHEN the tracker cannot be opened (the helper plugin answers `auth`), or the open listing fails, THEN `next` exits non-zero, stderr holds the error, stdout is empty, and no claim, card or change was made.
- S9 (Q5) WHEN `next --json --count 2` runs THEN stdout is a JSON array of two issues with the fields `tracker list --json` prints for the same issues.
- S10 (Q6) WHEN `/sdd-propose` is run with no argument THEN the skill text tells the agent to run `qrtx tracker next`, to ask one question naming the issue, to run `qrtx sync claim` then `qrtx tracker start` only on yes, to stop when the claim is held, and, when `next` fails or is empty, to ask the user for a slug or description.

## Decisions

- D1 `next` is a new `tracker` subcommand in `src/core/cli/tracker.go`, backed by one function in a new `src/core/tracker_next.go` that takes the `*Tracker` (it needs `canonicalMoved`) and returns the ranked list, always a non-nil slice so `--json` prints `[]`. It reads through the same `ListIssues`, `WithoutPhases`, `WithoutDomains`, `BlockerIndex` and `SortByPriority` as `tracker list`, and does not add `WithRecentCreates` (an issue created a minute ago and not yet listed is not offered; it is not ready work anyone planned). `next` stays in the shared `runTracker` path, so queued outbox writes are drained as for `list`. Rejected: a second ranking inside `propose-context`, because that report has a 20-issue cut and its own text format; and skipping the drain for `next`, because it would branch the shared path for no gain.
- D2 Only `backlog` and `unstarted` issues are candidates. A `started` issue is in someone's hands, with or without an assignee or a claim. Rejected: offering started issues without a claim, because a card moved by `tracker start` in another clone has no claim here and the user would plan work twice.
- D3 Blockers come from the open listing, which `tracker next` always asks for in full (all three open categories), so a blocker outside the candidate categories still counts; `next` calls `BlockerIndex(t.Backend, open)` directly and looks each candidate up by `t.Ref("", "", id)`, as `list` does. Rejected: reusing the CLI's `listBlockers`, because it is unexported in package cli and, with a full listing, only wraps `BlockerIndex`; and filtering the listing to the candidate categories first, because a started blocker would then not block.
- D4 Claims are read with `ReadSyncStatus`, which takes no lock and writes nothing; a claim blocks only when its session is live and is not the caller's. The caller is `ResolveSession(root, flagValue(args, "--session"), "")`: `next` takes `--session <id>` as `sync claim` does (chosen by the user) and has no hook input, so it recognises the caller's own claim when `--session` or `QRTX_SESSION` names the session; with neither, the id is `<worktree>:<ppid>`, the person's own earlier claim looks foreign and the issue is skipped (S11, accepted: the same limit `sync claim` warns about, and a skipped issue costs one more look). Rejected: no flag, because the skill would have to export `QRTX_SESSION` first. Both the candidate ref and each stored claim key go through `canonicalMoved`, because `Claim` rewrites only the key it is given and an issue moved after its claim keeps the old key in state (S12). Claims count from any worktree of the repo (they carry that worktree's root, which is not compared) but only within this project's sync scope (`syncScope(repoRoot)`, the repo-relative path, which is the prefix of each claim's map key in the state file): `ReadSyncStatus` drops that prefix, so task 1.1 adds a small reader in `src/core/sync_daemon.go` that returns the claims of one scope, and `github:12` claimed in another subproject of the same repo does not skip `github:12` here (S14). Where sync never ran, or the state is unreadable, there are no claims and a read error only warns (S13): the choice is advice and `sync claim` is the gate. Rejected: calling `Claim` to test, because it takes the claim; treating an expired lease as held, because `Claim` itself lets a second session take it over; and failing `next` on a corrupt sync state, because the board answer is still useful.
- D5 The choice is advice, not a lock: two sessions can both get the same top issue, and `qrtx sync claim` in the skill remains the gate, as the skill already says to stop when it is held. Rejected: having `next` claim the issue it prints, because a read command that writes state surprises scripts and makes a failed offer leave a claim behind.
- D6 An empty queue exits 0 with a stderr note; a tracker failure exits non-zero. Rejected: a non-zero exit for empty, because the skill and scripts could not tell "nothing to do" from "board unreachable" by exit code alone.
- D7 `--count <n>` (default 1) limits the output; `--session <id>` is an identity flag, not a filter, and there are no other filter flags. Rejected: `--label` or `--change` filters, because nothing in the request needs them and `tracker list` already filters.
- D8 When the tracker is unreachable there is no fallback to another source (`sdd/issues.jsonl`, an old tracker under `previous:`). The skill treats the failure as "no board" and asks for a slug. Rejected: falling back to a file tracker, because this repository's `.sdd.yaml` names Kaneo and a stale file would offer cards the board has closed.
- D9 The skill change is text only in `src/core/skills/sdd-propose/SKILL.md`; the installed copy under `.claude/skills/` is refreshed by `qrtx skills install`, not edited here. Rejected: editing the installed copy too, because it is outside this repository and would drift from the embedded source.

## Risks

- Two sessions run `next` at the same moment and offer the same issue → `sync claim` is the gate; the second gets the held error and the skill stops and tells the user (D5).
- A claim whose key was recorded under an older ref is missed and the issue is offered → `next` canonicalizes both the candidate and the stored keys (D4, S12); worst case the claim step reports it held.
- `runTracker` drains the outbox before and after any subcommand, so `next` may send queued writes, also when the listing fails → that is existing behaviour shared with `list`; `next` adds no write of its own (S6, S8).
- With neither `--session` nor `QRTX_SESSION` the person's own live claim is skipped (S11) → accepted and named in D4; the skill text offers the next issue.
- A board with many open issues makes `next` read more than `list` does by default → it uses the same single open listing as `list`, no extra call per issue.

Deploy: n/a (a new read-only subcommand and skill text; nothing persists and no other process depends on it).

Rollback: n/a (nothing persists; revert the commit).

## Observed

- `src/core/cli/tracker.go` has no `next` case; its `list` case lists `backlog`, `unstarted` and `started`, sorts with `qrtx.SortByPriority` (`src/core/tracker_precedence.go:166`, priority 1 first, none last, stable), removes phases and domains with `WithoutPhases` and `WithoutDomains` (`src/core/tracker_mirror.go:488`, `:500`), and prints blockers from `listBlockers` (`tracker.go:620`) built on `BlockerIndex` (`tracker_precedence.go:134`).
- `qrtx tracker list` run in this worktree exits 0 and prints five issues, one `started` (this card, after `tracker start`), four `backlog`, all P3; the output shows no claim information.
- `qrtx sync claim <ref>` exits 0 and prints `claimed … for <worktree>:<pid>` with a warning that no session id was set; `Claim` (`src/core/sync.go:572`) returns `*ClaimHeldError` only when the holder's lease is live, and takes the claim over otherwise.
- `ReadSyncStatus` (`src/core/sync_daemon.go:348`) reads the sync state without changing it and lists each claim with its session; the session list says whether each lease is live. With no state file it returns `Enabled: false` and no claims.
- `flagValue` in `src/core/cli/tracker.go` returns "" for a flag that is the last argument, and `--session` is already in its `valueFlags`; `sync claim` resolves its session with `ResolveSession(root, flagValue(args, "--session"), …)` (`src/core/cli/sync.go:81`).
- `ResolveSession` (`src/core/sync.go:408`) takes the id from the flag, then hook input, then `QRTX_SESSION`, then `<worktree>:<ppid>` marked unattributed.
- The `trackerUsage` string in `src/core/cli/tracker.go` lists every subcommand and has no `next`.
- `isAssigned` and `AssigneeLabel` (`src/core/tracker_assign.go`) tell whether an issue has an assignee.
- `proposeBacklog` (`src/core/tracker_open.go:280`) returns at most 20 open issues and a warning string instead of an error when the tracker fails; `propose-context` does not rank or filter them.
- The source of this item is `sdd/changes/archive/2026-12-07-auto-card-all-backends/change.sdd.md`, Deferred section; its card is this change's `issues:` link.
- The auth failure for a clone without the Kaneo login comes from the task brief, not from a run here: this checkout is bound, so `qrtx tracker list` succeeds. The plan tests the failure with the helper plugin (S8).

## Assumptions

- Priority order is the only ranking; the tracker's own order breaks ties (S2).
- An empty queue is not an error (D6).
- The skill, not core, asks the user; `next` prints and never prompts.
- The constitution, CHANGELOG and docs wording follow existing practice; a CHANGELOG entry is added with the change, as for earlier tracker commands.

## Non-goals

- Claiming, starting or assigning the issue from `next` (D5).
- Filters by label, domain, change or status (D7).
- Offering started issues (D2).
- Reading any tracker other than the configured one, or falling back when it is down (D8).
- Changing `propose-context`, `tracker list` output or the claim protocol.

## Deferred

(none)

## Tasks

### Phase 1 The `tracker next` command (accepted)

- [x] 1.1 Add `src/core/tracker_next.go` and its tests in `src/core/tracker_next_test.go` with `NextIssues(t *Tracker, repoRoot string, who SessionInfo, now time.Time, count int) ([]Issue, error)`: open listing of the three open categories, `WithoutPhases`, `WithoutDomains`, keep `backlog` and `unstarted`, drop blocked (via `BlockerIndex`), assigned (`isAssigned`) and other-live-session-claimed issues (via a new scoped reader beside `ReadSyncStatus` in `src/core/sync_daemon.go` that keeps only this project's `syncScope` claims, claim keys through `canonicalMoved`), `SortByPriority`, cut to `count`. It writes nothing. verify: `go test ./src/core -run 'TestNextIssues'` covers S1,S2,S3,S4,S5,S6,S12,S13,S14
- [x] 1.2 In `src/core/cli/tracker.go` add the `next` case (`--count`, `--json`, `--session`, empty result note on stderr, exit 0) and its entry in `trackerUsage`, written as `next [--count <n>] [--json] [--session <id>]`. `--count` and `--session` are read with `flagValue`; `next` ignores positionals; `--count` that is 0, negative or not a number is an error naming the value, and a trailing `--session` with no value is unset, as in `sync claim`. The tests set `QRTX_SESSION` through the testing package's env helper (empty for S11). verify: `go test ./src/core/cli -run 'TestTrackerNext'` covers S7,S9,S11,S15
- [x] 1.3 Add the unreachable-tracker case in `src/core/cli/tracker_next_test.go` (the CLI tests of 1.2 live there too) with a stub plugin script answering `auth`: non-zero exit, error on stderr, empty stdout, no change directory, no claim. verify: `go test ./src/core/cli -run 'TestTrackerNextAuth'` covers S8
### Phase 2 The no-argument `/sdd-propose` path and docs (accepted)

- [x] 2.1 In `src/core/skills/sdd-propose/SKILL.md` add the no-argument path (D9): run `qrtx tracker next`, one question naming the issue, on yes the existing issue-ref steps, on failure or empty ask for a slug or description. Add a test in `src/core/skills/skills_test.go` that the text names `qrtx tracker next`, the claim step after the question and the fallback. verify: `go test ./src/core/skills -run 'TestProposeNoArg'` covers S10
- [x] 2.2 Add the fragment `changelog.d/tracker-next-task.md` (the repo's rule: fragments, not edits to the changelog itself) and a `tracker next` paragraph in `docs/providers.md` after the `tracker title` line. verify: `grep -rn "tracker next" changelog.d docs/providers.md`

## Validate

- [x] V1.1 `go test ./src/core -run 'TestNextIssues'` covers S1,S2,S3,S4,S5,S6,S12,S13,S14
- [x] V1.2 `go test ./src/core/cli -run 'TestTrackerNext'` covers S7,S8,S9,S11,S15
- [x] V1.3 `go test ./src/core/skills -run 'TestProposeNoArg'` covers S10

## Constitution

- C1 Rule 1 → this plan is `sdd/changes/tracker-next-task/` in this repository, passed through `finish-propose` before any code.
- C2 Rule 2 → the plan, the code (tasks 1.1 to 2.2) and the archive land on one branch in one PR; nothing is pushed from this planning session.
- C3 Rule 3 → every Validate line names a package and a `-run` filter (V1.1 to V1.3).
- C4 Rule 4 → tasks are edited with the Edit tool and each test, commit and push is its own command; no scripted edits.
- C5 Rule 7 → planning stops at `finish-propose`; scope, push and PR wait for the user's one go-ahead.
- C6 Rule 8 → `next` reads the tracker through the existing opened tracker and adds no credential, flag, URL or file that holds one (the `auth` failure is shown, not worked around, D8).

## Review

- R1 Q3,S6,A1 "read-only / changes nothing" ignores that `runTracker` drains the outbox for every subcommand → reworded to "no write of its own", drain accepted as for `list` (D1, Risks), S6 checks stderr clean with an empty outbox.
- R2 S8,Q4 listing failure and unreadable sync state were not covered → S8 includes a listing failure; S13 and D4 treat a bad sync state as no claims with a warning.
- R3 D4,S5 the caller's session id needs a flag or `QRTX_SESSION` → the user chose a `--session` flag (D4); the unattributed case without either is accepted; S11 added.
- R4 D4,D1 `Claim` canonicalizes only the claimed key, not stored ones → D4 canonicalizes candidate and stored keys; D1 takes the `*Tracker`; S12 added.
- R5 D4,S5 claims are flat across scopes and worktrees → D4 says worktrees count and claims are filtered to this project's sync scope through a new scoped reader (S14); ref ids are not unique across scopes (`github:12`).
- R6 D3,D1 `listBlockers` is unexported and `list` adds `WithRecentCreates` → D3 uses `BlockerIndex` with the `t.Ref` key; D1 says recent creates are not added.
- R7 S7,Q5 a nil slice prints `null` → D1 and S7 require a non-nil slice and `[]`.
- R8 omitempty-vs-presence S7 `Task` has omitempty → not a conflict because `Task omitempty` belongs to `SyncEvent`, which `next` never prints; S7 prints `[]` or Issue objects.
- R10 S11,1.1,V1.1 S11 was checked in a core test that takes `who` as a parameter → S11 moved to task 1.2 and V1.2, which run through `runTracker` with `QRTX_SESSION` set by `t.Setenv`; 1.1 covers only "who differs from the holder".
- R11 D7,Acceptance `--session` was named nowhere as a flag → D7 calls it an identity flag, the usage line in 1.2 and the Acceptance bullet name it.
- R12 D4,1.2 a trailing `--session` with no value reads as unset in `flagValue` → 1.2 says so, as `sync claim` does.
- R13 1.2 `--count` is not in `valueFlags` and 0, negative or non-numeric values were unspecified → 1.2 reads it with `flagValue`, ignores positionals and rejects bad values with an error naming the value.
- R14 A2 `session` has omitempty in `SyncEvent` (src/core/sync.go:47) → not a conflict because `next` never marshals a `SyncEvent`; it prints only `Issue` objects or `[]`, and `--session` is an input flag, not output.
- R9 C1-C6 rules 5 and 6 have no C line → not a conflict because each rule the change touches has a line; rules 5 and 6 apply to the implementing session, not the plan.
