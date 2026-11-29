```change
name: planka-fake-race
status: planning
packages: []
```

## Why

The Planka fake server encodes its response after releasing its lock, while another request can change the same card. The `race` CI job fails on it now and then, so unrelated pull requests need reruns. The fix encodes the response while the lock is held.

## User request

Fix the data race in the Planka fake server that makes the `race` job fail intermittently (`TestCreateRetry`).

## Acceptance

- `go test -race ./providers/planka/... -count=20` reports no data race.
- A response from the fake shows the data as it was when the request was handled, even if another request changes it before the response is sent.

## Requirements

- Q1 The fake SHALL read the stored objects of a response only while it holds `Mu`.
- Q2 Status codes, error bodies and the stalled create SHALL behave as before.

## Scenarios

- S1 (Q1) WHEN a create is stalled and another request renames the same card before the stall ends THEN the create response holds the original name.
- S2 (Q1) WHEN `TestCreateRetry` runs 20 times with `-race` THEN no data race is reported.
- S3 (Q2) WHEN the existing Planka tests run THEN they pass unedited.

## Decisions

- D1 `handle` encodes the response body to bytes before unlocking, then sleeps and writes the bytes. Rejected: holding the lock through the stall because the rename in S1 must be served while the create is stalled.
- D2 The encoding stays in `handle`. Rejected: returning copies from every route case because each new case could forget to copy.

## Risks

- Exported methods such as `Card` return pointers that a test could read while a request writes → no test in this change does so; named in Non-goals.

Deploy: n/a (test helper only; no released binary changes behaviour).

Rollback: n/a (nothing persists).

## Observed

- `providers/planka/fakeapi/fakeapi.go` `handle` calls `s.route`, unlocks `Mu`, sleeps for the stall, then calls `write`, which encodes pointers into `Cards`; the `PATCH cards` case of `route` writes those cards.
- `go test -race ./providers/planka -run TestCreateRetry -count=10` on `9aaad2d` → `WARNING: DATA RACE` between `write` in `handle` and a write in `route`; the run ends `FAIL`.
- `.github/workflows/ci.yml` runs the `race` job as `go test -race ./...` with `GORACE=atexit_sleep_ms=0`.
- New in this plan and not in the repository yet: the test `TestResponseSnapshot`.

## Assumptions

- The fake is used only by tests.

## Non-goals

- Making the pointers returned by `Card`, `AddCard`, `AddList` or `ListOfType` safe to read during requests.
- Changing the Planka provider.

## Tasks

- [x] 1.1 In `providers/planka/fakeapi/fakeapi.go`, encode the response under the lock, and add `TestResponseSnapshot` beside it, which fails before the change. verify: `go test ./providers/planka/... -count=1` covers S1,S3

## Validate

- [x] V1.1 `go test -race ./providers/planka/... -count=20` covers S1,S2,S3

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is written before the code changes, and is archived after apply.

## Review

- R1 [new Server] `providers/planka/fakeapi/fakeapi.go` `New` fills `Lists` without the lock → not a conflict because it runs before the server starts serving.
- R2 D1, `providers/planka/planka_test.go` `TestCreateRetry`: the test would pass with the lock held through the stall → D1 now rejects that for S1.
