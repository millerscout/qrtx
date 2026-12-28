# Contributing

Thanks for helping. Issues and pull requests are welcome.

## Develop

```bash
go build ./...
go vet ./...
go run ./scripts/shorttest   # the tests of what you changed
```

CI runs every test, with cgo on and off, on every pull request.

### Local test loop

The full `go test ./...` takes minutes and can make the machine unusable, so leave it, and whole runs of `src/core` and `src/core/cli`, to CI. Locally:

- While working on one change, run only what it touches, with an anchored filter and `-short`: `go test -short ./src/core/cli/ -run '^TestName'`. A bare word such as `-run Config` also matches slow tests that have nothing to do with the change.
- Before committing, run `go run ./scripts/shorttest`. It tests what differs from `origin/main` (`-base <ref>` for another branch): a changed package whole, but in `src/core` and `src/core/cli` only the tests of changed test files and of `<name>_test.go` and `<name>_*_test.go` for a changed `<name>.go`. It runs with `-short`, two packages at a time, `GOMAXPROCS=2` and at low priority, and on macOS and Linux one run at a time on the machine. It lists what it leaves to CI, so a pass is not a full pass. `-n` prints the commands without running them.
- `go run ./scripts/shorttest -all` runs what `go test -short ./...` runs, split over several processes (`-workers <n>`, default half the CPUs). It loads the machine heavily.
- `-short` skips the slowest tests (daemon, tracker migration, telemetrybench, animated docs images, the release scripts), each marked `if testing.Short() { t.Skip(...) }`.
- When a release script changes (`scripts/release-cut.sh`, `scripts/release-tag.sh`, `scripts/changelog-collect.sh`), also run its tests, which `-short` skips: `go test ./src/core -run '^TestRelease(Cut|Tag|Hand)'`.
- Never add `-short` to a workflow. CI's test step names the slowest tests in its log and job summary.
- A change's Validate lines are re-run by `finish-apply`, so make them targeted `-run` commands, not `go test ./...`.

#### macOS: slow first run of new scripts

macOS checks each newly written executable the first time it runs, which can add a few hundred milliseconds to every fake script a test writes. To see whether your terminal pays this, run in it:

```bash
f=$(mktemp) && printf '#!/bin/sh\n' >"$f" && chmod +x "$f" && /usr/bin/time -p "$f"; rm -f "$f"
```

An exempt terminal prints a `real` time near 0.00; 0.1 or more means the check runs. To exempt an app, add it under System Settings > Privacy & Security > Developer Tools and restart it, together with any background process it keeps for its shells. Each app that starts your shells (Terminal, an agent app) needs its own entry. The setting loosens this macOS security check for every program that app starts, so turn it on only if you accept that.

Go 1.24 or newer. With cgo enabled, the tree-sitter grammars need a C compiler.

### Measuring the edit guard

`go run ./scripts/editguardcount` reads the Claude Code transcripts on this machine (never changing them) and prints how many edits were made with the Edit or Write tool and how many by script (`sed -i`, `perl -pi`, python or shell heredocs), before and after the edit-guard hook went live, with a table by UTC day and the number of reminders the hook showed. By default it counts the leadhype project from 2026-12-05 and splits at the first edit-guard reminder in any transcript. `--match <text>` picks other project folders, `--since` and `--split` take a time (RFC 3339) or a UTC date, `--subagents` adds subagent transcripts and `--dir` reads another transcript folder. Before the hook, leadhype was at 59% scripted in the first one-off count and 60% here, where a tool call stored in two files counts once; compare the script's before and after lines with each other. The daily share swings widely, so rerun it after a week or two of sessions before drawing a conclusion.

`go run ./scripts/rotationbench` reads the same transcripts (never changing them) and replays each through the session rotation rule of before and after `rotation-phase-boundary`, with `qrtx.RotationDecide`, the function the hooks call. It prints, for each rule, the stop lines, the prepare lines, the sessions that never got a line, and for how many automatic compactions a handoff had been asked for beforehand. `--dir`, `--match` and `--since` pick the transcripts and `--learn` gives the new rule the compaction point learned from the session's own compactions. Phase lines are not replayed. The Go benchmarks of the hooks run with `go test ./src/core/cli -run '^$' -bench BenchmarkRotation`.

## Guidelines

- Keep the CLI and the skills in step. `cli/cli_test.go` fails if a skill mentions an `qrtx` command that does not exist.
- A change to the manifest format needs a test and an update to `docs/format.md`. `examples/tic-tac-toe` must keep passing `qrtx change verify` (`TestExampleChangeIsValid`).
- New exported API is unstable until it is listed as stable in `doc.go`. Prefer unexported helpers.
- Golden fixtures live in `testdata/fixtures/`. Update them in the same change as the behaviour they pin.

## Releasing

A merge releases itself. Add a fragment file `changelog.d/<slug>.md` in your pull request (its format is in `changelog.d/README.md`); do not edit `CHANGELOG.md`, so two pull requests never conflict there. A bullet written directly under `## Unreleased` still works. The `changelog` job of `ci` runs `scripts/changelog-collect.sh --check` on every pull request and fails, naming the file, for a fragment the collector would reject. When `ci` succeeds on the merge commit and main has not moved, the `release-tag` workflow runs `scripts/release-cut.sh`: it folds the fragments into `## Unreleased` with `scripts/changelog-collect.sh` and deletes them, dates the section as the next patch version, puts a fresh `## Unreleased` above it, commits `Release vX.Y.Z` to main and pushes that commit and the annotated tag `vX.Y.Z` together, so a failed push leaves neither. `go install …@vX.Y.Z` then installs it. A merge with no bullet under Unreleased, a red `ci`, or a repeat run releases nothing, and a manual `workflow_dispatch` never cuts.

For a minor or major version, open a dating PR: run `scripts/changelog-collect.sh` to fold the fragments in (it deletes them, and the PR carries the deletions), then change `## Unreleased` to `## vX.Y.Z — YYYY-MM-DD` (above the latest tag) and add a fresh `## Unreleased` above it; the cut skips when that heading is missing. When `ci` succeeds on its merge commit, `scripts/release-tag.sh` tags it. A malformed or non-increasing heading fails the workflow run.

If a cut fails (the push was rejected, or `ci` was red) the next `ci` success on main cuts it. If main has already moved on, date the changelog by hand as above, or run `release-tag` with the dating commit's sha (`gh workflow run release-tag.yml -f sha=<sha>`) once `ci` is green on it. The decisions are in `scripts/release-cut.sh` and `scripts/release-tag.sh`, which `go test ./src/core -run '^TestRelease(Cut|Tag|Hand)'` exercises. The workflow pushes to main, so main must stay unprotected or allow it.

## License

qrtx is licensed under the Apache License 2.0 (see [LICENSE](LICENSE)).

Before a contribution can be merged you need to agree to the [Contributor License Agreement](CLA.md). You keep your copyright; the agreement also lets the maintainer offer your contribution under other licence terms. To agree, add this line to every commit message, with the commit author's email:

```
CLA-Signed-off-by: Your Name <you@example.com>
```

The `cla` check on your pull request verifies it.
