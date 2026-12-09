```change
name: core-self-update
status: complete
packages: []
```

## Why

Plugins can already refresh themselves (`plugin auto on`), but the `qrtx` binary that they follow cannot. A user learns about a new release only by chance, then re-runs `go install github.com/millerscout/qrtx/src/qrtx@latest`. The plugins go stale the moment qrtx moves on. This change adds `qrtx self-update`, a quiet once-a-day check that tells the user a newer release exists, and a shared opt-in `qrtx auto on` that installs core and plugin updates in the background. Releases are git tags only (`.github/workflows/release-tag.yml`; no goreleaser, no binaries), so the mechanism is `go install github.com/millerscout/qrtx/src/qrtx@vX.Y.Z`, the same one plugins use, and it needs a Go toolchain.

## User request

"lets plan a self update on core as well", after the answer that auto-update exists for plugins only. The requester chose: notify by default (install only when opted in), one switch for core and plugins, and refuse to update a binary that is not where `go install` writes.

## Acceptance

- `qrtx self-update` installs the latest release over the running binary, in the same build mode (cgo or not), and prints the old and new version. With no newer release it says so and changes nothing.
- With nothing configured, a qrtx command that starts at most once a day looks for a newer release in the background and, when one exists, prints one stderr line naming it and `qrtx self-update`. It never installs anything and never slows or fails the command.
- `qrtx auto on` turns on installing in the background for core and plugins: a newer core is installed, then the installed plugins are brought to the new version. `qrtx auto off` turns off the core check, the core notice and every background install; the existing plugin-is-older note is unchanged. `qrtx auto notify` returns core to the default and leaves the plugin flag as it is.
- A binary that is not in the `go install` directory (a copy, a package-manager install, a build from a checkout) is never replaced: the command says where `go install` writes and how to update by hand.
- A failed or interrupted update leaves the running binary as it was.

## Requirements

- Q1 `qrtx self-update` SHALL build the latest release tag with `go install` in a staging directory, check that the result is that version and starts, and only then replace the running binary, keeping the old one when anything fails.
- Q2 The build SHALL keep the running binary's build mode: its `CGO_ENABLED` and `-tags` build settings.
- Q3 The update SHALL replace only a binary that sits in the directory `go install` writes (`GOBIN`, else the first `GOPATH` entry's `bin`), and SHALL refuse every other path with a hand-update line.
- Q4 The background check SHALL run at most once in 24 hours, in a detached child, and the foreground command SHALL only read the child's recorded result, so no command waits for the network.
- Q5 The foreground notice SHALL appear only when the recorded latest release is higher than the running one, and SHALL name both versions.
- Q6 `qrtx auto notify|on|off|status` SHALL set a single three-level mode: `notify` (the default: check and notice), `on` (also install core and plugin updates), `off` (nothing). `qrtx plugin auto` SHALL keep controlling only plugins.
- Q7 The background check and install SHALL be skipped silently, without failing the command, for a development build, a pseudo-version, a missing `go`, a second update already running, and the update child itself; `qrtx self-update` run by hand SHALL say the reason and exit non-zero in those cases.
- Q8 After a core install made by auto-update, the new binary SHALL run `plugin update --quiet`, so plugins follow core in one pass.
- Q9 Commands that must stay stable (`--json`, hook calls, `sync`, `help`, `plugin`, `self-update`, `auto`) SHALL print no update notice and start no child, as for plugins today, and a host that embeds qrtx SHALL never start an update.

## Scenarios

- S1 (Q1) WHEN `self-update` runs at v0.11.0, `go list -m` reports v0.12.0 and the stub `go install` writes a binary that reports v0.12.0 THEN the binary at the `go install` directory is replaced, the output says `v0.11.0 -> v0.12.0`, and the exit code is 0.
- S2 (Q1) WHEN the latest release equals the running one THEN the output says it is up to date, the binary is untouched and no staging directory is left.
- S3 (Q1) WHEN the build fails, times out after 15 minutes, produces no file or two files, or produces a binary that reports another version or fails `help` THEN the old binary and its bytes are unchanged, the exit code is non-zero and the staging directory is gone.
- S4 (Q1) WHEN the final replace fails after the old binary was moved aside THEN the old binary is put back, and the message says to close programs that use it only when the error is a sharing violation (Windows), and otherwise gives the error itself.
- S18 (Q1,Q3) WHEN the `go install` directory is not writable THEN `self-update` fails before building, changes nothing, leaves no staging directory, and prints the error and the manual `go install` line.
- S5 (Q2) WHEN the running binary was built with `CGO_ENABLED=0` THEN the child's environment sets `CGO_ENABLED=0`, and when it was built with `-tags x` the child passes `-tags x`.
- S6 (Q3) WHEN `os.Executable()` (symlinks resolved) is not in the `go install` directory THEN `self-update` changes nothing, exits non-zero and names that directory and the manual `go install` line, and the background install does the same without a notice.
- S7 (Q4,Q5) WHEN a command starts, no check ran in 24 hours and mode is `notify` THEN a detached child records the latest release in `core-state.json` and the command's own output and exit code are unchanged.
- S8 (Q4) WHEN the last check was under 24 hours ago, or `self-update.lock` is held, THEN no child starts.
- S9 (Q5) WHEN `core-state.json` records v0.12.0 and the binary is v0.11.0 THEN one stderr line names both versions and `qrtx self-update`, and when it records v0.11.0 or lower, is unreadable, or records `"updatable":false` (the check child found the binary outside the `go install` directory, as in S6) THEN nothing prints.
- S17 (Q1) WHEN the plugin directory and the `go install` directory are on different volumes THEN the build is staged in a hidden directory inside the `go install` directory, the final rename stays on one volume and succeeds, and a stale staging directory there (older than 30 minutes) is removed by the next run.
- S10 (Q6) WHEN `auto on` is run THEN `qrtx auto status` shows `on`, the plugin flag is on too, and `qrtx plugin auto status` shows `on`; WHEN `auto off` THEN S7 and S9 stop happening and the plugin flag is off.
- S11 (Q6) WHEN a user ran only `plugin auto on` before this change THEN core mode is `notify`, no core install happens and `auto status` shows plugins `on` and core `notify`.
- S12 (Q6,Q8) WHEN mode is `on` and no attempt ran in 24 hours THEN the child looks up the latest and, when it is newer, installs it as in S1, then the new binary runs `plugin update --quiet` (which takes `update.lock` itself, so the core child must not hold it), and the result goes to `update.log`.
- S13 (Q7) WHEN the version is `(devel)`, a pseudo-version or `+dirty`, or `go` is not on `PATH`, THEN there is no check, no notice and no child, and `self-update` says why and exits non-zero.
- S14 (Q7) WHEN two `self-update` runs overlap THEN the second exits without building and says an update is running (the lock is `self-update.lock`, separate from the plugin `update.lock`), and a lock older than 30 minutes is taken over.
- S15 (Q9) WHEN the command is `--json`, a hook call, `sync`, `help`, `plugin`, `self-update` or `auto`, or `QRTX_PLUGIN_CHILD` is set, THEN no notice prints and no child starts, and `cli.Run` alone (embedded) starts none.
- S16 (Q3,Q1) WHEN the platform is Windows THEN the running `qrtx.exe` is renamed to `qrtx.exe.old` before the new file is moved in, `.old` is removed by the next `self-update` or background install, and a failed rename is the S4 path.

## Decisions

- D1 Install by `go install github.com/millerscout/qrtx/src/qrtx@vX.Y.Z` into a hidden staging directory inside the `go install` directory itself (the child's `GOBIN` points there), then on Unix rename the one file over the running binary, and on Windows rename the running exe aside first (S16), reusing the child environment, build limit, lock and restore code of plugin install. Rejected: staging under the plugin directory, because it can sit on another volume and the final rename would fail with a cross-device error. Rejected: downloading a binary from a release because releases are tags only and nothing builds or signs one; adding that is a different change.
- D2 The latest release is `go list -m -f {{.Version}} github.com/millerscout/qrtx@latest` run in a scratch directory with the plugin child environment. Rejected: the GitHub API, because it needs network rules and a token for rate limits and does not follow the user's `GOPROXY`.
- D3 The check runs only in a detached child (`qrtx self-update --check --quiet`, `QRTX_PLUGIN_CHILD=1`) that writes `core-state.json` with the time and the latest version; the foreground reads that file and never touches the network. Rejected: checking in the foreground, because a slow proxy would delay every command.
- D4 The default `notify` mode contacts the Go module proxy once a day without a prior opt-in, which is the one departure from the plugin rule that nothing is fetched unless the user asked. It sends nothing about the user or the project (the same call `go install` makes), and `qrtx auto off` or `QRTX_NO_UPDATE_CHECK=1` stops it. Rejected: off by default, because the requester chose notify-only so users learn of releases.
- D5 The mode lives in `auto.json` in the plugin directory (`{"mode":"notify|on|off"}`). `qrtx auto on` also sets the `plugins.json` flag, `auto off` clears it, and `auto notify` leaves it alone; both writes happen under `plugins.lock`, `auto.json` first, and `auto status` reads both files and shows each as it is, so a failure between the writes shows the true state rather than a false `on`. Because `plugin auto` keeps working and a user who ran only `plugin auto on` is not given core installs (S11). Rejected: reusing the `plugins.json` flag for core, because it would install core binaries for everyone who opted in to plugins only.
- D6 The target must be inside the `go install` directory, from `go env GOBIN GOPATH`, compared after resolving symlinks on both sides. `go env` runs with the user's own environment, not `childEnv`, which drops `GOBIN`. Rejected: installing next to a binary elsewhere or installing anyway, because it leaves two copies and the old one may shadow the new on `PATH`; the requester chose refuse.
- D7 Compare versions as `vX.Y.Z` triples and update only to a higher one; the check never downgrades. Rejected: string compare, because `v0.9.0` would sort above `v0.10.0`.
- D8 The new binary is verified before the swap by reading its module version with `debug/buildinfo` (as plugin install does) and running it with `help`; any mismatch or failure aborts (S3). Rejected: trusting `go install`'s exit code, because a wrong or broken binary would replace a working one.
- D9 A running sync daemon is left alone. The replace is a rename, so the daemon keeps its open copy, exits when every session is idle, and the next start uses the new binary. Rejected: stopping or restarting the daemon, because it would drop leases other sessions hold. Windows renames the running exe aside (S16), as that platform allows.
- D10 The core maintenance is added to `cli.MaintainPlugins` (renamed `Maintain`) and called from `src/qrtx/main.go` only, with the plugin skip rules (`skipMaintenance`) extended to `self-update` and `auto`. Rejected: a second hook in main, because two background spawns could race on the same lock.
- D11 `AutoUpdatePlugins`' interval, state-file, `update.lock` and spawn code are generalised to take the state file name and the child's arguments, so core and plugins share them; the plugin behaviour does not change. `clearStaleStaging` takes the directory and prefix so it also sweeps the hidden staging name in the `go install` directory (S17), and `pluginBuildLimit` becomes a package variable that tests set so S3's timeout runs in milliseconds. Core keeps its own `core-state.json` and `self-update.lock`. Rejected: sharing `update.lock`, because the chained `plugin update` of Q8 runs while the core child is alive and would find it held. Rejected: copying the function, because the two would drift.

## Risks

- A bad release is installed on every opted-in machine → D8 stops a wrong or non-starting binary, `notify` is the default, and `auto off` stops it; a release that starts but misbehaves is not caught.
- The user's `go install` directory is not on `PATH` before another copy → S6 refuses elsewhere, and the success message prints the path it wrote.
- The daily check phones the Go proxy by default → D4 documents it and gives `auto off` and `QRTX_NO_UPDATE_CHECK`.
- A build that needs a newer Go toolchain downloads it (`GOTOOLCHAIN=auto`, as for plugins) → the 15 minute limit applies and the failure leaves the old binary (S3).

Deploy: ship in one release; old binaries do not know `auto.json` or `core-state.json` and ignore them, and the first release with this change cannot update itself, so users install it once by hand with `go install`. Sequencing: the open change `repo-layout-src` moves the source under `src/`, so every path named here goes stale if it lands first; land this change first or re-ground its paths after that move. Update: that move landed first. The code now lives in `src/core` (root files and `cli/` under `src/core/`) and `src/qrtx/main.go`; this plan's file names are those of the old layout, and the install path is `src/qrtx` with no fallback to `cmd/qrtx` (requester's decision), so a binary built before the move reinstalls once by hand.

Rollback: revert the PR; `auto.json`, `core-state.json` and `update.log` are left behind and ignored, and a binary already updated stays a normal install that `go install ...@vX.Y.Z` can move back.

## Observed

- Releases are tags only: `.github/workflows/release-tag.yml` tags `vX.Y.Z` after ci; there is no goreleaser file, and `README.md` installs with `go install github.com/millerscout/qrtx/src/qrtx@latest`.
- The plugin mechanism to reuse is in `src/core/plugin_install.go`: `childEnv` (drops `GOBIN`, `GOWORK`, `GOFLAGS`, `GOTOOLCHAIN`, `GOOS`, `GOARCH`, `GOEXE`, sets `GOBIN`), the staging directory and 15 minute limit in `InstallPlugin`, `readBinVersion` (`debug/buildinfo`), `takePluginLock`, `lockHeld`, `writeJSONAtomic`, `PluginAutoInterval` (24h), `IsReleaseVersion` (`^v[0-9]+\.[0-9]+\.[0-9]+$`) and `AutoUpdatePlugins`.
- The trigger is `cli.MaintainPlugins(os.Args[1:], os.Stderr)` at `src/qrtx/main.go:17`, with `skipMaintenance` in `src/core/cli/plugin.go` skipping `plugin`, `sync`, `help`, `--json`, `--hook`, and the child (`QRTX_PLUGIN_CHILD`); `spawnPluginUpdate` starts the detached child with its output in `update.log`.
- `qrtx help` exits 0 (`qrtx help >/dev/null; echo $?` printed 0), so it can serve as the start check of D8.
- `src/core/plugin_install.go` removes stale staging with `clearStaleStaging`, which scans only the plugin directory for the `staging-` prefix, and bounds a build with the constant `pluginBuildLimit` (15 minutes), which no test can change.
- `src/core/cli/plugin_test.go` holds `TestPluginAutoSkipMaintenance`, whose should-skip and should-not-skip arguments exercise `skipMaintenance`.
- The plugin install tests in `src/core/plugin_install_test.go` are named `TestPluginInstall...` (for example `TestPluginInstallFailureKeepsOld`), so `-run PluginInstall` selects them.
- No `update`, `upgrade` or `version` command exists in `cli/` or `src/qrtx` (`grep` of those names found only `plugin update`).
- `docs/plugins.md` already documents plugin auto-update; `src/core/detach_unix.go` and `src/core/detach_windows.go` exist (they were at the repository root before the layout move).
- `qrtx change propose-context` found no overlapping change; the only open backlog item is `repo-layout-src`, which moves source under `src/`.

## Assumptions

- The user has a Go toolchain whenever they update, as for plugins.
- `go list -m ...@latest` returns the highest release tag (the repo has release tags), so the check can compare triples.
- The new tests are named `TestSelfUpdate...`, `TestSelfUpdateAuto...`, `TestAuto...` and `TestMaintain...`, so the `-run` filters of the Validate lines select them.
- A running daemon keeping its open copy of a replaced Unix binary is safe; no daemon file lock names the executable path.

## Non-goals

- No prebuilt binaries, no checksums or signature verification beyond Go's module checksum database, which `go install` already uses.
- No stopping or restarting the sync daemon, and no change to plugin pins (`--version` plugins stay pinned).
- No downgrade, no channel (pre-release or nightly), and no change to how releases are cut.
- No update of a program that embeds qrtx.

## Deferred

None.

## Tasks

### Phase 1 Core self-update command accepted

- [x] 1.1 Add `src/core/self_update.go` with `SelfUpdate(w io.Writer, opts)` and the latest-version lookup (D2), triple compare (D7), `go install` of `src/qrtx@vX.Y.Z` into staging with `CGO_ENABLED` and `-tags` read from `debug.ReadBuildInfo` settings (Q2), the verification of D8, the install-directory test of D6 and the swap with restore (Q1, S4, S16 rename-aside); verify: `go test . -run SelfUpdate`; covers S1,S2,S3,S4,S5,S6,S13,S14,S16,S17,S18
- [x] 1.2 In `src/core/plugin_install.go` expose the staging, lock and `childEnv` helpers that `SelfUpdate` needs, give `clearStaleStaging` a directory and prefix, and make `pluginBuildLimit` a variable, without changing plugin behaviour; verify: `go test . -run PluginInstall`; covers S3,S14
- [x] 1.3 Add `src/core/cli/self_update.go` with the command `qrtx self-update [--check] [--quiet]`, register it in `subUsage`, `dispatch` and `topUsage` in `src/core/cli/cli.go`; verify: `go test ./cli -run SelfUpdate`; covers S1,S2,S6,S13

### Phase 2 Check, notice and shared switch accepted

- [x] 2.1 Add to `src/core/self_update.go` the mode in `auto.json` (`notify` default, `on`, `off`), `core-state.json` (time, latest, `updatable`), and `CoreMaintenance(now, spawn)` that returns the notice of S9, applies the 24 hour throttle and `self-update.lock` of S8, honours `QRTX_NO_UPDATE_CHECK`, and spawns the check child (S7) or, in `on` mode, the install child (S12); tests in `src/core/self_update_auto_test.go`; verify: `go test . -run SelfUpdate`; covers S7,S8,S9,S11,S12,S13
- [x] 2.2 Add `src/core/cli/auto.go` with the command `qrtx auto notify|on|off|status`, setting the mode and the `plugins.json` flag as D5, and show both in `status`; verify: `go test ./cli -run Auto`; covers S10,S11
- [x] 2.3 Rename `MaintainPlugins` to `Maintain` in `src/core/cli/plugin.go`, generalise `spawnPluginUpdate` for the core child (D11), extend `skipMaintenance` (S15) and the should-skip cases of `TestPluginAutoSkipMaintenance` with `self-update` and `auto`, update `src/qrtx/main.go`, and make an install child run `plugin update --quiet` with the new binary after success (Q8); verify: `go test ./cli -run Maintain`; covers S12,S15
- [x] 2.4 Add the Unreleased bullet to `CHANGELOG.md`, and describe `self-update`, `auto`, the default check and `QRTX_NO_UPDATE_CHECK` in `docs/plugins.md` (retitled for updating) and `README.md`; verify: `go test ./cli -run Help`; covers S10

## Validate

- [x] V1.1 `go test . -run SelfUpdate` covers S1,S2,S3,S4,S5,S6,S13,S14,S16,S17,S18
- [x] V1.2 `go test . -run PluginInstall` covers S3,S14
- [x] V1.3 `go test ./cli -run SelfUpdate` covers S1,S2,S6,S13
- [x] V1.4 `go test . -run SelfUpdate` covers S7,S8,S9,S11,S12,S13
- [x] V1.5 `go test ./cli -run Auto` covers S10,S11
- [x] V1.6 `go test ./cli -run Maintain` covers S12,S15
- [x] V1.7 `go test ./cli -run Help` covers S10

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is the change `core-self-update`, planned before any code.
- C2 Rule 2: archive in the implementing PR → the archive move lands in the same PR as the code, after task 2.4 and V1.7.
- C3 Rule 3: Validate lines are targeted → every V line uses a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → apply uses the Edit tool and runs each test on its own.
- C5 Rule 5: Long test runs go in the background → the tests use a stub `go` and finish in seconds; any longer run goes in the background.

## Review

- R1 Q4,Q8,S8 the core child and the chained `plugin update` would both take `update.lock`, so the plugin pass finds it held and skips → core uses `self-update.lock` and `core-state.json` (D11, S8, S12, S14).
- R2 A3,Q6,S10 `auto off` promised no notice while the plugin-is-older note still prints with the plugin flag off, and `auto notify` leaves the plugin flag on → A3 now covers the core notice only and says `notify` leaves the plugin flag alone.
- R3 S12,Q4,D3 S12 relied on a recorded latest, but in `on` mode the foreground never reads one before installing → S12 now has the child look up the latest itself.
- R4 D6,D1 `childEnv` drops `GOBIN`, so `go env GOBIN` through it would report the wrong directory → D6 runs `go env` with the user's environment.
- R5 M3 [os.Executable] `sync_daemon.go:53` starts the daemon from `os.Executable()` and `tracker_exec.go:72` looks for plugins beside it → not a conflict because the new binary keeps the same path, so the next daemon start and plugin lookup use it (D9).
- R6 S16,Q3 `.old` cleanup had no owner → S16 says the next `self-update` or background install removes it.
- R7 [all-callers] Q3 `tracker_exec.go:133-139` `execTracker.bin()` has one call site and concerns tracker plugin names, not the install-directory test → not a conflict because Q3 constrains `os.Executable()`, not `bin()`.
- R8 [XDG_CONFIG_HOME] `providers/kit/credentials.go`, `telemetry/store.go`, `tracker_identity.go` read the same config base under their own file names → not a conflict because `auto.json` and `core-state.json` sit in the plugin directory, `qrtx/plugins`.
- R10 C5,S3 `pluginBuildLimit` is a const, so a 15 minute timeout cannot be tested in seconds → D11 and task 1.2 make it a variable.
- R11 D1,S16 D1 said rename over the running binary, which Windows cannot do → D1 now splits Unix and Windows.
- R12 S4,S18,D1 staging inside the `go install` directory fails with a permission error and S4's message named the wrong cause → S4 words the message by error type and S18 covers an unwritable directory.
- R13 S17,D11 `clearStaleStaging` only scans the plugin directory → D11 and task 1.2 give it a directory and prefix.
- R14 D5,S10,S11 `auto on` writes two files with no lock or order → D5 holds `plugins.lock`, writes `auto.json` first and has `status` show each file as it is.
- R15 S7 the `MODIFIES plugin-download/S4` tag pointed at a scenario about missing-plugin hints → the tag is removed and D4 records the departure from the plugin rule.
- R9 [skipMaintenance()] `cli/plugin.go:132` is the one place that skips commands → not a conflict because task 2.3 extends it for `self-update` and `auto` (S15).
