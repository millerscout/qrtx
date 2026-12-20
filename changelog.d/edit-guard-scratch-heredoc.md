### Fixed

- **Edit guard: no reminder for a scratch file passed as an argument** (change `edit-guard-scratch-heredoc`): the `sync edit-guard` hook no longer says a file was edited by script when a python heredoc writes to a temporary path given on its command line (`open(sys.argv[1], "w")`, also through a name bound once to `sys.argv[N]`), or when a heredoc's target uses a shell variable set to a temporary path earlier in the same command. Writes to any other path still get the reminder.
