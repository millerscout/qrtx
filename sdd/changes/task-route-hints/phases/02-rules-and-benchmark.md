# Phase rules and benchmark

- [x] 2.1 Copy the text of the 38 archived phase files into `testdata/fixtures/route_bench/rows.jsonl`, one row each with `id`, `change`, `text`, `label` and `why`. Label `standard` or `strong` by the work described, before writing any rule. verify: `go test . -run TestRouteRows` in `route_test.go` loads 38 rows with `loadPlanJSONL`, each with a unique id, one of the two labels and a non-empty `why`.
- [x] 2.2 Add `route.go` with the term table and the unexported tier function returning the tier and its reasons. verify: `go test . -run TestRouteRules` covers S1,S2. covers S1,S2
- [x] 2.3 Add `TestRouteBench` to `route_test.go`, with its safety check as a function a table test also calls. Do not change a label to make it pass. verify: `go test . -run TestRouteBench -v` logs the three counts. covers S3
- [x] 2.4 Give the user a table of id, label, routed tier and why. Accepting the next phase approves the labels. check: the table is in the apply reply.
