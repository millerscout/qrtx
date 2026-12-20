### Added

- **Session rotation** (change `session-rotation`): when a Claude Code session's context passes `session_rotate_at` (default 100000 tokens; `off` to silence), the prompt hook tells the agent to hand off. `qrtx change handoff` writes `sdd/changes/<slug>/handoff.md` (open tasks, branch, commit, uncommitted files, Notes) and prints the prompt for a fresh session, with a launch line for the Orca CLI and for `claude` when found. `/sdd-apply` reads the handoff first; `qrtx change archive` removes it. Run `qrtx skills refresh` to get the new skill text.
