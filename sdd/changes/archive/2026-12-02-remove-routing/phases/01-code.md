# Phase remove the code

Test: `go test ./...`

- [x] 1.1 Delete `route.go`, `route_test.go`, `cli/route.go` and `cli/route_test.go`, and the `route` and `route-log` cases in `cli/cli.go` with their usage text. verify: `go build ./...`, then a test that `change route` and `change route-log` fail with `unknown change subcommand`, covers S1
- [x] 1.2 Remove `Routing` from `repoconfig.go`, `Tier` from `roadmapPhase` and its parsing and rendering in `roadmap.go`, and `route-log` from `recorded` in `cli/telemetry.go`. verify: tests that a `routing:` block (valid, empty, malformed) and `tier=` attributes leave `change status`, `change verify` and `change finish-apply` unchanged, covers S2,S3
- [x] 1.3 Delete `telemetry/routing.go` and `AppendRouting` in `telemetry/store.go`; keep `sourceRouting` only for `purge`, with its comment saying so. verify: a test that purge deletes a `routing-<date>.jsonl` and report and status ignore it, covers S4
- [x] 1.4 Remove the routing words from `doc.go`. verify: `go vet ./... && GOOS=windows go vet ./...`
