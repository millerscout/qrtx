# Phase argv-paths

- [x] 1.1 Add the S1 to S4 and S6 to S8 commands to the hit and miss tables of `TestScriptedEdit` in `src/core/cli/editguard_test.go`, and one S1 hook case to `TestEditGuardHook`. verify: `go test ./src/core/cli -run 'TestScriptedEdit|TestEditGuardHook' -count=1` fails on the new miss cases, covers S1,S2,S3,S4,S6,S7,S8
- [x] 1.2 In `scriptedEdit` of `src/core/cli/sync.go`, expand variables assigned in the command (D2) in both branches, map each `sys.argv[N]` write target, directly or through one bound name (D1, D4), to the Nth argument of the python command line, and judge it with `tempPath` beside the literal paths; an unknown target is a hit. verify: `go test ./src/core/cli -run 'TestScriptedEdit|TestEditGuardHook' -count=1` passes, covers S1,S2,S3,S4,S5,S6,S7,S8
- [x] 1.3 Add `changelog.d/edit-guard-scratch-heredoc.md` under `### Fixed`, run `qrtx change finish-apply`, archive, run `qrtx change sync-base` and commit. verify: `git status --short` prints nothing
