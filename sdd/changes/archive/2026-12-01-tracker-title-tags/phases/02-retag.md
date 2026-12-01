# Phase retag

- [x] 2.1 Add the title tag parser and `Retag` (beside `Relink`: preview option, rate limit wait, skipped and failed lists, fresh read before each title update, record file in the tracker state directory, a notice when the listing reaches the page limit). verify: `go test . -run Retag -count=1`. covers S1,S3,S4,S5,S6,S7,S10,S11,S12
{: id="phase-02-task-1"}
- [x] 2.2 Add `qrtx tracker retag [--yes]`, usage text, `docs/providers.md` and the CHANGELOG. verify: `go test ./... -count=1`. covers S2
{: id="phase-02-task-2"}
