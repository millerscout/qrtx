### Added

- **`handoff_close` closes the old Orca chat after a handoff** (change `handoff-closes-old-chat`): with `handoff_in_app: true` in Orca, the handoff steps closed the old chat only when the go-ahead named archiving, which no flow asks, so finished chats piled up. The new key `handoff_close` takes `always` (the default: close with `qrtx orca close-self` once the new session started, no question about archiving), `ask` (the old rule) or `never`. A session an Orca handoff starts is told to close itself the same way once its report is sent. Set it with `qrtx config set handoff_close ask`; run `qrtx update` so the installed skills agree.

### Fixed

- **A session that worked on two changes is named for neither** (change `handoff-closes-old-chat`): the context-size hook, `qrtx change compact` and the rotate hook took the change from the session's newest claim, so a root that had worked on several changes got handoff prompts for one of them, pointing at a builder's worktree. When a session's claims reach two active changes, none is named: the context line only asks to commit and continue in a fresh session, and no handoff is written. Run `qrtx change handoff --change <slug>` yourself in that case.
