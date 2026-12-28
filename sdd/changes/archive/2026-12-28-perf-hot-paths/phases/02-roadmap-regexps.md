# Phase 2: roadmap constant regexps (kaneo:c7g4rs8n9ee6dfqppovf51lz)

- [x] 2.1 `src/core/roadmap.go`: move the `(?i)\blater\b` pattern (line 88) and the two `[.;]` splits (lines 468 and 546) to package-level `var`s and use them where they were built. Leave `review_refs.go` lines 101, 488 and 528 alone (D3). Edit the issue `kaneo:c7g4rs8n9ee6dfqppovf51lz` text to say only `roadmap.go` was in scope. covers S4. verify: `go test ./src/core/ -run 'TestRoadmap|TestGoldfish|TestOutcomePhase' -count=1`
