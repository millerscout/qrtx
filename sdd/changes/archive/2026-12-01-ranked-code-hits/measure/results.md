# Ranked search measurement

- Date: 2026-11-30
- Run once: `QRTX_RANK_BENCH=1 go test . -run TestRankBench -v -count=1`, with `go version go1.27.1 darwin/arm64`
- Rule and plan frozen in commit `ea7ae27`; ranker, rows and benchmark in `87e0ff4`, the commit that ran
- Code base: `87e0ff4` sits on `origin/main` `cb58661`, which holds the URL fix. The plan's Observed section describes `6ef8a8a`
- After the run the branch was rebased for phase 2: `ea7ae27` is now `dc115ac` and `87e0ff4` is now `19a6e9d`, on `origin/main` `6fa9ef7`. The ranker, benchmark, rows and `review_touch.go` do not differ between `87e0ff4` and `19a6e9d`
- `git status --porcelain` was the same before and after the run
- Rows were checked against `git show` and `git cat-file` before the run, without ranking

## Rule

`go` only when ranked search puts an edited file in its top 3 on at least 7 of the 10 rows and finds at least 3 more edited files in total than the largest-files control.

## Per row

"Found" counts edited files in the top 3.

| Row (base) | Edited | Ranking | Found | Time | Top 3 |
|---|---|---|---|---|---|
| propose-grounded-any-layout (`09c0aef`) | 3 | ranked | 0 | 21 ms | constitution.go:159, roadmap.go:162, review.go:555 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |
| tracker-standard (`6f0edfb`) | 5 | ranked | 1 | 21 ms | change.go:73, review.go:495, roadmap.go:180 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |
| tracker-providers (`ad8b065`) | 11 | ranked | 3 | 27 ms | doc.go:4, cli/tracker.go:15, tracker.go:65 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |
| tracker-sync (`ae86c67`) | 6 | ranked | 0 | 35 ms | tracker/issue.go:69, change.go:76, tracker.go:5 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |
| global-session-hooks (`9fe402f`) | 4 | ranked | 2 | 42 ms | skills/hooks.go:29, cli/sync.go:15, sync.go:121 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |
| no-legacy-sdd (`2c50967`) | 4 | ranked | 2 | 42 ms | providers/kit/credentials.go:35, skills/hooks.go:105, cli/cli.go:127 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |
| sync-hardening (`fb1cb6a`) | 9 | ranked | 0 | 43 ms | propose_failure.go:12, providers.go:19, propose_context.go:15 |
| | | today | 0 | 0 s | (none) |
| | | largest | 1 | 2 ms | review.go, roadmap.go, sync.go |
| sync-marks (`0b4b178`) | 4 | ranked | 2 | 43 ms | sync_daemon.go:17, sync.go:486, change.go:76 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |
| tracker-precedence (`5f12f9b`) | 12 | ranked | 2 | 40 ms | review.go:539, tracker/issue.go:63, cli/tracker.go:15 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |
| tracker-review-fixes (`d48d725`) | 3 | ranked | 1 | 39 ms | cli/tracker.go:15, review.go:598, tracker_open.go:173 |
| | | today | 0 | 0 s | (none) |
| | | largest | 0 | 1 ms | review.go, roadmap.go, review_touch.go |

## Totals

| Ranking | Rows with an edited file in the top 3 | Edited files in the top 3s, of 61 |
|---|---|---|
| ranked | 7 of 10 | 13 |
| today | 0 of 10 | 0 |
| largest | 1 of 10 | 1 |

## Reading the result

- The row condition passed with nothing to spare: 7 of 10, where 6 would have meant `stop`. The margin over the control was 12, where 3 was needed.
- Ranked search filled 30 slots, 13 with an edited file, and found 13 of the 61 edited files.
- The today column is empty by construction, not because a lookup broke. Every row scores `simple`, so `collectCodeHits` did not call any lookup. With the band fixed as `proposeBand(request, 0, false)`, a request with an identifier or path is `simple`, and one without has no token to look up, so this column could not have found anything. It does not show how today's lookup does when bullets or overlap raise the band.
- The largest-files control found 1 file, so beating it by 3 was a low bar.
- Only files were scored. Whether the cited lines are useful was not measured.

## Limits

- Ten rows from one repository of about 80 Go files is a weak gate. It claims no usage saving and nothing about other repositories or languages.
- Request texts in archived plans were written by an agent that knew some of the files. All three rankings saw the same text.
- The plan's author saw which files each change edited. Parameters were standard defaults fixed before the run.
- Walking and ranking took 21 to 43 ms per row here. Larger repositories were not timed.

This first verdict stands, including if a bug is found later; such a bug is noted here.

## Verdict

go
