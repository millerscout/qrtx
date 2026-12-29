## Tasks

- [x] 1.1 On the installed Orca, send with the `orca_session_id:` form to an idle scratch chat and to a closed one, before any code (verify: manual: the idle chat answers and `orca agent wait` exits 0; a send to a chat closed by `close-self` reopens it, accepted by the user; an unknown ID exits non-zero)
  {: nodiff}
- [x] 1.2 In `src/core/handoff.go` add the Orca delegate steps and child brief, used for `delegate` except a chain build; `handoffOrcaSteps` takes the root ID; without `--delegate` add the child-skips and waiting-root lines and replace the no-relay line. Update `src/core/handoff_orca_close_test.go` and add cases for S1 to S10, S12 to S14 in `src/core/handoff_orca_report_test.go` (verify: `go test ./src/core -run 'Handoff'`)
- [x] 1.3 Update `src/core/cli/handoff_test.go`, `src/core/cli/handoff_nosteps_test.go` and `src/core/cli/handoff_chain_test.go`, the `handoff_close` help in `src/core/config_options.go` and the comments in `src/core/repoconfig.go` (verify: `go test ./src/core/cli -run 'Handoff'`)
- [x] 1.4 Rewrite the Orca sentences in the sdd-apply and sdd-propose handoff references and sdd-archive step 5, and update the pinned sentences and hashes in `src/core/skills/skills_test.go` and `src/core/skills/startsession_test.go`; covers S11 (verify: `go test ./src/core/skills`)
- [x] 1.5 Update `docs/orca.md`, `docs/sync.md`, `docs/config.md` and add `changelog.d/orca-report-to-root.md`; covers S11 (verify: `go test ./src/core -run 'TestOrcaDocs'`)
