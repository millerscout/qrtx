### Changed

- `/sdd-propose` asks its fixed-choice questions (the next task to plan, the clarify question and, when plan mode did not run, the go-ahead) with `AskUserQuestion`, so they show as native buttons. In plan mode the `ExitPlanMode` approval is the go-ahead and no second question follows it. Where the host has no `AskUserQuestion`, the skill asks in prose. Run `qrtx install` to refresh the installed skill.
