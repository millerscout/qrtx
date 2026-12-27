### Changed

- **The sync daemon restarts itself after an update** (change `daemon-auto-stop`): when the qrtx a daemon was started from is replaced (`qrtx update` or `go install`), it hands over to the new one, keeping sessions, claims and the outbox. You do not need `qrtx sync stop`, also for this update: the first heartbeat or claim of the new qrtx in a repository replaces its old daemon. A changed `sync.tick` now applies without a restart, and `qrtx sync status` shows the daemon's version and program.
