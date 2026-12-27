### Changed

- **Only the root of a change starts sessions** (change `root-starts-phases`): with `handoff_in_app: true`, a session that another session started to build or validate a change no longer starts, moves or archives sessions. It reports to the root and stops after its phase; the root checks the work and starts the next session. Run `qrtx update` so the binary and the installed skills agree.
