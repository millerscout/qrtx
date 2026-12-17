### Added

- **Pick the Planka board from a list** (change `planka-board-picker`): on a terminal, `qrtx tracker setup planka --url <url> --token-env <VAR>` without `--board` lists the boards your key can see as `project / board` lines with your role on each; type part of a name to narrow the list, then a number to pick. Run `qrtx plugin update` for the matching `qrtx-tracker-planka`. `--board <id>` still skips the list, and a list that cannot be fetched falls back to asking for the id.
