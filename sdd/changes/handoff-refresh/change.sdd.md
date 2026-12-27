```change
name: handoff-refresh
status: planning
packages: []
issues: ["kaneo:t6erem7ydmi92x2kekd6q4bu"]
```

## Why

After a compaction the agent is told to read `handoff.md` and not to take task state from the summary. That file is written by the `PreCompact` hook, which Claude Code also runs when it prepares a summary ahead of time, well before the swap. Work done in between is missing from the facts the agent is told to trust. `sync begin --hook` with source `compact` rewrites the file first, then prints its line.

## User request

{: id="user-request"}
Refresh `handoff.md` after a compaction: `qrtx sync begin --hook` on `SessionStart` with source `compact` regenerates the generated facts of the session's change and keeps the Notes, because `sync compact --hook` may have run well before the swap.

Tracker: `kaneo:t6erem7ydmi92x2kekd6q4bu`

## Acceptance

- After a compaction, the open tasks, commit and uncommitted files in `handoff.md` are those of the moment the conversation resumes, not of the moment the summary was prepared.
- What the agent wrote under Notes is still there, unchanged.
- When the file cannot be refreshed, the agent is told so instead of being sent to stale facts without warning.

## Requirements

- Q1 The compaction `SessionStart` hook SHALL rewrite the session's `handoff.md` from the current state before it prints its line.
- Q2 A refresh SHALL keep the Notes byte for byte, and SHALL NOT replace a `handoff.md` it cannot read.
- Q3 A failed refresh SHALL NOT fail the hook, and the line SHALL say the facts may be out of date.
- Q4 The hook SHALL create or change no `handoff.md` where it names no change today.
- Q5 The refreshed file SHALL be the one in the checkout of the session's change.
- Q6 The hook's output SHALL stay one line that starts with `qrtx: this conversation was compacted`.

## Scenarios

- S1 (Q1) WHEN `handoff.md` was written, then a task was ticked and committed, and `SessionStart` runs with source `compact` THEN the file no longer lists that task as open and shows the new commit.
- S2 (Q1) WHEN the session's change has no `handoff.md` and `SessionStart` runs with source `compact` THEN the file is created.
- S3 (Q2) WHEN the file has text under Notes and it is refreshed THEN that text is byte for byte the same.
- S4 (Q2, Q3) WHEN `handoff.md` exists and cannot be read THEN the hook exits 0, the file keeps its content, and the line ends by saying the facts may be out of date.
- S5 (Q2) WHEN `qrtx change handoff` meets a `handoff.md` it cannot read THEN it exits non-zero and the file keeps its content.
- S6 (Q3) MODIFIES rotation-phase-boundary/S13 WHEN `handoff.md` cannot be written THEN the hook exits 0 and the line ends by saying the facts may be out of date.
- S7 (Q4) WHEN the source is not `compact`, rotation is off, or no change can be named THEN no `handoff.md` is created or changed.
- S8 (Q5) WHEN the session claims a change in another worktree THEN that worktree's `handoff.md` is refreshed and the line names it in full.
- S9 (Q6) WHEN the refresh succeeds or fails THEN the output is one line starting with `qrtx: this conversation was compacted`.
- S10 (Q2) WHEN `sync compact --hook` meets a `handoff.md` it cannot read THEN it exits 0, prints nothing and the file keeps its content.

## Decisions

- D1 `compactedLine` calls `WriteHandoff`, the same writer `PreCompact` uses. Rejected: printing the fresh facts in the line because the line stays one line and the file already holds them.
- D2 `PreCompact` keeps writing the file. Rejected: writing only at `SessionStart` because the summary instructions name the file, and a session whose `SessionStart` hook does not run would have none.
- D3 A read error other than "not exist" makes `WriteHandoffRole` fail before it writes. Rejected: treating it as empty Notes because the rename would replace the Notes with nothing.
- D4 The old file is read after the git commands, right before the write. Rejected: a lock on `handoff.md` because the agent writes it with its own tools, which take no lock.
- D5 A failed refresh appends one sentence to the line. Rejected: dropping the path to `handoff.md` because its Notes are still the best record.

## Risks

- Another session of the same checkout writes Notes while the file is rewritten → D4 narrows the window to the render and rename; the window is not closed.
- The hook now runs git commands at session start → only after a compaction with a named change, and `PreCompact` already runs the same ones.

Deploy: n/a (one binary; the file format does not change, and an older qrtx only skips the refresh).

Rollback: n/a (reverting the code is enough; no stored format changes).

PRs: one for the change

## Observed

- `src/core/cli/compact.go`: `runCompact` calls `qrtx.WriteHandoff`; `compactedLine` picks the change with `qrtx.SessionChange`, clears the rotation marker and prints the line, and writes no file.
- `src/core/cli/sync.go`: the `begin` case prints `compactedLine` when `--hook` is set.
- `src/core/handoff.go`: `WriteHandoffRole` reads the old file first and sets the Notes to empty on any read error, then runs git, then replaces the file with `writeFileAtomic`. `handoffNotes` returns the Notes byte for byte.
- `docs/sync.md`: "`PreCompact` hook takes no size: Claude Code also runs it when it prepares a summary ahead of time, well below the limit."
- `src/core/cli/rotation_test.go`: `TestBeginAfterCompact` covers the line; `rotationProject` and `phasedDemo` build its fixtures.

## Assumptions

- `SessionStart` with source `compact` runs after the swap and before the agent's next request.
- No stale `handoff.md` was caught in practice; the gap is read from the code and the documented hook timing.

## Non-goals

- Changing what `handoff.md` holds, the Notes rules, or the summary instructions.
- Changing the compaction point or the rotation lines.
- Checking whether `PreCompact` instructions reach a summary prepared ahead of time.

## Deferred

- Reading Claude Code's `autoCompactWindow` when choosing the compaction point, which starts again at 367000 after an upgrade.

## Tasks

### Phase Refresh after compaction
{: id="phase-01" status="accepted" file="phases/01-refresh.md"}

## Validate

- [ ] V1.1 `go test ./src/core/cli -run BeginAfterCompact -count=1`; covers S1,S2,S3,S4,S6,S7,S8,S9
- [ ] V1.2 `go test ./src/core -run Handoff -count=1`; covers S3,S5
- [ ] V1.3 `go test ./src/core/cli -run 'ChangeHandoff|CompactHook' -count=1`; covers S5,S10

## Constitution

- C1 Rule 1 → this plan is written and finished before any code changes.
- C2 Rule 2 → plan, code and archive go in one PR from branch `handoff-refresh`.
- C3 Rule 3 → V1.1 and V1.2 use `-run` filters.
- C4 Rule 4 → edits use the Edit and Write tools; tests run as their own calls.
- C6 Rule 6 → the `qrtx-handoff-refresh` worktree is removed once the PR has merged.
- C7 Rule 7 → one go-ahead names push and PR.
- C9 Rule 9 → `qrtx change sync-base` runs after the archive commit.

## Review

- R1 Q2 `src/core/rotation.go` only names `handoff.md` in advice text and never writes it → not a conflict because the writers are `WriteHandoffRole` and its callers, which D3 covers.
- R2 D3 Q2 S4 the current code empties the Notes on any read error → not a conflict because D3 and task 1.1 change it.
- R3 D1 Q1 `compactedLine` writes no file today → not a conflict because D1 is the planned change.
- R4 Q4 S7 `compactedLine` already writes a state mark and clears the rotation marker before the change is picked → Q4 narrowed to `handoff.md`, as S7 says.
- R5 `scripts/telemetrybench/claude.go` only drops `CLAUDE_ENV_FILE` from a child environment → not a conflict because the plan does not touch it.
- R6 `src/core/cli/telemetry.go` exports `QRTX_SESSION` through `CLAUDE_ENV_FILE` → not a conflict because that hook path is unchanged.

## Gaps

- G1 Tasks the `verify:` line of 1.3 passed before any edit, since `docs/sync.md` already names `handoff.md` → applied: it now looks for the new wording.
- G2 Tasks S4 and S6 need a failure that also works on Windows and as root → applied: task 1.2 uses a folder at the path, and skips only the permission case.
- G4 Validate S5 is command behaviour and D3 also reaches `PreCompact`, with no check for either → applied: added S10 and V1.3, and marked S6 as changing an earlier promise.
- G3 Non-goals the learned compaction point resets to 367000 on upgrade and `autoCompactWindow` is not read → deferred: listed under Deferred.
