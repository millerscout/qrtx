# Phase 2: edge cases

- [x] 2.1 `cli/sync_scope_test.go`: cwd moves across worktrees and repositories (verify: `go test ./cli -run ScopeCwd`) covers S6,S7
- [x] 2.2 `cli/sync_scope_test.go`: `QRTX_REPO` routing (verify: `go test ./cli -run ScopeRepoEnv`) covers S8
- [x] 2.3 `cli/sync_scope_test.go`: own claim, release, expiry and end hidden through the exported session (verify: `go test ./cli -run ScopeOwn`) covers S9
