### Added

- **Orca project setup** (change `orca-project-setup`): `orca.yaml` makes a new Orca worktree of this repository build its own `bin/qrtx` (nothing is installed over your `qrtx`) and, when a workspace is removed with `orca worktree rm --run-hooks`, warns about uncommitted plans under `sdd/changes/`. `docs/orca.md` explains the Orca set-up, multi-repo task folders and why qrtx hooks are silent at a task root.
- **`qrtx workspace import-orca`** (change `orca-project-setup`): prints the member repositories of an Orca multi-repo task folder, read from its `.orca-task-folder.json`, as a portable YAML list (name, path, kind, remote) with no absolute path and no credential; `--out <file>` writes it outside the Orca folder.
