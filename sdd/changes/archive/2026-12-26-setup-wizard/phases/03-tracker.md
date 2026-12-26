# Phase Tracker setup lists

- [x] 3.1 `src/core/cli/setup.go`, `src/core/cli/setup_places.go`: `need` uses the text field, and the project and board picker the filterable list instead of `pickPlace`, on a capable terminal; covers S3,S10. verify: `go test ./src/core/cli -run 'Wizard|Picker' -count=1`
- [x] 3.2 `src/core/cli/tracker.go` opens the backend list when none is given and counts the OIDC and login flags as value flags; back replays the answer log in `src/core/cli/setup.go`, keeping the place list from `src/core/cli/setup_places.go`; covers S9,S10. verify: `go test ./src/core/cli -run 'Wizard|Setup' -count=1`
- [x] 3.3 One confirm and choose helper replaces the raw questions in `src/core/cli/setup.go`, `src/core/cli/setup_google.go` and `src/core/cli/login.go`, asked before the first write; covers S11,S18. verify: `go test ./src/core/cli -run 'Wizard|Setup|Login' -count=1`
- [x] 3.4 `docs/config.md`, `docs/providers.md`, `README.md`, `changelog.d/setup-wizard.md` describe the wizard, `config edit` and `QRTX_PLAIN`. verify: `grep -l QRTX_PLAIN docs/config.md changelog.d/setup-wizard.md`
