# Phase Arrow-key widget

- [x] 1.1 Add `golang.org/x/term` to `go.mod` and `go.sum` and make `golang.org/x/text` (for `golang.org/x/text/width`) a direct dependency; the `go` line and `golang.org/x/sys` stay. verify: `go mod verify` and `git diff go.mod`
- [x] 1.2 New `src/core/cli/widget.go`: key decoder, list and text state machine with scroll and filter, renderer cut to the width, control characters stripped; `src/core/cli/widget_test.go`; covers S2,S3. verify: `go test ./src/core/cli -run Widget -count=1`
- [x] 1.3 New `src/core/cli/widget_term.go` (`!windows`) and `src/core/cli/widget_windows.go`: capability check, raw mode for one question through `promptReader`, restore on return, panic and signal; covers S1,S12,S13. Keep the module files `go.mod` and `go.sum` tidy. verify: `go test ./src/core/cli -run Widget -count=1` and `GOOS=windows go build ./src/core/cli`
