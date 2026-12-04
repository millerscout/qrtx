# Contributing

Thanks for helping. Issues and pull requests are welcome.

## Develop

```bash
go build ./...
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...   # the pure-Go build must pass too
```

### Local test loop

The full `go test ./...` takes minutes uncached, and CI and the nightly job run it on every push, so locally:

- While working on one change, run only what it touches: `go test ./cli/ -run TestName`.
- Before committing, run `go test -short ./...`. It skips the slowest tests (daemon, tracker migration, telemetrybench), each marked `if testing.Short() { t.Skip(...) }`, and finishes much sooner.
- Leave the complete `go test ./...` to CI. Never add `-short` to a workflow.
- A change's Validate lines are re-run by `finish-apply`, so make them targeted `-run` commands, not `go test ./...`.

Go 1.24 or newer. With cgo enabled, the tree-sitter grammars need a C compiler.

## Guidelines

- Keep the CLI and the skills in step. `cli/cli_test.go` fails if a skill mentions an `qrtx` command that does not exist.
- A change to the manifest format needs a test and an update to `docs/format.md`. `examples/tic-tac-toe` must keep passing `qrtx change verify` (`TestExampleChangeIsValid`).
- New exported API is unstable until it is listed as stable in `doc.go`. Prefer unexported helpers.
- Golden fixtures live in `testdata/fixtures/`. Update them in the same change as the behaviour they pin.

## Releasing

A release is one pull request. Open a dating PR that changes `## Unreleased` in `CHANGELOG.md` to `## vX.Y.Z — YYYY-MM-DD` (the version above the latest tag) and merge it. When `ci` succeeds on the merge commit, the `release-tag` workflow pushes the annotated tag `vX.Y.Z` on it; `go install …@vX.Y.Z` then installs it. Nothing else tags: an ordinary merge, a red `ci` run, or a repeat run makes no tag, and a malformed or non-increasing heading fails the workflow run.

If `ci` was red on the dating commit, rerun it there and the workflow tags it, or run `release-tag` by hand with the dating commit's sha (`gh workflow run release-tag.yml -f sha=<sha>`) once `ci` is green on it. A fix commit alone tags nothing. The decision is in `scripts/release-tag.sh`, which `go test . -run ReleaseTag` exercises.

## License

qrtx is licensed under the Apache License 2.0 (see [LICENSE](LICENSE)).

Before a contribution can be merged you need to agree to the [Contributor License Agreement](CLA.md). You keep your copyright; the agreement also lets the maintainer offer your contribution under other licence terms. To agree, add this line to every commit message, with the commit author's email:

```
CLA-Signed-off-by: Your Name <you@example.com>
```

The `cla` check on your pull request verifies it.
