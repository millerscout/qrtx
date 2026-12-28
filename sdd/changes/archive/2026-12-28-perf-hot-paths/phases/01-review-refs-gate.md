# Phase 1: review_refs substring gate (kaneo:nzqnqx3g10qcym574b1ixtiy)

- [x] 1.1 `src/core/review_refs_test.go`: add `TestRefHintsMetachars` and `TestRefHintsAbsentSymbol` and a `BenchmarkRefHints` that builds a plan replacing one symbol over a few thousand synthetic source lines. Record the benchmark's ns/op before the change in the change's Observed section. covers S2,S3. verify: `go test ./src/core/ -run 'TestRefHints' -count=1`
- [x] 1.2 `src/core/review_refs.go` (the `word.MatchString` loop near line 346): test `strings.Contains(l, sym)` before `word.MatchString(l)`, and build `word` only when some source line contains `sym`. covers S1,S2,S3. verify: `go test ./src/core/ -run 'TestRefHints|TestUncitedCallers|TestTreeSitterDefs' -count=1`
- [x] 1.3 `src/core/review_refs.go` `pathNamed` (near line 528): skip the candidate when `strings.Contains(text, c)` is false, before compiling its regexp. covers S1,S2. verify: `go test ./src/core/ -run 'TestRefHints' -count=1`
- [x] 1.4 Re-run `BenchmarkRefHints` and write the before and after figures under Observed. verify: `go test ./src/core/ -run '^$' -bench BenchmarkRefHints -benchtime 20x`
