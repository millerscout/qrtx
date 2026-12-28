### Added

- **Peer names in `sync status` and claim refusals** (change `sync-status-peer-names`): a session id is now followed by the name Claude Code gives that session, for example `claim demo/2.1  by 375c1042-… (leben-ab)`, so an agent can pass it to `SendMessage`. `--json` adds `name` (sessions) and `peer` (claims); a name shared by two running sessions is marked. Where Claude Code's session files are missing, the output is unchanged.
