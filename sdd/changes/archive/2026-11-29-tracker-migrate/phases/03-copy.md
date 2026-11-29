# Phase copy

- [x] 3.1 Add `CopyIssues` (Q8–Q10):
  - it refuses on queued writes for the old backend in any worktree, or on a declined binding;
  - it builds the new tracker with `OpenTrackerWith`;
  - attempt, move, final and abandon records go in `sdd/tracker-moves.jsonl`, with `merge=union` appended to `.gitattributes`;
  - on resume it reuses the copy id, skips moved issues, and uses `Fresh: false` for attempted issues that have no move;
  - after creating, it transitions and calls `RecordCreated`;
  - it rewrites links, dropping and reporting the rest, and rewrites this worktree's plans;
  - last, `previous` (`mode: copy`), the new block, and the final record.

  verify: `go test . -run TestMigrateCopy -count=1` covers file→fake plugin (labels, priority, links, dropped links, plans, `.gitattributes`), the outbox refusal, and losing the 104th of 120 creates then resuming with no duplicates (`TestMigrateCopyResume`); `TestTrackerSetupSwitch` covers file→planka through the CLI, including a refused copy that writes nothing. covers S4,S5,S6
{: id="phase-03-task-1"}
- [x] 3.2 Add move resolution (Q11) to the ref callers in Observed and to issue-ref claim keys: only final, unabandoned moves whose old backend is not current, followed through chains with cycle detection. verify: `go test . -run TestMigrateResolve -count=1` covers a pending move, a final one, an abandoned one, the backend set back, an A→B→A chain, and a claim conflict between a moved ref and its new ref. covers S4,S11
{: id="phase-03-task-2"}
