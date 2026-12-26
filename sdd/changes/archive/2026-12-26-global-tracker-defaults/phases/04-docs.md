# Phase Docs

- [x] 4.1 `docs/providers.md`: a section on `trackers.yaml` (path, keys, match rule, first-match order, opt-out with `backend: file`, where the place is kept, workspace scope, the `<owner>/<name>` project for a name already held, `--forget`, rollback, and that a plain `kaneo:` key in `identity.yaml` covers every project) beside the `credentials.yaml` section. verify: `grep -n 'trackers.yaml' docs/providers.md` shows the section
- [x] 4.2 `docs/tracker-protocol.md`: the `ensure_place` op, its arguments, result and errors. verify: `grep -n 'ensure_place' docs/tracker-protocol.md`
- [x] 4.3 `examples/kaneo/README.md`: the one-command global setup for the local server, and `changelog.d/global-tracker-defaults.md`. verify: both files name `--global`
