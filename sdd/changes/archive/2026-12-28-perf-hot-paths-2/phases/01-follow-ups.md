# Phase 1: follow-ups (kaneo:hq8nbrjcfi8njhyrp7931sip, kaneo:hpueo82zx78vcyswhgmp89fu, kaneo:gqu3gb66was5f9gvvkmm6i12)

- [x] 1.1 `src/core/textindex.go`: skip the regexp on lines that do not contain the symbol. covers S1. verify: `go test ./src/core/ -run 'TestTextIndexSymbols|TestTextIndexRanked' -count=1`
- [x] 1.2 `src/core/docs_arch.go` and `src/core/docs_gen.go`: `ScanGoPackages` reuses one result while `GenerateDocsWith` is open (`shareGoScan`). covers S2,S3. verify: `go test ./src/core/ -run 'TestScanGoPackagesSharedInRun' -count=1`
- [x] 1.3 `src/core/docs_scan_share_test.go`: test the scope (reuse inside, fresh outside and after). covers S2,S3. verify: `go test ./src/core/ -run 'TestScanGoPackagesSharedInRun' -count=1`
- [x] 1.4 `changelog.d/perf-hot-paths.md`: add a line for the text-index and docs-run changes. verify: `test -s changelog.d/perf-hot-paths.md`
- [x] 1.5 Close `kaneo:gqu3gb66was5f9gvvkmm6i12` with `qrtx tracker close --canceled` and the S4 reason; no source file changes for it. covers S4. verify: `qrtx tracker get kaneo:gqu3gb66was5f9gvvkmm6i12 --json` shows it canceled
