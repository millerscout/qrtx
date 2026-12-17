# Phase docs and changelog

- [x] 3.1 Describe the Planka picker in `docs/providers.md` (the Planka section and the setup example) and `examples/planka/README.md` section 4, and widen `docs/tracker-protocol.md` so `list_places` is not described as Kaneo-only; add `TestDocsPlankaBoardPicker` to `src/core/docs_kaneo_sso_test.go`. verify: `go test ./src/core -run TestDocsPlankaBoardPicker`. covers S1
{: id="phase-03-task-1"}
- [x] 3.2 Add the "Added" fragment `changelog.d/planka-board-picker.md`. verify: `bash scripts/changelog-collect.sh --check`.
{: id="phase-03-task-2"}
- [x] 3.3 Run `qrtx change finish-apply --change planka-board-picker`, then `/sdd-archive planka-board-picker` on this branch, commit the archive move, and run `qrtx change sync-base`. verify: `qrtx change finish-apply` exits 0.
{: id="phase-03-task-3"}
