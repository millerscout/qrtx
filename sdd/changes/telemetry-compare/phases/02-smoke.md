# Phase pipeline smoke test

- [ ] 2.1 Add `scripts/telemetrybench` with the opt-in variable, the preconditions (telemetry enabled, own receiver running), the new-directory rule, the utilization stop read from stream output, and a stand-in Claude written in Go for tests; tests clear `QRTX_TELEMETRY_BENCH` and use temporary settings and store directories. With the user's go-ahead, capture one stream output with its rate limit report as test data. verify: `go test ./scripts/telemetrybench -run 'TestOptIn|TestPreconditions|TestStop'` covers S12,S16,S17
{: id="phase-02-task-1"}
- [ ] 2.2 Add `smoke` with the plain, subagent, parallel, named change and optional advisor checks, using the matching of task 1.4 and waiting up to 30 seconds for each session. First capture a real subagent export and its result output with the user's go-ahead, and add both to test data with personal values removed. verify: `go test ./scripts/telemetrybench -run TestSmoke` covers S13,S14
{: id="phase-02-task-2"}
- [ ] 2.3 Document opting in, what it spends and what it leaves in the store in `docs/telemetry.md`, and say in `SECURITY.md` that the bench program runs Claude Code only when asked. verify: both files name `QRTX_TELEMETRY_BENCH`
{: id="phase-02-task-3"}
