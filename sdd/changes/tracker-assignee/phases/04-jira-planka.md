# Phase Jira and Planka

- [x] 4.1 Jira: keep the account id with the display name; set with `PUT /issue/{id}/assignee` (`null` clears); declare `assign`; extend its API fake. verify: `go test ./providers/jira/... -count=1`. covers S9
{: id="phase-04-task-1"}
- [x] 4.2 Planka: check the card membership endpoints and the `included` users against 2.3.1 with the example compose project, record the result in Observed, then read members into `assignee_ids` and write memberships so the user is the only member; extend its fake. verify: `go test ./providers/planka/... -count=1`. covers S9
{: id="phase-04-task-2"}
- [x] 4.3 Update the Jira and Planka sections of `docs/providers.md` (assignee fields, where to find the id). verify: `go test ./... -count=1`. covers S11
{: id="phase-04-task-3"}
