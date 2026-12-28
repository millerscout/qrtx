# Phase 2: branch without a git process

- [x] 2.1 `src/core`: add `headBranch` (D3) and use it first in `gitBranch` (`src/core/git_places.go`, `src/core/tracker_lifecycle.go`, `src/core/git_places_test.go`); test it against git for a branch, a linked worktree, a packed ref, detached, unborn and a tag of the same name. covers S3. verify: `go test ./src/core/ -run 'TestHeadBranch|TestGitPlaces|TestResolveSession' -count=1`
