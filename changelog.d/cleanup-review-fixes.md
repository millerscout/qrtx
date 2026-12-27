### Fixed

- **`change cleanup` could delete unmerged work** (change `session-flow-fixes`): in v0.11.78, `qrtx change cleanup` could delete a local branch whose last commit took already merged work out again (a stacked branch, or a hotfix that reached the default branch first). It now refuses. To get such a branch back, run the `git branch <name> <commit>` line that cleanup printed.
- **A moved or unmounted worktree** (change `session-flow-fixes`): cleanup unregistered it as already gone. It now refuses and names `git worktree repair` and `git worktree prune`, also for a folder deleted by hand.
- **A card that another worktree's change links** (change `session-flow-fixes`): cleanup closed it. It now leaves it open.
- **A removal that fails partway** (change `session-flow-fixes`): cleanup now names the folder left behind.
- **A branch that is a symbolic ref** (change `session-flow-fixes`): cleanup deleted the branch it points at. It now refuses.
- **Hooks waiting on the tracker** (change `session-flow-fixes`): a prompt or edit could start tracker plugins several times and wait as long as `tracker.timeout`. Most now start none, the rest wait at most about 3 seconds, and a hook never creates a tracker project.
