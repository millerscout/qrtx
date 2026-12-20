# Phase quoted

- [x] 1.1 Add S1 to S7 as miss rows (S1, S2, S4, S7 later message) and hit rows (S3, S5, S6) in `TestScriptedEdit` in `src/core/cli/editguard_test.go`, and one chained commit-message case to `TestEditGuardHook`. verify: `go test ./src/core/cli -run 'TestScriptedEdit|TestEditGuardHook' -count=1` fails on the new miss cases, covers S1,S2,S3,S4,S5,S6,S7
- [x] 1.2 Add `quotedMessagesRemoved` to `src/core/cli/sync.go` (D1 to D4) and call it first in `scriptedEdit`. verify: `go test ./src/core/cli -run 'TestScriptedEdit|TestEditGuardHook' -count=1` passes, covers S1,S2,S3,S4,S5,S6,S7
- [x] 1.3 Add `changelog.d/edit-guard-quoted-message.md` under `### Fixed`. verify: `go test ./src/core -run Changelog -count=1` passes, covers S1
- [x] 1.4 Run the whole `go test ./src/core/cli -count=1` in the background with `/Users/aurora/go/bin` off PATH, run `qrtx change finish-apply`, archive, sync the base and commit, each as its own command. verify: `git status --short` prints nothing, covers S1
