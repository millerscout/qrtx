### Fixed

- **A build under way is not moved** (change `move-keeps-build`): `qrtx workspace move` now also refuses while a task claim of the change is live, the caller's own included, or a file its tasks name has uncommitted or unmerged edits in the folder, and only one move of a change runs at a time. The refusal names what it saw and how to go on; `qrtx change handoff --change <slug> --delegate --here` still builds in the folder.
