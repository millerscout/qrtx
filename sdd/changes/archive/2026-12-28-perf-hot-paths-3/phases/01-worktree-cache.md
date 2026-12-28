# Phase 1: worktree cache (kaneo:gqu3gb66was5f9gvvkmm6i12)

- [x] 1.1 `src/core/worktree_cache.go` and `src/core/sync_watch.go`: add `worktreesOfCached` (fingerprint of main HEAD, `worktrees/` and each linked worktree's HEAD, gitdir and lock; fall back to git when unreadable) and use it in `watchRoot`. covers S1,S2,S3,S4. verify: `go test ./src/core/ -run 'TestWorktreesOfCached' -count=1`
- [x] 1.2 `src/core/worktree_cache_test.go`: test one git call for three unchanged ticks, and a fresh call after add, branch switch and remove. covers S1,S2. verify: `go test ./src/core/ -run 'TestWorktreesOfCached' -count=1`
- [x] 1.3 `changelog.d/perf-hot-paths.md`: replace the sentence saying the git calls were left alone. verify: `scripts/changelog-collect.sh --check`
