### Fixed

- **Fresh handoff after a compaction** (change `handoff-refresh`): `handoff.md` is rewritten when the conversation resumes, so its open tasks, commit and uncommitted files are current; the Notes are kept. A `handoff.md` that cannot be read is no longer replaced.
