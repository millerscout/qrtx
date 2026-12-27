### Added

- **One command cleans up after a merge** (change `session-flow-fixes`): `qrtx change cleanup <slug>` lands the card, releases the claims and removes the merged worktree and local branch, and refuses when work could be lost.

### Fixed

- **The hooks name the change the session works on** (change `session-flow-fixes`): the rotation and compaction hooks take the change from the session's claims, also in another worktree, and no longer tell a session to hand off a leftover or another session's change.
- **The compaction point follows real compactions** (change `session-flow-fixes`): qrtx now learns it from the size Claude Code reports for a finished automatic compaction, and ignores compactions of idle sessions. Sessions are no longer told to hand off too early because of a size learned from a summary prepared ahead of time or after an idle gap. The sizes learned before are not used: the point is 367000 until the next compaction.
