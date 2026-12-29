### Changed

- **Only you close the root chat** (change `keep-root-chat`): in Orca no printed step, launch prompt or skill asks the chat you planned in, or the chat that replaced it, to close itself, under any `handoff_close` value; run `qrtx change cleanup <slug>` when you are done with it. Replaced chats, checked children and workers close as before, and the sessions `change chain` starts are told in their own prompt when to close. Run `qrtx update` to refresh the skills.
