```change
name: edit-guard-heredoc-chains
status: complete
packages: []
issues: ["kaneo:odruc9j997w2o5ff1vjka2da"]
```

## Why

`edit-guard-heredoc-body` taught the `sync edit-guard` hook that the body of a `cat`/`tee` heredoc, or of a `git commit -m "$(cat <<'EOF'` message, is data. It judged the whole top-level line, so any `&&` or `;` on that line (and `git -C`, `-am`, `-F -`, `2>&1`) sent the body back into the check. `mkdir -p /tmp/x && cat > /tmp/x/a <<'EOF'` and the agent's usual `git add -A && git commit -m "$(cat <<'EOF' …)"` still remind when the body only mentions `sed -i`. The reminder then fires on text nobody runs, which teaches agents to ignore it. The fix judges each `&&`/`;` segment of a top-level line on its own, and keeps every earlier safeguard (`unsafe`, the temp-path rule) command-wide.

## User request

{: id="user-request"}
Fix the edit-guard heredoc chain false positives: the `sync edit-guard` PostToolUse hook (`scriptedEdit`, `dataBodiesRemoved` and `heredocData` in `src/core/cli/sync.go`) still reminds on data heredoc bodies that mention `sed -i` and similar when the line is chained with `&&` or `;` (`git add -A && git commit -m "$(cat <<'EOF' …)"`, `mkdir -p /tmp/x && cat > /tmp/x/a <<'EOF'`, `cd /tmp && cat > a <<'EOF'`, `cat > /tmp/a <<'EOF' && echo ok`), when the command is `git -C dir commit`, uses `-am`, or is `git commit -F - <<'EOF'`, and when `2>&1` follows the operator. Each `&&`/`;` segment of a top-level line is judged on its own, a segment that starts with `eval`, `bash -c` and the like still counts as a run, every hit case in `TestScriptedEdit` in `src/core/cli/editguard_test.go` stays a hit, and the new forms become miss cases. This was deferred from `edit-guard-heredoc-body` (critic F4, F5).

Tracker: `kaneo:odruc9j997w2o5ff1vjka2da`

## Acceptance

- `qrtx sync edit-guard --hook` prints no reminder for a data heredoc whose line is chained with `&&` or `;` before or after it: `mkdir -p /tmp/x && cat > /tmp/x/a <<'EOF'`, `cd /tmp && cat > a <<'EOF'`, `cat > /tmp/a <<'EOF' && echo ok`, `git add -A && git commit -m "$(cat <<'EOF' …)"`, when the body only mentions `sed -i`, `perl -pi` or python that writes.
- The same holds for `git -C dir commit -m`, `git commit -am`, `git commit -F - <<'EOF'` and a `2>&1` after the operator.
- It still reminds for every command `TestScriptedEdit` lists as a hit today, and for a chained body a shell can run or that writes a repo file (`eval "$(cat <<'EOF'` after `;`, `cd src && cat > a.go <<'EOF'`, `true; cat <<'EOF' | bash`, `alias cat=x; cat > /tmp/a <<'EOF'`).

## Requirements

- Q1 The edit guard SHALL leave out of its check the body of a `cat`/`tee` or git/gh message heredoc that D2 of `edit-guard-heredoc-body` accepts, when the line holds other commands joined to it by top-level `&&` or `;`, judging only the segment that owns the heredoc.
- Q2 The edit guard SHALL judge a relative redirect or `tee` target as temporary when the last top-level `cd` before it went to a literal temporary directory.
- Q3 The edit guard SHALL accept `git -C <word>`, combined short flags ending in `m` (`-am`), `-F -` and `--file=-` for `git commit|tag|notes`, `gh pr|issue|release` with `-F -` or `--body-file -`, and `2>&1` after the operator, as it accepts the plain forms.
- Q4 The edit guard SHALL keep every current hit a hit, and keep a chained body a hit whenever an earlier part of the command can redefine `cat`, the owner segment is not a data writer, its target is not temporary, or anything beside `&&` and `;` joins it to another command.

## Scenarios

- S1 (Q1) WHEN the command is `mkdir -p /tmp/x && cat > /tmp/x/a.py <<'EOF'` with a body line `sed -i 's/a/b/' src/f.go`, then `EOF` THEN `scriptedEdit` reports no hit.
- S2 (Q1) WHEN the command is `cat > /tmp/a <<'EOF' && echo ok` (or `; echo ok`) with a `sed -i` body THEN no hit.
- S3 (Q1) WHEN the command is `git add -A && git commit -m "$(cat <<'EOF'`, a body line `Stop flagging sed -i`, `EOF`, `)"` (also after `;`, and followed by `&& git push`) THEN no hit.
- S4 (Q2) WHEN the command is `cd /tmp && cat > a <<'EOF'` (also `cd /private/tmp/x && tee a <<'EOF'`) with a `sed -i` body THEN no hit.
- S5 (Q3) WHEN the command is `git -C /repo commit -m "$(cat <<'EOF' …)"`, `git commit -am "$(cat <<'EOF' …)"` or `git commit -F - <<'EOF'` with a body that mentions `sed -i` THEN no hit; `gh pr create --body-file - <<'EOF'` likewise.
- S6 (Q3) WHEN the command is `cat > /tmp/a <<'EOF' 2>&1` or `cat > /tmp/a 2>&1 <<'EOF'` with a `sed -i` body THEN no hit.
- S7 (Q4) WHEN `git add -A && eval "$(cat <<'EOF'`, `mkdir -p /tmp/x && bash -c "$(cat <<'EOF'`, `git status; eval "$(cat <<'EOF'` or `true; cat <<'EOF' | bash` has a body with `sed -i 's/a/b/' src/f.go` THEN it is a hit.
- S8 (Q4) WHEN `cd src && cat > a.go <<'EOF'`, `cd /tmp && cd - && cat > a <<'EOF'`, `cd /tmp && cat > ../src/a.go <<'EOF'`, `cd /tmp && cd "$X" && cat > a <<'EOF'`, `cd /tmp/nope; cat > a.go <<'EOF'`, `true || cd /tmp && cat > a.go <<'EOF'`, `cd "$TMPDIR"; tee a <<'EOF'` or `mkdir -p /tmp/x && cat > src/a.go <<'EOF'` runs THEN it is a hit.
- S9 (Q4) WHEN `alias cat=x; cat > /tmp/a <<'EOF'`, `PATH=/x:$PATH; cat > /tmp/a <<'EOF'`, `eval "alias cat=x"; cat > /tmp/a <<'EOF'`, `command eval 'cat(){ bash; }'; cat > /tmp/a <<'EOF'`, `trap '…' DEBUG; cat > /tmp/a <<'EOF'`, `BASH_CMDS[cat]=/bin/bash; cat > /tmp/a <<'EOF'`, `functions[cat]=bash; cat > /tmp/a <<'EOF'` or `path=(/x $path); cat > /tmp/a <<'EOF'` has a `sed -i` body THEN it is a hit.
- S10 (Q4) WHEN `cat > /tmp/a <<'EOF' && sed -i 's/a/b/' src/f.go` (sed after the body's end line) or `cat > /tmp/a <<'EOF' & bash` runs THEN it is a hit.
- S11 (Q4) WHEN `cat > /tmp/a <<'EOF' && cat > src/b.go <<'EOF2'` has `sed -i` bodies THEN the first body is data and the second is judged (the line is a hit through the repo write).
- S12 (Q4) WHEN `cat <<'EOF' >&3`, `cat > /tmp/a <<'EOF' >&2`, `git -c alias.x=… commit -m "$(cat <<'EOF'` `cat > /tmp/a <<'EOF' || bash`, `GIT_EDITOR=bash git commit -e -F - <<'EOF'`, `git commit -e -m "$(cat <<'EOF'…`, or `git config core.editor bash && git commit -F - <<'EOF'` has a `sed -i` body THEN it is a hit.
- S13 (Q4) WHEN any hit case of `TestScriptedEdit` and every hit of `edit-guard-heredoc-body` S4 to S11 runs THEN it is still a hit.

## Decisions

- D1 The scanner records the top-level `&&` and `;` positions of each line. An operator's segment runs from the last such separator before it (or the line start) to the next one after its delimiter (or the end of its line), and `heredocData` and `gitMessageRE` read only that segment, with its own operators blanked out, instead of the whole line. The scanner itself stays command-wide: `unsafe` (`exec`, `alias`, `function`, `name()`, `>(`, a `PATH` change) still covers everything before the operator, whichever segment it sat in. Rejected: splitting the string at the separators and scanning each segment on its own, because `alias cat=x;` or `PATH=…;` in an earlier segment would stop protecting a later one.
- D2 This changes D2(b) and D2(c) of the archived `edit-guard-heredoc-body` (`sdd/changes/archive/2026-12-20-edit-guard-heredoc-body/`): "starts the line" becomes "starts its segment", and "the rest of that line holds no `;` or `&`" becomes "its segment holds none". Only a top-level `&&` or `;` separates segments. A lone `&`, `|` and `||` do not, so they stay inside the segment and reject it, and `2>&1` is not read as `&` (D5). The text outside the owner segment is not judged for the owner, but it is still part of the command every other check reads, so `sed -i` in another segment, or after the body, is still a hit. D2(a), D2(d) and D3 stand. Rejected: letting `||` and `|` split too, because `cmd || cat <<'EOF'` runs under a condition the plain forms never had and a pipe feeds `cat` or `tee` a second input.
- D3 A command word `eval`, `source`, `.`, `command`, `builtin`, `trap`, `mapfile`, `readarray` or `git config` in command position, an assignment word `name[…]=` (`BASH_CMDS[cat]=`, `commands[cat]=`, `functions[cat]=`), `path=` or `fpath=`, sets `unsafe`, as `alias` does, because a segment that starts with one can define `cat` for the segments after it. A segment that starts with `bash -c`, `python3 -c` or `eval "$(cat <<'EOF'` owns a body that is not at top level, or whose owner is not `cat`/`tee`, so it keeps its body in the check without a rule of its own. Rejected: ignoring `eval` and `source` because a `;` used to reject such a line and now does not.
- D4 A relative target is temporary only when the last `cd` on the operator's line, before it, is a whole segment `cd <literal temporary directory>` (`tempPath`, quotes taken off, no `$`), it starts the line or follows `&&`, every separator from it to the owner segment is `&&`, no `||` or `;` lies between them, and the target holds no `..` component and does not start with `/`, `~` or `$`. A `cd` that can fail without stopping the line (`cd /tmp/x; cat > a`) or run in no shell (`true || cd /tmp && …`) therefore counts for nothing. A later `cd` to anything else, `cd -`, `cd "$X"`, `pushd`, `popd`, a `cd` inside `(`, `{`, a quote or after a `\`, makes the directory unknown, so the target is not temporary. The same helper serves `heredocData` and the `catTeeRE` branch of `scriptedEdit`, so both agree. Rejected: tracking `cd` across physical lines, because a body line `cd /tmp` of an earlier heredoc would look like a real `cd`.
- D5 `2>&1` is allowed in the segment (blanked before the metacharacter test) and no other `&`, `>&N`, `N>&M` or `&>`; so `cat <<'EOF' >&3` and `>&2` stay hits. Rejected: allowing any fd duplication, because `>&3` may point at a pipe another process reads.
- D6 `gitMessageRE` takes `git [-C <plain word>] commit|tag|notes` and `gh pr|issue|release`, a message flag that is `-m`, a cluster of short letters ending in `m` (`-am`), `--message`, `--body`, `-b`, `--title` or `-t`; and a new `-F -` / `--file=-` / `--file -` (`--body-file -` for gh) form for a top-level quoted heredoc whose segment starts with such a command and holds no `$`, backtick, `-c`, `-e`, `--edit` or `--editor`, and has no `NAME=value` prefix (`GIT_EDITOR=bash git commit -e -F -` would run the body); an assignment of `GIT_*`, `EDITOR` or `VISUAL` earlier in the command sets `unsafe`. Rejected: allowing `git -c`, because `git -c alias.x="!$(cat <<'EOF'…)"` runs the body (edit-guard-heredoc-body S11).
- D7 Leave `scripts/editguardcount` alone (D4 of the archived change). Rejected: counting chained forms there, because its before and after lines must keep one pattern to stay comparable; the replay in Observed ran from throwaway copies in a scratch folder.

## Risks

- A script written by chain and run from disk in the same command (`cat > /tmp/a.sh <<'EOF' … EOF` then `&& bash /tmp/a.sh`) is not flagged, as before → it is the existing Non-goal of the archived change; chaining only makes it one command, and the body is not run by the `cat` segment.
- The segment bounds could drop a body that a command reads (a `cat` line whose segment end is misplaced) → only the owner segment's own checks decide, `unsafe` stays command-wide, and S7 to S12 pin the escapes.
- `cd` tracking could call a repo path temporary → D4 requires a literal temporary directory, no `..`, and a single plain line, and S8 pins the unknown cases.

PRs: one for the change

Deploy: n/a (the hook runs from the installed binary; a release and `qrtx update` ship it, nothing persists)

Rollback: n/a (revert the commit; nothing persists)

## Observed

- Replay of real reminders (2026-12-20): `scripts/editguardcount`'s join on `toolUseID` (a PostToolUse attachment holding the reminder text, matched to the `Bash` tool_use with that id) over `~/.claude/projects` since 2026-12-05 found 154 reminded commands. The installed `qrtx v0.11.54` (the binary that fired them) reminds on 148 of them when they are replayed; the `origin/main` binary of #237 reminds on 147; a binary with this change is run again in task 1.4 and its count is recorded under the replay result below.
- Replay result (task 1.4, same 154 commands, cwd the worktree): installed v0.11.54 reminds on 148, post-#237 `origin/main` on 147 (rerun matched), this change on 146. The one command that stops reminding is `cd /private/tmp/…/scratchpad/hdb && cat > t2.py <<'EOF'`, a chained data heredoc. The other two `cd <scratchpad>; cat >(>) bcm-replay.py <<'EOF'` forms still remind on purpose: D4 trusts a `cd` only when `&&` joins it, because after `;` a failed `cd` would leave the write in the repo.
- Of those 147, the chained data-body forms are few: by line, three `cd <scratchpad> ;|&& cat >(>) <temp file> <<'EOF'` (the `cd /tmp && cat > a` form, one of them `cd …/hdb && cat > t2.py`), and none is `git add … && git commit -m "$(cat <<'EOF'`, `git -C`, `-am` or `-F -`, because those only remind when the message mentions `sed -i` or similar. The rest write repo files (`cat >> store/foo_test.go`, `mkdir … && cat > src/…`), run a python body that writes, or run `sed -i` outside a heredoc, and stay hits. Cutting the chain prefix off 21 chained heredoc lines and replaying them leaves all 21 reminding, so the prefix is not what made them hit.
- The session that planned this change was reminded by `cd /private/tmp/…/scratchpad && cat > go.mod <<'EOF'`, the `cd <temp> && cat > <relative>` form.
- Priority: low. The chained forms are about 2% of reminders and none of the git-commit forms has fired in two weeks, so this is a precision fix that keeps the reminder trusted, not a fix for a flood. It therefore stays small: one segment rule, one `cd` rule, the git/gh forms and `2>&1`, with no other widening.
- `scriptedEdit`, `dataBodiesRemoved`, `heredocData` and `gitMessageRE` are in `src/core/cli/sync.go`; `TestScriptedEdit` (hit table at line 14, miss table at line 99) and `TestEditGuardHook` are in `src/core/cli/editguard_test.go`. `heredocData` blanks the operators of the whole `lineStart..nl` line and rejects `\n\\|;&`$()<{}`; `gitMessageRE` matches `cmd[op.lineStart:op.start]` from the line start; `tempPath` needs an absolute temporary prefix, so `cat > a` after `cd /tmp` is a hit today.
- The `catTeeRE` branch of `scriptedEdit` judges the target of `cat > t <<` with `tempPath` after `expandVars`; with no `cd` knowledge it would still hit `cd /tmp && cat > a` after the body is gone, so D4 changes it as well.

## Assumptions

- Agents chain with `&&` and `;` far more than with `||` or `&`, so leaving the last two as rejects costs only a reminder.
- `cd <temp>` followed by a relative target is the common scratch form; a `pushd` or a subshell `cd` is rare enough to stay a hit.

## Non-goals

- A script written by heredoc and run from disk later, in the same command or another (the archived Non-goal), and a temp file copied into the repo (`cat > /tmp/a <<'EOF' && cp /tmp/a src/f.go`): the hook does not follow files, and the newline form already misses it today.
- Changing `scripts/editguardcount` (D7).
- Following `cd` across physical lines or through functions, and judging python or `perl` heredoc bodies by segment.

## Deferred

(none)

## Tasks

### Phase chains
{: id="phase-01" status="accepted" file="phases/01-chains.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'TestScriptedEdit|TestEditGuardHook' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S12,S13
- [x] V1.2 `go vet ./src/core/cli` exits 0 and the replay of the 154 reminded commands through the new binary reminds on no fewer than the commands that write repo files, covers S13

## Constitution

- C1 Rule 1 → planned in `sdd/changes/edit-guard-heredoc-chains` before any code.
- C2 Rule 2 → plan, code, tests, changelog fragment and archive go in one PR.
- C3 Rule 3 → V1.1 runs two named tests in one package.
- C4 Rule 4 → code and tests change with the Edit tool; tests, commits and pushes run as their own commands.
- C5 Rule 5 → the whole `cli` package test runs in the background before the PR (task 1.5).
- C6 Rule 7 → the task that started this session is the one go-ahead and covers implementation and the PR.
- C7 Rule 9 → task 1.5 checks the branch against `origin/main` before the PR.

## Review

- R1 Q2, D4, S4 `cd` tracking trusted a `cd` that never ran (`cd /tmp/nope; cat > a.go`, `true || cd /tmp && …`, `cd "$TMPDIR"; tee a` with TMPDIR empty) → applied: D4 needs a whole-segment literal temp `cd` joined to the owner only by `&&`; S4 lost the `;` and bare `$TMPDIR` forms and S8 gained them as hits.
- R2 Q4, D1, D3 the `unsafe` list missed `command eval`, `trap`, `BASH_CMDS[cat]=`, `functions[cat]=`, `path=(…)` → applied: D3 widened; S9 pins them.
- R3 Q3, D6, S5 `GIT_EDITOR=bash git commit -e -F - <<'EOF'` runs the body → applied: D6 rejects `-e`/`--edit`/`--editor` and env prefixes, and an earlier `git config` or `GIT_*`/`EDITOR`/`VISUAL` assignment sets `unsafe`; S12 pins them.
- R4 Non-goals a temp file copied into the repo in the same chain → applied: named in Non-goals (the newline form already misses it).
- R5 review-packet hints → not a conflict because the packet printed none.

- R6 apply critic (independent, sonnet, ran the binary): F1 a temp script written and run in the same chain (`cat > /tmp/a.sh <<'EOF' && bash /tmp/a.sh`) → not a conflict: Risks and Non-goals already accept it. F2 `c""d src` or `chdir src` after a trusted `cd` → applied: a word with an inner quote, or `chdir`, makes the directory unknown. F3 a quoted `".."` part in a relative target → applied: `relativeTarget` rejects any quote. F4 git abbreviations `--e`/`--ed`/`--edi` of `--edit` → applied: `editorFlag` takes them.

## Gaps

- G1 Observed the replay's third count exists only after the code → applied: task 1.4 records it, V1.2 checks it.
- G2 Scenarios `||`-joined and lone-`&` owners → none: S10 and S12 already pin `&` and `||` as hits.
- G3 Opportunities `cd` tracking for python heredoc paths → deferred: Non-goals name it; the replay found no case.
