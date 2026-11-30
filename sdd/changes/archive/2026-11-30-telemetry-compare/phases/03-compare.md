# Phase two-version comparison and verdict

- [x] 3.1 Add `compare` with the band, verdict and inconclusive rules of Q5 to Q7, text and `--json`, reading only. verify: `go test ./... -run TestTelemetryCompareVerdict` covers S6,S7,S8,S9,S10,S11
{: id="phase-03-task-1"}
- [x] 3.2 Write the small task with its hidden test under `scripts/telemetrybench/testdata/`, accept another task directory with `--task`, and add `run`: alternating versions with `--path` and `--settings`, calibration as a single version, one line per run appended when it finishes, ending started processes on interrupt. verify: `go test ./scripts/telemetrybench -run TestRun` covers S15,S18
{: id="phase-03-task-2"}
- [x] 3.3 Document the runs file, the rule, its limits and how another harness writes the file; add a CHANGELOG entry. verify: `docs/telemetry.md` shows one example line that `compare` accepts in a test
{: id="phase-03-task-3"}
