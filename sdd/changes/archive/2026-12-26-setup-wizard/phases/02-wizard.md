# Phase Wizard for init and config

- [x] 2.1 `src/core/config_options.go`: apply several sets and unsets to the bytes and replace the file once; test in `src/core/config_values_test.go`; covers S8. verify: `go test ./src/core -run ConfigOption -count=1`
- [x] 2.2 New `src/core/cli/wizard.go` and `src/core/cli/wizard_test.go`: answer log with back, and summary; option steps per S7; covers S4,S5,S7,S15,S16,S17. verify: `go test ./src/core/cli -run Wizard -count=1`
- [x] 2.3 `src/core/cli/setup.go` `runInit`: on a capable terminal run the wizard before any write, with the backend step of S6; otherwise unchanged; covers S5,S6,S14. verify: `go test ./src/core/cli -run 'Wizard|Init' -count=1`
- [x] 2.4 `src/core/cli/config.go` `edit`, and in `src/core/cli/cli.go` its usage text and an `initUsage` that describes the wizard; covers S8. verify: `go test ./src/core/cli -run 'Config|Wizard|Help' -count=1`
