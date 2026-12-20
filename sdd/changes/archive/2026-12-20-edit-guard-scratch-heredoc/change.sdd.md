```change
name: edit-guard-scratch-heredoc
status: complete
packages: []
issues: ["kaneo:udiehq1uzqqbw2bpum9v5z3h"]
```

## Why

The edit-guard hook (`qrtx sync edit-guard --hook`) reminds the agent to use the Edit tool after a scripted edit, and stays silent for a heredoc that writes only under a temporary directory. A python heredoc that gets its output path as a command-line argument (`python3 - /private/tmp/x/out.json <<'EOF' … open(sys.argv[1], "w")`) still gets the reminder, because `scriptedEdit` only knows literal paths inside `open(...)` or `Path(...)`. Scripts that write a scratch file this way are told off for nothing, which teaches the agent to ignore the reminder.

## User request

{: id="user-request"}
Fix the edit-guard heredoc false positive: a heredoc that writes only a scratch file whose path is passed as an argument gets the scripted-edit reminder.

Tracker: `kaneo:udiehq1uzqqbw2bpum9v5z3h`

## Acceptance

- A python heredoc that writes with `open(sys.argv[N], …)` or `Path(sys.argv[N])` gets no reminder when the Nth argument on its command line, and every literal write path, is under a temporary directory.
- The same heredoc gets the reminder when that argument is outside a temporary directory, is a shell variable qrtx cannot resolve, or is missing.
- The same holds when the code binds `out = sys.argv[N]` once and writes through `out`, and when the argument (or a `cat`/`tee` target) uses a shell variable assigned earlier in the same command.
- Every command the hook flagged or let through before gets the same answer, apart from these new silences.

## Requirements

- Q1 The edit guard SHALL map each `sys.argv[N]` write target of a python heredoc to the Nth argument of its command line, and SHALL stay silent when all write targets (mapped and literal) are temporary.
- Q2 The edit guard SHALL still flag such a heredoc when a mapped argument is not temporary, is an unresolved shell variable, or cannot be found.
- Q3 The edit guard SHALL keep every earlier answer of `TestScriptedEdit` and `TestEditGuardHook`, and an argument the heredoc only reads SHALL never count as a write target.
- Q4 The edit guard SHALL follow one binding of a name to `sys.argv[N]` or `Path(sys.argv[N])` to a later write through that name.
- Q5 The edit guard SHALL expand a shell variable assigned a literal (or `$(mktemp …)`) value earlier in the same command before judging a path, and SHALL treat a variable not assigned in the command as non-temporary.

## Scenarios

- S1 (Q1) WHEN the command is `python3 -I - /private/tmp/x/out.json <<'EOF'` with `import sys` and `open(sys.argv[1],"w").write("x")` THEN `scriptedEdit` reports no hit and the hook prints nothing.
- S7 (Q4) WHEN the heredoc binds `out = sys.argv[1]` (or `out = Path(sys.argv[1])`) and writes with `open(out, "w")` or `out.write_text(…)`, and the argument is temporary THEN no hit; with `src/x.go` as the argument THEN a hit.
- S8 (Q5) WHEN the command starts `S=/private/tmp/x/scratchpad;` (or `S="$(mktemp -d)" &&`) and then runs `python3 -I - "$S/out.json" <<'EOF'` writing `sys.argv[1]`, or `cat > "$S/a.md" <<'EOF'` THEN no hit; with `S=src` THEN a hit; with `$S` never assigned in the command THEN a hit.
- S2 (Q1) WHEN the command is `cd src && python3 -u - /tmp/in '/var/folders/a b/out' <<'EOF'` writing `Path(sys.argv[2]).write_text("x")` THEN no hit (flags skipped, quoted argument with a space kept whole, the scan starts at `python`).
- S3 (Q2) WHEN the mapped argument is `src/x.go` or `"$SCRATCH/out.json"` THEN it is a hit.
- S4 (Q2) WHEN the write uses `sys.argv[2]` but only one argument is given, or the command runs `python3 -c` THEN it is a hit.
- S5 (Q3) WHEN every case of `TestScriptedEdit` and `TestEditGuardHook` runs THEN it gives the same answer as before.
- S6 (Q3) WHEN `python3 - src/in.go <<'EOF'` reads `sys.argv[1]` and writes only `open("/tmp/o","w")` THEN no hit, as today.

## Decisions

- D1 Map only write calls whose path is `sys.argv[N]` (`open(sys.argv[N]` with a write mode, `Path(sys.argv[N])` with `write_text`/`write_bytes`) to the Nth argument. Arguments are the quote-aware tokens after `python…` up to the first `<`, `>`, `|`, `;`, `&` or newline; leading flags are skipped, `-` or a script name is `sys.argv[0]`. A `-c` or `-m` flag, more than one python invocation with a heredoc, or a missing index makes the target unknown, which is a hit. Rejected: treating every argument as a write target because an input argument outside a temporary directory would then flag a heredoc that writes only a temp file (S6), an answer that is silent today.
- D2 Expand `$NAME` and `${NAME}` from `NAME=value` assignments that appear earlier in the same command text (a quoted or bare literal, or `$(mktemp …)`, which `tempPath` already accepts); any other variable stays as written and counts as non-temporary unless it starts with a prefix `tempPath` accepts (`$TMPDIR`). Rejected: reading the shell's environment because the hook sees only the command text; and leaving variables unexpanded because these sessions name their scratch dir in a variable set in the same command.
- D3 The `cat`/`tee` branch gets the same expansion before `tempPath`, and nothing else changes there. Rejected: leaving it because `S=/private/tmp/…; cat > "$S/a.md" <<EOF` is the same scratch write as the python case.
- D5 (apply, from the critic) Arguments count only when every write site of the python code (`open(X, <writing mode>)`, `Path(X).write_*`, `name.write_*`) has a quoted literal or a `sys.argv` index as its path; otherwise the old literal-only rule decides, and a command with more than one heredoc never maps arguments. A variable counts only from a plain `NAME=value` that ends its own command before the use; `NAME+=`, an environment prefix (`S=x cmd`), a subshell assignment and `$(mktemp <path>)` leave it unknown. Rejected: mapping arguments beside writes qrtx cannot place because a temp argument then hid a repo write that the old rule flagged.
- D4 Follow a name bound once, on its own line, as `name = sys.argv[N]` or `name = Path(sys.argv[N])`, to `open(name, <write mode>)` or `name.write_text`/`write_bytes`. Rejected: data-flow analysis of the Python code because a regex heuristic is what `edit-tool-guard` D3 accepted, and the guard only reminds.

## Risks

- A python program that writes to a repo file it computes from a temp argument would pass → the guard is a reminder, not a gate (it blocks nothing), and `edit-tool-guard` D3 already accepts heuristic detection.

Deploy: n/a (a hook heuristic in the CLI; nothing persists)

Rollback: n/a (nothing persists; revert the commit)

PRs: one for the change

## Observed

- Fed to the installed hook (`qrtx sync edit-guard --hook`, v0.11.53) as PostToolUse JSON from this worktree: `python3 - /private/tmp/x/out.json <<'EOF'` with `open(sys.argv[1],"w")` printed the reminder; `python3 - <<'EOF'` with `open("/private/tmp/x/a","w")` printed nothing; `cat > /private/tmp/x/a.md <<'EOF'` printed nothing; `cat > "$out" <<'EOF'` printed the reminder.
- `scriptedEdit` in `src/core/cli/sync.go`: the python branch sets `hit` when `pythonRE`, `heredocRE` and `pyWriteRE` match, and clears it only when `pyPathRE` finds literal paths that all pass `tempPath`.
- `tempPath` in `src/core/cli/sync.go` accepts `/tmp/`, `/var/tmp/`, `/private/tmp/`, `/var/folders/`, `/dev/null`, `$TMPDIR`, `${TMPDIR}` and `$(mktemp` prefixes.
- `src/core/cli/editguard_test.go` holds `TestScriptedEdit` (hit and miss tables) and `TestEditGuardHook`.
- `changelog.d/README.md` asks for one fragment per change, here `changelog.d/edit-guard-scratch-heredoc.md`, under a heading such as `### Fixed`.
- `sdd/changes/archive/2026-12-19-edit-tool-guard/change.sdd.md` S9 promises silence for a heredoc that writes only under a temporary directory; this change extends it to arguments.

## Assumptions

- The archived session reported that the hook "fired on a heredoc that wrote a scratchpad file whose path came from `sys.argv`"; its exact command was not found, so S1, S7 and S8 cover the direct, bound-name and same-command-variable shapes.

## Non-goals

- A variable set in an earlier Bash call, or exported by the shell profile: qrtx sees only this command and keeps the reminder.
- A name bound more than once, built from other values, or passed through a function: the reminder stays.
- Turning the reminder into a block.

## Deferred

(none)

## Tasks

### Phase argv-paths
{: id="phase-01" status="accepted" file="phases/01-argv-paths.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'TestScriptedEdit|TestEditGuardHook' -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan passes `finish-propose` before any code changes.
- C2 Rule 2: plan, code and archive in one PR → task 1.3 commits the plan archive, code and tests together.
- C3 Rule 3: Validate lines are targeted → V1.1 names tests by `-run` in one package.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → every task edits with the Edit tool and runs its check as its own call.
- C5 Rule 5: Long test runs go in the background → the checks run two named tests in seconds.
- C6 Rule 6: Leave no empty or useless folders → the worktree `qrtx-editguard-heredoc` is removed after the merge.
- C7 Rule 7: One go-ahead per change between plan and PR → the user is asked once for the plan, the push and the PR.
- C8 Rule 9: Sync the base before the PR → task 1.3 runs `qrtx change sync-base` before the push.

## Review

- R1 A3 Q3 D1 adding every argument to the judged paths flags `python3 - src/in.go` that only reads it and writes a temp literal, silent today → D1 maps only `sys.argv[N]` write targets; S6 keeps the old answer.
- R2 S4 task 1.2 said no argument and no literal path stays a hit, while a literal temp path would clear it → a `sys.argv[N]` write with no Nth argument is an unknown target and a hit whatever the literals say (S4, D1).
- R3 D1 parsing gaps: a script name, other commands before or after python, several python invocations, redirections, quoted arguments → D1 names the tokenizer (quote-aware, stops at `<`, `>`, `|`, `;`, `&`, newline; script or `-` is `sys.argv[0]`; `-c`/`-m` or two python heredocs mean unknown); S2 and S4 test it.
- R4 S3 D2 `tempPath` trims quotes, so `"$SCRATCH/out.json"` is judged as `$SCRATCH/…` → not a conflict because it is a hit as S3 says, and `"$TMPDIR/x"` passes as D2 says.
- R5 S1 a `<<` on the python line or inside the code → not a conflict because the scan stops at the first `<`; S2 puts the heredoc on the python line.
- R6 Q3 S5 the existing hit and miss cases contain no `sys.argv` → not a conflict because the mapping never runs for them.
- R7 hint `scripts/telemetrybench/claude.go` lists env var names for the bench → not a conflict because it does not touch `scriptedEdit`.
- R8 hint `src/core/cli/telemetry.go` reads the session env file → not a conflict because it is unrelated to the edit guard.
- R9 Constitution: Rule 8 is not touched → not a conflict because the change handles no credential.

## Gaps

- G1 Observed `docs/install.md` and `docs/config.md` describe the guard as a reminder after a heredoc edit and name no python argument rule → none: the wording still holds.
- G3 Opportunities the `cat > "$out"` variable case is also a reminder for a scratch write → applied: D2 and D3 expand variables set in the same command in both branches (S8).
- G4 Gaps the reported command was not found and may bind `sys.argv` to a name or take its path from a shell variable → applied: Q4, Q5, D4, S7 and S8; S1 uses `-I`, as these sessions run Python.
