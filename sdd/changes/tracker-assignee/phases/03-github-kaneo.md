# Phase GitHub and Kaneo

- [x] 3.1 GitHub: read `assignees` into `assignee_ids` and the first login into `assignee`; set with `assignees`; map 422 to `invalid`; declare `assign`. verify: `go test ./providers/github/... -count=1`. covers S9
{: id="phase-03-task-1"}
- [x] 3.2 Kaneo: decode `userId`; set with `PUT /api/task/assignee/{id}` (`null` clears); show the user's name when the board's members give it, else the id; update the docs lines that say assignees are not read. verify: `go test ./providers/kaneo/... -count=1`. covers S9
{: id="phase-03-task-2"}
- [ ] 3.3 Run `qrtx tracker check --backend kaneo` read-only against the local board and record in Observed what `userId` and the member listing return; no write without the user's confirmation. verify: `qrtx tracker check --backend kaneo` exits 0. covers S9
{: id="phase-03-task-3"}
