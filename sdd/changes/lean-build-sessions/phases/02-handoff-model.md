# Phase handoff model

- [x] 2.1 In `src/core/cli/handoff_test.go` add `TestHandoffDefaultModel`: with no `handoff_model` the text output, `--json`, each launch line and the in-app step name `claude-sonnet-5-6`; with `handoff_model: claude-sonnet-5-5` they name that id. Change the `def` constant at line 649 to the new id. verify: `go test ./src/core/cli -run '^TestHandoffDefaultModel$' -count=1` fails on the default case
- [x] 2.2 Set `DefaultHandoffModel` in `src/core/repoconfig.go` to `claude-sonnet-5-6`. covers S5. verify: `go test ./src/core/cli -run '^TestHandoffDefaultModel$' -count=1` passes
- [x] 2.3 Replace the default id in `README.md:65`, `docs/config.md:22` and `docs/sync.md:102`, and add a `Changed` line to `CHANGELOG.md`; leave `CHANGELOG.md:25`, `scripts/telemetrybench/captured_test.go` and `src/qrtx-telemetry/testdata/` as they are. verify: `grep -rn 'claude-sonnet-5-5' README.md docs src/core` prints only the set-value case of `handoff_test.go`
