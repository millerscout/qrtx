# Phase docs

- [x] 4.1 Document switching backends in `docs/providers.md`:
  - the prompt, `--migrate` and `--migrate-scope`;
  - `tracker.previous`, `sdd/tracker-moves.jsonl`, and resuming a copy;
  - migrating from one clone only;
  - upgrading every clone first;
  - the bare-ref ban;
  - `setup file` and `--config`.

  Add a CHANGELOG entry under Unreleased. verify: `go test ./... -count=1` passes and `git status --short testdata/golden` is empty. covers S12
{: id="phase-04-task-1"}
