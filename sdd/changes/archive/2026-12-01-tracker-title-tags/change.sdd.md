```change
name: tracker-title-tags
status: complete
packages: []
issues: []
```

## Why

A backlog written with bracketed tags at the start of each title shows no labels on its board, repeats a tag where two of them share a name, and spends the first words of every title on tags. This change adds a command that previews and then turns those tags into labels and removes them from the titles, lets qrtx edit one title, and shows labels where qrtx shows issues.

## User request

The user asked why the board still had no labels and why some titles carried the same tag twice, then said "plan the suggestions": add the title tags as labels with one label for a repeated tag, clean the tags out of titles (qrtx has no command that edits a title), and stop the doubling at its source. Asked what a title should look like afterwards, the user chose "Remove all tags": the issue key stays.

## Acceptance

- `qrtx tracker retag` shows, per issue, the labels it would add and the new title, and sends no change of its own.
- `qrtx tracker retag --yes` leaves each such issue with those labels and a title without its tags, keeping a leading issue key; a repeated tag gives one label.
- No issue ends up with its tags gone and its labels missing, whatever fails or is interrupted, and running again finishes the job.
- Every changed title can be put back from a record the run wrote.
- `qrtx tracker title <ref> <title>` renames one issue.
- `tracker list` and `tracker get` show an issue's labels.

## Requirements

- Q1 A title's tags SHALL be the run of bracketed groups at its start, or right after one leading issue key (letters and digits, a hyphen, a number), with optional spaces between groups; each group is text without brackets, not blank once surrounding spaces are trimmed, and is not followed by `(`. The tag is the trimmed text. The new title SHALL be the key, if any, and the text after the run. Brackets anywhere else SHALL be left alone.
- Q2 `qrtx tracker retag` without `--yes` SHALL list every issue that has tags, with the labels to add and the old and new title, and the count, and SHALL send no write of its own (queued tracker writes still go out, as before any tracker command).
- Q3 With `--yes` it SHALL, for each issue, read it again, add the missing tag labels, then read the issue once more. From that read, and only when every tag in its title is among its labels, it SHALL send the new title in a separate update and confirm it; otherwise the issue keeps its title and is named. Each retry of the title update SHALL repeat that read and check. Tags equal apart from case SHALL give one label, and existing labels that the backend reports SHALL be kept.
- Q4 An issue whose title would be left empty, or whose labels or title the backend refuses or ignores, SHALL keep its title, be named with the reason, and not stop the others. A rate limit SHALL be waited out. The command SHALL exit non-zero when any issue failed.
- Q5 A second run SHALL write nothing for issues already done and SHALL finish ones left half done.
- Q6 Before changing a title, a run with `--yes` SHALL append the issue's ref (naming its place, when the backend names one), old title and new title to a record file in the tracker state directory (inside git's common directory, or `.sdd/` outside git), whose path it prints; when that write fails the title SHALL NOT be changed.
- Q7 `qrtx tracker title <ref> <title>` SHALL change only the title, refuse an empty one, and fail when the backend returns the old one.
- Q8 `tracker list` and `tracker get` SHALL show labels when an issue has any, and SHALL print as before when it has none.
- Q9 When the issue listing stops at qrtx's page limit, `retag` SHALL say that more issues may remain and exit non-zero.

## Scenarios

- S1 (Q1) WHEN titles are `AB-1 [X][Y] text`, `[X] text`, `AB-2 [X] [X] text`, `AB-3 text [Z]`, `[x](http://e.test) text` and `[ ] text` THEN the first three give new titles `AB-1 text`, `text` and `AB-2 text`, and the last three are not listed. WHEN a title starts `[ X ]` THEN the label is `X`.
- S2 (Q2) WHEN retag runs without `--yes` with nothing queued THEN it prints each change and the count, the backend receives no write and no record file appears.
- S3 (Q3) WHEN an issue titled `AB-1 [X][x] text` with label `keep` is retagged THEN it has labels `keep` and `X` and the title `AB-1 text`.
- S4 (Q3,Q5) WHEN the title update fails after the labels were stored THEN the issue still has its tagged title and the labels; the next run writes only the title. WHEN adding labels fails THEN no title update is sent.
- S5 (Q4) WHEN one issue's title is only tags, one backend reply drops a label and one call is rate limited THEN the first two are named and keep their titles, the third succeeds after the wait, the others are done and the exit code is non-zero.
- S6 (Q5) WHEN retag has completed and runs again THEN it reports nothing to change and writes nothing.
- S7 (Q6) WHEN a run changes titles THEN the record file holds the old and new text of each title it tried to change, written before the attempt, and `qrtx tracker title <ref> <old>` restores one. WHEN the record cannot be written THEN no title changes.
- S8 (Q7) WHEN `tracker title` gets a new title THEN `tracker get` shows it with labels, links and priority unchanged; with an empty title it exits non-zero without writing.
- S9 (Q8) WHEN an issue has labels THEN `get` prints them and `list` prints them before any `blocked by` field; WHEN it has none THEN their output is unchanged.
- S10 (Q3) WHEN a tag is added to the title between the label write and the title update THEN the issue keeps its title and is named, and the next run converts it.
- S11 (Q9) WHEN the listing reaches the page limit THEN the run handles what was listed, says more may remain and exits non-zero.
- S12 (Q6) WHEN the repository has since moved to another place of the same backend THEN restoring with a recorded ref changes the old place's issue, or fails, and never another issue with the same id.

## Decisions

- D1 Preview is the default and `--yes` writes, as in the planned `domain apply`. Rejected: `--dry-run` as in `relink`, because this rewrites text people typed.
- D2 Labels and title are two updates, labels first. Rejected: one update with both, because the Kaneo plugin writes the title before the labels and a failure between them would lose the tags.
- D3 Labels are the tag text as written, matched ignoring case. Rejected: prefixes by position, because qrtx cannot know what a position means.
- D4 All tags in the run are removed (the user's choice). Rejected: only collapsing repeats, and leaving titles alone, both offered. There is no flag for either.
- D5 Undo is the record file plus `tracker title`. Rejected: an undo command, because renaming from the record is enough for a one-time cleanup; labels added are not removed by it.
- D6 qrtx works through the existing `update_issue` operation. Rejected: a new protocol operation, because titles and labels are already in it.
- D7 `retag` covers issues in every status. Rejected: open ones only, because closed issues would keep the old style.
- D8 `tracker-domains` reads areas from title tags and from labels, so it works before or after a retag; its plan is amended with this one. Rejected: requiring domains to run first, because the order would be easy to get wrong.
- D9 Recorded refs carry the place (`<backend>@<scope>:<id>`). Rejected: the short ref qrtx prints, because after a move within one backend it names whatever has that id in the new place.

## Risks

- Something that writes titles with tags runs again → an add with a known client ref returns the existing issue without renaming it; fix the writer in its own repository (Deferred).
- A large backlog under a rate limit takes many minutes → progress is printed per issue and a rerun resumes.
- A label edited elsewhere between the read and the write is lost (`SetLabels` sends the whole set) → each issue is read just before its write; avoid editing during the run.
- A title edited between that read and the title update is overwritten → the issue is read again after the labels and before each retry, and the new title comes from that read; the remaining window is one request.
- A backend refuses a tag as a label (for example one with a space) → that issue keeps its title and is named.
- Sync reports renamed issues among those it polls (at most 200) as changed, possibly once for each of the two writes → expected; noted in the docs.
- The Planka plugin does not report unnamed labels and removes them on any label write, as `label add` already does → named in Non-goals and the docs; preview and check a Planka board first.

Deploy: release qrtx; plugins are unchanged. Preview on a real board, back it up, then run with `--yes`.

Rollback: stop the run; rename from the record file with `tracker title`, passing each recorded ref as written, which keeps reaching its own place after a move. Added labels stay and can be removed with `tracker label remove`.

## Observed

- Every tracker command drains the outbox before and after (`cli/tracker.go`).
- `tracker_exec.go` `listComplete` knows whether a listing reached the page limit; `ListIssues` drops that.
- `tracker_state.go` `ensureTrackerStateDir` is where qrtx keeps uncommitted state.
- A test in `cli/tracker_precedence_test.go` expects a blocked line to end with `blocked by`.
- `cli/tracker.go` has `add`, `label`, `link`, `priority` and `relink`, and no command that edits a title; `get` and `list` print no labels.
- `docs/providers.md` documents `tracker relink`; `docs/tracker-protocol.md` documents the label commands.
- `tracker/issue.go` `UpdateIssueInput` already has `Title` and `Labels`.
- `providers/kaneo/write.go` `UpdateIssue` writes the title before the labels; `addLabels` skips names the task has and creates missing workspace labels.
- `providers/github/github.go`, `providers/jira/jira.go`, `providers/planka/planka.go` and `tracker_file.go` apply both `Title` and `Labels` on update.
- `tracker_labels.go` `SetLabels` ignores case, keeps other labels and fails when the backend does not return an added label.
- `tracker_relink.go` has the rate limit wait (`waitingOut`) and the result shape to follow; it lists with an empty filter, which includes every status.
- On the first repository to use this, every title starts with a key and two tags, many pairs repeat one tag, no issue has a label, and every issue already has a priority, so priority needs no backfill.
- Before this plan's amendment, `sdd/changes/tracker-domains/change.sdd.md` Q2 and Q5 read tags and match words in titles only.

## Assumptions

- The user wants the cleanup as a repeatable qrtx command rather than a one-off script.
- A leading bracket group is a tag. A project that starts titles with other bracketed text sees it in the preview before anything is written.

## Non-goals

- Choosing among tags or renaming them while converting.
- Changing descriptions or priority.
- Keeping labels a backend does not report, such as unnamed Planka labels.
- Editing files that generate issues.

## Deferred

- Setup in the repository that first uses this: change its title generator to pass tags with `--label` instead of writing them into titles, then preview and apply on its board.

## Tasks

### Phase title edit and labels shown
{: id="phase-01" status="accepted" file="phases/01-title.md"}

### Phase retag
{: id="phase-02" status="accepted" file="phases/02-retag.md"}

## Validate

- [x] V1.1 `go test . ./cli/ -run 'Retag|TrackerTitle|TrackerShowsLabels' -count=1`. covers S1,S2,S3,S4,S5,S6,S7,S8,S9,S10,S11,S12
- [x] V1.2 `go test ./... -count=1`.
- [x] V1.3 manual: on a real Kaneo board after a database and title backup (the user chose this over a throwaway instance), preview, run with `--yes` twice, check labels and titles on the board, and restore one title from the record. covers S2,S3,S6,S7

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is in the qrtx repo before code; the first repository's own changes are Deferred setup.

## Review

- R1 K4,Q3,Q6,A3,A4 a title changed between the label write and the title update could lose a tag → Q3 sends only from a fresh read whose tags are all labels, repeated on retry; S10.
- R2 Q1,S1 blank and padded tags → tags are trimmed and a blank group is not a tag; S1.
- R3 Q2,S2 vs the outbox drain → the preview sends no write of its own; Q2, S2.
- R4 Q6 `.sdd/` inside git → the record lives in the tracker state directory; Q6.
- R5 Q8 vs `blocked by` ending a line → labels print before it; S9, task 1.2.
- R6 Q3,A2 vs unnamed Planka labels → promise narrowed to reported labels; Non-goals and Risks.
- R7 Q2,Q5 vs the page limit → Q9, S11, task 2.1.
- R8 sync polls at most 200 issues → risk reworded.
- R9 Observed vs the amended domains plan → reworded.
- R11 Q6 vs moves within a backend (`tracker-migrate-scoped`) → recorded refs name their place; D9, S12.
- R10 D8 vs the domains plan → not a conflict because domains only reads labels, and its phase tasks still cover the amended scenarios.
