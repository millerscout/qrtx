```change
name: regression-validate-targeted
status: complete
packages: []
```

## Why

`RegressionValidateCommand` writes `go test ./... -count=1` into the Validate line of a regression change when the request names no directory, or names a file in the repository root. `finish-apply` re-runs every Validate line, so each such change re-runs the whole suite, which takes minutes, while CI already runs it. The fallback becomes the root package alone.

## User request

Fix `RegressionValidateCommand` in `propose_failure.go` so it stops writing `go test ./...`. It is the follow-up of the `short-test-loop` change (PR 90), which told agents to write targeted Validate lines.

## Acceptance

- `RegressionValidateCommand` never returns a command containing `./...`.
- A request naming a file in a subdirectory still gets `go test ./<dir>/ -count=1`.
- A request naming no file, or a file in the repository root, gets `go test . -count=1`.

## Requirements

- Q1 `RegressionValidateCommand` SHALL return `go test ./<dir>/ -count=1` when the first path found in the request, or else in the observed text, lies in a subdirectory, as before.
- Q2 It SHALL return `go test . -count=1` when no path is found or the path is in the repository root, and SHALL NOT return a command that contains `./...`.

## Scenarios

- S1 (Q1) WHEN the request names `internal/sdd/roadmap.go` THEN the command is `go test ./internal/sdd/ -count=1`; WHEN only the observed text names `internal/ide/sdd_tool.go` THEN it is `go test ./internal/ide/ -count=1`.
- S2 (Q2) WHEN the request names no file, or only a URL, THEN the command is `go test . -count=1`.
- S3 (Q2) WHEN the request names a file in the root THEN the command is `go test . -count=1`.

## Decisions

- D1 The fallback is the root package. Rejected: `go test -short ./... -count=1`, because the point is to keep whole-tree runs out of Validate lines, and an agent narrows the placeholder line to what it changed anyway.

## Risks

- A regression outside the root package gets a Validate line that does not cover it → the line is a starting point, the sdd-apply skill tells agents to write targeted lines, and CI runs the full suite.

Deploy: n/a (the generated text of new plans only; no data persists).

Rollback: n/a (nothing persists).

## Observed

- `propose_failure.go` `RegressionValidateCommand` returns `go test ./... -count=1` in two branches: no path, and a path whose directory is `.`.
- `propose_failure_test.go`, `propose_score_test.go` and `prose_band_test.go` assert that string.
- `roadmap.go` writes the command into the V1.1 Validate line of a failure-shaped request.

## Assumptions

- Nothing outside those tests reads the old string.

## Non-goals

- Changing how a request path is found, or the regression task text.

## Tasks

### Phase 1 Targeted fallback

- [x] 1.1 Make `RegressionValidateCommand` return `go test . -count=1` in both fallback branches, and update the three test files, covers S1,S2,S3. verify: the Validate line V1.1 passes

## Validate

- [x] V1.1 `go test . -run 'TestRegressionValidateCommand|TestURLIsNotAPath|TestProseRequestPlan' -count=1` covers S1,S2,S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is written before the code changes; no exemption is claimed.
- C2 Rule 2: archive in the implementing PR → it is archived on the same branch.

## Review

- None: checked Q2 against both fallback branches of `RegressionValidateCommand` and the three tests that assert the old string.
