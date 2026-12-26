### Fixed

- **Rotation no longer reads a doubled context after an advisor call** (change `context-last-iteration`): on such a request the transcript's top-level usage adds two passes together, so the hook could tell a session to hand off far too early, and a compaction could record the doubled size. qrtx now reads the last message pass. Run `qrtx update` to get the fix.
