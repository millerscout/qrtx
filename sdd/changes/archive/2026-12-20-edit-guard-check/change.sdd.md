```change
name: edit-guard-check
status: complete
packages: []
issues: ["kaneo:gnff1lvm1ds4d1tcmera8vlg"]
```

## Why

The edit-guard hook (change `edit-tool-guard`, #228) was meant to cut scripted edits (sed -i, python or shell heredocs) in the leadhype project, where they were 59% of all edits on 2026-12-19, against 11% in qrtx. That number came from a one-off python script in a scratchpad that no longer exists, so nobody can rerun it to see whether the hook worked. This change adds that count as a script in the repo, so it can be rerun in a week or a month with the same counting, split at the moment the hook went live.

## User request

{: id="user-request"}
Plan the deferred `edit-guard-check` as a rerunnable script: count scripted edits in leadhype sessions again after the edit-guard release and compare with the 59% measured before it, in a form that can be rerun in a week or two when there is more data.

Tracker: `kaneo:gnff1lvm1ds4d1tcmera8vlg`

## Acceptance

- `go run ./scripts/editguardcount` on this machine prints, for leadhype sessions, the Edit/Write tool calls, the scripted edits and the scripted share before and after the hook went live, and the number of edit-guard reminders shown after it.
- The before and after shares use the baseline's pattern, grouping and skip list, deduplicated by tool_use id (D3), so the comparison is between the script's own before and after lines, not with the old 59%; on this machine the before line prints about 60% (Observed).
- With no `--split`, the split is the first edit-guard reminder found in any transcript, and the output names it; `--split <time>` overrides it.
- `--since` and `--split` take an RFC 3339 time or a `YYYY-MM-DD` date (UTC).
- `--match`, `--since` and `--dir` pick other projects, an earlier or later window and another transcript folder, so the same script measures qrtx or another project.
- A per-day table shows the share for each day, so a reader can see the day-to-day spread instead of one number.
- The script only reads transcripts and never changes them.
- The program is `scripts/editguardcount/main.go`, with its tests in `scripts/editguardcount/main_test.go`, so `go test` in CI keeps it working.

## Requirements

- Q1 The script SHALL count Edit and Write tool calls and scripted-edit Bash commands with the same pattern, project grouping and skipped paths as the 2026-12-19 baseline, deduplicated by tool_use id, and print the scripted share before and after the split.
- Q2 The split SHALL default to the earliest edit-guard reminder in any transcript under `--dir`, and `--split` SHALL override it.
- Q3 A tool call stored in more than one transcript file SHALL be counted once.
- Q4 The script SHALL print per-day counts and shares for the window, by UTC day, and a share of 0% (not an error) for a side with no edits.
- Q5 The script SHALL skip unreadable lines, fail with a message on a missing folder or a bad flag, and never write to the transcript folder.
- Q6 The reminder text the script looks for SHALL stay in step with the text the hook prints.

## Scenarios

- S1 (Q1) WHEN a matching transcript holds an Edit call and a `sed -i` command before the split and an Edit call after it THEN the output shows before: tool 1, scripted 1, 50%, and after: tool 1, scripted 0, 0%.
- S2 (Q1) WHEN transcripts sit in a folder whose name lacks the `--match` text, or in a path containing `planning-bench` or `scratchpad`, or carry a timestamp before `--since` THEN they are not counted.
- S3 (Q2) WHEN no `--split` is given and one transcript holds an edit-guard reminder attachment THEN the split is that attachment's timestamp and the output says `split: <time> (first edit-guard reminder)`, and reminders at or after the split are counted.
- S4 (Q2) WHEN no `--split` is given and no transcript holds a reminder THEN the script exits 2 and says to pass `--split`.
- S5 (Q3) WHEN the same tool_use id appears in two transcript files THEN it is counted once.
- S6 (Q4) WHEN the window has edits on two days and no edits after the split THEN the per-day table lists both days and the after line shows 0%.
- S7 (Q5) WHEN a transcript holds a malformed line THEN that line is skipped and the rest is counted; WHEN `--dir` does not exist or `--split` is not a time THEN the script exits 2 with a message naming it.
- S8 (Q5) WHEN the script has run over a fixture folder THEN every fixture file has the same bytes and modification time as before.
- S10 (Q1) WHEN a session folder holds `subagents/<id>.jsonl` with a `sed -i` command THEN it is not counted by default and is counted with `--subagents`, whose output says subagent transcripts are included.
- S11 (Q2) WHEN the reminder text appears only in a tool_result or an assistant text block (a session that read `sync.go`) THEN it sets no split and is not counted as a reminder; only `type: attachment` lines count.
- S12 (Q2) WHEN `--split 2026-12-19T19:00:00+02:00` is given THEN an edit at `2026-12-19T17:30:00Z` counts as after and one at `2026-12-19T16:59:00Z` as before.
- S13 (Q3) WHEN two tool_use blocks have no id THEN both are counted.
- S9 (Q6) WHEN `editGuardReminder` in `src/core/cli/sync.go` no longer contains the prefix the script matches THEN `go test ./scripts/editguardcount` fails naming the prefix.

## Decisions

- D1 A Go program in `scripts/editguardcount`, run with `go run ./scripts/editguardcount`, with its own tests, next to `scripts/telemetrybench`. Rejected: a python script because the repo's tests and CI are Go, so it would go untested; a `qrtx` subcommand because counting one machine's transcripts is a maintainer measurement, not something users of qrtx need.
- D2 Copy the baseline's pattern (`sed -i|perl -pi|python3? -\s*<<|python3? -c .*open\(|cat\s*>+\s*\S+\s*<<|tee\s+\S+\s*<<`), its grouping (folder name contains the `--match` text, default `leadhype`), its skip list (`planning-bench`, `scratchpad`) and its tool set (Edit, Write), with `--since` defaulting to 2026-12-05. Rejected: reusing the hook's `scriptedEdit` because it is unexported in `src/core/cli` and changed in #234 (temp files are now silent), so its count would not compare with 59%.
- D3 Count each tool_use id once across files; a block with no id is always counted. The baseline did not; deduplicated, its window gives 60% instead of 59% (Observed), so the script prints its own "before" figure and the comparison is made between its two lines, never against the old 59%. Rejected: counting duplicates to reproduce 59% exactly, because a resumed session would count the same edit twice and inflate whichever side it lands on.
- D4 The default split is the earliest reminder attachment (a line whose top-level `type` is `attachment` and that contains the reminder's prefix; the text inside tool results or messages does not count) in any transcript under `--dir`, not only matching ones, since the hook is installed globally. Rejected: the #228 merge time, because the hook only fires once the machine was updated; and the earliest reminder in matching folders only, because a quiet project would get a late split.
- D5 Also print the number of reminders shown after the split in the matching folders (the output says so), from the same attachment lines, as the hook's own count; it is printed beside the pattern count, not used for the share. Rejected: printing only the pattern count, because the pattern still counts temp-file heredocs that the hook ignores since #234, and the reader needs to see the difference.
- D7 By default read only `<dir>/<project>/*.jsonl`, as the baseline did; `--subagents` also reads `<dir>/<project>/<session>/subagents/*.jsonl`, grouped by the top-level project folder and passed through the same id dedup, and labels the output so. Rejected: always reading subagent transcripts, because the baseline never did and the before share would move from 60% (Observed: subagents alone are 23% before, 17% after), breaking the comparison; and ignoring them for good, because 696 leadhype subagent transcripts hold real edits.
- D8 (apply, after the critic) A reminder is an attachment whose `attachment.hookEvent` is `PostToolUse` and whose attachment body holds the prefix, counted once per `attachment.toolUseID`: Claude Code stores each hook answer twice (`hook_success` and `hook_additional_context`), and a `file` attachment may quote the text. The skip list is matched against the path below `--dir`, and a transcript that cannot be read is named on stderr and skipped instead of ending the run. Rejected: a split warning when `--split` falls outside the window (critic F4), because the output already prints both times and a 0-count side.
- D6 No changelog fragment: the script is for maintainers, not shipped in the binary, so the merge does not need a release. Rejected: a `### Added` fragment, because it would cut a release that changes nothing for users.

## Risks

- One day of data after the split swings a lot (the baseline's daily share ran from 36% to 79%) → the per-day table shows the spread, and the docs say to rerun after a week or two before drawing a conclusion.
- The transcript format of Claude Code may change (attachment shape, field names) → the script reads only `timestamp`, `type`, `message.content[].type/name/id/input.command` and the reminder text, and a fixture test pins those; a format change shows as zero counts, not a crash.
- The reminder text in `src/core/cli/sync.go` may change and the script would silently count no reminders → the script matches the prefix `qrtx: that command edited a file by script`, and a test reads `src/core/cli/sync.go` and fails when the prefix is gone (S9).
- PRs: one for the change

Deploy: n/a (a script run by hand from the repo; nothing is installed or persisted)

Rollback: n/a (nothing persists; delete the folder)

## Observed

- The baseline came from session `ef0d1ed4` on 2026-12-19, with a script `sed_proj.py` in a scratchpad that no longer exists. Its output: `leadhype tool 4363 scripted 6378 (59% scripted)`, `qrtx (mimile/sdd, orca) tool 6449 scripted 797 (11% scripted)`. Its pattern, grouping (`'leadhype' in d` on the project folder name), skip list (`planning-bench`, `scratchpad`), tool set (`Edit`, `Write`) and window (`ts >= '2026-12-05'`) are recovered from that transcript and copied in D2.
- The hook was added by #228 (`e258b9a`, merged 2026-12-19 14:14 -0300, first in `v0.11.49`). The earliest reminder in any transcript is at `2026-12-19T17:40:33.502Z`, in a leadhype session.
- A reminder is stored as a transcript line with `"type":"attachment"`, `"hookEvent":"PostToolUse"` and rendered content `PostToolUse:Bash hook additional context: qrtx: that command edited a file by script …`; the text comes from `editGuardReminder` in `src/core/cli/sync.go`.
- A one-off rerun of the baseline counting with that split (`python3 -I` over `~/.claude/projects/*leadhype*`): before 59% raw (tool 4363, scripted 6408) and 60% deduplicated by tool_use id (tool 2945, scripted 4441); after 11% both ways (tool 724, scripted 87); 134 reminder lines after the split, which are about 67 reminders because each is stored as two attachment lines (`hook_success` and `hook_additional_context`, same `toolUseID`).
- The script's own run on 2026-12-20: before tool 2945, scripted 4442 (60%); after tool 739, scripted 91 (11%); 70 reminders. The gap between 91 scripted and 70 reminders is the temp-file heredocs the pattern counts and the hook ignores (D5).
- leadhype has 696 subagent transcripts under `<project>/<session>/subagents/*.jsonl`, which the baseline's `*/*.jsonl` glob never read. The same counting over them only: before 23% deduplicated (tool 2742, scripted 830), after 17% (tool 131, scripted 26), 130 reminder lines after the split.
- leadhype sessions run under `~/projects/leadhype` and its `dss-*` worktrees, which hold `.sdd.yaml`, so the hook (silent outside a qrtx project, `runEditGuard` in `src/core/cli/sync.go`) fires there.
- Transcripts live under `$CLAUDE_CONFIG_DIR/projects` when that variable is set (the test setup in `src/core/cli/main_test.go` sets it), else `~/.claude/projects`.
- `scripts/telemetrybench` is the existing Go program under `scripts/` with its own `main_test.go`; `CONTRIBUTING.md` documents the test loop and mentions it.
- `changelog.d/README.md` defines fragments; CI validates fragments but does not require one.

## Assumptions

- The transcripts under `~/.claude/projects` are kept (Claude Code's cleanup period is long enough) until the rerun in a week or two.
- The baseline's grouping by folder name is good enough; sessions run from a folder without "leadhype" in its name are not counted, as before.

## Non-goals

- Changing the edit-guard hook or its classifier.
- Running the measurement on a schedule or storing its results.
- Matching the old 59% to the digit (D3).

## Deferred

- `edit-guard-heredoc-body`: the hook and the baseline pattern match `sed -i` or `perl -pi` written inside a heredoc body (a file that only mentions them), not only in the command (G3).

## Tasks

### Phase count
{: id="phase-01" status="accepted" file="phases/01-count.md"}

## Validate

- [ ] V1.1 `go test ./scripts/editguardcount -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S12,S13
- [x] V1.2 `go vet ./scripts/editguardcount`

## Constitution

- C1 Rule 1 → this change is planned in `sdd/changes/edit-guard-check` before any code.
- C2 Rule 2 → plan, script, tests, docs and archive go in one PR (Risks `PRs:` line).
- C3 Rule 3 → V1.1 and V1.2 name one package, not `./...`.
- C4 Rule 4 → files are written with the Write and Edit tools; tests, commits and pushes run as their own commands (task 1.4).
- C5 Rule 6 → the only new folder, `scripts/editguardcount`, holds the program, its tests and its fixtures.
- C6 Rule 7 → the go-ahead on this plan covers implementation, push and PR.
- C8 Rule 5 → the package's tests use small temp fixtures and run in seconds, so V1.1 runs in the foreground.
- C7 Rule 9 → task 1.4 runs `qrtx change sync-base` before the PR.

## Review

- R1 Acceptance, Q1, D3 the before share was said to be counted like the 59% baseline while D3 deduplicates → applied: Acceptance and Q1 now say deduplicated, and the comparison is between the script's own lines.
- R2 D4, Q3 subagent transcripts in `<session>/subagents/` already hold reminders, and grouping and dedup for them were unstated → applied: D7 groups them by the top-level project folder and passes them through the id dedup; S10 covers them.
- R3 D4, S3 the reminder text also appears in tool results and messages of sessions that read `sync.go`, which would give a false split → applied: D4 counts only top-level `type: attachment` lines; S11.
- R4 S2, S3 times could be compared as strings and `--split` may carry an offset → applied: task 1.2 parses times (G4), S12 covers an offset, Q4 says per-day is by UTC day.
- R5 Q3 a tool_use with no id would collapse into one count → applied: D3 counts id-less blocks always; S13.
- R6 D5 the scope of the reminder count was unstated → applied: D5 counts reminders in matching folders and the output says so.
- R7 `scripts/telemetrybench/claude.go`, `src/core/cli/telemetry.go` share the transcript and env data → not a conflict because the script reads no env file and neither file changes the transcript format or the reminder text.
- R8 Constitution Rule 5 had no line → applied: C8.

## Gaps

- G1 Scenarios subagent transcripts in `<session>/subagents/` were never read by the baseline or the plan → applied: D7, S10 and the `--subagents` flag.
- G2 Risks one day of data cannot show a trend → applied: the per-day table (Q4) and the rerun advice in task 1.3's `CONTRIBUTING.md` paragraph.
- G3 Opportunity while planning, the hook fired on a `cat > /private/tmp/…py <<'EOF'` whose body contained the text `sed -i` inside a regex: `scriptedEdit` tests `sedInPlaceRE` against the whole command, heredoc body included, and the baseline pattern counts it too → deferred: follow-up slug `edit-guard-heredoc-body` (match `sed -i` and `perl -pi` only in the command header, outside heredoc bodies); out of scope here because it changes the hook.
- G4 Oversights the timestamps in transcripts are UTC with `Z`, while `--since` and `--split` may be typed with an offset or as a date → applied: task 1.2 parses both sides as times (RFC 3339 or `YYYY-MM-DD` in UTC), never compares strings, and S7 covers a bad value.
