# Phase mirror phases

- [x] 2.1 Add the mirror step for `mirror: phases`, `tracker mirror --change`, and the calls from finish-propose, finish-apply and archive, keeping `mirror` in `cli/setup.go`. verify: `go test . ./cli/ -run Mirror -count=1`. covers S4,S5,S6,S9
{: id="phase-02-task-1"}
- [x] 2.2 Filter `role: phase` issues from `tracker list` the propose backlog and the sync poll, before limits; docs and CHANGELOG. verify: `go test ./... -count=1`. covers S7,S9
{: id="phase-02-task-2"}
