# Phase picker in tracker setup

- [x] 2.1 In `src/core/cli/setup.go` move the kaneo auth questions (token env, OIDC and login flags, keyless) before the project question, building the binding once and patching its scopes after the project is known. verify: `go test ./src/core/cli -run 'TestSetup'` still passes with the existing keyless, OIDC and login tests.
{: id="phase-02-task-1"}
- [x] 2.2 Add `src/core/cli/setup_picker.go`: `pickPlace(stdout, places)` prints the numbered list (20 per page, `+N more`), filters on a typed line over label, slug and id, picks on a number, and returns on end of input. verify: `go test ./src/core/cli -run 'TestSetupPicker(List|Filter|Page|Empty)'`. covers S1,S2,S3,S4,S13
{: id="phase-02-task-2"}
- [x] 2.3 Add `listPlacesFor(plan)` in `src/core/cli/setup_places.go`: write the plan's binding with scope `*` into a 0600 temp dir, set `QRTX_CREDENTIALS`, `QRTX_OIDC` and `QRTX_LOGIN` for the call, run `list_places` through the exec tracker (`src/core/tracker_places.go`) with the url-only config, and always remove the dir (by defer and on `os.Interrupt`). verify: `go test ./src/core/cli -run 'TestSetupPickerRoutes|TestSetupPickerTempFiles'`. covers S5,S6,S12
{: id="phase-02-task-3"}
- [x] 2.4 Wire it into the kaneo case: only on a terminal, only without `--project`, only when capabilities declare `list_places`; on any failure print one reason line and fall back to the typed prompt. verify: `go test ./src/core/cli -run 'TestSetupPickerFallback|TestSetupPickerFlag'`. covers S7,S8,S9
{: id="phase-02-task-4"}
- [x] 2.5 Prove no other command sends `list_places`. verify: `go test ./src/core ./src/core/cli -run TestListPlacesNotSent`. covers S10
{: id="phase-02-task-5"}
