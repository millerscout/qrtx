# Phase assignee in the protocol and the identity file

- [x] 1.1 Add `AssigneeIDs` (`assignee_ids`) to `Issue`, `SetAssignee` (`set_assignee`) to `UpdateIssueInput` and `Assign` (`assign`) to the tracker capabilities, and the same in `docs/schema/tracker/v1/issue.json`, `request.json` and `docs/tracker-protocol.md`. verify: `go test ./tracker/ -run Assignee -count=1`. covers S2
{: id="phase-01-task-1"}
- [x] 1.2 Make qrtx send `set_assignee` only to a plugin that declares `assign`, failing with unsupported otherwise. verify: `go test . -run Assignee -count=1`. covers S2
{: id="phase-01-task-2"}
- [x] 1.3 Add a reader for `identity.yaml` (next to `credentials.yaml`) and `QRTX_ASSIGNEE_<BACKEND>`, longest key first, with line-named errors. verify: `go test . -run Assignee -count=1`. covers S1
{: id="phase-01-task-3"}
- [x] 1.4 Make the file backend keep `assignee_ids` as read and refuse `set_assignee` (no `assign`), and add the assignee round trip to the conformance sequence for plugins that declare `assign`. verify: `go test . ./tracker/ -run Assignee -count=1`. covers S2,S9
{: id="phase-01-task-4"}
