# Phase receiver stop

- [ ] 1.1 Add a test that stops a started receiver 200 times and a test where the receiver closes the connection without a reply; both fail on the current code. verify: `go test ./telemetry/ -run 'TestStopRepeated|TestStopDroppedReply' -count=1` fails before 1.2 and 1.3. covers S1,S2
{: id="phase-01-task-1"}
- [ ] 1.2 In `telemetry/receiver.go`, flush the `200` reply, then stop with `srv.Shutdown` under a one-second timeout, falling back to `srv.Close`. verify: `go test ./telemetry/ -run TestStopRepeated -count=1`. covers S1
{: id="phase-01-task-2"}
- [ ] 1.3 In `telemetry/process.go`, treat EOF or a reset from the shutdown request as sent and continue to the probe loop. verify: `go test ./telemetry/ -run TestStopDroppedReply -count=1`. covers S2
{: id="phase-01-task-3"}
- [ ] 1.4 Keep tests for the wrong token and the receiver that stays up. verify: `go test ./telemetry/ -run 'TestStopWrongToken|TestStopStillRunning' -count=1`. covers S3,S4
{: id="phase-01-task-4"}
