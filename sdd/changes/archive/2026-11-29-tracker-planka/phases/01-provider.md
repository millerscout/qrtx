# Phase Planka provider

- [x] 1.1 Add `providers/planka/fakeapi`, an `httptest` fake of the Planka v2.3.1 subset, written from the routes and behaviour in Observed (no Planka code copied). It covers:
  - `GET /api/boards/:id` (lists, labels, and cards in active and closed lists only);
  - `GET /api/lists/:id/cards` with 50-card pages and the `before[listChangedAt]`/`before[id]` cursor;
  - card create (422 without `type` or `position`), show, update (`listId`, `position`, `name`, `description`; 422 when moving into an active or closed list without `position`) and delete;
  - archive and trash lists with null names, created with the board;
  - board label create, card-label create and delete, comment create;
  - `X-Api-Key` checking (401 otherwise), a request log, and one injectable stall per route.

  verify: the fake's smoke test shows an archived card missing from the board response and present in the archive list's pages.
{: id="phase-01-task-1"}
- [x] 1.2 Implement `providers/planka` and `cmd/qrtx-tracker-planka`:
  - **Config:** `url`, `board` (a JSON string or integer, read as `json.Number`), and optional `lists: {backlog, unstarted, started, completed}` (list names; defaults `Backlog`, `To do`, `Doing`, and the board's only closed list).
  - **Auth:** an `AuthFunc` that sets `X-Api-Key` from `kit.Credentials(host:port of url, board)`; a 401 maps to `auth` with the Q7 message.
  - **Mapping:** category from the list per Q2, and the marker and `sdd-prec` line in the card description.
  - **Ops:** `ListIssuesPage` with one cursor over the board call, then archive pages (Q5), filtering in-process; create in the list for `in.Category` with `type: project` and an end `position`, scanning per D5 only when `Fresh` is false; update; transition per Q3 (`native` wins, `invalid_transition` on a missing list); comment; labels created on first use (D6).

  verify: `go test ./providers/planka/ -count=1` runs `kittest.Run` against the fake, plus the S2 mapping board, the S3 transitions and missing-list error, the S5 paging, the S6 labels and priority, and the S7 auth checks. covers S1,S2,S3,S5,S6,S7
{: id="phase-01-task-2"}
- [x] 1.3 Test a replayed create: the fake stores the card, then stalls past the deadline; a second provider (new `Init`, `Fresh` false) returns the same card, and one card exists. Repeat with the card moved to Archive first, and check that `Fresh` true makes no scan request. verify: `go test ./providers/planka/ -run TestCreateRetry -count=1`. covers S4
{: id="phase-01-task-3"}
