### Changed

- **The desktop-app handoff is off unless `.sdd.yaml` sets `handoff_in_app: true`** (change `handoff-toggle`): `qrtx change handoff` prints only the prompt and the launch lines, with no `app` block and no steps, and the phase and ceiling rotation lines end "give the user the prompt it prints for a fresh session, and stop", as before `sessions-by-role`. Set `handoff_in_app: true` to get the steps that start the next session from the Claude desktop app. `--role build|validate` works either way.
