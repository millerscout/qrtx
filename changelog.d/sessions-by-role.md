### Changed

- **Handoffs start the next session inside the Claude desktop app** (change `sessions-by-role`): `qrtx change handoff` now prints the steps by which the agent starts the fresh session in the same checkout, moves it to top level and archives its own session, and takes `--role build|validate` so a phased change runs in a planning, a build and a validate session. Outside the app it prints what it printed before. The phase and ceiling rotation lines tell the agent to start the session when those steps are listed.
