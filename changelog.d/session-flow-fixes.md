### Added

- **One command cleans up after a merge** (change `session-flow-fixes`): `qrtx change cleanup <slug>` lands the card, releases the claims and removes the merged worktree and local branch, and refuses when work could be lost.
- **The go-ahead names the GitHub account** (change `session-flow-fixes`): set `pr_account` (`qrtx config set pr_account <login>`) and the skills name that login in the go-ahead and run each `gh` write with its token, without switching the active account. Run `qrtx update` to get the skills.

### Fixed

- **A child session reports only when it is finished** (change `session-flow-fixes`): the apply skill and the brief of a child tell it to wait for a long run or a reviewer inside its turn, and to end the turn only with a report or a question.
- **The hooks name the change the session works on** (change `session-flow-fixes`): the rotation and compaction hooks take the change from the session's claims, also in another worktree, and no longer tell a session to hand off a leftover or another session's change.
- **The compaction point follows real compactions** (change `session-flow-fixes`): qrtx now learns it from the size Claude Code reports for a finished automatic compaction, and ignores compactions of idle sessions. Sessions are no longer told to hand off too early because of a size learned from a summary prepared ahead of time or after an idle gap. The sizes learned before are not used: the point is 367000 until the next compaction.
