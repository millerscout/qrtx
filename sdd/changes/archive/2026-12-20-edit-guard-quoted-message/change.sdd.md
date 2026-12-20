```change
name: edit-guard-quoted-message
status: complete
packages: []
issues: ["kaneo:lbji9vqrgtw8cmvmln5gc76s"]
```

## Why

The `sync edit-guard` PostToolUse hook reminds on `git add a b && git commit -q -m "Edit guard: … sed -i …"` (it fired on 2026-12-20) because `sedInPlaceRE` matches inside a plain quoted commit message. `edit-guard-heredoc-body` and `edit-guard-heredoc-chains` taught the hook that heredoc bodies are data, but a plain `-m "…"` or `-m '…'` message is the commoner way agents write a commit that talks about `sed -i`. A reminder on text nobody runs teaches agents to ignore the hook. The fix cuts the text of a quoted git/gh message argument out of the check, and keeps it in whenever the shell could run something inside it (`$(…)`, a backtick).

## User request

{: id="user-request"}
In qrtx, the `sync edit-guard` PostToolUse hook (`scriptedEdit` in `src/core/cli/sync.go`) reminds on a `git commit -m "…"` whose plain double-quoted message mentions `sed -i`: `git add a b && git commit -q -m "Edit guard: … sed -i …"` fired on 2026-12-20. Leave a quoted git/gh message argument out of the check without letting `$(…)` or a backtick inside double quotes escape it. Add hit and miss cases to `TestScriptedEdit`.

Tracker: `kaneo:lbji9vqrgtw8cmvmln5gc76s`

## Acceptance

- `qrtx sync edit-guard --hook` prints no reminder for `git commit -m "… sed -i …"` and `git commit -m '… sed -i …'`, alone or chained (`git add a b && git commit -q -m "…"`, `-am`, `--message=`, `git -C dir commit`, `git tag -a v1 -m`, `gh pr create --title … --body "…"`), when the quoted text only mentions `sed -i`, `perl -pi` or a python write.
- It still reminds when the quoted text holds a real `$(…)` or backtick (`git commit -m "$(sed -i 's/a/b/' f)"`), when `sed -i` sits outside the message (`git commit -m "x" && sed -i …`), and for every hit `TestScriptedEdit` lists today.

## Requirements

- Q1 The edit guard SHALL leave the text of a single- or double-quoted message argument of `git commit|tag|notes` and `gh pr|issue|release` out of the check, when the command is at command position at the top level.
- Q2 The edit guard SHALL keep a double-quoted message in the check when it holds an unescaped `$(` or backtick, and SHALL stop cutting at that point of the line.
- Q3 The edit guard SHALL keep in the check every command around the message, and every quoted argument that is not the value of a message flag.

## Scenarios

- S1 (Q1) WHEN the command is `git commit -m "Stop flagging sed -i"` or `git commit -m 'Stop flagging sed -i'` THEN `scriptedEdit` reports no hit.
- S2 (Q1) WHEN the command is `git add a b && git commit -q -m "Edit guard: sed -i in messages"` (also after `;`, with `-am`, `--message=`, `git -C dir commit`, `git tag -a v1 -m`, `git notes add -m`, a `GIT_AUTHOR_NAME=x` prefix, two `-m` flags, `gh pr create --title "sed -i" --body "perl -pi"`) THEN no hit.
- S3 (Q2) WHEN the command is `git commit -m "fix $(sed -i 's/a/b/' f.go)"` or a message with a backtick `sed -i` command THEN it is a hit.
- S4 (Q2) WHEN the message holds only an escaped backtick or `\$(` (``git commit -m "use \`sed -i\` less"``) THEN no hit.
- S5 (Q3) WHEN the command is `git commit -m "x" && sed -i 's/a/b/' f.go`, `sed -i … ; git commit -m "x"` or `git commit -m "x" | sed -i …` THEN it is a hit.
- S6 (Q3) WHEN the quoted `sed -i` text is not a message value (`git commit --author "sed -i" -m x`, `bash -c "sed -i s/a/b/ f"`, `eval "git commit -m 'x'; sed -i s/a/b/ f"`, `echo git commit -m "sed -i s/a/b/ f"`, `git -c alias.x='!sed -i s/a/b/ f' commit -m y`) THEN it is a hit.
- S7 (Q2) WHEN an earlier part of the line cannot be followed (an unterminated quote, `$'…'`, a `#` comment, a heredoc `<<`, a `$(…)` in any double-quoted word such as `echo "$(date)";`) and a later `git commit -m "sed -i"` follows THEN that later message is still in the check, and the heredoc forms of the earlier changes still behave as before.

## Decisions

- D1 A new scanner `quotedMessagesRemoved` in `src/core/cli/sync.go` walks the command word by word at the top level, tracking single and double quotes, and replaces the text of a message value with nothing (`""`/`''`) before `dataBodiesRemoved` runs. Rejected: one regex over the whole string, because a regex cannot tell a message from `bash -c "…"`, from text inside an outer `eval "…"` that the shell expands first, or from a quote that opened earlier.
- D2 Only a word at command position (line start, or after `;`, `&`, `|`, `(`, newline, with `NAME=value` prefixes allowed) that is `git [-C <word>] commit|tag|notes` or `gh pr|issue|release` opens message mode, and only a word that is wholly one quoted string and follows `-m`, a short cluster ending in `m`, `--message`, `--body`, `-b`, `--title` or `-t` (or the `--flag="…"` form) is cut. Rejected: cutting any quoted argument of a git command, because `git -c alias.x='!sed -i …'` and `--author` values are not messages (this extends `gitMessageCmd` of `edit-guard-heredoc-chains`, D6, to plain strings).
- D3 A single-quoted string is always literal and is cut. A double-quoted string is cut only when it holds no unescaped backtick, no `$(` and no `${(` (zsh flags such as `(e)` evaluate text); `\` skips the next character. Otherwise the scanner stops cutting for the rest of the command and leaves it untouched, because it cannot find the matching quote through a substitution. Rejected: cutting the literal part and keeping only the substitution, because it needs a second parser for nested quotes for little gain, and a message with a real command substitution is rare.
- D4 The scanner also stops, leaving the rest as is, on a `$(` or backtick inside any double-quoted word (a message or not, `--author "$(git config user.name)"`), and on a heredoc `<<`, `$'`, `$"`, an unquoted `$(` or backtick, a `#` at word start and an unterminated quote. The `"$(cat <<'EOF'` message form stays the job of `dataBodiesRemoved` (D2 of `edit-guard-heredoc-body`). Rejected: following heredoc bodies in the new scanner, because a body can hold apostrophes that desync the quote tracking.

## Risks

- A message the shell does run (a command substitution the scanner missed) is cut and hides a real `sed -i` → D3 and D4 stop the scan on every `$(`, backtick and ambiguous quoting, and S3 and S6 pin the escapes.
- A cut at the wrong place hides an edit that follows → the scanner only replaces the text between a message value's own quotes, and S5 pins that surrounding commands stay.

PRs: one for the change

Deploy: n/a (the hook runs from the installed binary; a release and `qrtx update` ship it, nothing persists)

Rollback: n/a (revert the commit; nothing persists)

## Observed

- 2026-12-20: `git add a b && git commit -q -m "Edit guard: … sed -i …"` fired the reminder in the session that planned `edit-guard-heredoc-chains`; the text only mentioned `sed -i`. `sedInPlaceRE` in `src/core/cli/sync.go:37` is `\bsed\b[^|;&\n]*\s(-[A-Za-z]*i…)(\s|$)` and is run on the whole command in `scriptedEdit` (`src/core/cli/sync.go:813`).
- `dataBodiesRemoved` (`src/core/cli/sync.go`) handles only heredoc bodies: `gitMessageRE` matches `git commit -m "$(cat ` before a quoted heredoc, `gitFileRE` the `-F -` form. A plain `-m "…"` string is not touched anywhere. `gitMessageCmd` already names the accepted commands (`git [-C word] commit|tag|notes`, `gh pr|issue|release`).
- `TestScriptedEdit` (`src/core/cli/editguard_test.go`) has a hit table and a miss table (`misses`), each a `{name, cmd}` row; `TestEditGuardHook` runs the hook end to end.

## Assumptions

- A message with a real `$(…)` or backtick stays a hit even when the `sed -i` text is not inside the substitution; that is the safe side and rare.
- No replay is needed to ship; the optional replay of `sdd/changes/archive/2026-12-20-edit-guard-heredoc-chains/` only counts reminders, and `-m "…sed -i…"` was seen once.

## Non-goals

- Quoted text of other commands (`echo "sed -i"`, `bash -c`, `git -c alias`), and `-F file` messages: they stay in the check.
- Attached `-m"…"` and global git options such as `git --no-pager commit`: not cut, so they stay hits.
- Cutting the literal part of a double-quoted message that also holds a substitution (D3).
- Changing `scripts/editguardcount`.

## Deferred

(none)

## Tasks

### Phase quoted
{: id="phase-01" status="accepted" file="phases/01-quoted.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'TestScriptedEdit|TestEditGuardHook' -count=1` covers S1,S2,S3,S4,S5,S6,S7
- [x] V1.2 `go vet ./src/core/cli` exits 0, covers S1

## Constitution

- C1 Rule 1 → planned in `sdd/changes/edit-guard-quoted-message` before any code.
- C2 Rule 2 → plan, code, tests, changelog fragment and archive go in one PR.
- C3 Rule 3 → V1.1 runs two named tests in one package.
- C4 Rule 4 → code and tests change with the Edit tool; tests, commits and pushes run as their own commands.
- C5 Rule 5 → the whole `cli` package test runs in the background before the PR (task 1.4).
- C6 Rule 7 → the task that started this session is the one go-ahead and covers implementation and the PR.
- C7 Rule 9 → task 1.4 syncs the base before the PR when `pr_sync` is set.
- C8 Rule 6 → the scratch binary and test output stay in the session scratchpad and are removed at the end; the new change folder holds files.

## Review

- R1 D3, D4, K1, S7 the scanner stops on a `$(` or backtick in any double-quoted word, not only a message → applied: D4 and S7 say so (the safe direction), and a hit row `echo "$(date)"; git commit -m "sed -i"` pins it.
- R5 critic F1 D3, S4 zsh `${(e)${:-\$(sed -i …)}}` in a double-quoted message evaluates the escaped `\$(` → applied: D3 also stops on `${(` (zsh parameter flags), and a hit row pins it. Attached `-m"…"` and `git --no-pager commit` are not cut and stay hits (false positives, left as Non-goals).
- R2 hint `dataBodiesRemoved` at sync.go:991 → not a conflict because `quotedMessagesRemoved` runs first and bails on `"$(` and `<<`, so the heredoc message forms reach it untouched.
- R3 hint `CLAUDE_ENV_FILE` in scripts/telemetrybench/claude.go and src/core/cli/telemetry.go → not a conflict because both read an env var and never touch the command text.
- R4 Constitution Rule 6 no C claim → applied: C8.

## Gaps

- None: every acceptance bullet has a scenario and a task; the optional replay is not required.
