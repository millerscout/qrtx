# Phase archive flow matches sdd-archive

- [x] 2.1 In `src/core/docs_workflow.go` change the `archive` flow: archive to contracts, archive to tracker (comments or closes; In Review when `tracker.review_status` is set), tracker to tracker (`tracker land` after the merge), docs regenerated as its own step. Keep `workflow` at 12 nodes or fewer. verify: `go test ./src/core/ -run TestWorkflowArchiveMatchesSkill -count=1`. covers S9
- [x] 2.2 Add `change run-validate`, `constitution show`, `tracker outbox` and `tracker land` nodes to `archive_steps`, and extend `docs_workflow_test.go` so the usage check covers `tracker` and `constitution` commands. verify: `go test ./src/core/ -run TestWorkflowCommandsInUsage -count=1`. covers S10
