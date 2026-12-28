# Phase 5: graph WalkDir (kaneo:hvlvlk4zrvn97iozio6k8x9k)

- [x] 5.1 `src/core/graph_test.go`: add `TestFindContractPackagesWalk` with nested contracts and contracts inside a dot directory, `vendor` and `node_modules`, plus a missing root. Run it before the swap to pin today's list and error. covers S5,S6. verify: `go test ./src/core/ -run 'TestFindContractPackages' -count=1`
- [x] 5.2 `src/core/graph.go` `FindContractPackages`: switch `filepath.Walk` to `filepath.WalkDir`, using `d.IsDir()` and `d.Name()`, keeping the root check and the skipped names. covers S5,S6. verify: `go test ./src/core/ -run 'TestFindContractPackages|TestVerifyAST' -count=1`
