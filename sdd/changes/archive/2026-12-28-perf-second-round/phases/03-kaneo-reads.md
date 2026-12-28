# Phase 3: Kaneo reads together

- [x] 3.1 `src/qrtx-tracker-kaneo/provider`: keep `permissionTransport`'s missing permissions per method and path under a mutex, then send the independent reads of `load` and `ListIssuesPage` together, returning errors in the old order. Files: `src/qrtx-tracker-kaneo/provider/kaneo.go`, `src/qrtx-tracker-kaneo/provider/model.go`, `src/qrtx-tracker-kaneo/provider/together_test.go`. covers S4,S5. verify: `go test -race ./src/qrtx-tracker-kaneo/... -count=1`
- [x] 3.2 Time `tracker get` and `tracker list` against the real server, before and after, several runs each; drop 3.1's concurrency where it is worse. verify: `manual:` figures written under Observed
