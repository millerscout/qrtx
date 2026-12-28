```change
name: sync-status-peer-names
status: complete
packages: []
issues: ["kaneo:z8701eot87memslcywhlanxp"]
```

## Why

`qrtx sync status` and a refused `qrtx sync claim` name the session that holds a claim by its Claude Code session id (`375c1042-d8ba-…`). An agent that must message "the session building change X" uses `ListAgents` and `SendMessage`, which know sessions only by name and short ref (`leben-ab [ba831c]`). Nothing joins the two, so the agent stops and asks the user to pick a session, and the user copies the message by hand.

Claude Code already records the join: each live session writes `~/.claude/sessions/<pid>.json` with its `sessionId` (the value qrtx keeps as the session id) and its `name` (the name `ListAgents` and `SendMessage` use). qrtx can read that file and print the name next to every session id it shows. That is option 2 of the report. Option 1 (`ListAgents` rows carrying qrtx data) is Claude Code's own tool. Option 3 (`qrtx sync message`) would need Claude Code's private messaging socket.

## User request

{: id="user-request"}
A session that holds a qrtx claim can't be found by SendMessage. `qrtx sync status` names the holder by session id; `ListAgents` and `SendMessage` list sessions under other names and short refs; nothing maps one to the other. The agent had to stop and ask the user to pick among four unrelated-looking sessions, because a wrong guess would send "merge to main" to the wrong session. Expected: any one of (1) `ListAgents` rows carry the qrtx session id or the held claims, (2) `qrtx sync status` prints the peer name and `[ref]` that `SendMessage` accepts, (3) `qrtx sync message <session-or-claim> "<text>"` delivers to the holder. Environment: qrtx daemon v0.11.92, macOS, Claude Code with several sessions in one repository.

Scope confirmed by the user: option 2, in `sync status` and in the claim refusal. Option 1 is a non-goal. Option 3 is deferred.

Tracker: `kaneo:z8701eot87memslcywhlanxp`.

## Acceptance

- `qrtx sync status` prints, for each session and for each claim holder, the name Claude Code uses for that session, so the agent can pass it to `SendMessage`.
- `qrtx sync status --json` carries the same name in a new key, and every existing key keeps its name and meaning.
- A refused `qrtx sync claim` names the holder by id and by name, so a skill that stops there can tell the user or the agent whom to message.
- Where Claude Code's session files are missing, unreadable or do not know the session, the output is exactly what it is today.
- Two live sessions with the same name are shown as such, so the name is not taken for an address.

## Requirements

- Q1 `qrtx sync status` SHALL print the peer name beside each session id and each claim holder whose session Claude Code knows.
- Q2 A refused `qrtx sync claim` SHALL name the holder's peer name beside its session id.
- Q3 The name lookup SHALL fall back to today's output, without an error, when Claude Code's session directory is missing, a file is unreadable or partial, or no file carries the session id.
- Q4 The lookup SHALL read the files at the moment of the call, SHALL NOT write to the sync state, and SHALL NOT create files or folders.
- Q5 With several files for one session id (a stale file from a crashed process, a resumed session), the lookup SHALL prefer the file of a running process, then the newest `updatedAt`.
- Q6 A name carried by more than one running Claude Code session SHALL be marked as shared wherever it is printed (session line, claim line, claim refusal, JSON) and SHALL NOT be shown as a plain name.
- Q7 The existing text lines and JSON keys of `sync status` SHALL keep their order and spelling; the persisted claim type SHALL NOT change.

## Scenarios

- S1 (Q1) WHEN session `375c1042-…` holds `drone-factories/2.1` and `~/.claude/sessions/81003.json` has that `sessionId` and `"name":"leben-ab"` THEN `qrtx sync status` prints `claim drone-factories/2.1  by 375c1042-… (leben-ab)` and `session 375c1042-… (leben-ab)  live until …`.
- S2 (Q1, Q7) WHEN `qrtx sync status --json` runs for the same state THEN each session has `"name":"leben-ab"`, each claim has `"peer":"leben-ab"`, and `id`, `live`, `lease_until`, `session`, `key` are unchanged.
- S3 (Q2) WHEN session B runs `qrtx sync claim drone-factories/2.1` while A holds it THEN it exits non-zero with `… is claimed by session 375c1042-… (leben-ab) (worktree …, branch …)`.
- S4 (Q3) WHEN the sessions directory does not exist, or the matching file is not valid JSON, or has no `name` THEN `sync status` and the claim refusal print exactly today's text and exit as before.
- S5 (Q4) WHEN `sync status` runs where sync never ran THEN no state file, folder or lock appears and the output has no peer names.
- S6 (Q5) WHEN two files carry the same `sessionId`, the older one for a dead pid with name `old-name` THEN the name of the running process is printed.
- S7 (Q5) WHEN no file for the id has a running pid THEN the name from the file with the newest `updatedAt` is printed.
- S8 (Q6) WHEN two running Claude Code sessions with different ids both have the name `sdd-e3` THEN each session line, the claim line of a holder and the claim refusal print `sdd-e3 [name shared by 2 running sessions]`, and the JSON has `"name_shared":true` on both sessions and `"peer_shared":true` on their claims.
- S9 (Q4) WHEN a session is renamed between two `sync status` runs THEN the second run prints the new name; nothing was stored by the first.
- S10 (Q7) WHEN a claim is saved and the sync state file is read THEN its claim entries have the same keys as before this change.

## Decisions

- D1 Join through Claude Code's `~/.claude/sessions/<pid>.json` and print the name only. Rejected: option 3 (`qrtx sync message` over `/tmp/cc-socks/<pid>.sock`) because that protocol and its `.key` tokens are private to Claude Code and may change between its versions; deferred. Rejected: option 1 because `ListAgents` is a Claude Code tool qrtx cannot change.
- D2 Print the name and not the `[ref]`. Rejected: deriving a ref because it is not a field of the session file and is not a prefix of the session id (this session: id `c6172304-…`, ref `c8f1b3`); a guessed ref could send a message to the wrong session. `SendMessage` addresses by name and wants the ref only when two names collide, which S8 flags.
- D3 Put the name on `SyncSessionStatus` and wrap claims in a new `SyncClaimStatus` that embeds `syncClaim` and adds `peer` and `peer_shared` (both omitempty). Rejected: a field on `syncClaim` because it is the persisted state type and the field would leak into the state file (S10).
- D4 Find the directory from `QRTX_CLAUDE_SESSIONS_DIR`, else `$CLAUDE_CONFIG_DIR/sessions`, else `~/.claude/sessions`. Rejected: reading only the home folder because tests would then read the real one, and Claude Code lets the user move its config.
- D5 Look the name up on each call and store nothing. Rejected: saving it at heartbeat because names change (`nameSource`, `nameSince`) and a cached name would go stale (S9).
- D7 "Running" for the shared-name count means a session file whose pid is running, whether or not qrtx holds a lease for it. Rejected: counting only qrtx-live sessions because `SendMessage` sees every running session, and a session qrtx never heard from can still take the same name.
- D6 Liveness of a pid is a signal-0 probe on Unix; on Windows every file counts as running and the newest `updatedAt` decides. Rejected: skipping liveness because a stale file after a crash would then name the wrong session (S6).

## Risks

- The session file is a private, undocumented format that Claude Code may change → every failure falls back to today's output (S4), and the join is one small file (`src/core/peername.go`) so a format change is a one-place fix.
- A stale file for a reused pid could name the wrong session → the match is on `sessionId`, not on pid, and the pid probe only breaks ties between files of one session id.
- A plain name could be taken for an address when two sessions share it → S8 marks it on every surface and names the count (D7).
- PRs: one for the change.
- Deploy: ship the qrtx release; no data moves. An older daemon keeps running and keeps writing the same state file, which this change does not alter, so a new CLI with an old daemon works.
- Rollback: n/a (nothing persists; reverting the release restores the old output).

## Observed

- `qrtx sync status` in this checkout (qrtx daemon v0.11.92) prints `session 2e9d0fac-b3a5-43dd-9005-5d1723a9059b  live until 22:22:00 /Users/aurora/projects/mimile/sdd orca-cli-contract-test` and `claim orca-orchestrator/1.1  by 2e9d0fac-b3a5-43dd-9005-5d1723a9059b`: an id and a path, no name. Printed by `src/core/cli/sync.go:1335-1348`.
- `ListAgents` in the same moment lists `orca-orchestrator · build [4a3230]`, `sdd-e3 [f0a129]`, `leben-ab [ba831c]` and none of the ids above, as the report says.
- `~/.claude/sessions/36071.json` holds `"sessionId":"2e9d0fac-b3a5-43dd-9005-5d1723a9059b"` and `"name":"orca-orchestrator · build"`; `81003.json` holds `"sessionId":"375c1042-d8ba-4498-9b13-228018d54878"` and `"name":"leben-ab"` (the holder named in the report). Other keys there: `pid`, `cwd`, `kind`, `status`, `updatedAt`, `nameSource`, `nameSince`, `messagingSocketPath`. No key carries the `[ref]`.
- The session id qrtx uses is Claude Code's: in this session `QRTX_SESSION` and `CLAUDE_CODE_SESSION_ID` are both `c6172304-190f-4d09-a444-1ad9586b6a47`, and `~/.claude/sessions/42390.json` has that `sessionId` with name `sdd-50`. `ORCA_AGENT_SESSION_ID` (`40807f91-…`) is a different id, so the join is on `sessionId`.
- `SyncSessionStatus` and `SyncStatus` are in `src/core/sync_daemon.go:627-645`; `ReadSyncStatus` (line 650) creates nothing. `SyncStatus.Claims` is `[]syncClaim`, the persisted type (`src/core/sync.go:71`).
- The claim refusal text is `ClaimHeldError.Error()` at `src/core/sync.go:585`; `src/core/cli/sync.go:1219` returns it unchanged. No test or skill matches its text.
- Other readers of `syncClaim`: `src/core/change_cleanup.go:626`, `src/core/handoff.go:216,252`, `src/core/orca_start.go:253` read the state map, not `SyncStatus.Claims`.
- The text of `sync status` is asserted only for the daemon line (`src/core/cli/daemon_test.go:193`). `docs/sync.md:135` describes the command.
- No existing helper probes whether a pid is running (`grep Signal(0)` finds none).

## Assumptions

- A session file's `sessionId` equals the id qrtx stores whenever the hook or `QRTX_SESSION` supplied one; an unattributed session (`<worktree>:<pid>`) matches no file and prints as today.
- `SendMessage` accepts the `name` from the file, as it accepted `leben-ab` and `sdd-e3` in the report; the ref is needed only when names collide.
- Windows and Linux Claude Code write the same files in the same folder; where they do not, S4 applies.

## Non-goals

- Changing `ListAgents` or what Claude Code shows (option 1).
- Sending a message from qrtx.
- Printing or computing the `[ref]`.
- Mapping Orca terminal titles or worktrees to sessions.

## Deferred

- `sync-message` (option 3): `qrtx sync message <session-or-claim> "<text>"` over Claude Code's messaging socket, only when Claude Code documents that protocol.

## Tasks

- [x] 1.1 Add `src/core/peername.go`: `PeerNames(ids []string) map[string]PeerName` with `PeerName{Name string; Shared int}`, reading every `*.json` of the sessions directory (D4), keeping the file of a running pid and then the newest `updatedAt` per `sessionId`, counting running sessions per name (D7), and returning an empty map on any error; add the pid probe as `peername_other.go` and `peername_windows.go`, with tests in `src/core/peername_test.go` (D6). covers S4,S6,S7,S8,S9 verify: `go test ./src/core -run TestPeerNames`
- [x] 1.2 In `src/core/sync_daemon.go` add `Name` and `NameShared` (both omitempty) to `SyncSessionStatus`, add `SyncClaimStatus` embedding `syncClaim` with `Peer` and `PeerShared`, and fill both in `ReadSyncStatus` from `PeerNames`. covers S2,S5,S10 verify: `go test ./src/core -run 'TestReadSyncStatusPeer|TestSyncStateClaimKeys'`
- [x] 1.3 In `src/core/cli/sync.go` print the name after the id on the `session` and `claim` lines, with `[name shared by N running sessions]` for a shared name. covers S1,S8 verify: `go test ./src/core/cli -run TestSyncStatusPeerNames`
- [x] 1.4 In `src/core/sync.go` give `ClaimHeldError` `Peer` and `PeerShared` fields, filled in `Claim` after the held check (the refusal returns before the state is saved, so it writes nothing), and print them in `Error()` when set. covers S3,S4,S8 verify: `go test ./src/core -run TestClaimHeldNamesPeer`
- [x] 1.6 Tests: `src/core/peername_sync_test.go`, `src/core/cli/sync_peername_test.go`, and the `holders` helper type in `src/core/sync_test.go`. covers S1,S2,S3,S5,S8,S10 verify: `go test ./src/core/cli -run TestSyncStatusPeerNames`
- [x] 1.5 Update `docs/sync.md` (the `sync status` row and the claims paragraph) and add a `changelog.d` entry. verify: `grep -n "peer" docs/sync.md`

## Validate

- [x] V1.1 `go test ./src/core -run 'TestPeerNames|TestReadSyncStatusPeer|TestSyncStateClaimKeys|TestClaimHeldNamesPeer'`, with fixtures in a temp directory set through `QRTX_CLAUDE_SESSIONS_DIR`, covers S3,S4,S5,S6,S7,S9,S10
- [x] V1.2 `go test ./src/core/cli -run TestSyncStatusPeerNames` covers S1,S2,S8
- [x] V1.3 manual: in a checkout with a live Claude Code session holding a claim, `qrtx sync status` shows the same name as `ListAgents` for that session, and `SendMessage` to it is delivered, covers S1

## Constitution

- C1 Rule 1 (sdd plans with sdd) → this plan exists and passes `finish-propose` before code.
- C2 Rule 2 (plan, code and archive in one PR) → the plan stays uncommitted until the code is ready; the PR carries plan, code and archive, and does not ride the open `orca-cli-contract-test` branch's PR.
- C3 Rule 3 (Validate lines are targeted) → V1.1 and V1.2 name `-run` patterns, not the whole suite.
- C4 Rule 5 (long test runs go in the background) → only targeted `-run` tests are used; a full `go test ./...` is started in the background.
- C5 Rule 6 (leave no empty or useless folders) → the change adds files in existing folders only.
- C6 Rule 9 (sync the base before the PR) → done at the PR step after `finish-apply`.
- C7 Rule 4 (edit with the Edit tool, never chain an edit with a test, commit or push) → the build edits files with Edit or Write and runs each `verify:` command as its own call.

## Review

- R1 Q6,S8,D3 shared marker was only on sessions, not on claim holders or the refusal → applied: Q6, S8, D3 and tasks 1.2 to 1.4 now carry `peer_shared` and the marker on every surface.
- R2 Q5,Q6,D6 "live" meant both a qrtx lease and a running pid → applied: D7 defines it as a running pid; the text says "running".
- R3 A4 [omitempty-vs-presence] the hint cites `src/core/sync.go:48` → not a conflict because that is `SyncEvent.Session`, which `sync status` never marshals; `syncClaim.Session` (`src/core/sync.go:72`) has no omitempty.
- R4 D1 [uncited-writer] `QRTX_SESSION` is also exported by `src/core/cli/telemetry.go:245` and read by `scripts/telemetrybench/claude.go:22` → not a conflict because the plan reads the session id and writes nothing of it; D1 holds before and after those writers run.
- R6 S4 [omitempty-vs-presence] S4 expects no `name` where Claude Code does not know the session, and `SyncSessionStatus.Name` is omitempty → not a conflict because dropping the key is what S4 promises (the output stays as today); the other keys have no omitempty change.
- R5 Constitution Rule 4 had no C line → applied: C7.

## Gaps

- G1 Tasks the `skills/` text for `sdd-propose` and `sdd-apply` stops on a claim refusal and does not say whom to message → deferred: not needed, the refusal text itself now names the peer; revisit with `sync-message`.
- G2 Validate V1.3 is manual and needs a live session → none: the automated tests use fixture files, and the manual check confirms the name `SendMessage` accepts.
- G3 Tasks 1.1 pid probe on Windows treats every file as running → none: recorded in D6; the newest `updatedAt` still decides.
