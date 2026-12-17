# Phase list_places op in the Kaneo plugin

- [x] 1.1 Add `OpListPlaces = "list_places"` and the `Place` result type to `src/core/tracker/issue.go` (re-exported in `src/core/tracker.go`, tested in `src/qrtx-kit/placer_test.go`), and route it in `src/qrtx-kit/provider.go` to an optional `Placer` interface so a plugin without it is never dispatched. verify: `go build ./src/...` and `go test ./src/qrtx-kit -run TestPlacerOptional`. covers S10
{: id="phase-01-task-1"}
- [x] 1.2 Teach the Kaneo `Init` (`src/qrtx-tracker-kaneo/provider/kaneo.go:104`) to accept an empty project, and make every op except `capabilities` and the new list op return the existing `invalid` error when the project is empty, with one guard in the dispatch (D8). verify: `go test ./src/qrtx-tracker-kaneo/provider -run TestEmptyProjectRefused`. covers S11
{: id="phase-01-task-2"}
- [x] 1.3 Add `GET /api/workspace` and `GET /api/project?workspaceId=` (with `includeArchived`) to `src/qrtx-tracker-kaneo/provider/fakeapi/fakeapi.go`, with a second workspace and an archived project, and a request log the tests can read. verify: `go test ./src/qrtx-tracker-kaneo/provider/fakeapi`.
{: id="phase-01-task-3"}
- [x] 1.4 Add the list in the new `src/qrtx-tracker-kaneo/provider/places.go` with tests in `src/qrtx-tracker-kaneo/provider/places_test.go` (workspaces, then their projects, archived left out, label `<workspace> / <project>`, detail `slug id`), declare the new op in the plugin's `Ops`, and describe it in `docs/tracker-protocol.md`. verify: `go test ./src/qrtx-tracker-kaneo/provider -run TestListPlaces`. covers S11
{: id="phase-01-task-4"}
