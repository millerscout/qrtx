```change
name: plugin-download
status: planning
packages: []
issues: ["file:sdd-3f5ltd"]
```

## Why

qrtx keeps its first-party plugins (the tracker plugins for GitHub, Jira, Kaneo and Planka, and the wiki plugins for S3, GCS and HTTP) out of the main binary, so a project that does not use one never pays for its dependencies. Today a user who turns one on must read an error, copy a long `go install github.com/millerscout/qrtx/cmd/qrtx-wiki-s3@latest` line, run it, and later remember to reinstall it when qrtx moves on, or the plugin and qrtx drift apart. This change adds `qrtx plugin install <name>`, which does that install for the user at the version of the qrtx that runs it, into a directory qrtx searches, plus `list` and `update` to keep the plugins in step, and an opt-in auto-update for plugins the user already installed. Nothing is ever downloaded without the user typing `qrtx plugin install` (or turning auto-update on, which only refreshes what they installed).

## User request

{: id="user-request"}
plugin-download: fetch a plugin (wiki, telemetry and others) when it is first needed, instead of go install by hand.

`plugin-download`: fetch a plugin (wiki, telemetry and others) when it is first needed, instead of `go install` by hand.

Deferred from qrtx change `wiki-object-store`.

Tracker: `file:sdd-3f5ltd`

Answers from the requester: the source is `go install`, "also we need the auto-update feature, is that possible?", and a plugin is fetched "Only on `qrtx plugin install`".

## Acceptance

- `qrtx plugin install wiki-s3` (also `qrtx-wiki-s3`) builds the first-party plugin `qrtx-wiki-s3` with `go install` at the running qrtx's release version, puts it in the plugin directory, and says where; afterwards `docs.wiki.driver: s3` finds it with no change to `PATH`.
- No command downloads anything unless it is `qrtx plugin install` or `qrtx plugin update`, or an auto-update the user turned on with `qrtx plugin auto on`; a missing plugin only prints `qrtx plugin install <name>`.
- `qrtx plugin list` shows each first-party plugin as installed (with its version and where it is) or not installed, and marks an installed one `outdated` when its version differs from qrtx's release version; `qrtx plugin update` reinstalls the outdated ones.
- With `qrtx plugin auto on`, a `qrtx` command that starts with an outdated installed plugin refreshes it in the background, without delaying or failing that command; with it off (the default) the command only prints a one-line notice.
- A failed install or update (no `go`, no network, a build error, a build of qrtx that is not a release) leaves every installed binary and `plugins.json` as they were and says what to do by hand.
- Plugins found next to qrtx or on `PATH` work as before, and the old `go install` line is still printed for a plugin name that is not first-party.

## Requirements

- Q1 `qrtx plugin install <name>` SHALL build the named first-party plugin with `go install <module>/cmd/qrtx-<name>@<version>` into a staging directory inside the plugin directory, in a temporary working directory with an explicit child environment (`GOBIN` the staging directory, `GOWORK=off`, `GOFLAGS` empty, `GOTOOLCHAIN=auto`, `GOOS`, `GOARCH` and `GOEXE` removed) and a 15 minute limit; it SHALL require exactly one new binary in staging, move it into place, and record its name, the version read from the built binary's build information (the requested version when that cannot be read), whether the version was pinned with `--version`, and the install time in `plugins.json`.
- Q2 The plugin lookup SHALL search `pluginDirs()`, then the plugin directory, then `PATH`; a plugin that is missing SHALL be reported with `qrtx plugin install <name>` when it is first-party and with the old `go install` line otherwise; no command other than the ones in Q1, Q4 and Q5 SHALL fetch or build anything.
- Q3 A failed install or update SHALL leave every installed binary and `plugins.json` byte-identical, SHALL remove its staging directory, and SHALL print the cause and the manual `go install` line; where the platform cannot replace a running binary, the old binary stays and the error says so.
- Q4 `qrtx plugin list` SHALL report, for every first-party plugin, installed or not, the recorded version, the path found, `pinned` where it was pinned, and `outdated` when a release-version qrtx runs and the recorded version of an unpinned plugin differs from it; `qrtx plugin update [name]` SHALL reinstall each outdated unpinned installed plugin (or the one named) at qrtx's version and SHALL fetch nothing for one that is not installed.
- Q5 `qrtx plugin auto on|off|status` SHALL set and show a flag in `plugins.json`, off by default. The `qrtx` binary's `main` SHALL, before any command except `plugin`, `sync`, a hook call, `--json` output or help, and only when qrtx is a release build, either print a one-line notice (flag off) or start `qrtx plugin update --quiet` in the background (flag on) when an unpinned installed plugin is outdated; the start SHALL happen at most once in 24 hours (the time kept in `auto-state.json`) and never while `update.lock` is held, and the command SHALL neither wait for it nor fail because of it.
- Q6 A plugin found next to qrtx or on `PATH` and a third-party plugin SHALL never be installed, replaced or reported as outdated by these commands; `install` SHALL warn when a copy of the plugin already exists next to qrtx or on `PATH`, saying which copy the lookup uses.
- Q7 A build of qrtx whose version does not match `^v[0-9]+\.[0-9]+\.[0-9]+$` (a `(devel)` build, a pseudo-version, a `+dirty` version) SHALL refuse `install` and `update` without `--version`, and the refusal SHALL say so; it SHALL show no `outdated` mark, print no notice and start no update.
- Q8 Concurrent `install` runs SHALL each end installed: the builds run apart in their own staging directories and only the move and the `plugins.json` write take the short `plugins.lock`.

## Scenarios

- S1 (Q1) WHEN `go` on `PATH` is a stub that writes `qrtx-wiki-s3` (`.exe` on Windows) into its `GOBIN` and `qrtx plugin install wiki-s3` runs for a qrtx at `v1.2.3` THEN the stub was called with `install github.com/millerscout/qrtx/cmd/qrtx-wiki-s3@v1.2.3` and an environment with `GOWORK=off`, an empty `GOFLAGS`, `GOTOOLCHAIN=auto` and no `GOOS`, `GOARCH` or `GOEXE`, the binary is in the plugin directory and executable, `plugins.json` records `wiki-s3` at `v1.2.3` (not pinned), the output names the path, and the staging directory is gone.
- S2 (Q1) WHEN the name is `qrtx-wiki-s3`, `wiki-s3` or `WIKI-S3` THEN the same plugin is installed; WHEN the name is `tracker-nope`, `wiki-../x` or empty THEN nothing runs and the error lists the first-party names; WHEN the stub writes two files or none THEN the install fails and installs nothing.
- S3 (Q2) WHEN a plugin is in the plugin directory only THEN `pluginPath` finds it after `pluginDirs()` and before `PATH`, a copy in a `pluginDirs()` directory wins over it, and WHEN `SetPluginDirs` has replaced `pluginDirs` with a directory that lacks the plugin THEN the installed one is still found.
- S4 (Q2) WHEN `docs.wiki.driver` is `s3`, nothing is installed and `docs gen` publishes THEN the error says `qrtx plugin install wiki-s3` and no `go` process ran; WHEN `tracker setup` finds `qrtx-tracker-jira` missing THEN it prints `qrtx plugin install tracker-jira`; WHEN the missing plugin is the third-party `fakeplug` THEN the old `go install` line is printed.
- S5 (Q3) WHEN the stub `go` fails, or is missing from `PATH`, or the network is off, or the version cannot be fetched THEN the exit is non-zero, an already installed older binary and `plugins.json` are byte-identical to before, no staging directory is left, and the message gives the cause and ends with the manual `go install` line; WHEN moving the binary into place fails THEN the old binary stays and the message says so.
- S6 (Q4) WHEN `wiki-s3` is installed at `v1.2.2`, `tracker-github` is not installed, and qrtx is `v1.2.3` THEN `list` shows `wiki-s3 v1.2.2 outdated` with its path and `tracker-github not installed`, and `update` reinstalls only `wiki-s3`; WHEN `wiki-s3` was installed with `--version v1.0.0` THEN `list` shows `pinned` and no `outdated`, and `update` leaves it, and WHEN `install wiki-s3` runs again without `--version` THEN it is unpinned.
- S7 (Q4) WHEN `update tracker-github` runs while it is not installed THEN it fetches nothing and says to use `install`.
- S8 (Q6) WHEN `qrtx-wiki-s3` is only on `PATH` THEN `list` shows `wiki-s3 not installed (found on PATH: <path>)` and `update` leaves it alone; WHEN a binary is in the plugin directory with no `plugins.json` entry THEN `list` shows it installed at `unknown` and not outdated; WHEN `install wiki-s3` runs while a copy is on `PATH` THEN the output warns and says the plugin directory copy is the one the lookup finds (and a copy next to qrtx would win over it).
- S9 (Q5) WHEN auto-update is off (the default), qrtx is a release build and an unpinned installed plugin is outdated THEN a command prints one line naming `qrtx plugin update` on stderr and starts nothing.
- S10 (Q5) WHEN auto-update is on and the same holds and a command starts THEN it returns without waiting for the update, the background `qrtx plugin update --quiet` runs, and the plugin is current afterwards; WHEN `auto-state.json` records an attempt under 24 hours ago, or `update.lock` is held, THEN no second update starts; WHEN the update fails THEN the command's exit code and output are unchanged, `plugins.json` is unchanged and `auto-state.json` records the attempt time.
- S11 (Q5) WHEN nothing is installed, every installed plugin is current or pinned, the command is `plugin`, `sync`, a hook call, has `--json` or is help, or `main` is not the qrtx binary (an embedding host calls `cli.Run`) THEN nothing is started, no notice is printed and no network is read.
- S12 (Q7) WHEN qrtx reports `(devel)`, `v1.2.4-0.20261204-abc123+dirty` or a pseudo-version THEN `install wiki-s3` without `--version` runs nothing and says a build that is not a release needs `--version`, `list` shows no `outdated`, no notice is printed and no update starts; with `--version latest` or `--version v1.2.3` it installs that.
- S13 (Q8) WHEN two `install` runs for different plugins overlap THEN both end installed and `plugins.json` lists both; WHEN a run was killed while holding `plugins.lock` (older than a minute) or leaving a staging directory THEN the next run clears them and succeeds; WHEN `update.lock` is older than 30 minutes THEN auto-update treats it as stale.

## Decisions

- D1 The source is `go install` of the plugin's `cmd/` package at qrtx's version, run with `GOBIN` pointing at a staging directory and the explicit child environment of Q1. Rejected: downloading prebuilt binaries, because the release workflow publishes tags only and no binary artifacts exist; and a `go install` straight into the plugin directory, because a failed build could leave a half-written binary there.
- D2 The default version is qrtx's own release version (`debug.ReadBuildInfo`, accepted only when it matches `^v[0-9]+\.[0-9]+\.[0-9]+$`) so a plugin and qrtx speak the same protocol; `--version` overrides it, `latest` is allowed, and a pre-release tag needs `--version`. Rejected: treating only `(devel)` as a development build, because Go 1.24 stamps a checkout build with a `+dirty` pseudo-version that `go install` cannot fetch; and always `@latest`, because a plugin newer than qrtx can speak a protocol qrtx does not know.
- D3 Only the first-party plugins in a fixed catalog can be installed; a test keeps the catalog equal to the directories under `cmd/` that start with `qrtx-tracker-` or `qrtx-wiki-`. Rejected: any `qrtx-*` name or a module path, because the command would then build and run arbitrary code the project did not publish.
- D4 The plugin directory is `$QRTX_PLUGIN_DIR`, else `qrtx/plugins` under the user config directory by the rule `identityPath` uses for its own file (`$XDG_CONFIG_HOME`, `~/.config`, `%AppData%`), without following `QRTX_IDENTITY`; the lookup adds it itself after `pluginDirs()`, so a host that calls `SetPluginDirs` still finds installed plugins, and it shadows a `PATH` copy but not one in `pluginDirs()`. Rejected: `$GOBIN` or `~/go/bin`, because qrtx would overwrite binaries it did not put there; putting it inside `pluginDirs`, because `SetPluginDirs` would drop it; and following `QRTX_IDENTITY`, because tests that set it for other reasons would move the plugin directory.
- D5 Auto-update is opt-in with `qrtx plugin auto on`, stored in `plugins.json`, and it only refreshes unpinned plugins the user already installed with `install`. Rejected: on by default, because the requester chose to fetch only on `qrtx plugin install`; and updating inline before running the plugin, because a build takes minutes and a wiki op times out in 30 seconds.
- D6 The trigger is a function in `cli` called only from `cmd/qrtx/main.go`, never from `cli.Run`, so the sync daemon and hosts that embed qrtx never start it; it skips `plugin`, `sync`, hook calls, `--json` output and help. It starts `qrtx plugin update --quiet` through a spawn helper with a build-tagged file for Unix (new session, so a hook timeout or Ctrl-C does not kill it) and one for Windows (detached process), with its standard streams sent to `update.log` in the plugin directory, and sets `QRTX_PLUGIN_CHILD=1` so the child starts no further update. The 24-hour throttle lives in `auto-state.json` and `update.lock` (written with the owner's pid and time) is held for the whole update, so a second run skips while it is held and calls it stale after 30 minutes, longer than the 15 minute build limit. Rejected: running it from `runPlugin` or `cli.Run`, because embedding hosts run that code with another executable and version; and a timer in the daemon, because it would put network work in a process that must stay quiet.
- D7 With auto-update off, an outdated unpinned plugin gets a one-line stderr notice at most once per run, and only for a release build of qrtx. Rejected: staying silent, because an old plugin can fail against a new qrtx with a protocol error the user cannot connect to the cause; and noticing in a development build, because every plugin differs from it.
- D8 `plugins.json` is the record of what `install` put in the plugin directory; its version comes from the built binary's build information (`debug/buildinfo`), so `--version latest` records the real version and a binary the file does not list is reported as installed with version `unknown` and is not outdated-checked. A pinned plugin (installed with `--version`) is skipped by `update` and auto-update until `install` runs again without it. Rejected: recording the requested version, because `latest` would stay outdated forever; asking each plugin for a `--version` flag, because plugins speak the adapter protocol; and letting `update` reset pins, because it would silently replace what the user chose.
- D9 `plugins.json` and the binaries stay byte-identical on failure (Q3). The attempt time and throttle go to a separate `auto-state.json`, written by temp file and rename. `install` and `update` take `plugins.lock` only for the short move-and-write, wait for it up to 30 seconds and fail after that, and treat it as stale after a minute; the builds do not hold it. Rejected: one lock around the whole build, because overlapping installs of large plugins would block each other for minutes; and keeping the attempt time in `plugins.json`, because a failed update must leave that file unchanged.
- D10 Telemetry is not a plugin: it is part of the qrtx binary today, so the catalog holds the tracker and wiki plugins only. Rejected: adding a telemetry plugin now, because splitting the code is the separate backlog `repo-layout-src`.
- D11 One helper `installHint(name)` returns `qrtx plugin install <name>` for a first-party name and the old `go install …@latest` line for any other, and `pluginPath`, `execWiki` and `tracker setup` all call it. Rejected: first-party text everywhere, because a third-party plugin cannot be installed by this command.
- D12 On Windows moving the new binary over a running one can fail; then the old binary stays and the error says to close the program that uses it. Rejected: renaming the old one aside, because it leaves files to clean up and a half-replaced state.

## Risks

- `go` is missing or the network is off at the moment the user needs the plugin → the error names the cause and prints the manual `go install` line, and nothing installed changes (S5).
- A background update is killed halfway or two run at once → staging directory and rename keep the installed binary whole, `update.lock` goes stale after 30 minutes, and the 24-hour throttle bounds retries (S10, S13).
- A plugin newer or older than qrtx fails with a protocol error → the default version is qrtx's own, `list` marks the skew and the notice names `qrtx plugin update` (S6, S9).
- `go install` runs inside a project with its own `go.mod`, `GOFLAGS` or cross-compile variables → the child environment is built explicitly in a temporary directory (S1).
- A developer's real plugin directory leaks into tests → the `qrtx` and `cli` test setups set `QRTX_PLUGIN_DIR` to a temporary directory (task 1.3).

Deploy: n/a (the command and directory are new; an older qrtx ignores the plugin directory and keeps finding plugins next to it or on `PATH`).

Rollback: n/a (`git revert` removes the command; installed plugins, `plugins.json` and `auto-state.json` stay in the plugin directory and are removed by deleting it).

## Observed

`tracker_exec.go` defines `pluginDirs` (set to `executableDirs`, replaceable with `SetPluginDirs`), `pluginPath` (searches `pluginDirs()` then `PATH` and returns an unavailable `*AdapterError` naming the places searched), `FindPlugin` and `runPlugin`. `docs_wiki_exec.go` line 51 appends `; install it with: go install github.com/millerscout/qrtx/cmd/<bin>@latest` to a missing wiki plugin. Tests that assert the old hint or reach `pluginPath`: `docs_wiki_exec_test.go` (line 122), `cli/docs_test.go` (line 436), `cli/setup_test.go` (line 218), `cli/setup_switch_test.go` (line 147), `tracker_setup_test.go`, `plugin_path_test.go` (`stubPluginDirs`, `writeExecutable`). `cli/setup.go` line 460 prints the same `go install` line for a tracker plugin; `cli/cli.go` line 714 names `go install` for qrtx itself and stays. `tracker_identity.go` has `identityPath`, which resolves `<user config dir>/qrtx/identity.yaml` from `$QRTX_IDENTITY`, `$XDG_CONFIG_HOME`, `~/.config` or `%AppData%`; `providers/kit/credentials.go` and `telemetry/store.go` read the same config base under their own names, so `qrtx/plugins` does not collide. `cli/telemetry.go` line 478 reads the version with `debug.ReadBuildInfo`. `cli/cli.go` has `topUsage`, the `subUsage` map, `Run` (shared with embedding hosts) and `dispatch`, which routes `tracker`, `docs`, `sync` and `telemetry`; `cmd/qrtx/main.go` is the qrtx binary's entry. The directory `cmd/` holds `qrtx`, `qrtx-tracker-github`, `qrtx-tracker-jira`, `qrtx-tracker-kaneo`, `qrtx-tracker-planka`, `qrtx-wiki-gcs`, `qrtx-wiki-http` and `qrtx-wiki-s3`. `.github/workflows/release-tag.yml` only creates tags: no binary artifacts are published. `docs/providers.md` lines 8 to 11 and 110, `docs/wiki-protocol.md` line 21 and `README.md` list the manual `go install` lines. `CONTRIBUTING.md` says `go install …@vX.Y.Z` installs a release and that a bullet under `## Unreleased` in `CHANGELOG.md` releases it.

New names this plan adds, absent from the repository today: `plugin_install.go`, `plugin_install_test.go`, `cli/plugin.go`, `cli/plugin_test.go`, `PluginCatalog`, `PluginInstallDir`, `InstallPlugin`, `UpdatePlugins`, `ListPlugins`, `PluginInfo`, `AutoUpdatePlugins`, `IsReleaseVersion`, `plugins.json`, `auto-state.json`, `plugins.lock`, `update.lock`, `update.log`, `QRTX_PLUGIN_DIR`, `QRTX_PLUGIN_CHILD`, `qrtx plugin`, `plugin install`, `plugin list`, `plugin update`, `plugin auto`, `--quiet`, `--version`, `docs/plugins.md`, `installHint`, `runPluginCmd`, `spawn_unix.go`, `spawn_windows.go`, `debug/buildinfo`, `TestMain` (the `qrtx` package has none today; `cli` may). Test selectors used: `WikiExec` (matches `TestWikiExecMissingPlugin` in `docs_wiki_exec_test.go`), `Setup`, `Help` (`TestHelpWritesNothing` in `cli/help_test.go`), `PluginInstall`, `PluginPath`, `PluginAuto` and `Plugin`.

## Assumptions

- A user who installs a plugin has `go` on `PATH`; one without it follows the printed manual line or installs a release by other means.
- qrtx's release tags `vX.Y.Z` exist for every released version, because `release-tag.yml` creates them.

## Non-goals

- Downloading prebuilt binaries, checksums or signatures (there are no binary releases).
- Installing third-party plugins, or removing a plugin (`rm` of the file and its `plugins.json` entry is by hand).
- Fetching a plugin the first time it is needed without the user typing a command.
- Moving telemetry or any built-in code into a plugin, and the `src/` layout (`repo-layout-src`).
- Pre-release tags (`v1.2.3-rc1`) as a default plugin version; they need `--version`.

## Deferred

- Prebuilt plugin binaries in releases, when the project publishes them: a later slug could add a faster source beside `go install`.
- `qrtx plugin remove`.

## Tasks

### Phase 1 Install, list, update accepted

- [ ] 1.1 Add `plugin_install.go` with `PluginCatalog`, `PluginInstallDir`, `IsReleaseVersion`, the `plugins.json` read and write guarded by `plugins.lock` (30 second wait, stale after a minute), and `InstallPlugin(name, version string, w io.Writer)` that builds in a staging directory inside the plugin directory with the child environment and 15 minute limit of Q1, requires one new binary, reads its version with `debug/buildinfo`, moves it into place, records it (pinned when a version was given), warns about a copy next to qrtx or on `PATH`, refuses a build that is not a release without a version, and clears stale staging directories and locks; verify: `go test . -run PluginInstall`; covers S1,S2,S5,S8,S12,S13
- [ ] 1.2 In `plugin_install.go` add `ListPlugins` returning a `PluginInfo` per catalog plugin (installed or not, recorded version, path, pinned, outdated, found on `PATH`) and `UpdatePlugins(name string, w io.Writer)` that reinstalls only outdated unpinned installed plugins at qrtx's version; verify: `go test . -run PluginInstall`; covers S6,S7,S8,S12
- [ ] 1.3 In `tracker_exec.go` make `pluginPath` search `PluginInstallDir()` after `pluginDirs()` and before `PATH` and call `installHint`, defined there for first-party and other names; in `plugin_path_test.go` and the `TestMain` of the `qrtx` and `cli` packages (add one where missing) set `QRTX_PLUGIN_DIR` to a temporary directory, and add the `SetPluginDirs` case; verify: `go test . -run PluginPath`; covers S3,S4
- [ ] 1.4 In `docs_wiki_exec.go` replace the appended `go install` line with `installHint` and update `docs_wiki_exec_test.go` and `cli/docs_test.go`; verify: `go test . -run WikiExec`; covers S4
- [ ] 1.5 In `cli/setup.go` print `installHint` instead of the `go install` line and update `cli/setup_test.go` and `cli/setup_switch_test.go`; verify: `go test ./cli -run Setup`; covers S4
- [ ] 1.6 Add `cli/plugin.go` with `runPluginCmd` (`install`, `list`, `update`, `--version`, `--quiet`, `--json` for list), register `plugin` in `subUsage`, `dispatch` and `topUsage` in `cli/cli.go`, and test it in `cli/plugin_test.go` with a stub `go` that writes `.exe` on Windows; verify: `go test ./cli -run Plugin`; covers S1,S2,S5,S6,S7,S8,S12

### Phase 2 Auto-update accepted

- [ ] 2.1 In `plugin_install.go` add `AutoUpdatePlugins` that applies Q5: the notice when the flag is off, otherwise the 24-hour throttle in `auto-state.json` and `update.lock` (owner pid and time, stale after 30 minutes) deciding whether to call the spawn function, recording the attempt time; and add `plugin auto on|off|status` in `cli/plugin.go`; verify: `go test . -run PluginAuto`; covers S9,S10,S11,S12,S13
- [ ] 2.2 Add `spawn_unix.go` and `spawn_windows.go` in `cli` (build-tagged) that start `qrtx plugin update --quiet` detached with output to `update.log` and `QRTX_PLUGIN_CHILD=1`, and call it from `cmd/qrtx/main.go` before the command, skipping the commands and the child of Q5 and ignoring every error; verify: `go test ./cli -run PluginAuto`; covers S9,S10,S11
- [ ] 2.3 Add `docs/plugins.md` describing install, list, update, auto-update, pins and the plugin directory, point `docs/providers.md`, `docs/wiki-protocol.md` and `README.md` at it, and add the Unreleased entry to `CHANGELOG.md`; verify: `go test ./cli -run Help`; covers S1

## Validate

- [ ] V1.1 `go test . -run PluginInstall` covers S1,S2,S5,S6,S7,S8,S12,S13
- [ ] V1.2 `go test . -run PluginPath` covers S3,S4
- [ ] V1.3 `go test . -run PluginAuto` covers S9,S10,S11,S12,S13
- [ ] V1.4 `go test ./cli -run Plugin` covers S1,S2,S5,S6,S7,S8,S9,S10,S11,S12
- [ ] V1.5 `go test ./cli -run Setup` covers S4
- [ ] V1.6 `go test . -run WikiExec` covers S4
- [ ] V1.7 `go test ./cli -run Help` covers S1

## Constitution

- C1 Rule 1: sdd plans with sdd → this plan is the change `plugin-download`, planned before any code.
- C2 Rule 2: archive in the implementing PR → the archive move lands in the same PR as the code, after task 2.3 and V1.7.
- C3 Rule 3: Validate lines are targeted → every V line uses a `-run` filter.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test, commit or push → apply uses the Edit tool and runs each test on its own.
- C5 Rule 5: Long test runs go in the background → the tests use a stub `go` and finish in seconds; any longer run goes in the background.

## Review

- R1 Q3,S10,Q5 a failed auto-update records the attempt time but Q3 keeps `plugins.json` unchanged → the attempt time and throttle live in `auto-state.json` (D9, S10).
- R2 D6,S13,D9 a lock that goes stale in 10 minutes is shorter than a build, and the wait rule was missing → `plugins.lock` covers only the move and write (wait 30 seconds, stale after a minute), `update.lock` covers the whole update and goes stale after 30 minutes, above the 15 minute build limit (D6, D9, Q8).
- R3 Q7,S12,D2 `(devel)` is not the only non-release version → a release is only `^v[0-9]+\.[0-9]+\.[0-9]+$` (D2, Q7, S12 covers `+dirty` and pseudo-versions).
- R4 Q4,Q5,D7,Q7 a non-release build would mark every plugin outdated and spawn refused updates → Q7, Q4, D7 and S12 skip the mark, notice and update then.
- R5 Q1,D8,S6 `latest` or a pin would stay outdated or be downgraded → the recorded version is read from the binary, pins are recorded and skipped by `update` and auto-update (D8, S6).
- R6 Q2,S3 the lookup searches `pluginDirs()`, not the executable → Q2 and S3 say so and S3 covers `SetPluginDirs`.
- R7 D4,tasks tests that reach `pluginPath` would see a real plugin directory, and `QRTX_IDENTITY` would move it → D4 drops that dependency and task 1.3 sets `QRTX_PLUGIN_DIR` in both packages' test setup.
- R8 Q2,S4 the old hint sits in `docs_wiki_exec.go`, `cli/setup.go` and four tests, and third-party names exist → D11 adds `installHint`, tasks 1.3 to 1.5 name the sites and tests, S4 covers the tracker path and `fakeplug`, and `topUsage`, README, CHANGELOG are in tasks 1.6 and 2.3.
- R9 D6,Q5 the trigger in `cli.Run` would run in hosts, in the child and on every hook → the trigger is called from `cmd/qrtx/main.go` only, skips `plugin`, `sync`, hooks, `--json` and help, and the child sets `QRTX_PLUGIN_CHILD=1` (D6, S11).
- R10 D6,D12 detaching is not portable and Windows cannot replace a running binary → D6 names the build-tagged spawn files and log file, D12 and Q3 say the old binary stays, S1's stub writes `.exe` on Windows.
- R11 Q1,D1 the child environment was incomplete → Q1 and S1 set and assert `GOBIN`, `GOWORK`, `GOFLAGS`, `GOTOOLCHAIN` and clear `GOOS`, `GOARCH`, `GOEXE`; exactly one binary is required (S2).
- R12 Q6,S8,D4 the plugin directory shadows a `PATH` copy and an `unknown` binary was unspecified → Q6 and S8 add the warning, the shadow rule (D4) and the `unknown` case.
- R13 [uncited-writer XDG_CONFIG_HOME] `providers/kit/credentials.go`, `telemetry/store.go` → not a conflict because both read the same config base under their own names (`credentials.yaml`, `qrtx/telemetry`), and `qrtx/plugins` does not collide.
- R14 C1 to C5 the docs and help text were uncovered → tasks 1.6 and 2.3 and V1.7 cover `topUsage`, README, `docs/plugins.md` and CHANGELOG (CONTRIBUTING requires the Unreleased bullet).
