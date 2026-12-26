```change
name: context-last-iteration
status: complete
packages: []
issues: ["kaneo:kkjh5ol89nzijci9jmz98s2p"]
```

## Why

On a request where the API runs a tool itself (the advisor), the transcript's top-level `usage` adds the `message` passes together, so qrtx reads the context at about double. The rotation hook then tells a session to stop while it is far from compaction, and a compaction can record a doubled size. The approach is to read the size of the last `message` pass.

## User request

{: id="user-request"}
`contextTokens` in `src/core/cli/rotation.go` reads the top-level `usage` of the last transcript entry. When `usage.iterations` holds several passes, the top-level `input_tokens` and `cache_*` fields add the `message` passes together, so the context reads about double (357k reported where the last pass was about 180k) and the rotation hook can tell a session to stop far too early. Make the context come from the last iteration of type `message` when `iterations` is present, keeping today's behaviour otherwise, and check `scripts/rotationbench/main.go` for the same flaw. Done: a test with an `iterations` fixture, `go test -short ./...` passing, and a pull request that is not merged.

## Acceptance

- A session whose last request ran the advisor gets rotation lines for the size of that request's last `message` pass, not for the sum of its passes.
- `scripts/rotationbench` replays such a request at the same size.
- A transcript without `iterations` reads as before.

## Requirements

- Q1 The context size SHALL be that of the last `iterations` entry of type `message` when there is one.
- Q2 The context size SHALL be the top-level sum when `iterations` is absent, empty or has no `message` entry.
- Q3 A recorded compaction size SHALL be the same context size.
- Q4 `rotationbench` SHALL replay requests at the same context size.

## Scenarios

- S1 (Q1) WHEN the top-level fields add up to about 357k and the last `message` pass is 180k THEN `contextTokens` returns 180000.
- S2 (Q1) WHEN a prompt follows such a request, with the default compaction point THEN `sync inbox --hook` prints no rotation line.
- S3 (Q2) WHEN `iterations` is absent, empty or holds no `message` entry THEN `contextTokens` returns the top-level sum.
- S4 (Q3) WHEN an automatic compaction follows such a request THEN `compact-points.json` gets the last `message` pass's size.
- S5 (Q4) WHEN `rotationbench` replays such a request THEN the new rule gives no line for the summed size.

## Decisions

- D1 Take the last entry of type `message`, wherever it stands in the list. Rejected: the last entry of any type because another pass type (`advisor_message`) has its own, unrelated context.
- D2 Give `rotationbench` its own small `context()` method, as `scripts/buildbench/main.go` has. Rejected: one exported type in `src/core` because it widens the package's public surface and touches `buildbench` for a few lines.
- D3 Leave sizes already stored in `compact-points.json` alone. Rejected: a migration because the file keeps five sizes per model and `CompactPointOf` drops sizes more than a quarter away from the newest, so the next correct recording already excludes a doubled one.

## Risks

- A later transcript format renames the `message` pass type → the top-level sum is used, which is today's behaviour and errs early.

Deploy: n/a (one binary reads transcripts; no stored format changes)

Rollback: n/a (nothing new persists)

PRs: one for the change

## Observed

- `src/core/cli/rotation.go` `contextTokens` adds `input_tokens`, `cache_creation_input_tokens` and `cache_read_input_tokens` of `message.usage` and reads no `iterations`.
- `src/core/cli/compact.go` `recordCompactSize` stores what `contextTokens` returns, so a compaction after an advisor call can record a doubled size.
- `src/core/compactpoint.go` `CompactPointOf` takes the median of the kept sizes within a quarter of the newest one.
- `scripts/rotationbench/main.go` `step` adds the same three top-level fields.
- `scripts/buildbench/main.go` `tokenUsage.context()` already reads the last `message` pass.
- A local transcript entry, read with `python3 -I`: passes `message` (255747), `advisor_message` (237612), `message` (257335); the top-level fields add up to 513082, the two `message` passes together.

## Assumptions

- The brief's "a pull request (not merged)" is the Rule 7 go-ahead for push and PR.

## Non-goals

- The token totals of `buildbench` and any change to the rotation shares or ceiling.

## Tasks

- [x] 1.1 Read the last `message` pass in `contextTokens` (`src/core/cli/rotation.go`), with tests in `src/core/cli/rotation_iterations_test.go`. verify: `go test ./src/core/cli -run 'Iterations'` (covers S1,S2,S3,S4)
- [x] 1.2 Do the same in `scripts/rotationbench/main.go`, with a replay test in `scripts/rotationbench/iterations_test.go`. verify: `go test ./scripts/rotationbench -run Iterations` (covers S5)
- [x] 1.3 Add `changelog.d/context-last-iteration.md`. verify: `scripts/changelog-collect.sh --check`

## Validate

- [x] V1.1 `go test ./src/core/cli -run 'Iterations'` covers S1,S2,S3,S4
- [x] V1.2 `go test ./scripts/rotationbench -run Iterations` covers S5

## Constitution

- C1 Rule 1 → this plan, then `finish-propose`, `/sdd-apply` and `/sdd-archive`.
- C2 Rule 2 → plan, code and archive are pushed together in one pull request.
- C3 Rule 3 → both Validate lines name one package and a `-run` filter.
- C4 Rule 4 → edits go through the Edit and Write tools, each apart from test and git commands.
- C5 Rule 5 → `go test -short ./...` runs in the background.
- C6 Rule 6 → the worktree this change creates is removed after the push.
- C7 Rule 7 → one go-ahead, in the brief (Assumptions).
- C8 Rule 9 → does not apply: `.sdd.yaml` sets no `pr_sync`.

## Review

- R1 Q1 the cited `contextTokens` still sums the top-level fields → not a conflict because that is the change's target.
- R2 D1 against `buildbench` → not a conflict because it already scans from the end for the last `message` pass.
- R3 M1 the brief names the pull request and not the push → not a conflict because a pull request cannot be opened without pushing its branch.
- R4 C8 Rule 9 had no line → added C8.
- R5 other users of `CLAUDE_CONFIG_DIR` in `scripts/editguardcount/main.go`, `scripts/telemetrybench/guard.go`, `src/core/cli/cli.go`, `src/core/cli/install.go` and `scripts/buildbench/main.go` → not a conflict because the plan changes no folder lookup.
- R6 other users of `.claude/projects` in `scripts/editguardcount/main.go` and `scripts/buildbench/main.go` → not a conflict because neither computes a rotation size.
