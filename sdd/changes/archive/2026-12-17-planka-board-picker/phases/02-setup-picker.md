# Phase shared picker and Planka setup

- [x] 2.1 Generalise `pickKaneoProject` and `listKaneoPlaces` in `src/core/cli/setup_places.go` into `pickFromSource` and `listPlaces` taking a `placeSource` (backend name, noun, token prompt, keyless allowed, older-plugin marker), keeping the two Kaneo names as thin wrappers so the Kaneo case in `src/core/cli/setup.go` and its tests are unchanged. verify: `go test ./src/core/cli -run 'TestSetupPicker|TestListPlacesNotSent'` (the Kaneo tests, unmodified). covers S13
{: id="phase-02-task-1"}
- [x] 2.2 In the Planka case of `planSetup` in `src/core/cli/setup.go`, call `pickFromSource` with the Planka source when `--board` is empty and `isTerminal()`, then fall back to `need("--board", …)`; keep the digits check after the pick. verify: `go test ./src/core/cli -run 'TestSetupPlankaPickerList'`. covers S1,S6,S7
{: id="phase-02-task-2"}
- [x] 2.3 Add `src/core/cli/setup_picker_planka_test.go` with a Planka rig (the Planka fake, the Planka plugin on PATH, a per-test `TMPDIR`) and the tests `TestSetupPlankaPickerList`, `Filter`, `Skip`, `Routes` (OIDC helper and unlogged login: refused with core's reason, real files untouched), `TempFiles`, `Fallback`, `Flag` and `OldPlugin`, each driving `promptIn` through the shared `terminalIn`. verify: `go test ./src/core/cli -run TestSetupPlankaPicker`. covers S1,S2,S3,S4,S5,S6,S7,S8,S9
{: id="phase-02-task-3"}
