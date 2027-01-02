### Fixed

- **The sync daemon uses far less CPU while nothing changes** (change `sync-daemon-idle-cpu`): each tick of `qrtx sync serve` parsed the whole sync state and event log several times and scanned a project once for every live worktree. It now parses the state only after it changed, scans each project once per tick, and reads only the end of the event log. Events arrive as before.
- **A tracker that cannot be reached is asked again after `sync.interval`** (change `sync-daemon-idle-cpu`): the daemon retried a failed poll on every tick (5 seconds) and filled `sync.log` with the same error.
