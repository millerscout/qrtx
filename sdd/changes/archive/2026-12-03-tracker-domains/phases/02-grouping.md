# Phase tracker grouping

- [x] 2.1 Add `tracker domain <ref> <id>`, domain parent filtering, the start refusal and domain inheritance on start (a manifest writer beside `setManifestIssues`), with the sdd ref `domain` field and schema. verify: `go test . ./cli/ -run Domain -count=1`. covers S4,S6,S7
{: id="phase-02-task-1"}
- [x] 2.2 Add `qrtx domain apply [--yes]`; docs and CHANGELOG. verify: `go test ./... -count=1`. covers S5,S8
{: id="phase-02-task-2"}
