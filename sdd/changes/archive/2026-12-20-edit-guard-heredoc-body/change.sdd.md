```change
name: edit-guard-heredoc-body
status: complete
packages: []
issues: ["kaneo:l9w7w7enrv2shexs6ymk5jnm"]
```

## Why

The edit-guard hook reminds an agent to use the Edit tool after a scripted edit. It reads the whole Bash command, heredoc bodies included, so a `cat > /tmp/x.py <<'EOF'` whose body only mentions `sed -i`, `cat > src/…` or python code that writes is taken for a scripted edit of the repo. The reminder then fires on a scratch file, which teaches agents to ignore it. The body of a `cat` or `tee` heredoc that nothing reads after it is data written to a file, not a command; the fix leaves such bodies out of the check and judges everything else as today, so a body qrtx cannot place keeps the reminder.

## User request

{: id="user-request"}
Fix the edit-guard heredoc body false positive: the hook fires on a heredoc whose body only mentions `sed -i` (or similar), for example a `cat > /private/tmp/…py <<'EOF'` that writes a scratch script, as found while planning `edit-guard-check` and deferred there as `edit-guard-heredoc-body`.

Tracker: `kaneo:l9w7w7enrv2shexs6ymk5jnm`

## Acceptance

- `qrtx sync edit-guard --hook` prints no reminder for a `cat > <temp file> <<'EOF'` (or `tee`) heredoc whose body only mentions `sed -i`, `perl -pi`, `cat > <repo file>` or python code that writes, nor for a `git commit -m "$(cat <<'EOF' … EOF)"` message that mentions them.
- It still reminds when any other command reads the body (`bash <<'EOF'`, `perl <<'EOF'`, `ssh host <<'EOF'`, `python3 - <<'EOF'`, or a `cat <<'EOF' | bash` pipe) and the body edits a repo file, when `sed -i` runs outside the heredoc, and for every command `TestScriptedEdit` lists as a hit today.
- Text that only looks like a heredoc start (a here-string `<<<`, `<<` inside quotes or `$((1<<2))`), and a body whose end line is never found, never hide the lines after them.

## Requirements

- Q1 The edit guard SHALL leave out of its check the body of a heredoc that `cat` or `tee` reads with nothing piped after it.
- Q2 The edit guard SHALL judge every other heredoc body and all text outside bodies exactly as before, so every current hit stays a hit.
- Q3 Text that only looks like a heredoc operator, or a `cat`/`tee` body whose end line is not found, SHALL NOT remove any line from the check.

## Scenarios

- S1 (Q1) WHEN the command is `cat > /private/tmp/x/a.py <<'EOF'` with a body line `RE = r"sed -i|perl -pi"`, then `EOF`, then `python3 -I /private/tmp/x/a.py` THEN `scriptedEdit` reports no hit and the hook prints nothing.
- S2 (Q1) WHEN `cat > /tmp/notes.md <<'EOF'` has a body line `Run cat > src/main.go <<X to write it` THEN no hit.
- S3 (Q1) WHEN `cat > /tmp/doc.md <<'EOF'` has a body that says `python` and holds `open("out.txt", "w").write("x")` THEN no hit.
- S8 (Q1) WHEN the command is `git commit -m "$(cat <<'EOF'`, a body line `Stop flagging sed -i in bodies`, `EOF` and `)"` THEN no hit.
- S4 (Q2) WHEN `bash <<'EOF'`, `perl <<'EOF'` with `system("sed -i 's/a/b/' src/f.go")`, or `cat <<'EOF' | bash` has a body line with `sed -i 's/a/b/' src/f.go` THEN it is a hit.
- S5 (Q2) WHEN `python3 - <<'EOF'` or `cat <<'EOF' | python3 -` has a body that writes `src/x.go` THEN it is a hit.
- S6 (Q2) WHEN `sed -i 's/a/b/' src/f.go` runs on a line after a temp `cat` heredoc, including one whose delimiter is quoted (`<<"EOF"`) or indented under `<<-` THEN it is a hit, and every hit case in `TestScriptedEdit` stays a hit.
- S7 (Q3) WHEN a line `grep x <<<"EOF"`, `echo "cat <<EOF"` or `echo $((1<<2))` is followed by `sed -i 's/a/b/' src/f.go` THEN it is a hit.
- S10 (Q2) WHEN a `cat <<'EOF'` body with `sed -i 's/a/b/' src/f.go` (or python that writes `src/x.go`) feeds `bash -c "$(…)"`, `eval "$(…)"`, `python3 -c "$(…)"` or `bash <(…)`, or its operator line ends in `\` and the next line is `| bash` THEN it is a hit.
- S11 (Q2) WHEN the body holds `sed -i 's/a/b/' src/f.go` and the heredoc is `cat > /tmp/n <<EOF` (unquoted, body `$(sed -i …)`), `cat <<'EOF' > >(bash)`, `tee >(bash) <<'EOF'`, `cat <<'EOF' >&3`, `(cat <<'EOF'` closed by `) | bash`, `git -c alias.x="!$(cat <<'EOF'` or `git status; eval "$(cat <<'EOF'` THEN it is a hit.
- S12 (Q1) WHEN `gh pr create --title t --body "$(cat <<'EOF'` has a body line `Stop flagging sed -i in bodies` THEN no hit.
- S9 (Q3) WHEN `cat > /tmp/a <<'EOF'` never gets its `EOF` line and a later line runs `sed -i 's/a/b/' src/f.go` THEN it is a hit.

## Decisions

- D1 Before any check, `scriptedEdit` removes the bodies of data heredocs from the command and judges the rest with the existing code; nothing else changes, so `tickBoxRE`, `catTeeRE`, the python checks, `cmdHeader` and `pythonArgv` all read the command without those bodies, and the operator lines stay. Rejected: splitting every body out and judging only the ones a reader is found for, because naming every reader (`bash`, `perl`, `ruby`, `node`, `ssh`, `eval`, `source`, `xargs sh -c` …) misses some, and matching a name like `sh` hits paths such as `/tmp/x.sh` (cold review R5, R6).
- D2 A heredoc is data only when its body cannot be run or expanded, which needs all of: (a) its delimiter is quoted (`'EOF'`, `"EOF"` or `\EOF`), so the shell expands nothing in the body; (b) its operator line starts (past any `NAME=value` prefixes) with `cat` or `tee`, or starts with `git commit`, `git tag`, `git notes`, `gh pr`, `gh issue` or `gh release` and the operator sits in a `"$(cat <<'EOF'` that directly follows `-m`, `--message`, `--body`, `-b`, `--title` or `-t`; (c) the rest of that line holds no `|`, `;`, `&`, backtick, `<(` or `>(`, redirects only with `>` or `>>` to a plain word that does not start with `&` or `/dev/`, gives `tee` only plain words, and does not end in `\`; (d) every file the line writes (a redirect target or a `tee` file) is a temporary path, and nothing earlier in the command changes `PATH` or can redefine or redirect `cat` (`exec`, `alias`, `function`, `name()`, `enable`, `hash`, `>(`), and the line is outside every group, loop, `if` or `case` (critic F1, F3). Its delimiter is the word after `<<` or `<<-` with the quotes taken off; the body is the lines after the operator's line, in operator order when a line holds several, up to a line equal to the delimiter once spaces and tabs are trimmed. Rejected: allowing `cat` after `;`, `&` or `(`, any `$(` under git or gh, or unquoted delimiters, because each lets a body run (second cold read: `(cat <<'EOF' … ) | bash`, `git -c alias.x="!$(cat <<'EOF'…)"`, `git status; eval "$(cat <<'EOF'…)"`, `cat > /tmp/n <<EOF` with `$(sed -i …)` in the body, `cat <<'EOF' > >(bash)`, `cat <<'EOF' >&3`); and ending the body at `EOF)`, because a body that never ends simply stays in the check (D3).
- D3 Fail safe: a body whose end line is never found stays in the check, and a `<<` preceded by `<` (here-string), inside `((…))`, or inside quotes is not an operator, except a `$(` opened inside double quotes, which starts a new unquoted span so `"$(cat <<'EOF'` counts. Since only a `cat`/`tee` data body is ever removed, a mistaken operator elsewhere removes nothing. Rejected: trusting `heredocRE` alone, because it matches `<<"EOF` inside `<<<"EOF"`, `<< 2` inside `$((1 << 2))` and `<<EOF` inside an `echo "…"`.
- D4 Leave the counting pattern of `scripts/editguardcount` unchanged. Rejected: applying the same fix there, because its before and after lines must use one pattern to be comparable, and the baseline it copies matched bodies too.

## Risks

- A real edit hidden in a `cat`/`tee` body that only a later line runs (`cat > /tmp/x.sh <<'EOF'` with `sed -i …` in the body, then `bash /tmp/x.sh`) is no longer flagged → accepted and named in Non-goals: the hook already ignores a script file run from disk.
- The splitter could misplace a body and remove a real command → only `cat`/`tee` bodies with a found end line are removed (D2, D3), and S6, S7 and S9 pin the cases that would hide a later `sed -i`.
- PRs: one for the change

Deploy: n/a (the hook runs from the installed binary; a release and `qrtx update` ship it, nothing persists)

Rollback: n/a (revert the commit; nothing persists)

## Observed

- `scriptedEdit` in `src/core/cli/sync.go` tests `sedInPlaceRE` and `perlInPlaceRE` against the whole command, picks the python branch when `pythonRE`, `heredocRE` and `pyWriteRE` match anywhere in it, and runs `catTeeRE` over the whole command; heredoc bodies are never set apart. `cmdHeader` only cuts the command at the end of the first heredoc line.
- Through the installed hook (`qrtx v0.11.54`, `qrtx sync edit-guard --hook` with a qrtx project as cwd), all three body cases (S1, S2, S3) print the reminder today, and the five keep cases (bash body with `sed -i`, python heredoc to `src/x.go`, `cat <<'EOF' | python3 -` to `src/x.go`, `sed -i` after a temp heredoc, `cat > src/a.go <<'EOF'`) print it too.
- Also through the installed hook: the S8 `git commit -m "$(cat <<'EOF'…"` message that mentions `sed -i` reminds today, and so do the five S10 commands (`bash -c`, `eval`, `python3 -c` over `$(cat <<'EOF'…)`, `bash <(cat <<'EOF'…)`, and a `cat <<'EOF' \` line continued into `| bash`), each with `sed -i` or a repo write in the body.
- Also through the installed hook: the seven S11 commands and the S12 `gh pr create --body "$(cat <<'EOF'…"` all remind today.
- The S1 command is the one that fired while planning `edit-guard-check` (deferred there as `edit-guard-heredoc-body`, archive `sdd/changes/archive/2026-12-20-edit-guard-check/`).
- `TestScriptedEdit` and `TestEditGuardHook` in `src/core/cli/editguard_test.go` hold the hit and miss tables and the hook cases.
- Fragments go in `changelog.d/<slug>.md` with a `### Fixed` heading (`changelog.d/README.md`).

## Assumptions

- Agents end a heredoc with its delimiter alone on a line, as Claude Code's own examples do; a body ended any other way stays in the check (D3), so the guess only costs a reminder.

## Non-goals

- A script written by heredoc and run from disk later (`bash /tmp/x.sh`), or a body written into a fifo another process reads (`mkfifo p; bash p &` then `cat <<'EOF' > p`); the hook does not follow files.
- Changing `scripts/editguardcount` (D4).
- Here-strings and process substitution as edit sources.

## Deferred

- `edit-guard-heredoc-chains` (critic F4, F5): a data body on a line chained with `&&` or `;` (`cd /tmp && cat > a <<'EOF'`, `git add -A && git commit -m "$(cat <<'EOF'…"`), `git -C dir commit`, `-am`, `git commit -F - <<'EOF'` and `2>&1` still remind; allowing them means judging each `&&`/`;` segment on its own, which D2 rejects for now.

## Tasks

### Phase bodies
{: id="phase-01" status="accepted" file="phases/01-bodies.md"}

## Validate

- [ ] V1.1 `go test ./src/core/cli -run 'TestScriptedEdit|TestEditGuardHook' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S12

## Constitution

- C1 Rule 1 → planned in `sdd/changes/edit-guard-heredoc-body` before any code.
- C2 Rule 2 → plan, code, tests, changelog fragment and archive go in one PR.
- C3 Rule 3 → V1.1 runs two named tests in one package.
- C4 Rule 4 → code and tests change with the Edit tool; tests, commits and pushes run as their own commands.
- C5 Rule 5 → the whole `cli` package test, which takes about four minutes, runs in the background before the PR.
- C6 Rule 7 → the go-ahead on this plan covers implementation, push and PR.
- C7 Rule 9 → task 1.3 checks the branch against `origin/main` before the PR.

## Review

- R1 D1, D2 `tickBoxRE` and `catTeeRE` were not said to read the judged text, so a `[ ]` in a data body could tick a real `sed -i` → applied: D1 now runs every check, tick included, on the command without data bodies.
- R2 D2 a quoted delimiter (`<<"EOF"`) would never be found if its quotes stayed → applied: D2 takes the quotes off; S6 covers `<<"EOF"` followed by `sed -i`.
- R3 D2 a closer written `EOF)` would let a body run to the end → applied: D3 keeps a body with no end line in the check, so nothing is hidden; S9.
- R4 D3 `$((1 << 2))` matches `heredocRE` and would start a body → applied: D3 skips `<<` inside `((…))`, and only `cat`/`tee` bodies are ever removed; S7 variant.
- R5 D2 matching reader names such as `sh` hits paths like `/tmp/x.sh` → applied: D2 no longer names readers; a body is removed only when `cat` or `tee` owns it.
- R6 Q2 `perl`, `ruby`, `node`, `ssh`, `eval` and `source` bodies are hits today and would have become data → applied: Q2 keeps every body except `cat`/`tee` data in the check; S4 adds a `perl` body.
- R7 D2 several operators on one line were unspecified → applied: bodies follow in operator order.
- R8 `<<-` with tab-indented delimiter and a trailing space → not a conflict because D2 trims spaces and tabs before comparing; S6 covers `<<-`.
- R9 `bash -c '… <<EOF …'` → not a conflict because a quoted `<<` is no operator (D3), so the text stays in the check.
- R10 Constitution C1 to C7 → not a conflict; Rules 6 and 8 are not touched.

## Gaps

- G1 Scenarios a `git commit -m "$(cat <<'EOF' …)"` message that mentions `sed -i` is a heredoc inside double quotes, which the first D3 would have kept as text → applied: D3 starts a new unquoted span at `$(` inside double quotes; S8.
- G2 Scenarios the first design moved the reader check onto names on the operator line → applied: reversed to a `cat`/`tee` allowlist (D1, D2), which removes less and fails safe.
- G3 Opportunity `scripts/editguardcount` counts these bodies too → none: D4 keeps its pattern fixed so its before and after lines compare.
- G5 Gaps (advisor) a `cat` heredoc inside `$(…)` or `<(…)` sends its body to a command that runs it (`bash -c`, `eval`, `python3 -c`, `bash <(…)`), so treating every `$(cat <<` as data would hide hits that exist today → applied: D2 allows `$(` only under `git` or `gh` and never `<(`/`>(`; S10.
- G6 Oversights (advisor) a `\` at the end of the operator line moves a `| bash` to the next physical line → applied: D2 keeps such a body in the check; S10.
- G7 Review (second cold read, one question: can a removed body still run?) found five escapes → applied: D2 now needs a quoted delimiter, `cat`/`tee` at line start writing only to a plain file, and the git/gh exception only for a message argument of `git commit|tag|notes` or `gh pr|issue|release`; S11 and S12; the fifo case joins Non-goals.
- G4 Oversights `tee -a /tmp/x <<'EOF'` and `cat >> /tmp/x <<'EOF'` → none: D2 owns any command that starts with `cat` or `tee`, and the target is still judged by the `catTeeRE` branch on the operator line.
