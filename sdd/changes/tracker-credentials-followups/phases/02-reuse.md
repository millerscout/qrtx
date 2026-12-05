# Phase reuse

- [x] 2.1 In `tracker_exec.go` add a mutex-guarded in-memory map keyed by host and scope holding the minted `AdapterCredential` and the earlier `exp` of its token and gateway identity; `execTracker.mint` returns the entry while that `exp` is more than 60 seconds ahead and stores a new one only when both have a numeric `exp` (`mintCredential` in `tracker_oidc.go` returns the `exp` it read and stays free of the map). verify: `go test . -run TestOIDCReuse` (new, in `tracker_oidc_test.go`, a counting fake helper) covers one helper run for two operations with the same token, no file holding the token under the temp and config directories, and a fresh mint at 30 seconds left, with no `exp`, and for a second host or scope. covers S3,S4,S5
{: id="phase-02-task-1"}
- [x] 2.2 In `run` (`tracker_exec.go`) make the `retry_credential` replay call `mint` with `fresh` set, which skips and then overwrites the map entry, and drop the entry on any `auth` error of a run that carried a cached credential. verify: `go test . -run TestOIDCReuseRetry` (new, in `tracker_oidc_test.go`) covers the helper running again with an hour left, the replay carrying the new token, the next operation reusing it, and a plain `auth` error making the next operation mint again. covers S6,S15
{: id="phase-02-task-2"}
- [ ] 2.3 Add `resetTokenCache` in `tracker_helper_test.go` and call it from every test that mints, so no test sees another's token. verify: `go test . -run 'TestOIDC|TestTrackerOIDC' -count=1` passes. covers S3
{: id="phase-02-task-3"}
