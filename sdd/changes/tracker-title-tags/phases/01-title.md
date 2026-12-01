# Phase title edit and labels shown

- [ ] 1.1 Add `qrtx tracker title <ref> <title>` with the returned-title check, and usage text. verify: `go test ./cli/ -run TrackerTitle -count=1`. covers S8
{: id="phase-01-task-1"}
- [ ] 1.2 Show labels in `tracker list` (a tab field before `blocked by`) and `tracker get`. verify: `go test ./cli/ -run TrackerShowsLabels -count=1`. covers S9
{: id="phase-01-task-2"}
