### Changed

- **Rule 4 covers mass edits and renames** (change `edit-tool-mass-edits`): `sdd/constitution.md` and the `sdd-apply` skill now name a proper tool for each job: the Edit tool with `replace_all` for many occurrences in one file, `git mv` for renames, `gopls rename` or `gofmt -r` for a symbol across files, and an exact-pattern `sed` only as its own command with the diff read afterwards.
