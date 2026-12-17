# Phase list_places op in the Planka plugin

- [x] 1.1 Teach `Init` in `src/qrtx-tracker-planka/provider/planka.go` to accept an empty board, move the client build into a lazy `openClient(scope)`, add `Ready()` (the kit's existing guard, so every op but `capabilities` and `list_places` returns the existing `invalid` error when the board is empty), and make `Capabilities` report `Host` when no client exists and declare `tracker.OpListPlaces`. verify: `go test ./src/qrtx-tracker-planka/provider -run TestEmptyBoardRefused` (calls every declared op with no board and expects `invalid` and no request). covers S11
{: id="phase-01-task-1"}
- [x] 1.2 Add to `src/qrtx-tracker-planka/provider/fakeapi/fakeapi.go` a `GET /api/projects` answer (a branch in `handle` for a two-part path) with `AddProject` and `AddBoard`, a role per board for the key's user (editor, viewer, none), and one board the key cannot see; the answer follows the v2.3.1 shape (`items`, `included.boards`, `included.boardMemberships`). verify: `go test ./src/qrtx-tracker-planka/provider/fakeapi`.
{: id="phase-01-task-2"}
- [x] 1.3 Add `ListPlaces` in the new `src/qrtx-tracker-planka/provider/places.go` (one `GET /api/projects`, join boards to projects and memberships, label `<project> / <board>`, detail `<board id> <role>`, skip ids that are not all digits) with tests in `src/qrtx-tracker-planka/provider/places_test.go`, including a refused key (`auth`) and the zero-board answer. verify: `go test ./src/qrtx-tracker-planka/provider -run TestListPlaces`. covers S9,S10,S12
{: id="phase-01-task-3"}
