### Fixed

- **`qrtx update` no longer treats a remembered home directory as a project** (change `home-not-remembered`): a root whose `.claude/skills` is the global Claude Code skills directory is taken off the remembered list by the next `qrtx update` (one line says so; `--all --dry-run` says it would be), is not counted among the projects that are behind, and is not remembered again. Naming it (`qrtx update <home>`) is a failure with nothing written under it.
