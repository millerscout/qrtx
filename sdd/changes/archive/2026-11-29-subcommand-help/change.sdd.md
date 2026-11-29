```change
name: subcommand-help
status: complete
packages: []
```

## Why

`qrtx <subcommand> --help` does not print help. Every subcommand parses its arguments by hand and ignores flags it does not know, so `--help` and `-h` fall through to the real work. On 2026-11-29 `qrtx init --help`, run to read the flags, installed `.claude/skills/sdd-*` and wrote `sdd/constitution.md` into a folder that was not a qrtx project. The files had to be removed by hand. Other subcommands do the same: `graph --help` writes the graph, `constitution init --help` writes a constitution, `change new --help` creates a change named `--help`, `sync begin --help` writes sync state and `sync serve --help` starts the daemon. `qrtx --help` itself fails with `unknown subcommand: --help` and exits 1.

The fix is one help gate at the top of `cli.Run`, before any dispatch or `RepoRoot` call. It prints the usage for the subcommand on stdout and returns nil, so every subcommand, including any added later, gets help without its handler running.

## User request

While setting up other repositories, a session ran `qrtx init --help` expecting help, and init ran in that folder instead. The user wants `--help` and `-h` to print usage and exit 0 without writing anything, for `init` and every other subcommand with the same gap, with a test that runs `qrtx <sub> --help` in an empty temp dir.

## Acceptance

- `qrtx init --help` in an empty folder prints a usage that lists init's flags, exits 0, and leaves the folder empty.
- `qrtx <sub> --help` and `qrtx <sub> -h` do the same for every subcommand (`verify-ast`, `graph`, `sync-from-code`, `mutate`, `change`, `skills`, `constitution`, `tracker`, `init`, `sync`), including nested forms such as `qrtx change new --help` and `qrtx sync serve --help`.
- `qrtx --help`, `qrtx -h` and `qrtx help` print the top-level usage and exit 0.
- Commands without `--help` behave as before, and a missing or unknown subcommand still prints usage on stderr and exits 1.

## Requirements

- Q1 For a known subcommand, `cli.Run` SHALL treat `--help` or `-h` anywhere in the arguments, before a bare `--`, as a help request: it SHALL print that subcommand's usage on stdout, return nil, and run no subcommand code.
- Q2 `qrtx --help`, `qrtx -h` and `qrtx help` SHALL print the top-level usage on stdout and return nil.
- Q3 Every subcommand SHALL have a usage line that names its flags, including `init`, `graph`, `sync-from-code`, `verify-ast` and `mutate`, which have none today. Usage text SHALL use `qrtx.CLIName` so embedding hosts see their own name.
- Q4 A help request for an unknown subcommand SHALL keep today's error: usage on stderr and `unknown subcommand`.
- Q5 Commands without a help flag SHALL behave as before, including usage on stderr and exit 1 for a missing or unknown subcommand.

## Scenarios

- S1 (Q1) WHEN the built `qrtx` runs `init --help` in an empty temp dir with `QRTX_REPO` unset and `HOME` pointed at another empty temp dir THEN it exits 0, stdout contains `Usage:` and `--no-skills`, and neither dir gains a file.
- S2 (Q1,Q3) WHEN each top-level subcommand runs with `--help`, and some with `-h`, in the same setup THEN each exits 0, prints `Usage:` on stdout and creates no file.
- S3 (Q1) WHEN nested forms that write or block run with `--help` (`change new --help`, `constitution init --help`, `tracker init --help`, `tracker add x --help`, `sync begin --help`, `sync serve --help`, `skills install --help`, `graph -h`) THEN each exits 0 promptly, prints `Usage:`, and creates no file.
- S4 (Q2) WHEN `qrtx --help`, `qrtx -h` or `qrtx help` runs THEN stdout holds the top-level usage and the exit code is 0.
- S5 (Q4) WHEN `qrtx nope --help` runs THEN the exit code is 1 and stderr has the usage.
- S6 (Q5) WHEN `qrtx` runs with no arguments THEN the exit code is 1 and stderr has the usage, as today; the existing test suite passes unchanged.
- S7 (Q1) WHEN `--help` follows a bare `--` (`qrtx tracker add -- --help`) THEN it is not a help request.

## Decisions

- D1 One gate at the top of `cli.Run` scans all arguments for `--help`/`-h` (stopping at `--`) and prints from a single `usage(sub)` table when `args[0]` is in that table; an unknown subcommand falls through to the existing unknown-subcommand error (Q4). Rejected: a check in each handler because the handlers parse by hand, several call `RepoRoot` or write before looking at flags, and a new subcommand would reopen the gap.
- D2 The help request prints the subcommand group's usage (for `change new --help`, the `change` usage), not a per-leaf text. Rejected: per-leaf usage because the group lines list every leaf and its flags (the `change` line gains its flags and arguments, such as `new <slug>`, to meet Q3), and a leaf table doubles the text to keep in sync.
- D3 Help goes to stdout with exit 0; errors keep usage on stderr with exit 1. Rejected: stderr for help because `qrtx init --help | less` should work, as with other CLIs.
- D4 `-h` and `--help` are reserved anywhere before `--`. Rejected: checking only `args[1]` because `tracker add x --help` and `change new --help` put the flag later. No current flag takes `-h` or `--help` as a value (grep finds neither literal in the repo); free-text positionals (a `tracker add` title, a `sync claim` key) can, and go after `--`. `tracker merge-driver` gets temp file paths from git, never `-h`.

## Risks

- A tracker title or description that is literally `-h` or `--help` now prints help instead of adding → pass it after `--` (S7). Such a title is unlikely.
- Usage strings drift from the parsers → they live in one table in `cli/cli.go` next to the dispatch, and the test asserts each subcommand prints one.

Deploy: n/a (CLI behavior only; nothing persists).

Rollback: n/a (revert the commit; nothing persists).

## Observed

- `cli/cli.go:20` `Run` dispatches on `args[0]` and never looks for a help flag. `qrtx --help` hits `default` (l.115–117): usage on stderr and `unknown subcommand: --help`.
- `cli/setup.go:242` `runInit` calls `RepoRoot`, then `skills.InstallKeep` (l.249) and `qrtx.InitConstitution` (l.269) unless `--no-skills`/`--no-constitution`. Unknown flags are ignored, so `init --help` installs skills and writes the constitution.
- `verify.go:117` `RepoRoot` falls back to the working directory when no root marker is found, so `init` writes into any folder.
- `cli/cli.go:44` `graph` writes the graph; `cli/cli.go:55` `sync-from-code` ignores unknown flags and syncs; `cli/cli.go:501` `constitution init` checks only `args[1]=="--force"` and writes; `cli/cli.go:135` `change new` uses `args[1]` as the slug.
- `cli/tracker.go:16` `trackerUsage` and `cli/sync.go:15` `syncUsage` exist. `change`, `skills` and `constitution` have inline usage strings (`cli/cli.go:127,373,468`). `init`, `graph`, `sync-from-code`, `verify-ast` and `mutate` have none.
- `cli/sync.go:251` `sync serve` runs `qrtx.RunDaemon`, which blocks.
- `cmd/qrtx/main.go` calls `RepoRoot` and `SetCodeIndex` (no writes), then `cli.Run`.
- `cli/tracker_test.go:23` `buildBin`/`qrtxBinary` build the binary once per test run; `cli/main_test.go` sets `QRTX_NO_DAEMON=1`.

## Assumptions

- No caller passes `-h` or `--help` as a flag value today. A free-text positional that is literally `-h` or `--help` needs `--` (Risks).

## Non-goals

- A flag-parsing rewrite (for example `flag.FlagSet` per subcommand) or rejecting unknown flags.
- Per-leaf help text for each nested subcommand.

## Deferred

(none)

## Tasks

- [x] 1.1 Add the help gate and usage table to `cli/cli.go` (D1–D4): `helpRequested(args)`, the `subUsage` table with lines for every subcommand (new ones for `init`, `graph`, `sync-from-code`, `verify-ast`, `mutate`), the top-level usage for `help`/`--help`/`-h`, reuse of the table in the existing error paths, and `positionals` in `cli/tracker.go` returning every argument after `--` so the Risks workaround works. verify: `go build ./... && go vet ./cli`. covers S4,S5,S6
- [x] 1.2 Add `TestHelpWritesNothing` in `cli/help_test.go`: run the built `qrtx` from `qrtxBinary` in an empty `t.TempDir()` with `QRTX_REPO` unset, `HOME`/`CLAUDE_CONFIG_DIR` in a second empty temp dir and `QRTX_NO_DAEMON=1`, with a timeout, over the S1–S4 cases; assert exit 0, `Usage:` on stdout, and that a walk of both dirs finds nothing. Add `TestHelpUnknownSubcommand` (S5) and `TestHelpRequested` (S7, plus `positionals` after `--`). verify: `go test ./cli -run TestHelp -count=1`. covers S1,S2,S3,S4,S5,S7

## Validate

- [x] V1.1 `go test ./cli -run TestHelp -count=1` covers S1,S2,S3,S4,S5,S7
- [x] V1.2 `go test ./... -count=1` covers S6

## Constitution

- C1 Rule 1 → this change is planned here with `qrtx change new` and `finish-propose` before any code, then applied with the same tool (tasks 1.1–1.2, V1.1–V1.2) and archived separately.

## Review

- R1 Q1,Q4,S5 A help request for an unknown subcommand cannot both return nil and fail → Q1 now covers known subcommands only, and D1 falls through to the unknown-subcommand error.
- R2 D2,Q3 vs `cli/cli.go:127` The `change` usage lists leaf names but no flags → D2 says the `change` line gains its flags and arguments.
- R3 D4,Assumptions vs `cli/tracker.go:119` Free-text positionals (`tracker add` title, `sync claim` key) can be `-h`/`--help` → D4 and Assumptions say such values go after `--`.
- R4 `cli/setup.go:249` → not a conflict because the gate in `Run` returns before `runInit`; S1 asserts no file.
- R5 `change.go:18` → not a conflict because `NewChange` is reached only through `runChange`, after the gate; S3 covers `change new --help`.
- R6 `doc.go:2` → not a conflict because it is a comment.
- R7 `living.go:13` → not a conflict because `ArchiveChange` runs only from `change archive`, after the gate.
- R8 `propose_context.go:99` → not a conflict because it is inside `change propose-context`, after the gate.
- R9 `roadmap.go:180` → not a conflict because it is inside a `change` handler, after the gate.
- R10 `sync_watch.go:121`, `cmd/qrtx/main.go` → not a conflict because `sync watch --help` is gated, and `main` only sets the code index (no writes).
- R11 `cli/cli.go:142` → not a conflict because it is the `change new` success message.
- R12 `cli/tracker.go:222` → not a conflict because `tracker start` output is after the gate; S7 covers `--`.
