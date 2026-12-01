# Phase wire ranked hits

- [ ] 2.1 Check first that `measure/results.md` ends in `go` and that the user accepted this phase after reading it; otherwise stop. Rebase on `origin/main`. verify: the verdict line and a clean rebase.
- [ ] 2.2 Add the optional interface in `providers.go`, implement it on `TextIndex`, and call it from `collectCodeHits` as Q6 says: the other lookups keep their conditions, ranked search runs in every band, gets the raw request and asks for 3 hits, with a replaceable lookup variable. The benchmark replaces that variable with one returning nil while it measures today's lookup, and restores it. verify: `go test . -run 'TestCollectCodeHits|TestTextIndex' -v` covers S8,S9.
- [ ] 2.3 Leave `text` hits out of the paths given to `proposeDomain` and `behaviourPackages`. verify: `go test . -run 'TestProposeContext|TestGraphHitCount' -v` covers S10.
- [ ] 2.4 Add one `text` row to the `propose-context` JSON golden; update `docs/embedding.md`, `skills/sdd-propose/SKILL.md`, `doc.go` (unstable) and `CHANGELOG.md`. verify: `go build ./... && go vet ./... && go test ./... && CGO_ENABLED=0 go test ./...` covers S11.
- [ ] 2.5 Finish and archive the change. verify: `qrtx change finish-apply --change ranked-code-hits` exits 0 and `qrtx change archive ranked-code-hits --run-validate` exits 0.
