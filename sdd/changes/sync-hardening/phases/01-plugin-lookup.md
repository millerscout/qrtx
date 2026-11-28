# Phase plugin lookup and daemon PATH

- [ ] 0.1 Rebase this branch onto `main` once `sync-marks` is merged (D8), and re-run `go test ./...` before starting. verify: `git log --oneline origin/main` contains `Report each synced task once`, and the suite passes on the rebased branch.
{: id="phase-01-task-0"}
- [ ] 1.1 Add the package var `pluginDirs func() []string` (default: the unresolved, then the resolved, directory of `os.Executable()`) and `pluginPath(name)` in `tracker_exec.go`. It searches those directories (with `.exe` on Windows), then `exec.LookPath`. A miss returns `unavailable` naming every place searched. Use it in `execTracker.run` and in `cli/setup.go`'s plugin check. Do not change the daemon's `PATH`. Document in `docs/providers.md` that `token_command` tools still need `PATH`. Remove the `knownBug` guard from `TestPluginMinimalPath`. verify: `go test -tags e2e ./e2e/ -run TestPluginMinimalPath` passes, and `go test . -run TestPluginPath` (with `pluginDirs` stubbed) covers found in the directory, found on `PATH`, and the not-found message. covers S1
{: id="phase-01-task-1"}
