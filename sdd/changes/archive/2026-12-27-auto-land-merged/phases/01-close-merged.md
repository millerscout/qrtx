# Phase Close merged cards

- [x] 1.1 New `src/core/tracker_autoland.go`: read the archived folders from the remote ref and decide which cards of a list may close (D2, D3, D4), with `src/core/tracker_autoland_test.go`; covers S1,S2,S3,S4,S5,S6,S13,S14. verify: `go test ./src/core -run AutoLand -count=1`
- [x] 1.2 In `src/core/tracker_autoland.go`, register the daemon work: fetch with a timeout, list, direct transition (D8, D9, D10), the closed-card record and last-run stamp in the project's state folder under the state lock, and the inbox event in `src/core/sync.go`; covers S8,S9,S10,S11,S15. verify: `go test ./src/core -run AutoLand -count=1`
- [x] 1.3 The auto_land toggle in `src/core/repoconfig.go`, `src/core/tracker_config.go`, `src/core/tracker_applied.go`, `src/core/tracker_defaults.go`, `src/core/tracker_setup.go`, `src/core/tracker_migrate.go`; covers S7,S12. verify: `go test ./src/core -run 'AutoLand|TrackerConfig|TrackerDefaults' -count=1`
- [x] 1.4 `docs/config.md` and `changelog.d/auto-land-merged.md` describe the behaviour and the switch. verify: `grep -l auto_land docs/config.md changelog.d/auto-land-merged.md`
