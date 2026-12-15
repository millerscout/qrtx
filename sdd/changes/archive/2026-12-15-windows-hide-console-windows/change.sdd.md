```change
name: windows-hide-console-windows
status: complete
packages: []
issues: [github:millerscout/qrtx#216]
```

## Why

On Windows 11 with Windows Terminal as the default terminal, a user of the Claude Code desktop app sees console windows open and close about once a second while a session is active (issue #216, qrtx v0.11.43). Two sources: the `qrtx sync serve` daemon is started with `DETACHED_PROCESS`, so it has no console and every `git.exe` it runs gets a new one (each also starts `OpenConsole.exe`); and the hooks `qrtx skills install --hooks` writes call `qrtx.exe`, a console-subsystem program, from a parent with no console, so every hook call (PostToolUse fires on every tool call) opens one.

The approach: fix it at the root of each process tree instead of at each of the 32 `exec.Command` sites. A process that owns a hidden console (`CREATE_NO_WINDOW`) lets every child inherit it, so no child opens a window. The daemon and the other detached children get `CREATE_NO_WINDOW` in place of `DETACHED_PROCESS`; the hooks call a tiny GUI-subsystem launcher, built at install time, that starts qrtx under `CREATE_NO_WINDOW` and passes stdin, stdout and the exit code through. The launcher is the workaround the reporter confirmed. The few git calls the daemon makes on every tick also get an explicit no-window flag, so a daemon started by hand from a GUI parent stays quiet too.

## User request

"got a new issue reported on qrtx" → issue millerscout/qrtx#216: on Windows, the qrtx sync daemon and the hooks open a console window for every git/qrtx call. Suggested fix from the reporter: start child processes with `HideWindow` and `CREATE_NO_WINDOW`, never `DETACHED_PROCESS` for the daemon, make the hook commands not open a window, and optionally batch or cache the repeated `git rev-parse` and `git worktree list` calls. The user chose to build the hook launcher at install time (a `windowsgui` shim built with `go build`).

## Acceptance

- On Windows with Windows Terminal as the default terminal, a session that runs for a minute with the daemon alive and hooks installed opens no console window and starts no `OpenConsole.exe` (the reporter's 20 to 25 second process log shows no `OpenConsole.exe` paired with `git.exe`).
- `qrtx sync serve` auto-started by a heartbeat owns a hidden console, outlives the process that started it, and `qrtx sync status` and `qrtx sync stop` work as before.
- `qrtx install` and `qrtx skills install --hooks` on Windows write hook commands that call the launcher, the hooks still read the hook JSON on stdin, print their output on stdout and return qrtx's exit code, and one run of the installer leaves one hook per event, not the old plain-`qrtx` hook next to the new one.
- On macOS and Linux nothing about the hooks or the daemon changes.
- When the launcher cannot be built (no Go toolchain, build error), the installer says so, keeps the plain `qrtx` hooks and exits 0; it does not leave a hook that points at a missing file.

## Requirements

- Q1 The qrtx daemon on Windows SHALL run under its own hidden console, so the `git` children it starts open no console window.
- Q2 Every other detached child of qrtx on Windows (the plugin updater, the telemetry daemon) SHALL be started with a hidden console, not with no console.
- Q3 The git calls the daemon makes (`gitToplevel`, `worktreesOf` and the tracker-state calls, which foreground commands also use) SHALL carry the no-window flag on Windows, so they stay hidden when the daemon's own console is missing.
- Q4 The hooks that qrtx installs on Windows SHALL run through a launcher that hides its console window and passes stdin, stdout, stderr and the exit code through unchanged.
- Q5 The installer SHALL replace an older plain-`qrtx` hook with the launcher hook, and removal and detection SHALL treat both forms as qrtx hooks.
- Q6 The installer SHALL fall back to the plain `qrtx` hooks, with a message, when it cannot build the launcher, and a hook SHALL never name a launcher file that does not exist.
- Q7 Behaviour on macOS and Linux, and the output of `sync` and `skills` commands, SHALL stay as it is.
- Q8 The telemetry hook that `qrtx telemetry enable` installs SHALL use the launcher on Windows, and enable, re-enable and disable SHALL leave one telemetry hook, never an orphaned or duplicate one.
- Q9 Only the commands that write hooks (`install`, `skills install`, `skills install --global`, `telemetry enable`) SHALL build the launcher; no other command, and no `--check`, `--dry-run`, `--heal`, `remove` or `skills refresh` run, writes it.

## Scenarios

- S1 (Q1) WHEN a hook heartbeat auto-starts the daemon on Windows THEN the daemon process is created with `CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP` and without `DETACHED_PROCESS`, and `qrtx sync status` shows it running after the starting process exits.
- S2 (Q1) WHEN the daemon runs `git rev-parse --show-toplevel` or `git worktree list --porcelain` THEN no new console window appears and no `OpenConsole.exe` starts (manual check on Windows with the reporter's process log).
- S3 (Q2) WHEN `qrtx plugin update` or the telemetry daemon spawns a detached child on Windows THEN the child gets `CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP`, and its `go install` children open no window.
- S4 (Q3) WHEN the daemon is started by hand from a parent with no console THEN its git calls on the tick still open no window.
- S5 (Q4) WHEN Claude Code runs the PostToolUse hook through the launcher with hook JSON on stdin THEN qrtx receives the JSON, its stdout reaches Claude Code, and the launcher exits with qrtx's exit code, with no window shown.
- S6 (Q4) WHEN the launcher cannot find or start qrtx THEN it exits non-zero with the reason on stderr, which Claude Code reports as a failed hook, and it does not hang.
- S7 (Q5) WHEN `qrtx install` runs on Windows in a settings file that already has the plain `qrtx sync heartbeat --hook --quiet` hooks THEN each event ends with one qrtx hook, calling the launcher, and a second run changes nothing.
- S8 (Q5) WHEN `qrtx remove` or the installer's replace mode (heal finding a launcher that is gone) runs THEN hooks of both forms (`qrtx ...` and `"<launcher>" ...`) are removed and hooks that are not qrtx's stay.
- S9 (Q6) WHEN `go` is not on PATH or the launcher build fails THEN the installer writes the plain `qrtx` hooks, prints one line saying why windows may still flash, and exits 0.
- S10 (Q6) WHEN the launcher file is deleted after install and the installer runs again THEN it is rebuilt before the hook command is written.
- S11 (Q7) WHEN the same commands run on macOS or Linux THEN the hook commands, the detach flags (`Setsid`) and the installer output are the ones from before this change.
- S12 (Q9) WHEN `qrtx install --check`, `--dry-run`, a `maintainHeal` run, `qrtx remove` or `skills refresh` runs on Windows THEN no `go build` starts and no launcher file is written or changed.
- S13 (Q8) WHEN `qrtx telemetry enable` runs on Windows after `qrtx install` THEN the telemetry SessionStart hook calls the launcher, a second `enable` changes nothing, and `telemetry disable` removes it whether it holds the launcher or the plain form.
- S14 (Q5) WHEN a settings file holds a sync hook in the older absolute-path form (`"C:\...\qrtx.exe" sync heartbeat --hook --quiet`, backslashes doubled by `%q`) THEN installing rewrites it to the launcher form, and `isSyncCommand` recognises it on every platform.
- S15 (Q6) WHEN the launcher build fails and a launcher-form hook already exists and its file is still there THEN the existing hook is left as it is; when its file is gone THEN it is rewritten to the plain `qrtx` form.

## Decisions

- D1 Hide windows at the root of each process tree: the daemon, the detached children and the hook launcher own a hidden console that their children inherit. Rejected: adding `HideWindow` and `CREATE_NO_WINDOW` to all 32 `exec.Command` sites because the root fix covers them with a few lines, and a new site added later would again be missed.
- D2 The three `detach_windows.go` helpers use `CREATE_NO_WINDOW | CREATE_NEW_PROCESS_GROUP`, and keep `CREATE_NEW_PROCESS_GROUP` so Ctrl-C in the parent's console does not reach the daemon. Rejected: keeping `DETACHED_PROCESS` because it leaves the daemon without a console, which is the bug.
- D3 The git calls on the daemon tick (`gitToplevel` in `src/core/sync.go`, `worktreesOf` in `src/core/sync_watch.go`, `src/core/tracker_state.go` and `src/core/tracker_lifecycle.go`) call a new `hideWindow(cmd)` that sets `HideWindow` and `CREATE_NO_WINDOW` on Windows and does nothing elsewhere. Rejected: wrapping every spawn site, see D1.
- D4 The launcher is a GUI-subsystem program, so it has no console of its own: it starts qrtx with `CREATE_NO_WINDOW`, so qrtx and its children run under a hidden console. It is a single Go file embedded in the qrtx binary and built by `qrtx install` with `go build -ldflags "-H=windowsgui"` into the plugin install directory (`qrtx.PluginInstallDir()`) as `qrtx-hook.exe`; the absolute qrtx path is written into the temporary copy of the source as a Go string constant (`strconv.Quote`), not passed with `-X`, so a path with spaces such as `C:\Users\Jane Doe\go\bin\qrtx.exe` needs no ldflags quoting. Rejected: patching the PE subsystem of a copy of `qrtx.exe` because binary patching is fragile; and shipping a prebuilt launcher because qrtx has no release binaries (`go install` only). The user chose the build-at-install route.
- D5 The launcher is not versioned with qrtx: it only starts the `qrtx` named by `target` (falling back to `qrtx` on PATH when `target` is missing) and forwards. It is rebuilt on every `qrtx install` (and `skills install`, `telemetry enable`), so a changed embedded source reaches the user the next time they run one of those, and no other command rebuilds it (Q9); a self-update that replaces `qrtx.exe` in place needs no rebuild. Rejected: rebuilding on every hook call because it would cost a compile per tool call.
- D6 `hookCommand()` (`src/core/cli/cli.go`) stays free of side effects: on Windows it returns the quoted launcher path when the launcher file already exists, else the old value. A new `ensureHookShim()` builds the launcher and is called only by the four write paths (`skills install`, `skills install --global`, `telemetry enable`, `qrtx install` through `installEnv` when it is not a dry run or check) before they call `hookCommand()`. `maintainHeal` (`src/core/cli/install.go:45-66`), `--check`, `--dry-run`, `--heal`, `remove` and `skills refresh` never call it. Rejected: building inside `hookCommand()` because `installEnv` calls it on nearly every qrtx command through `maintainHeal`, so an ordinary command would run `go build` and a dry run would write a file.
- D6a The temp-build guard (`isTempBuild` in `cli.go:793`, `telemetry.go:109`, `install.go:184`) runs on the qrtx path the launcher would target, before `ensureHookShim` builds anything, so a `go run` or `go test` binary never gets a launcher. Rejected: leaving the guard on the returned command because a launcher path in the plugin directory is never a temp build and would hide it.
- D7 `MergeSyncHooks` rewrites, in place, any existing sync hook whose arguments match and whose program `isSyncCommand` accepts (plain `qrtx`, a quoted absolute `qrtx.exe` path, or the launcher) when its command differs from the new one, instead of appending. `isSyncCommand` and `SyncHookPrograms` split the program on both `/` and `\` (not `filepath.Base`, which does not split a Windows path on macOS and Linux) and accept `qrtx-hook.exe`. On a failed build with a launcher hook already present, the hook is kept when its file exists and rewritten to plain `qrtx` when it does not (S15). Rejected: removing and re-adding because it would reorder the user's other hooks, and appending because every event would run twice.
- D7a The telemetry hook (`src/core/cli/telemetry.go:109-126`, `src/qrtx-telemetry/setup.go`) matches an existing hook by arguments and program base name in `hasHook`, `removeHook` and the stored `Install.Hook`, so enable replaces a plain hook with the launcher form in place and disable removes either form. `runsTelemetry` runs `<command> telemetry --help` through the launcher, which must return the exit code. Rejected: leaving telemetry on the exact-string match because enable after install would append a second hook, and disable would leave the plain one.
- D1a Residue: a user whose launcher build fails keeps plain `qrtx` hooks (S9), and those still open a window per call. The installer's one-line message says so. Hook-run qrtx children (`prsync.go`, `tracker_exec.go`, `finish.go`) inherit the launcher's hidden console, and the foreground `go install` and `git` sites in `self_update.go`, `plugin_install.go` and `cli/setup.go` run in a console the user already has, so they need no change. Rejected: hiding windows at those foreground sites too because they run in a console the user already has and a hidden flag there would lose visible output.
- D8 Caching or batching the repeated `git rev-parse` and `git worktree list` calls is not part of this change. Rejected: doing it here because it changes daemon behaviour (staleness) and needs its own scenarios; it goes under Deferred.

## Risks

- A hidden console that the daemon owns is harder to see when something hangs → the daemon already logs to `sync.log` in the state directory, which `qrtx sync status` names; no change to it.
- The launcher might break stdin or the exit code of a hook → the launcher is under 60 lines, a Windows-only Go test (`TestHookShim`, skipped elsewhere) runs a built launcher against a fake target and checks stdin, stdout and the exit code, and the S5 check is manual with Claude Code (V1.6). S1 to S6 run only on Windows or by hand; the others run on every platform through the injected builder.
- `go build` at install time is slow or has no network for module download → the launcher imports only the standard library and builds from a file argument, so it needs no module download; a failure falls back to plain hooks (S9).
- A Windows check cannot run on the macOS development machine → cross-compile with `GOOS=windows go vet` and `go build` in the Validate lines, run the pure logic (hook merge and migration) on every platform, and make the window check a named manual task for the reporter or a Windows machine.
- PRs: one for the change
- Deploy: ship in one release. Existing Windows users stop seeing hook windows only after they run `qrtx install` once: self-update, `skills refresh`, `--heal` and `maintainHeal` never build the launcher (Q9). Until then their plain-`qrtx` hooks keep working, and the new daemon flags (which fix the daemon's git windows) take effect with the next daemon start (`qrtx sync stop`, then the next heartbeat). The changelog fragment says so.
- Rollback: revert the release; a hook that names `qrtx-hook.exe` keeps working as long as the file exists, and `qrtx install` of the older version writes the plain hooks (the old `isSyncCommand` does not match the launcher form, so it would add them next to the launcher ones; the changelog fragment says to remove the `qrtx-hook.exe` entries from the settings file by hand first).

## Observed

- Issue millerscout/qrtx#216, read with `gh api repos/millerscout/qrtx/issues/216`: reporter on v0.11.43, Windows 11, Windows Terminal default; logged new processes for 25 s and saw each daemon `git.exe` paired with an `OpenConsole.exe`; confirmed a `-H=windowsgui` launcher with `HideWindow` and `CREATE_NO_WINDOW`, and a daemon run through it, opened no windows over 20 s.
- `src/core/detach_windows.go:10-16`, `src/core/cli/spawn_windows.go:10-17` and `src/qrtx-telemetry/detach_windows.go` set `CreationFlags: detachedProcess | createNewProcessGroup` (`0x8 | 0x200`); `detachedProcess` means no console.
- `src/core/sync_daemon.go:74-77` starts the daemon with `exec.Command(prog, args...)` then `detach(cmd)`; `src/core/cli/plugin.go:186-189` (`spawnChild`) and `src/qrtx-telemetry/process.go:102-106` also call `detach`.
- `grep -rn 'SysProcAttr\|CREATE_NO_WINDOW\|HideWindow'` over `src` finds only the detach helpers, so no spawn site hides a window today. There are 32 `exec.Command` calls outside tests (`grep -rn 'exec\.Command' --include='*.go' src`).
- The git calls the reporter names are `gitToplevel` at `src/core/sync.go:439`, `worktreesOf` at `src/core/sync_watch.go:33`, and `git rev-parse --git-common-dir` at `src/core/tracker_state.go:18`.
- `src/core/skills/hooks.go:20-30` lists the five hooks; `MergeSyncHooks` skips a hook only when `hasCommand` finds the exact command string (`hooks.go:146-158`), so a changed command string would be appended next to the old one. `isSyncCommand` (`hooks.go:271-283`) matches only the base names `qrtx` and `qrtx.exe`.
- `hookCommand()` at `src/core/cli/cli.go:868` returns `qrtx` when it is on PATH, else the quoted `os.Executable()`. Its callers: `src/core/cli/cli.go:639`, `cli.go:793`, `src/core/cli/telemetry.go:109` and `src/core/cli/install.go:131` (as `Env.QrtxCmd`, used at `src/core/install/install.go:211`, which has a `ReplaceHooks` mode at `install.go:208`).
- qrtx is installed with `go install` (`README.md:16`), so a Go toolchain exists on every machine that has qrtx; the repo has no release binaries.
- `skills.CountSyncHooks` (`src/core/skills/hooks.go:197-227`), which `CheckClaude` and heal's `Assess` use, counts a hook as present when `isSyncCommand(cmd)` and the command ends with the hook's arguments, so it is form-agnostic once `isSyncCommand` accepts the launcher. `Heal` (`src/core/install/heal.go:190`) in `HealNotice` and `HealSkills` mode writes only skills, a stamp or a manifest; only `qrtx install --heal` (`HealAll`) rewrites settings, using `env.QrtxCmd`.
- The checkout used for planning is a worktree of `origin/main` at `c537cde`; `qrtx change propose-context` could not reach the Kaneo tracker (`dial tcp [::1]:5173: connect: connection refused`), so no backlog, card or known-fix rows were available. This plan was not run on Windows.

## Assumptions

- A Windows child of a process that owns a console (hidden or not) inherits that console unless it is created with `DETACHED_PROCESS` or `CREATE_NEW_CONSOLE`, so the root fix covers the daemon's git children. Backed by the reporter's 11-child, 20 s check with the daemon run through a hidden-console launcher.
- Claude Code starts hook commands through a shell, so a quoted launcher path in the hook command works as the quoted `qrtx.exe` path does today (`hookCommand` already returns a quoted path).
- A GUI-subsystem process still receives the stdin and stdout handles its parent passes, and Go's `os.Stdin` and `os.Stdout` use them. The reporter's launcher did this.
- The launcher only needs the standard library, so `go build <file>` works outside a module.

## Non-goals

- Caching or batching `git rev-parse` and `git worktree list` (see Deferred).
- Hiding windows of commands the user runs from their own terminal, and of `bash -lc` verify commands (`src/core/finish.go`, `src/core/evidence.go`), which run in a console the user already has.
- Changing the daemon's polling rate or the number of hook calls.
- Shipping a prebuilt launcher or release binaries.

## Deferred

- `windows-console-live-check` (a check, not a change): on Windows 11 with Windows Terminal as the default terminal, build this branch, run `qrtx install` and `qrtx sync stop`, start a Claude Code desktop session and log new processes for 25 s as the reporter did. Expect no `OpenConsole.exe`, no visible console window, `qrtx sync status` showing the daemon, and the hook output reaching Claude Code. Nothing in this change ran on Windows; `TestHookShim`, `TestHideWindow` (Windows form) and the launcher itself are compiled but not executed. The reporter of #216 or the maintainer runs it after the release.
- `windows-git-call-cache`: batch or cache the repeated `git rev-parse` and `git worktree list` calls the daemon makes per session, which the reporter asks for as a nice-to-have. Needs its own staleness scenarios.

## Tasks

### Phase 1 Hidden consoles for the daemon and detached children accepted

- [x] 1.1 In `src/core/detach_windows.go`, `src/core/cli/spawn_windows.go` and `src/qrtx-telemetry/detach_windows.go` replace `detachedProcess` with `createNoWindow = 0x08000000`, keep `createNewProcessGroup`, and put the flag value in an untagged file per package (`const windowsDetachFlags uint32 = createNoWindow | createNewProcessGroup`, with the constants beside it) so `TestDetachFlags` runs on every platform and asserts the value has `0x08000000` and not `0x00000008`; verify: `go test -run TestDetachFlags ./src/core ./src/core/cli ./src/qrtx-telemetry` and `GOOS=windows go vet ./src/core/... ./src/qrtx-telemetry/...`; the constants and tests are the new files `src/core/detach_flags.go`, `src/core/detach_flags_test.go`, `src/core/cli/detach_flags.go`, `src/core/cli/detach_flags_test.go`, `src/qrtx-telemetry/detach_flags.go` and `src/qrtx-telemetry/detach_flags_test.go`; covers S1,S3
- [x] 1.2 Add `hideWindow(cmd *exec.Cmd)` in `src/core/hidewindow_windows.go` (sets `SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}`, keeping any flags already set) and `src/core/hidewindow_other.go` (no-op), and call it from `gitToplevel` (`src/core/sync.go`), `worktreesOf` (`src/core/sync_watch.go`), `src/core/tracker_state.go` and `src/core/tracker_lifecycle.go`; verify: `go test -run TestHideWindow ./src/core` and `GOOS=windows go build ./src/core/...`; covers S2,S4,S11
- [x] 1.3 Add `changelog.d/windows-hide-console-windows.md` describing the daemon fix and saying that Windows users must run `qrtx sync stop` once and, for the hook windows, `qrtx install` once; verify: `scripts/changelog-collect.sh --check`; covers S1

### Phase 2 Hook launcher built at install time accepted

- [x] 2.1 Add the launcher source `src/core/skills/hookshim/main.go` (`//go:build ignore`, package main, standard library only): it runs `target` (or `qrtx` from PATH) with its own arguments, `HideWindow: true`, `CreationFlags: CREATE_NO_WINDOW`, forwards stdin, stdout, stderr and the exit code, and exits 1 with the reason on stderr when the start fails; verify: `GOOS=windows go build -o /dev/null src/core/skills/hookshim/main.go` and `go test -run TestHookShim ./src/core/skills` (Windows-only test runs it against a fake target; on other systems it only parses the file); covers S5,S6
- [x] 2.2 In `src/core/skills/hookshim.go` embed the source and add `BuildHookShim(dir, qrtxPath string, run func(args []string, env []string) error) (string, error)` (the `run` argument is the injectable `go build` runner, the real one is `exec.Command("go", ...)`): it writes the source to a temp directory, writes `qrtxPath` into the copy as a quoted Go string constant (a test uses a path with spaces), builds with `-ldflags "-H=windowsgui"` and `GOOS=windows`, moves the result to `<dir>/qrtx-hook.exe`, removes the temp directory on success and failure, and returns an error (leaving any previous launcher untouched) on a missing `go` or a failed build; verify: `go test -run TestBuildHookShim ./src/core/skills` (fake runner for success, failure, and a deleted launcher being rebuilt); covers S9,S10
- [x] 2.3 In `src/core/skills/hooks.go` make `isSyncCommand` and `SyncHookPrograms` split the program on both `/` and `\` and accept `qrtx-hook.exe`, and make `MergeSyncHooks` rewrite any existing sync hook whose arguments match and whose program `isSyncCommand` accepts to the new command in place when it differs (D7), keeping a launcher hook whose file exists when the build failed (S15); verify: `go test -run 'TestMergeSyncHooksMigrates|TestIsSyncCommandShim|TestIsSyncCommandWindowsPath|TestRemoveSyncHooksBoth|TestMergeSyncHooksKeepsShim' ./src/core/skills`; covers S7,S8,S14,S15
- [x] 2.4 In `src/core/cli/cli.go` keep `hookCommand()` free of side effects (on Windows it returns the quoted launcher path when `qrtx-hook.exe` exists in `qrtx.PluginInstallDir()`, else the old value) and add `ensureHookShim()` in `src/core/cli/hookcmd_windows.go` (a no-op in `hookcmd_other.go`) that runs the `isTempBuild` check on the qrtx path, calls `skills.BuildHookShim`, and prints one line on failure; call it only from `skills install`, `skills install --global`, `telemetry enable` and `installEnv` when the run writes (not `--check`, `--dry-run`, `maintainHeal`, `--heal`, `remove`, `skills refresh`); verify: `go test -run 'TestHookCommand|TestEnsureHookShimNotCalled' ./src/core/cli`, `go test -run TestHealKeepsShimHooks ./src/core/install` (new files `src/core/install/heal_shim_test.go` and `src/core/cli/hookcmd_test.go`; `runInstall` in `src/core/cli/install.go` calls `ensureHookShim` on a write run; the Windows test of task 1.2 is `src/core/hidewindow_test.go` and `src/core/hidewindow_windows_test.go`) and `GOOS=windows go vet ./src/core/cli`; covers S9,S10,S11,S12
- [x] 2.4a In `src/core/cli/telemetry.go` and `src/qrtx-telemetry/setup.go` make `hasHook`, `removeHook` and the stored `Install.Hook` match the telemetry hook by arguments and program base name (plain, quoted absolute path, launcher), and confirm `runsTelemetry` returns the launcher's exit code; verify: `go test -run 'TestTelemetryEnableShim|TestTelemetryDisableEitherForm' ./src/core/cli ./src/qrtx-telemetry`; covers S13
- [x] 2.5 Add the launcher paragraph to `docs/sync.md`, where hooks are described (find with `grep -rn 'install --hooks' docs README.md`), and extend `changelog.d/windows-hide-console-windows.md` with the launcher, the rollback note and the line that existing users run `qrtx install` once; verify: `scripts/changelog-collect.sh --check`; covers S7

## Validate

- [x] V1.1 `go test -run TestDetachFlags ./src/core ./src/core/cli ./src/qrtx-telemetry` covers S1,S3
- [x] V1.2 `go test -run TestHideWindow ./src/core` covers S4,S11
- [x] V1.3 `go test -run 'TestMergeSyncHooksMigrates|TestIsSyncCommandShim|TestIsSyncCommandWindowsPath|TestRemoveSyncHooksBoth|TestMergeSyncHooksKeepsShim|TestBuildHookShim' ./src/core/skills` covers S7,S8,S9,S10,S14,S15
- [x] V1.4 `go test -run 'TestHookCommand|TestEnsureHookShimNotCalled' ./src/core/cli` covers S11,S12
- [x] V1.5 `GOOS=windows go vet ./src/core/... ./src/qrtx-telemetry/...` and `GOOS=windows go build -o /dev/null src/core/skills/hookshim/main.go` covers S1,S3,S5,S6
- [x] V1.7 `go test -run 'TestTelemetryEnableShim|TestTelemetryDisableEitherForm' ./src/core/cli ./src/qrtx-telemetry` covers S13
- [x] V1.6 `GOOS=windows go test -c -o /dev/null ./src/core/skills` compiles the Windows-only `TestHookShim` in `src/core/skills/hookshim_windows_test.go`, which runs on a Windows machine and was not run here; the live check (Windows 11, Windows Terminal, log new processes for 25 s as the reporter did, expect no `OpenConsole.exe`) moved to Deferred covers S2,S6

## Constitution

- C1 Rule 1: sdd plans with sdd → this change is planned with `/sdd-propose` in this repository before any code changes.
- C2 Rule 2: plan, code and archive in one PR → `PRs: one for the change`; the archive move lands in the same PR after `finish-apply`.
- C3 Rule 3: Validate lines are targeted → every V line uses a `-run` filter, one package or a `GOOS=windows go vet` of named packages, none runs `go test ./...`.
- C4 Rule 4: Agents edit with the Edit tool and never chain an edit with a test → apply edits with the Edit tool and runs each `verify:` as its own command.
- C5 Rule 5: Long test runs go in the background → task 2.2's `go build` test and the `GOOS=windows go vet` runs may pass a minute, so apply runs them in the background.
- C6 Rule 6: Leave no empty or useless folders → `BuildHookShim` (task 2.2) removes its temporary build directory on success and on failure; the new folder `src/core/skills/hookshim/` holds the launcher source; after the PR the worktree `qrtx-win-console` made for this plan is removed with `git worktree remove`.
- C7 Rule 7: One go-ahead per change between plan and PR → the user's go-ahead for this plan stands for scope, apply, push and PR; a changed Decision voids it.
- C8 Rule 8: Credentials are saved by reference → None of the tasks stores, reads or passes a credential; the launcher forwards stdin it does not inspect.
- C9 Rule 9: Sync the base before the PR → `.sdd.yaml` has no `pr_sync`, so the rule does not apply.

## Review

- R1 D6 `hookCommand()` is called by `installEnv` on nearly every command through `maintainHeal`, so building there runs `go build` on ordinary commands and writes in `--check` and `--dry-run` → D6 rewritten: `hookCommand()` has no side effects, `ensureHookShim()` runs only on write paths; Q9 and S12 added.
- R2 D6 the `isTempBuild` guard would stop firing once the command is a launcher path → D6a: the guard runs on the qrtx path before the launcher is built.
- R3 Q5 the telemetry hook is matched by exact string in `hasHook`, `removeHook` and `Install.Hook`, so enable after install would duplicate it and disable would orphan the plain one → D7a, Q8, S13 and task 2.4a added.
- R4 D7 migration matched only plain `qrtx`, missing the quoted absolute path form, and a failed build with a launcher hook already present was unspecified → D7 widened to any form `isSyncCommand` accepts; S14 and S15 added.
- R5 D7 `filepath.Base` does not split a Windows path on macOS and Linux, and `%q` doubles backslashes → D7 splits on both separators; test `TestIsSyncCommandWindowsPath` in task 2.3.
- R6 K2 `BuildHookShim` shells out to `go build`, so S9 and S10 were untestable off Windows → task 2.2 takes an injectable runner; the Risks line names which scenarios are manual.
- R7 D1 said the launcher owns a hidden console but a `-H=windowsgui` program has none → D4 now says the launcher starts qrtx with `CREATE_NO_WINDOW`.
- R8 Q3 said "on the daemon's tick" while `gitToplevel` also serves foreground paths → not a conflict because the extra flag is harmless there; Q3 reworded.
- R10 D6, `skills.CountSyncHooks`, `install.Heal`: `hookCommand()` now varies with the launcher file, which could make heal count a launcher hook as missing or rewrite it → not a conflict because `CountSyncHooks` matches through `isSyncCommand` and the arguments (D7 makes that accept the launcher), and only `install --heal` writes settings; task 2.4's test `TestHealKeepsShimHooks` pins it.
- R11 D5, Deploy: both said `skills refresh` rebuilds the launcher, against Q9 → D5 and Deploy now name only the four write commands and say existing users must run `qrtx install` once.
- R12 D4: `-X main.target` with a path containing spaces needs ldflags quoting → the path is written into the source as a quoted Go constant; task 2.2 tests a path with spaces.
- R9 D1 all 32 `exec.Command` sites: the detached roots are covered by the three `detach` helpers, foreground sites run in the user's own console, and hook-run children inherit the launcher's → not a conflict; D1a names the residue (plain-hook fallback still flashes).
