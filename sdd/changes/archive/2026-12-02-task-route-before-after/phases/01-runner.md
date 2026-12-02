# Phase runner compares two setups

Test: `go test ./telemetry/ ./scripts/telemetrybench/`

- [x] 1.1 `files=<dir>` on `--version`: checked when the flag is read, copied over `start/` for that version's runs keeping dot names and refusing non-regular files; `QRTX_REPO` dropped from run environments; usage text updated (D1). verify: tests for a dot file, a missing folder, a file, a symlink, no folder and a caller with `QRTX_REPO`, covers S2,S3
- [x] 1.2 Optional `utilization` key in `telemetry.Run`, written by `compareRuns` (D7). verify: a stand-in run with and without a reading, and `compare` on both, covers S4
- [x] 1.3 `telemetrybench routes --task <dir> --runs <file> [--runs <file>] --off <name> --on <name>`: needs no opt-in variable; resolves the store from the user settings without starting anything; takes slug and phase ids from the task; for each run reads the records of `<out>/<run>/work` (`<out>` being the runs file's folder) by project id (a routing-record reader tested on lines `LogRoute` wrote), the `Agent` calls and models in `stream.jsonl` and the stored session; prints store, usability, cost by model, attempts, retries, utilization and followed, stopped, not judged or the reason; exits non-zero for a run not followed or a missing folder (D5, D6). verify: stand-in tests for each case of S8 and S9, a missing phase, a retry and an empty session, covers S8,S9,S10,S11
- [x] 1.4 `docs/telemetry.md`: the `files=` key, the `utilization` key and the `routes` command, with what each does not show. verify: `go test ./...`
