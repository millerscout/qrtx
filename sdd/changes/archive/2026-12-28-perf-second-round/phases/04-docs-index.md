# Phase 4: docs scan and index inserts

- [x] 4.1 `src/core/docs_arch.go` `BuildArchViewWith`: with the syntactic finder, put its scan into `sharedGoScan`; test in `src/core/docs_arch_share_test.go`. covers S6. verify: `go test ./src/core/ -run 'TestDocsGen|TestScanGoPackages' -count=1`
- [x] 4.2 `src/core/storedindex.go` `refresh`: prepare the `defs` and `terms` inserts once per transaction. covers S7. verify: `go test ./src/core/ -run 'TestStoredIndex' -count=1`
- [x] 4.3 `changelog.d/perf-second-round.md`: one `### Changed` entry. verify: `ls changelog.d/perf-second-round.md`
