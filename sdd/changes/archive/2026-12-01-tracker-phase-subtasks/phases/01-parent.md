# Phase parent issues

- [x] 1.1 Add `parent`, `set_parent` and the capability to `tracker/`, the kit handler, `tracker_exec.go` (its hand-built update arguments), `docs/schema/tracker/v1/` (`issue.json` roles gain `phase` and `domain`, and `request.json`), `docs/tracker-protocol.md` and the file backend. verify: `go test ./tracker/ ./providers/kit/ . -count=1`. covers S1
{: id="phase-01-task-1"}
- [x] 1.2 Implement it in `providers/kaneo` over `subtask` relations. verify: `go test ./providers/kaneo/ -count=1`. covers S1,S3
{: id="phase-01-task-2"}
- [x] 1.3 Add `tracker parent`, `tracker add --parent`, and parents in tracker copy. verify: `go test . ./cli/ -run 'Parent|Migrate' -count=1`. covers S2,S8
{: id="phase-01-task-3"}
