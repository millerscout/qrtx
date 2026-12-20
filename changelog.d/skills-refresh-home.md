### Changed

- **The home directory is no project for `skills refresh`, `init` and `skills install`** (change `skills-refresh-home`): in a directory whose `.claude/skills` is the global Claude Code skills directory, `qrtx skills refresh` prints one line naming `qrtx update` and exits 0, and `qrtx init` and `qrtx skills install` without `--dir` exit non-zero naming `qrtx install`. None of them writes anything there, and the "run: qrtx skills refresh" note is no longer printed there. `skills install --dir <path>` and `--hooks --global` are unchanged.
