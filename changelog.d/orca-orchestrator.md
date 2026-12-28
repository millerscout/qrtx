### Added

- `qrtx orchestrate` and the `qrtx-orchestrator` agent: with `orchestrator: on` (off by default), `qrtx orchestrate start` opens a chat in Orca that shows every change and starts their build and validate sessions, asking before each one unless you set `level auto --cap N`. `launch` holds the level, the cap and the duplicate checks, `wait` follows the sync daemon's events without polling Orca, and `status` lists every launch and refusal. See [docs/orca.md](docs/orca.md#orchestrate-sessions). Run `qrtx install` to get the agent file.
