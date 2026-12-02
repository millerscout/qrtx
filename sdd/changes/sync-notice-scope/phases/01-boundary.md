# Phase 1: repository boundary and content

- [x] 1.1 `sync_scope_test.go`: `TestScopeSharedNotices` (verify: `go test . -run ScopeShared`; fails with `--git-dir`) covers S1
- [x] 1.2 `sync_scope_test.go`: `TestScopeUnrelatedRepos` (verify: `go test . -run ScopeUnrelated`; fails with one shared state dir) covers S3
- [x] 1.3 `sync_scope_test.go`: `TestScopeNoticeContent` (verify: `go test . -run ScopeNotice`; fails when the issue body joins `Detail`) covers S5
- [x] 1.4 `e2e/scope_test.go`: `TestScopeNoticesCrossWorktrees`, `TestScopeOtherRepoSilent` (verify: `go test -tags e2e ./e2e/ -run '^TestScope'`) covers S2,S4
