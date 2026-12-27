### Fixed

- **Plugin and update lock race** (change `plugin-lock-race`): two runs that found the same stale lock could both take it, and one plugin then went missing from `plugins.json`. A stale lock is now removed only if it is still stale at the moment of removal. A small `<lock>.guard` file stays next to each lock.
