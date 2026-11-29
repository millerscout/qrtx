```change
name: sync-hardening
status: complete
packages: []
```

## Why

`regression-suite` (PR #3) added tests that drive qrtx the way Claude Code does. Together with real use, those tests found eight bugs in sync and the tracker:
- **Plugin not found under the desktop app:** a daemon a hook started from the desktop app cannot find `qrtx-tracker-*`, so it never polls GitHub (`sdd-product`'s `sync.log`).
- **Wrong worktree:** task events are credited to the root that scanned them, not to the worktree they came from.
- **Duplicate expiry:** a claim stored under the old key format expires twice.
- **Silent session fallback:** a command with no session id records a `<path>:<pid>` session silently, so its claims belong to nobody you can name.
- **Corrupted manifest:** `tracker start` corrupts a manifest whose `issues:` list spans several lines.
- **Fence mismatch:** `setManifestIssues` and the parser disagree about a "```change" fence with text on the same line.
- **Wrong outbox count:** `sync status` reports `outbox: 0` while writes are pending, until sync has state.
- **Dead daemon looks alive on Windows:** a killed daemon's lock file looks held until the 60s stale rule.

Separately, `claim --release` extends the session's lease without starting a daemon, and whether the `SessionStart` export of `QRTX_SESSION` reaches the agent's Bash is still unconfirmed.

This change fixes each one. It starts from the test that already reproduces it: four e2e scenarios skipped as known bugs, a fuzz property that was narrowed, a skipped Windows step, plus new unit tests. Alternatives go in Decisions.

## User request

After v0.5.0 the user asked to plan improvements, with tests to prevent regression, and approved a plan with tests first (`regression-suite`), then fixes (`sync-hardening`). Once `regression-suite` merged, the user said to go ahead with `sync-hardening`.

## Acceptance

- **Plugin lookup:** a daemon started by a hook from an app whose `PATH` lacks `~/go/bin` still finds `qrtx-tracker-github` installed next to `qrtx`, and `sync.log` shows no "not found" lines. Binaries the plugin itself runs (for example `gh` in a `token_command`) still need a usable `PATH`; the docs say so.
- **Task attribution:** a task checked in worktree B is reported as B's, whichever session's daemon saw it.
- **One expiry per claim:** upgrading from the old claim keys never produces two `claim_expired` events for one claim.
- **Unattributed sessions:** a `qrtx sync` command run without any session id warns on stderr, and `sync status` labels that session `unattributed`.
- **Manifest `issues:` editing:** `tracker start` keeps the manifest valid YAML whether `issues:` is a flow list, a block list or a flow list wrapped over lines, and whether or not the fence line has trailing text.
- **Outbox count:** `sync status` always reports the real number of pending tracker writes.
- **Windows lock recovery:** on Windows, a killed daemon is seen as gone at once, and the next non-debounced heartbeat or claim starts a replacement, instead of waiting a minute.
- **Release:** `claim --release` no longer extends the lease.
- **Hook session id:** a freshly started Claude Code session with the hooks sees its own `QRTX_SESSION` in its Bash (checked by hand).
- **Known-bug guards gone:** the four `knownBug` guards, the narrowed fuzz property and the Windows skip are removed, and the full CI matrix stays green.

## Requirements

- Q1 Tracker plugin resolution SHALL look for `qrtx-tracker-<name>` (with `.exe` on Windows) in `pluginDirs()`, then on `PATH`. `pluginDirs()` defaults to the unresolved directory of `os.Executable()`, then its symlink-resolved directory; tests stub it, and a host that overrides `DaemonCommand` sets it too. A miss SHALL name every place searched. The daemon's `PATH` is left unchanged.
- Q2 A `task_progress` event and its `watch` entry SHALL carry, as `root`, `canonicalRoot(filepath.Join(worktree, rel))`: the repo root inside the worktree where the changed file lives. This holds whichever live root's scan found it.
- Q3 When `state.json` is loaded, claim keys in the pre-`syncScope` format (`<12 hex>|<key>`) SHALL be rewritten to `syncScope(claim.root)|key`. When several claims map to one new key, one SHALL remain: for the same session, the newest. Across sessions (legacy keys were per worktree, so two sessions could hold one key), the claim of a live session wins, else the newest, and each dropped claim gets a `claim_expired` event. A legacy claim whose root no longer exists SHALL expire with an event instead of being guessed. Git runs only for legacy keys, cached per root, and only on locked loads; `ReadSyncStatus` dedupes in memory.
- Q4 When `qrtx sync heartbeat`, `begin`, `end`, `claim` or `inbox` runs without `--hook` and resolves its session through the `<worktree>:<pid>` fallback, it SHALL print `warning: no session id; set QRTX_SESSION or run inside a qrtx-hooked session` to stderr. Hook commands never print it, but a hook fallback is still flagged. The session SHALL be stored with `unattributed: true`, and `sync status` SHALL show `(unattributed)` for it, with `"unattributed": true` (omitted when false) in `--json`.
- Q5 `setManifestIssues` SHALL locate the change block exactly as `ParseChangeMarkdown` does. It SHALL replace the `issues` entry's lines, from the key's line to the line before the next top-level key (or the body's end), mapped back to raw offsets in the file. It SHALL return an error when `issues` shares a line with another key. Every line outside that span SHALL stay byte-identical.
- Q6 `ReadSyncStatus` SHALL report the outbox count (and the daemon state) even when `state.json` does not exist, with `enabled: false`.
- Q7 On Windows, a lock file holding a complete `<pid> <16 hex>` owner whose process has exited (`OpenProcess` fails, or `GetExitCodeProcess` is not `STILL_ACTIVE`) SHALL be treated as stale at once. A takeover SHALL remove the file only if it still holds that same owner string. An incomplete or unreadable owner falls back to the 60s rule.
- Q8 `claim --release` SHALL NOT change the session's lease or re-create an expired session. Heartbeat, begin and claim (new or re-claim) extend it.
- Q9 The existing behaviour and tests, the JSON goldens and the e2e scenarios SHALL stay green. JSON fields SHALL only be added (`unattributed`, omitted when false), never renamed or removed, so the existing goldens stay unchanged.
- Q10 On Windows, releasing a lock the caller still owns SHALL remove the lock file even when another handle has it open briefly: a failed removal is retried for up to 1s, only while the file still holds the caller's owner string. (Added 2026-11-29.)

## Scenarios

- S1 (Q1) WHEN e2e `TestPluginMinimalPath` runs without its `knownBug` guard THEN it passes: the daemon, started with `PATH=/usr/bin:/bin`, polls the fake plugin and logs a `remote_change`. A unit test with `pluginDirs` stubbed to a temp dir finds a plugin there and not on `PATH`, and a plugin found nowhere gives an error naming every directory searched and `PATH`.
- S2 (Q2) WHEN e2e `TestWatchAttribution` runs without its guard THEN every `task_progress` for the file flipped in worktree B has `root` equal to B. A unit test with two roots that both see B's file gives the same result for the event and the `watch` entry.
- S3 (Q3) WHEN e2e `TestLegacyClaimMigration` runs without its guard THEN exactly one `claim_expired` is written. A unit test loads a `state.json` holding: an old and a new key for one session; legacy keys for the same task from two sessions in two worktrees, one live and one expired; and a legacy claim whose root is gone. Afterwards one claim remains per key, the live session's wins, and each dropped or gone claim has a `claim_expired` event.
- S4 (Q4) WHEN e2e `TestUnattributedSessionWarns` runs without its guard THEN stderr holds the warning and `sync status` shows `(unattributed)`. Commands with `--session`, `QRTX_SESSION` or `--hook`, and `sync status` and `sync watch`, print no warning.
- S5 (Q5) WHEN `setManifestIssues` edits a block whose `issues:` is a block list (`issues:` followed by `  - a` and `  - b`), a flow list wrapped over lines with `]` on its own line, a single line, or absent, or whose fence line is "```changename: x", or whose body starts with blank lines THEN the result parses, `issues` equals the new refs, and the other lines are unchanged. A body where `issues` shares a line with another key returns an error. `FuzzSetManifestIssues` runs without its two narrowing guards, and the saved seeds (including the multi-line one, now committed) pass.
- S6 (Q6) WHEN a write is queued while no session has ever run THEN `qrtx sync status --json` shows `"enabled": false` and `"outbox": 1`. e2e `TestOutboxDrain` checks the outbox before starting any session.
- S7 (Q7) WHEN `TestDaemonAutostart` runs on `windows-latest` without its skip THEN a killed daemon disappears from status within 3s, and the next heartbeat starts a new one. The test releases its process handle. A Windows-only unit test starts a child, waits for it to exit, writes that child's pid into a lock file, and shows it is taken over at once, while a lock naming the test's own pid is not. A half-written owner (`12`) falls back to the 60s rule.
- S8 (Q8) WHEN session A releases a claim after its lease has ended THEN `sync status` does not show A as live: the release neither extends A's lease nor re-creates A (code before this change re-created A as live). The soak checks, at every sample, that a live session has a running daemon within 1s.
- S9 (Q9) WHEN CI runs the full matrix, `-race`, fuzz and e2e THEN all are green. The goldens are unchanged (`unattributed` is omitted when false).
- S10 (Q10) WHEN a Windows-only unit test holds the lock file open for reading, releases the lock, and closes the handle 100ms later THEN the file is gone once the release returns.

## Decisions

- D1 Plugins are looked up in `pluginDirs()` (the executable's unresolved directory, then its resolved one, which covers Homebrew's `bin` symlinks into `Cellar`) before `PATH`. The daemon's `PATH` is not changed. Rejected: prepending the directory to the daemon's `PATH`, because it would let binaries there shadow the plugin's own tools (`gh`, `git`) without finding plugins any better; storing absolute plugin paths in `.sdd.yaml`, because the file is committed and machines differ; and relying on the user's shell `PATH`, because the desktop app does not load it.
- D2 `watchRoot` records each scanned file's worktree root (`filepath.Join(wt.Path, rel)`) and stamps events with it. Rejected: running the watch from every live root and deduplicating, because the first scanner would still win.
- D3 Legacy keys are migrated when the state loads, inside `syncTxLocked`, so every reader and writer sees one format. Rejected: a one-off `qrtx sync migrate` command, because an old daemon or hook could write old keys again until everything is upgraded.
- D4 An unattributed session is stored with a flag, not a new id format. Rejected: refusing the command, because scripts and terminals without hooks must keep working.
- D5 A shared helper returns the raw offset of the block body (right after "```change") and how much leading text `TrimSpace` removed. `setManifestIssues` decodes exactly the trimmed text the parser decodes, and takes the span from the `issues` key's line up to the line before the next top-level key's line (yaml.v3 `Node`s carry only start lines). It maps those lines back to raw offsets, keeping the "```change" prefix when the span starts on the fence line. Rejected: re-encoding the whole block from the `Node`, because it rewrites quoting and spacing on every line.
- D6 `claim --release` leaves the lease alone. Rejected: starting the daemon on release, because a release ends work and should not keep the session or a daemon alive.
- D7 The Windows dead-owner check uses `syscall.OpenProcess` and `syscall.GetExitCodeProcess` (`STILL_ACTIVE` = 259), from the standard library. Rejected: `os.FindProcess`, because it succeeds for an exited process while any handle stays open; and `golang.org/x/sys/windows`, because it isn't needed.
- D8 This change applies on top of `sync-marks` (finished in worktree `qrtx-sync-marks`, not yet merged), which also rewrites `sync_watch.go`, `sync.go`, `cli/sync.go` and `change.go`. Rejected: applying in parallel, because the two would conflict in the same functions (`watchRoot`, `ResolveSession`, `extractFencedBlock`).

## Risks

- `os.Executable` resolves to a Homebrew or Go-cache path that holds no plugins → `PATH` stays the fallback, and the error names both places.
- The `Node` line span is wrong for unusual YAML (anchors or comments inside the list) → the fuzz property checks parse and equality on every input it generates, and blocks this tool writes use plain lists.
- On Windows, pid reuse makes a dead owner look alive → the 60s stale rule remains the fallback, and a takeover removes the file only if it still holds the same owner string.

Deploy: merge after `sync-marks` (D8), then tag a patch release. State written by older versions (legacy keys, sessions without the flag) is upgraded when it loads. Older binaries ignore the `unattributed` field.

Rollback: install the previous release; `state.json` written by this version still loads in it, since the keys are the `syncScope` format it already uses and unknown fields are ignored.

## Observed

- e2e known-bug scenarios (`e2e/scenarios_test.go`) fail with their symptoms under `QRTX_E2E_KNOWN_BUGS=1` (regression-suite Observed, 2026-11-27):
  - `qrtx-tracker-fake not found on PATH`;
  - root `…/main` instead of the worktree;
  - 2 `claim_expired`;
  - no warning.
- `tracker_exec.go` resolves plugins with `exec.LookPath(e.bin())` only. `cli/setup.go` checks the plugin with `LookPath`. `sync_daemon.go` `ensureDaemonLocked` spawns with `os.Environ()`.
- `sync_watch.go` `watchRoot`: `tx.emit(SyncEvent{Kind: EventTaskProgress, Root: canonicalRoot(root), …, Worktree: sf.worktree.Path})`, where `root` is the scanning root.
- `sync.go` `ResolveSession` has a silent `<worktree>:<ppid>` default. `Claim` with `release` calls `tx.touchSession` before releasing.
- `tracker_lifecycle.go` `setManifestIssues` finds `bodyStart` at the first newline after "```change" and removes lines matching `(?m)^issues:.*\n?`. `change.go` `extractFencedBlock` takes the text right after "```change", skipping one optional newline.
- `sync_daemon.go` `ReadSyncStatus` returns before counting the outbox when `state.json` is missing (found by e2e `TestOutboxDrain`).
- `lock_windows.go` `tryCreateLock` takes over only when the file's mtime is older than 60s (`TestDaemonAutostart` on `windows-latest`).
- `regression-suite` Deferred lists these items. Its fuzz seed for the multi-line list (`issues: [00\n00000]`) was withheld until this fix.
- `sync-marks` (worktree `qrtx-sync-marks`, commits `ad5f734` and `d032c26`, not pushed on 2026-11-27) changes `sync_watch.go`, `sync.go`, `cli/sync.go` and `change.go` (126 lines added, 40 removed) and their tests, to report each synced task once, in order. Read on 2026-11-27 (`git diff 2c50967 d032c26`):
  - `watchRoot` still stamps `Root: canonicalRoot(root)`; its per-worktree `wroot := filepath.Join(wt.Path, rel)` is unchanged, so 2.1 still applies, now to the `scannedFile` built from `taskFiles`.
  - `extractFencedBlock` is unchanged; only `ChangeProgress` moved into `taskFiles`. 3.1's helper wraps the same code.
  - `cli/sync.go` still resolves `who` once for every subcommand; `inbox` now calls `InboxLimit`. Q4's list of warning commands holds.
  - `InboxLimit` hides `task_progress` from a worktree only the caller works in (`soleWorktree`). A stray `<worktree>:<pid>` session in that worktree turns this off, one more reason to flag it (Q4).
- `cli/sync.go` resolves `who` for every subcommand, `status` and `watch` included. A `--hook` call whose JSON lacks `session_id` also falls back.
- yaml.v3 `Node` has only start `Line`/`Column`, so a list's end must come from the next sibling key.
- On Windows, `os.FindProcess` succeeds for an exited process while a handle is open (the test keeps `p` from `FindProcess`).
- `main` gained `f2d6559` (`no-legacy-sdd`, 2026-11-28). It wraps `daemonRunning` and `RunDaemon`'s `tryLockFile(daemon.lock)` in a new `daemon.guard` lock. Phase 4's owner check runs inside `tryCreateLock`, under that guard, so it keeps working; the guard also serializes the two contenders R14 worried about. Task 0.1's rebase picks it up.
- This session's Bash has no `QRTX_SESSION`, but it started before the hooks existed, so the `SessionStart` export is still unconfirmed.
- Apply, 2026-11-28 (task 0.1): at the user's request `origin/main` was merged (`1e6fea6`), not rebased onto. `sync-marks` reached `main` squashed as `fb1cb6a` (millerscout/qrtx#7), so `ad5f734` and `d032c26` are not on `main`; their content is. `go test ./...` passed on the merged branch, and the Observed lines above about the code still held.
- Apply, 2026-11-28 (task 2.2): the migration runs in `syncTxLocked` before `expire()`. Running it after would expire an expired session's old and new key twice. S3's `ReadSyncStatus` dedupe finds a claim's scope from `.git` on disk (`scopeFromFiles`), so it runs no git.
- Apply, 2026-11-28 (task 2.5): S8's "`sync status` still shows A expired" does not hold literally. The release loads the state under the lock, and `expire()` (unchanged, present before this change) then removes A and its claims, so status no longer lists A. Q8 holds: the lease is untouched and the session is not re-created. `TestSyncReleaseKeepsLease` asserts expired before the release and absent after it.
- Apply, 2026-11-28 (task 3.1): with the guards removed, the committed multi-line seed and the "```changename: 0" seed failed on the old code and pass now. Besides the shared-line case, `setManifestIssues` returns an error, writing nothing, for a `{…}` change mapping, a block that is not a mapping, invalid YAML, text before the key on its line, and an anchor inside the entry that another key uses. As Q5 says, comment lines between the entry and the next key are inside the replaced span.
- Apply, 2026-11-28 (task 4.1): the code and `lock_windows_test.go` are written and pass `GOOS=windows go vet ./...` and `go test -c`, but nothing has run on Windows, so 4.1 stays unchecked until `windows-latest` CI.
- Apply, 2026-11-28 (evidence for 4.2 and V1.5, which stay open): the Claude Code session that applied this change, a hooked one running the installed `fb1cb6a` build, had `QRTX_SESSION` in its Bash, equal to its session id, and its shell snapshot showed the `export`. This change does not touch the export in `BeginSession`. `qrtx sync status` was not run for it, and nothing was installed.
- 2026-11-29: `ci` on `main` after millerscout/qrtx#8 failed on `windows-latest` (run 46218074806), though the PR's run passed on the same tree. `TestTrackerLock` had 10 lock timeouts in about 62s. Likely cause, from the code: 4.1 makes a waiter read the lock file on each attempt, Go opens files on Windows without `FILE_SHARE_DELETE`, and `releaser` drops the `os.Remove` error, so the file stays until the 60s rule. Task 4.3 fixes it. `TestDaemonTwoRoots` also failed ("still running after stop"), as it did before this change (run 46141993852).
- 2026-11-29 (tasks 4.1, 4.3): on the test-only commit `2b26c16` (run 46270864466) the Windows job failed `TestLockReleaseWhileRead` ("lock file left behind after release") and `TestTrackerLock` (10 lock timeouts, count 90); the other 12 jobs passed. With the retry, `a6bea4e` (run 46270869804) passed all 13 jobs. `TestDaemonAutostart` is unskipped there.
- 2026-11-29 (V1.4): checked at the user's decision on millerscout/qrtx#9's green run 46270869804. The run on `main` after millerscout/qrtx#8 failed; #9 fixes its lock failure. The intermittent `TestDaemonTwoRoots` failure is not addressed.
- 2026-11-29: `ci` on `main` after millerscout/qrtx#9 (`87f43f8`, run 46272693510) passed all 13 jobs on the first attempt.
- 2026-11-29 (task 4.2, V1.5): after `go install github.com/millerscout/qrtx/cmd/...@87f43f87682b` and stopping the three running daemons, a new Claude Code session (`1a2fd6df-a9d6-411b-9a53-567a36d46316`, started through the desktop app at the user's request) ran `echo "$QRTX_SESSION"` and got its own session id, as the app reports it. `qrtx sync status` showed `daemon: running (pid 87933 since 2026-11-29T11:38:51-03:00)` and that session live, not `(unattributed)`.
- 2026-11-29: S8 was reworded at the user's request to match the behaviour recorded for task 2.5.

## Assumptions

- `os.Executable()` points at the installed `qrtx` (for example `~/go/bin/qrtx`), and `go install` puts the plugins in the same directory.

## Non-goals

- Cross-machine sync, and new tracker providers.
- Changing claim semantics beyond Q8.

## Deferred

- `nightly-secret-check` (regression-suite V1.7).
- `manifest-fence-consistency` is folded into Q5 here.

## Tasks

### Phase plugin lookup
{: id="phase-01" status="accepted" file="phases/01-plugin-lookup.md"}

### Phase sync state fixes
{: id="phase-02" status="accepted" file="phases/02-sync-state.md"}

### Phase manifest issues editing
{: id="phase-03" status="accepted" file="phases/03-manifest-issues.md"}

### Phase Windows lock and hook check
{: id="phase-04" status="accepted" file="phases/04-windows-hooks.md"}

## Validate

- [x] V1.1 `go test ./... -count=1` covers S2,S3,S5,S6,S8,S9
- [x] V1.2 `go test -tags e2e ./e2e/ -count=1` covers S1,S2,S3,S4,S6
- [x] V1.3 `go test -run '^$' -fuzz FuzzSetManifestIssues -fuzztime 20s .` covers S5
- [x] V1.4 manual: the PR's CI is green on all jobs, including `windows-latest` with `TestDaemonAutostart` unskipped. covers S7,S9
- [x] V1.5 manual: start a new Claude Code session in a qrtx project with the global hooks, run `echo $QRTX_SESSION` in its Bash, and record the result. covers S4

## Constitution

- C1 Rule 1 → planned here with `qrtx change new`, `propose-context` and `finish-propose` before code, then applied and archived through the skills.

## Review

- R1 D1, Q1: resolving symlinks sends Homebrew's `bin` to `Cellar`, missing plugins → `pluginDirs()` searches the unresolved directory, then the resolved one, then `PATH`, and names all of them.
- R2 D1, S1: in-process tests' executable is the go-test binary, and hosts override `DaemonCommand` → `pluginDirs` is a seam that tests stub and hosts set (Q1).
- R3 Q1, D1: prepending to the daemon's `PATH` doesn't find plugins and could shadow `gh`/`git` → the daemon's `PATH` is unchanged (D1); Acceptance notes that `token_command` tools still need a `PATH`.
- R4 Q2, task 2.1: only the event was fixed, the `watch` entry wasn't, and worktree paths weren't canonical → both use `canonicalRoot(filepath.Join(wt, rel))` (Q2, S2).
- R5 Q3: legacy per-worktree keys can collide across sessions → the live session wins, else the newest, and dropped claims get events (Q3, S3).
- R6 Q3, task 2.2: a gone root gives a wrong scope, and migrating on every read-only load runs git each tick → gone roots expire with an event; git runs only for legacy keys, cached, on locked loads; `ReadSyncStatus` dedupes in memory (Q3).
- R7 Q4, task 2.3: `status`/`watch` would warn, and hooks can fall back too → the warning is limited to heartbeat/begin/end/claim/inbox without `--hook`; hook fallbacks are flagged silently (Q4, S4).
- R8 Q9, S9 vs the goldens: with `omitempty` nothing changes → the goldens stay unchanged (Q9, S9).
- R9 D5, Q5: `Node`s have only start lines, so a wrapped list's `]` would be left behind → the span ends at the next top-level key, a shared-line key is an error, and S5 covers `]` on its own line.
- R10 Q5 vs `extractFencedBlock`: the body can start mid-line and is trimmed → the shared helper returns the raw offset and the trim, decodes the same trimmed text, and keeps the fence prefix (D5, S5).
- R11 Q8 vs task 2.5: re-claims also extend the lease → Q8 now says "claim (new or re-claim)".
- R12 S8, task 2.5: the soak had no release exclusion to drop → S8 uses the release-after-expiry unit test (which fails today) plus a per-sample "live ⇒ daemon" soak check.
- R13 D7, S7: `os.FindProcess` succeeds for exited processes with open handles, and pid 0 proves nothing → `OpenProcess` + `GetExitCodeProcess`, the test releases its handle, and the unit test uses a real exited child (D7, S7).
- R14 Q7: two contenders could remove each other's lock, and half-written owners give wrong pids → only a complete owner string counts, and a takeover removes only if the content is unchanged (Q7, Risks).
- R15 Acceptance 7: debounced heartbeats never start a daemon → reworded to "the next non-debounced heartbeat or claim".
- R16 hint [omitempty-vs-presence] `sync.go:47` `session` vs S3 → not a conflict: `claim_expired` from `releaseClaims` always sets `Session`.
- R17 hint [omitempty-vs-presence] `sync.go:50` `key` vs S3 → not a conflict: claim keys are never empty (`Claim` rejects them).
- R18 C1 vs Rule 1 → not a conflict: planned under `sdd/changes/sync-hardening`.
- R19 D8, task 0.1 (added after the cold review) vs the `sync-marks` diff → not a conflict: it leaves `Root` stamping, `extractFencedBlock` and `who` resolution as they were (Observed). Task 0.1 cites no scenario, because a rebase proves none.
