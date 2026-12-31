```change
name: tracker-move-back
status: complete
packages: []
issues: ["kaneo:gb241dhixfrs663pno86i7e9"]
```

## Why

A session was asked to set cards back to Planned and could not: `qrtx tracker` has no command for it, so the user had to drag them on the board. The adapters can already set a status; the command line does not reach it. One `tracker move` command exposes that.

## User request

{: id="user-request"}
Add a `qrtx tracker move` command, so a card can be set back to Planned without dragging it on the board. It may set any board status.

Tracker: `kaneo:gb241dhixfrs663pno86i7e9` (https://kaneo.lara-berry.casa/dashboard/workspace/8APgPDArKdw9L08PB1gvKTom6Wt33v5k/project/lh7wp36blxmy4qb89nu451re/task/gb241dhixfrs663pno86i7e9)

## Acceptance

- `qrtx tracker move <ref>... --to planned` puts each named card in Planned on the Kaneo board.
- `--to` also takes any other board status by name, or one of `backlog`, `unstarted`, `started`, `completed`, `canceled`.
- A bad command, an unreadable card or a queued change writes nothing and says why. A status the board refuses, or a write that fails, is reported for each card, so the output says which cards moved.

## Requirements

- Q1 `tracker move` SHALL set each named card to the status `--to` gives.
- Q2 `tracker move` SHALL write no card when the command is malformed, a named card cannot be read, the backend takes no status names, or a status change for a card is still queued.
- Q3 `tracker move` SHALL report every write that fails and exit non-zero.
- Q4 `tracker move` SHALL leave a card's assignee unchanged and say when `tracker next` will skip the card because it is assigned.

## Scenarios

- S1 (Q1) WHEN a Kaneo card in In Progress is moved `--to planned` THEN the board stores `planned`, stdout shows `<ref> In Progress -> Planned` and `tracker get <ref>` shows `[backlog]`.
- S2 (Q1) WHEN two Kaneo cards are moved `--to "In Review"` and then `--to completed` THEN the board stores the review column and then the final column for both.
- S3 (Q1) WHEN a card already has the named status, by its name or its column slug, THEN the command exits 0, prints `<ref> stays <name>` and the board gets no status write.
- S4 (Q1) WHEN a card on the file backend is moved `--to backlog` THEN `tracker get <ref>` shows `[backlog]`.
- S5 (Q2) WHEN `--to` is missing, no ref is given or any ref cannot be read THEN the command exits non-zero and no card changes.
- S6 (Q2) WHEN a card of the file or GitHub backend is moved to a board status name THEN the command exits non-zero, names the five category words, and the card's status and labels are unchanged.
- S7 (Q2) WHEN a status change for a named card is waiting in the outbox and not marked failed THEN the command exits non-zero, names its number and `tracker outbox --drop`, and no card changes.
- S8 (Q3) WHEN a card cannot be moved to a status of that name THEN the command exits non-zero and stderr lists the statuses the adapter allows for it.
- S9 (Q3) WHEN the second of two writes fails THEN the first card is moved and reported, stderr names the second with the error and the status it reads back with, and the exit code is non-zero.
- S10 (Q4) WHEN an assigned card is moved to a backlog or unstarted status THEN its assignee is unchanged and stderr names `tracker unassign <ref>`.
- S11 (Q3) WHEN the board answers a status write with success but does not store it THEN the card is reported as failed and the exit code is non-zero.

## Decisions

- D1 `--to <status>` carries the target; refs are positional. Rejected: `move <ref>... <status>` because an unquoted `In Progress` would read `In` as a ref.
- D2 `--to` accepts any board status. Rejected: only Planned and To Do, because the user chose any status, knowing it skips the blocker and assignee checks of `start`. No such guard is added.
- D3 A category word sends that category with its `status_map` name, as `close` does. Any other value is sent as the native name, with the card's current category (`unstarted` when that is `canceled`, so Jira adds no resolution). Rejected: guessing a category from the name, because board names are the project's own. A canceled status that needs a resolution is reached with `--to canceled`.
- D4 The file and GitHub backends refuse names that are not category words. Rejected: passing them through, because GitHub ignores the name and would act on the placeholder category, and the file store would save a wrong category.
- D5 A card already named like `--to` (on Jira, with or without the resolution in brackets) gets no write; other no-ops are left to the adapter and print `stays`. After every write the card is read again, and a status name or category that differs from what the adapter returned counts as failed, because Kaneo builds its reply without reading. After a category word the card must read back in that category, except that Jira and GitHub read `backlog` as `unstarted`, which is said on stderr. A read that fails is reported as `outcome unknown`. Rejected: comparing the returned name with `--to`, because a renamed Kaneo column keeps its old slug and would be reported as failed.
- D6 The move is written directly, as `close` does; on an error the card is read again. A card whose status differs from the one read before the write counts as moved, an unchanged one as failed, and one that cannot be read as `outcome unknown`. Rejected: queuing it in the outbox, because a failure would not be seen by the caller.
- D7 A card with a queued status change is refused. Rejected: moving it anyway, because the drain that runs after the command could send the older change and undo the move.
- D8 The assignee stays. Rejected: unassigning on a move back, because the request is about status and `tracker unassign` already exists.

## Risks

- A real Kaneo server may refuse or ignore a write of `planned` to an existing task; only the fake server and the code were read → V1.3 moves this change's own card on the board and reads it back.
- Later lifecycle writes (`start`, `review`, `land`, phase mirror) still move a moved card → intended; the card follows its change once work on it resumes.
- Auto-land can complete a card moved by hand into the review status when its change has already merged → intended; that is what the review status means.
- Jira and Planka answer a write by reading the card, so a status name they accept and do not store prints `stays` and exits 0, not the failure S11 describes → accepted for now: telling it apart means comparing names, which D5 rejects.
- A status change queued from another worktree is not seen by D7 → accepted: it needs an outage in that folder, and running `move` again repairs it.

Deploy: n/a (one binary; no stored format changes)

Rollback: n/a (a move is undone by another move)

PRs: one for the change

## Observed

- `src/core/cli/tracker.go` has `close`, `start`, `review` and `land`, and no command that sets another status. `close` calls `TransitionIssue` directly. The command drains the outbox when it starts and again by `defer`.
- `src/core/tracker_outbox.go`: `sameStatus` compares names ignoring case, spaces, `-` and `_`; `ListOutbox` returns this folder's entries with `Op`, `Backend`, `IssueID`, `Seq` and `Failed`; the drain does not resend failed entries.
- `src/qrtx-kit/provider.go` rejects a transition whose category is not one of the five.
- `src/qrtx-tracker-kaneo/provider/model.go` accepts `planned`, `archived` and any column slug or name, ignoring the category, and lists the allowed ones on a miss. `TransitionIssue` in `src/qrtx-tracker-kaneo/provider/write.go` writes nothing when the status is unchanged.
- `src/qrtx-tracker-github/provider/github.go` acts on the category and ignores the name (except `duplicate`). `src/qrtx-tracker-jira/provider/jira.go` picks among the card's available transitions by name, adds a resolution for `canceled` and shows it in the status name. `src/qrtx-tracker-planka/provider/planka.go` picks the list by name.
- `src/core/tracker/envelope.go`: `AdapterError.Error()` leaves out `Allowed`.
- `src/core/tracker_next.go` skips assigned cards. `src/core/tracker_autoland.go` closes only cards in the review status.
- `README.md` has the command table, `docs/providers.md` the board flow and `examples/kaneo/README.md` the status table. Release notes are fragments under `changelog.d/`, so `changelog.d/tracker-move-back.md` is new.
- `src/core/cli/telemetry.go` holds the `recorded` subcommand list. New files: `src/core/tracker_move.go` and `src/core/cli/tracker_move_test.go`; `kaneoRepo` in `src/core/cli/tracker_relink_test.go` sets up the fake board.

## Assumptions

- "Them" in the request are cards on the Kaneo board; the command moves the cards the caller names and picks none itself.
- The user's answer on scope: any board status.

## Non-goals

- No change to assignees, claims, issue links or change manifests.
- Phase subtasks are not moved with their parent, and the mirror may set them again.
- No `--json` output.

## Tasks

### Phase tracker move
{: id="phase-01" status="accepted" file="phases/01-tracker-move.md"}

## Validate

- [x] V1.1 `go test ./src/core/cli/ -run TestTrackerMove -count=1` covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11
- [x] V1.2 `go vet ./src/core/ ./src/core/cli/` exits 0. covers S1
- [x] V1.3 manual: with the built binary, `qrtx tracker move kaneo:gb241dhixfrs663pno86i7e9 --to planned`, then `tracker get` shows `[backlog]`; `--to "In Progress"` puts it back. covers S1

## Constitution

- C1 Rule 1 → this plan, applied with `/sdd-apply` and filed with `/sdd-archive`.
- C2 Rule 2 → plan, code and archive go in one PR.
- C3 Rule 3 → V1.1 has a `-run` filter; V1.2 vets two packages and runs no test.
- C4 Rule 4 → edits are made with the Edit and Write tools, apart from test and git commands.
- C7 Rule 7 → one go-ahead after this plan, naming push, PR, the account and sessions.

## Review

- R1 S3,D3,D5 a card matched by column slug, or a Jira name with its resolution, would be reported as failed → D5 drops the comparison with `--to`, leaves no-ops to the adapter and catches an ignored write by reading the card again; S3 rewritten, S11 added.
- R2 Q1,D3,D5 Jira and GitHub never read back `backlog` → D5 checks the category and says so for that case.
- R3 Q4,S10 `next` skips cards for other reasons too → Q4 limited to the assignee.
- R4 Q2,S8 Jira's allowed statuses differ per card and cannot be checked before writing → Q2 lists what is checked first, Acceptance reports refusals per card, S8 reworded.
- R5 Q3,S9 a write can succeed and its re-read fail → D6 reads again and reports `outcome unknown`.
- R6 S7,D7 failed entries are never resent → S7 and task 1.1 refuse only entries not marked failed.
- R7 K2 auto-land can complete a card moved into review → added to Risks.
- R8 `GIT_SSH_COMMAND` hint in `src/core/tracker_exec.go` → not a conflict because it sets the environment of the git wiki plugin and has no part in status moves.

## Gaps

- G1 Tasks a positional status (`move <ref> planned`) is a likely typo → none: the missing `--to` is rejected before any read, and the usage line names it.
- G2 Phase file the docs task's check token was read as a new product by `finish-propose` → applied: task 1.4 reworded.
- G3 D5 a write the server ignores would be reported as a move, since Kaneo does not re-read → applied: D5, D6, S11 and tasks 1.1 and 1.3 read the card after every write.
- G4 Task 1.4 `docs/providers.md` says a move never takes a card backwards, which `tracker move` does → applied: task 1.4 rewords that rule to cover automatic moves and names the exception.
