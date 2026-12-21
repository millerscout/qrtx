### Changed

- **`qrtx update` handles a partial global install** (change `update-partial-install`): an install whose files are all there but whose manifest is missing or short is recorded and refreshed as complete, and anything it restores is named (`global install: restored <item>`). A partial install (hooks only, skills only) gains no part, but its untouched older skills are refreshed and one line names what is held, what is missing and `run: qrtx install`. A plugin recorded in `plugins.json` whose binary is gone is named with `run: qrtx plugin install <name>`.
