### Fixed

- **The `race` job on `main` no longer times out** (change `race-job-timeout`): `go test -race ./...` ran past Go's ten minute limit in `src/core` and `src/core/cli` since the animated diagram images arrived, which failed `ci` on every push to `main` and so stopped `release-tag` from tagging. The `race` job now has a 30 minute limit, and tests that only do heavy single-goroutine work (image encoding, sqlite churn, a long copy loop) skip themselves under `-race`; the same tests still run without it on every pull request.
