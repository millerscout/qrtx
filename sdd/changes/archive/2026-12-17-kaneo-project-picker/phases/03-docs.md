# Phase docs and changelog

- [x] 3.1 Replace "copy the project id from the URL" in `examples/kaneo/README.md` section 4 and `docs/providers.md` with the picker, keeping `--project <id>` for scripts, and say what the list needs (a key that can read the workspace). verify: `go test ./src/core -run TestDocsKaneoProjectPicker` (add the assertion beside `src/core/docs_kaneo_sso_test.go`'s existing checks, and run that file too).
{: id="phase-03-task-1"}
- [x] 3.2 Add a `changelog.d` entry as `changelog.d/README.md` describes, and archive the change on this branch with `/sdd-archive kaneo-project-picker`. verify: `qrtx change list` no longer lists the slug.
{: id="phase-03-task-2"}
