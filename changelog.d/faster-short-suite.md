### Changed

- **Faster local test run** (change `faster-short-suite`): `go run ./scripts/shorttest` runs the tests of `go test -short ./...` with `src/core` and `src/core/cli` split over several processes. On macOS the tests of both packages call the real git instead of the slower `/usr/bin/git` wrapper. Nothing changes in the `qrtx` binary.
