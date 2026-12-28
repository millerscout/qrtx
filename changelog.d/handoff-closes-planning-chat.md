### Fixed

- **A planning chat that started the next session in Orca stayed open** (change `handoff-closes-planning-chat`): the `sdd-propose` handoff reference never named `handoff_close` and kept the planning chat open as the build session's parent, so a chat that wrote a handoff and started the next session did not close, with no phases or with them. Inside Orca it now follows `handoff_close` like `sdd-apply`: `always` (the default) closes it with `qrtx orca close-self` once the new session has started, with no question about archiving. Run `qrtx update` so the installed skills agree.
