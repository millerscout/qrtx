### Changed

- **Leaner slow tests** (change `leaner-slow-tests`): for contributors, `-short` now also skips the release-script tests (run `go test ./src/core -run '^TestRelease(Cut|Tag|Hand)'` when a script changes), and a test run of `src/core` or `src/core/cli` removes its temporary folders instead of leaving built binaries behind.
