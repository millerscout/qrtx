# Phase start checks and assigns

- [x] 2.1 Add `AssignedError`, `StartOptions.Take` and the refusal in `StartFromIssueWith` before the change is created (`--force` skipping both refusals, `--take` only this one, and failing without an identity or `assign`), with the stderr warnings of Q5. verify: `go test . -run Assignee -count=1`. covers S3,S5,S12,S13
{: id="phase-02-task-1"}
- [x] 2.2 Queue the assignment after `add_sdd` and the transition, with a new `outboxUpdateArgs` field saying whether it is a take; at send, re-read and skip an assignment already the user's, drop one whose issue now has another holder, and turn `invalid`, not found and unsupported into a dropped entry that adds a drain warning and does not block the issue; keep `auth`, rate limited and `unavailable`. verify: `go test . -run Assignee -count=1`. covers S4,S6
{: id="phase-02-task-2"}
- [x] 2.3 Add `--take` to `tracker start`, and `tracker assign <ref> [--take]` and `tracker unassign <ref> [--force]` as direct writes confirmed by the returned issue, with usage text. verify: `go test ./cli/ -run Assignee -count=1`. covers S3,S7
{: id="phase-02-task-3"}
- [x] 2.4 Show the assignee in `tracker list` (after labels, before `blocked by`) and `tracker get`. verify: `go test ./cli/ -run Assignee -count=1`. covers S8
{: id="phase-02-task-4"}
- [x] 2.5 Pin that archive, `finish-apply` and `sync claim` make no assignee call. verify: `go test . ./cli/ -run Assignee -count=1`. covers S10
{: id="phase-02-task-5"}
- [x] 2.6 Document the identity file, the flags and the warnings in `docs/providers.md`, `docs/tracker-protocol.md` (Lifecycle table) and the changelog. verify: `go test ./cli/ -run Help -count=1`. covers S11
{: id="phase-02-task-6"}
