```change
name: telemetry-stop-and-fuzz
status: planning
packages: []
```

## Why

Main CI on the v0.10.0 release commit failed one job, and the PR run for the same commit failed the `fuzz` job. Neither comes from the release. Two real defects: `qrtx telemetry stop` can report an error although the receiver stops, because the receiver closes its own connection while the reply is still being sent; and `setManifestIssues` can write a change manifest that `ParseChangeMarkdown` then rejects, which the fuzz target `FuzzSetManifestIssues` finds within a minute. Both ship as v0.10.1.

## User request

"Plan the v0.10.1 fix also fix fuzz in the ci" (2026-12-01), after the v0.10.0 main run failed `TestTelemetryStatus` and an earlier main run failed `TestTelemetryStart`.

## Acceptance

- **Stop is reliable:** `qrtx telemetry stop` succeeds whenever the receiver stops, however the connection ends; the telemetry tests that call it pass on every run, not on most.
- **Stop stays honest:** a wrong token is still refused, and a receiver that is still running after the request is still reported.
- **No broken manifest:** editing a change's `issues:` never leaves a manifest `qrtx` cannot read back.
- **Fuzz job green:** the `fuzz` job of `ci.yml` passes, and the input CI found stays in the repository as a regression case.

## Requirements

- Q1 The receiver SHALL deliver its reply to an authorized shutdown request before it closes the connection.
- Q2 `telemetry.Stop` SHALL treat a connection that ends after it sent the shutdown request as a stop request that went through, and SHALL still report success only when the receiver no longer answers.
- Q3 The shutdown path SHALL keep refusing a request without the stored token and SHALL keep reporting a receiver that is still running after the wait.
- Q4 `setManifestIssues` SHALL return an error and no text when its result would not parse as a change manifest, and SHALL return the same text as before for every input whose result parses.
- Q5 The `fuzz` job SHALL pass, with the crasher that failed it kept in `testdata/fuzz/`.

## Scenarios

- S1 (Q1) WHEN a test starts a receiver and stops it with `telemetry.Stop` 200 times in a loop THEN every call returns `stopped` with no error and the receiver no longer answers afterwards.
- S2 (Q2) WHEN the receiver closes the connection without a reply after reading the shutdown request THEN `Stop` waits for the receiver to go away and returns stopped.
- S3 (Q3) WHEN the shutdown request carries a wrong token THEN the answer is 403 and the receiver keeps running.
- S4 (Q3) WHEN the receiver stays up after an accepted shutdown request THEN `Stop` returns the error `stop: the receiver is still running` after its wait.
- S5 (Q4) WHEN the change block ends in a form feed, as in the crasher "```changename: 0\f\n```", and a ref is set THEN `setManifestIssues` returns an error and the caller's file is unchanged, or returns text that parses with that ref.
- S6 (Q4) WHEN the block is an ordinary change manifest THEN the output equals the output before this change, checked by the existing `TestSetManifestIssues` cases and every file under `testdata/fuzz/FuzzSetManifestIssues`.
- S7 (Q5) WHEN `go test -run '^$' -fuzz '^FuzzSetManifestIssues$' -fuzztime 100s .` is run THEN it ends without a failing input.

## Decisions

- D1 The handler flushes the reply, then stops the server with `srv.Shutdown` under a short timeout and falls back to `srv.Close`. Rejected: keep `srv.Close` and only retry in the client, because the receiver would still cut off its own reply, and any other client of `/shutdown` would see the same error.
- D2 `Stop` also accepts a dropped connection (EOF or reset) after sending the request, then relies on the probe loop it already has. Rejected: trusting the dropped connection as success, because only the probe shows the receiver is gone (S4).
- D3 `setManifestIssues` re-parses its own result and refuses a result that fails. Rejected: only skipping control characters in the fuzz test, because the product would still write a manifest `qrtx` cannot read, and the user would see a broken change file.
- D4 The crasher stays as a seed file under `testdata/fuzz/FuzzSetManifestIssues/`, the way Go stores one. Rejected: leaving it only in the CI artifact, because it expires and a green run would then prove nothing.
- D5 `TestTrackerArchive/failing_tracker_never_blocks_archive` failed once on `ubuntu 1.24, cgo 1` (run 46738542826, 7.6s) and passed on the same code in later runs; it is not planned here. Rejected: planning a fix without its failure message, because the log shows only `FAIL`.

## Risks

- The graceful shutdown waits on a slow client → the timeout falls back to `srv.Close`, so `Stop` still ends within its existing wait (S2, S4).
- The re-parse refuses an input that used to be written and was valid → S6 compares the output with the old output on every kept corpus file and the existing cases.

Deploy: n/a (a receiver started by v0.10.0 keeps its old stop code until restarted; the new client works against it through D2).

Rollback: n/a (no stored data changes; revert the commit).

## Observed

- `telemetry/receiver.go:206` writes `200` for `POST /shutdown` and runs `go stop()` at once; `telemetry/receiver.go:298` sets stop to `srv.Close()`, which closes open connections, including the one still sending the reply.
- `telemetry/process.go:123` sends the request with `client` (1s timeout, keep-alives off) and returns the error from `client.Do`; the probe loop below it waits for the receiver to go away.
- Main CI run 46770958553 (commit bbd78bb): `test (ubuntu-latest, go 1.24.x, cgo 0)` failed with `telemetry_test.go:225: Post "http://127.0.0.1:44741/shutdown": EOF` in `TestTelemetryStatus`; the other 11 jobs passed.
- Main CI run 46741935737 (commit 35dea9c), attempt 1: `test (macos-latest, go stable, cgo 1)` failed `TestTelemetryStart` with `telemetry_test.go:307: after one stop: running`; the rerun passed.
- PR run 46770907931: job `fuzz` failed `FuzzSetManifestIssues` with `fuzz_test.go:66: output no longer parses: fuzz: invalid change yaml: yaml: control characters are not allowed`.
- Reproduced locally with `go test -run '^$' -fuzz '^FuzzSetManifestIssues$' -fuzztime 100s .` (fails after 26s); the input is text "```changename: 0\f\n```" with ref "0", and the output is "```changename: 0\nissues: [\"0\"]\n```" plus the form feed. A 20s run earlier passed, so the failure depends on how long the fuzzer runs.
- Refs holding `\x01`, `\x7f`, `\u0085`, ` ` or a tab are written and read back correctly, so the ref is not the cause; the text around the block is.
- `manifest_issues.go:17` trims the block with `strings.TrimSpace` before parsing, and inserts at `base+len(body)` or after the last line, so trailing whitespace such as `\f` ends up beside the new line instead of at the edge.

## Assumptions

- A form feed in a change block is rare in real use, so refusing it is acceptable (D3).
- The two telemetry failures share one cause: both end in the receiver closing a connection that was still replying (D1, D2).

## Non-goals

- The `TestTrackerArchive` flake (D5), the macOS-only timing of other tests, and any change to the telemetry receiver beyond its shutdown.

## Deferred

- A planned look at `TestTrackerArchive/failing_tracker_never_blocks_archive` once it fails again with its message visible.

## Tasks

### Phase receiver stop
{: id="phase-01" status="accepted" file="phases/01-stop.md"}

### Phase manifest edit and fuzz
{: id="phase-02" status="accepted" file="phases/02-fuzz.md"}

## Validate

- [ ] V1.1 `go test ./telemetry/ ./cli/ -run 'TestTelemetry|TestStop' -count=20` covers S1,S2,S3,S4
- [ ] V1.2 `go test . -run 'TestSetManifestIssues|FuzzSetManifestIssues' -count=1` covers S5,S6
- [ ] V1.3 `go test -run '^$' -fuzz '^FuzzSetManifestIssues$' -fuzztime 100s .` covers S7
- [ ] V1.4 `go test ./... -count=1` and `CGO_ENABLED=0 go test ./... -count=1` pass

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned under `sdd/changes/telemetry-stop-and-fuzz/` and each task cites its scenarios.

## Review

- R1 D1 the rejected reason named doctor probes as readers of the shutdown reply, and the code cited has none → reworded to say any client of `/shutdown` sees the error.
- R2 S1 said `qrtx telemetry stop` run 200 times against one receiver, which can only stop it once → reworded to start and stop 200 times in a test loop.
- R3 Q4, S5 the form feed case allows an error or a parsing result → not a conflict because both leave no unreadable manifest, and D3 picks the error.
- R4 packet the packet listed no mechanical hints, and the reading was done by the plan's author against the cited code rather than a reader with fresh context → not a conflict because no hint was left unanswered; a fresh reader can still run the packet before apply.
