```change
name: validate-allowlist-strict
status: planning
packages: []
issues: ["kaneo:jb65pbkhupleal6ah9bavs7u"]
```

## Why

`run-validate`, `finish-apply`, `archive --run-validate` and `qrtx evidence record` run a command from a plan with `bash -lc` when it starts with an allowed prefix such as `go test `. The check is a prefix test on the text, so `go test ./x; touch file` passes it and `touch file` runs too, and a leading `NAME=$(cmd) go test ./x` runs `cmd` as well. The allowlist is documented as a guard against accidents, and a plan line with a stray `;` or `&&` is exactly that kind of accident. Since `evidence record` started recording these runs as test results, a command that ran something else would also be recorded as a pass for whichever command came last. This change makes the allowlist mean what the docs say: one plain command.

## User request

{: id="user-request"}
run-validate allowlist: tighten the prefix match

allowedValidateCommand matches by prefix, so a command like 'go test ...; other' passes it. Found by the test-evidence critic (F6), pre-existing. Reject shell metacharacters or match whole commands.

Tracker: `kaneo:jb65pbkhupleal6ah9bavs7u` (http://localhost:5173/dashboard/workspace/cCwA2zUnh7xwkbq38mY7aX854quHWXse/project/ntirw5678bfjp7za5rq4577o/task/jb65pbkhupleal6ah9bavs7u)

## Acceptance

- A Validate line or `evidence record` command that has `;`, `&&`, `||`, `|`, `&`, a redirect, a newline, or a command or process substitution outside single quotes is refused, and nothing in it runs.
- The refusal says which operator it found and to give each command its own Validate line.
- The commands the repository already writes keep running: `go test ./src/core -run 'A|B' -count=1`, `FOO=1 go test ./x`, a `validate_allow` command such as `scripts/check.sh --quick`.
- `QRTX_RUN_VALIDATE=1` still runs any command, as it does today.
- A command that does not start with an allowed prefix is refused with the same words as before.

## Requirements

- Q1 The allowlist SHALL admit a command only when it is one plain command: no operator and no command or process substitution outside single quotes, and no unclosed quote.
- Q2 The allowlist SHALL keep admitting a plain command that starts with a built-in prefix or a `validate_allow` prefix, with or without leading `NAME=value` assignments.
- Q3 `QRTX_RUN_VALIDATE=1` SHALL still admit any command, and `evidence record` SHALL refuse and run exactly what `run-validate` does.
- Q4 A refusal for a missing prefix SHALL keep its wording.
- Q5 A refusal SHALL NOT print the value of a leading `NAME=value` assignment.

## Scenarios

- S1 (Q1) WHEN a Validate line is `go test ./x ; touch <marker>` THEN `run-validate` refuses that line naming `;`, the marker file is not created, and no evidence file is written for it
- S2 (Q1) WHEN a Validate line has `&&` or `||` between two commands THEN it is refused naming the operator and saying to give each command its own Validate line
- S3 (Q1) WHEN a command has a pipe, a redirect, a background `&`, a newline or a here-document outside quotes THEN each is refused and nothing runs
- S4 (Q1) WHEN a command has `$(...)`, a backtick, `<(...)` or `>(...)`, outside quotes, inside double quotes or in a leading `NAME=value`, THEN it is refused and the marker file is not created
- S5 (Q2) WHEN the operators appear only inside single quotes or `|` only inside double quotes, as in `go test ./x -run 'A|B'`, or the command starts with `FOO=1` THEN it is admitted and runs as before
- S6 (Q2) WHEN a `validate_allow` command is plain THEN it runs, and WHEN the same command has `; other` after it THEN it is refused
- S7 (Q3) WHEN `QRTX_RUN_VALIDATE=1` is set THEN each command refused above runs as it does today
- S8 (Q3) WHEN `evidence record` is given a command that `run-validate` would refuse THEN it exits non-zero with the same reason, runs nothing and writes no evidence folder
- S9 (Q4) WHEN a command does not start with an allowed prefix THEN the error still says `not allowlisted (set QRTX_RUN_VALIDATE=1 to override)` followed by the command
- S10 (Q1) WHEN a quote is not closed THEN the command is refused saying the quote is not closed, and nothing runs
- S11 (Q1) WHEN a single-quoted word ends in a backslash and an operator follows, as in `go test ./x '\'; touch <marker> ''`, or a command has `$'` or `$"` outside quotes, THEN it is refused and the marker file is not created
- S12 (Q5) WHEN a refused command starts with `TOKEN=abcsecret` THEN the error shows `TOKEN=<value>` and the text `abcsecret` appears nowhere in the output

## Decisions

- D1 Refuse every operator and every command or process substitution outside single quotes, scanning the whole line including leading `NAME=value` assignments. Rejected: refusing only `;` because `&&`, `|`, a newline, a redirect and `$(...)` each run something else, and the substitution in an assignment value passed the old check (Observed).
- D2 `&&` and `||` are refused as well: one command per Validate line. Rejected: admitting `a && b` when both sides are allowed because Rule 3 already asks for targeted single-command lines, the existing `&&` lines are all archived and never run again, splitting and checking each side is more parser than a refusal, and the refusal tells the author the fix.
- D3 Quotes decide: inside single quotes nothing counts; inside double quotes operators do not count but `$(...)` and backticks do, because bash expands them there. Rejected: refusing every `|` and `;` even inside quotes because `-run 'A|B'` is the normal way to write several test names (S5).
- D4 The check applies to the built-in prefixes and to `validate_allow` prefixes alike. Rejected: trusting a `validate_allow` entry because `scripts/check.sh; other` would then pass.
- D5 A command with an unclosed quote is refused. Rejected: guessing where the quote ends because bash would fail on it or read it differently from us.
- D6 The refusal for an operator names the operator and the fix, and the refusal for a missing prefix keeps its wording. Rejected: one new message for both because `evidence record` tests and users match the old words.
- D8 A backslash escapes the next character outside quotes and inside double quotes, never inside single quotes (where bash reads it as a plain character), and `$'` and `$"` outside quotes are refused because they use other quoting rules than the scan. Rejected: treating a backslash as an escape everywhere because `'\'; touch m '` would then read as one quoted word and admit the `;` (found by the cold review).
- D9 The refusal prints the command through `redactAssignments`, the function `evidence record` already uses, so a leading `NAME=value` shows as `NAME=<value>`. Rejected: echoing the command as typed because a refused `TOKEN=abc; other` would print the secret to stderr and to a CI log (Rule 8).
- D7 `QRTX_RUN_VALIDATE=1` bypasses the whole check, as before. Rejected: applying the operator check to it too because the variable exists so a person can run what they decide to run.

## Risks

- A plan that already has `&&`, a pipe or `2>&1` in an unticked Validate line stops running → the message names the operator and the fix, the docs and the changelog say so, and only unticked lines are affected because a ticked line is never run again; none of the active plans has one (Observed).
- The scan reads shell quoting by hand and could differ from bash on a corner such as a backslash before a quote → the scan refuses when unsure (an unclosed quote is refused, `$'` and `$"` are refused, and D8 fixes what a backslash means in each quote state), so a wrong guess refuses a command and never admits one.
- A command can still do harm through an allowed prefix, such as `go run` or `go test -exec` → this change does not claim otherwise; it is a Non-goal and `SECURITY.md` already says the allowlist is not a sandbox.

Deploy: n/a (nothing persists; the check runs inside the one binary).
Rollback: n/a (revert the change; no data or file format changes).

## Observed

- `src/core/finish.go:278` `allowedValidateCommand` strips leading `NAME=value` tokens, then admits the line when `strings.HasPrefix` matches a built-in or `validate_allow` prefix; the rest of the line is never read. It is called at `src/core/finish.go:198` (run-validate, finish-apply, archive) and `src/core/evidence.go:332` (`evidence record`), and both run the line with `bash -lc`.
- Reproduced with a binary built from this worktree and a scratch repository, `qrtx evidence record --change ev --scenario S1 -- "go test ./nothing-here; touch <scratch>/vas-marker"`: the output ended `evidence: ev recorded as pass for S1`, exit 0, and the marker file existed, so the second command ran and its exit status was recorded as the result.
- Reproduced the same way with `-- 'X=$(touch${IFS}vas-marker3) go test ./nothing-here'`: the output ended `the command exited 1; recorded as fail for S1` (the test failed as expected) and `vas-marker3` existed, so the substitution in the assignment value ran.
- A command with a space in its substitution, `X=$(touch /path) go version`, is refused today with `command not allowlisted`, because the assignment stripping splits on the first space; that is an accident of the strip, not a guard.
- `src/core/finish_test.go:27` `TestAllowedValidateCommand` and `TestAllowedValidateCommandRepoPrefixes` pin the prefixes, the env stripping and `validate_allow`; `src/core/evidence_test.go:221` expects the error to contain `allowlisted`. No test passes a line with an operator.
- A quote-aware scan of the 376 Validate lines under `sdd/changes` found some with an operator outside quotes: pipes (`grep`, `go list`; none starts with an allowed prefix, so they already needed `QRTX_RUN_VALIDATE=1`) and `&&` joining `go test` and `go vet`, all under `sdd/changes/archive/`. A second scan of the active changes found none.
- `docs/config.md:91-100` lists what runs, `SECURITY.md:7` says "The allowlist limits accidents; it is not a sandbox. `go test` and `go run` execute repository code", and `docs/tracker-protocol.md:263` says `evidence record` passes "the same allowlist as `run-validate`".

## Assumptions

- A Validate line that needs two commands is written as two lines, as Rule 3 already asks.
- The archived lines with `&&` are never run again, because `run-validate` skips ticked lines and archive moves the change.
- Leaving the quote handling of the leading assignments as it is (a quoted value with a space is refused today) is acceptable: it refuses, never admits.

## Non-goals

- Making the allowlist a sandbox: `go run`, `go test -exec`, `python3 scripts/` and every `qrtx` subcommand still run what the repository says.
- Checking all the lines of a plan before running the first one; a refused third line still comes after the first two ran.
- The `quick_check` command of `.sdd.yaml`, which is the repository's own shell command and is not allowlisted.
- Quoted assignment values with spaces (`FOO='a b' go test ./x`), which are refused today and stay refused.

## Tasks

### Phase strict single command
{: id="phase-01" status="accepted" file="phases/01-strict-command.md"}

## Validate

- [ ] V1.1 `go test ./src/core -run 'TestShellOperator|TestAllowedValidateCommand' -count=1` covers S2,S3,S4,S5,S6,S10,S11
- [ ] V1.2 `go test ./src/core -run 'TestValidateCommandRefusals|TestEvidenceRecord' -count=1` covers S1,S7,S8,S9,S12

## Constitution

- C1 Rule 1 → this is the change plan, written with `qrtx change` and `finish-propose`.
- C2 Rule 2 → plan, code and archive go in one pull request; the plan stays uncommitted until its code is ready.
- C3 Rule 3 → both Validate lines are targeted `-run` filters; none runs `go test ./...`, and D2 asks the same of plans.
- C4 Rule 4 → the plan and the code are edited with the Edit and Write tools, never chained with a test, commit or push.
- C5 Rule 5 → the filters are short; a longer run goes in the background.
- C6 Rule 6 → the change adds no folder, and the worktree `qrtx-validate-allowlist-strict` is removed after the merge, after changing directory out of it, with `git worktree list` checked.
- C7 Rule 7 → one go-ahead covers the implementation session, push, the pull request and accepting the phase; it has not been given yet.
- C8 Rule 8 → D9 and task 1.2 print a refused command with a leading `NAME=value` redacted (S12), and `evidence record` stores nothing for a refused command; a credential still goes by reference.
- C9 Rule 9 → the base is synced before the PR, by merge and not rebase so the `base` commit in the evidence files stays reachable.

## Review

- R1 D2, Observed on the `&&` lines → fixed: the plan no longer gives a count; the lines are all under the archive, which `run-validate` never reads, and no active plan has one.
- R2 K2, D3, D5, the scan's backslash rule → fixed: D8 and S11 say a backslash escapes only outside single quotes, and refuse `$'` and `$"`; task 1.1 puts `'\'; touch m '` in its table.
- R3 D6, `allowedValidateCommand` returns only a bool and calls itself at its two assignment branches → fixed: task 1.2 makes `validateCommandProblem` run the scan once on the whole line and then the prefix and assignment rules, keeps `allowedValidateCommand` as a wrapper, and switches both callers (`RunValidateTasks`, `RecordEvidence`) to the reason.
- R4 other executors of a command, hint on `RunQuickCheck` in `src/core/repoconfig.go` → not a conflict because `quick_check` comes from the repository's `.sdd.yaml`, not from a plan's Validate line; it is already named in Non-goals.
- R5 shell constructs the scan could admit (`&>`, `|&`, `>|`, `<<<`, `$((`, `${..}`, line continuation, `{a,b}`, globs, `#`) → not a conflict because every unquoted `&`, `|`, `<`, `>` and `$(` is refused, a continuation holds a newline, and the rest run nothing extra under `bash -lc`.
- R6 lines the scan would refuse that real plans use → not a conflict because `'A|B'`, `'^$'` and `"a\|b"` stay admitted by D3 and D8; the refused ones are the archived `&&` and pipe lines of K1, and task 1.1 puts `'^$'` in the plain table.
- R7 the leading-assignment loop after the scan → not a conflict because the scan has already refused a substitution in a value, and the loop never admits what the scan refused; `FOO='a b' go test` stays refused (Non-goals).
- R8 test names and the test environment → fixed: no name collides, and tasks 1.2 and its tests say `evidenceRepo` sets `QRTX_RUN_VALIDATE=1`, so the refusal tests clear it with `t.Setenv(EnvRunValidate, "")` and the escape test sets it.
- R9 cited line numbers → not a conflict because the plan cites `src/core/finish.go:198`, `:278` and `src/core/evidence.go:332`, which match the code.
- R10 C8, a refusal echoes `TOKEN=abc` → fixed: D9, S12 and Q5 redact the leading values in the refusal with `redactAssignments`.
