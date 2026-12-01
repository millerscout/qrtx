# Phase manifest edit and fuzz

- [ ] 2.1 Save the crasher as `testdata/fuzz/FuzzSetManifestIssues/` seed (text "```changename: 0\f\n```", ref "0") and a `TestSetManifestIssuesFormFeed` that fails on the current code. verify: `go test . -run TestSetManifestIssuesFormFeed -count=1` fails before 2.2. covers S5
{: id="phase-02-task-1"}
- [ ] 2.2 In `manifest_issues.go`, re-parse the result with `ParseChangeMarkdown` and return an error when it fails. verify: `go test . -run 'TestSetManifestIssues' -count=1`. covers S5,S6
{: id="phase-02-task-2"}
- [ ] 2.3 Fuzz it again for 100s, and keep any new input the same way. verify: `go test -run '^$' -fuzz '^FuzzSetManifestIssues$' -fuzztime 100s .` ends without a failing input. covers S7
{: id="phase-02-task-3"}
