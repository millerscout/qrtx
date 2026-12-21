# Installing plugins and updating qrtx

The tracker plugins (`github`, `jira`, `kaneo`, `planka`) and the wiki plugins (`gcs`, `github`, `http`, `s3`) are separate programs, so a project that does not use one never pays for its dependencies. `qrtx plugin` installs them for you. It runs `go install`, so Go must be on `PATH`.

```bash
qrtx plugin install wiki-s3        # also: qrtx-wiki-s3
qrtx plugin install wiki-github    # a repository's GitHub Wiki
qrtx plugin list
qrtx plugin update
qrtx plugin auto on
```

Nothing is fetched unless you run `plugin install` or `plugin update`, or turned `plugin auto` on. A missing plugin only prints the command to run.

## install

`qrtx plugin install <name>` builds `github.com/millerscout/qrtx/src/qrtx-<name>@<qrtx's version>` (for a tag from before the source moved under `src/`, it retries the old `cmd/qrtx-<name>` path) in a staging directory and moves the binary into the plugin directory, so a failed build never leaves a half-written plugin. Only the first-party plugins above can be installed. Any other plugin is installed by hand (`go install …` or a copy onto `PATH`) and is never touched by these commands.

A plugin is installed at the version of the `qrtx` that runs the command, so the two speak the same protocol. That needs a released `qrtx` (`vX.Y.Z`). A `qrtx` built from a checkout reports a development version `go install` cannot fetch, so pass `--version`: `qrtx plugin install wiki-s3 --version latest`. A plugin installed with `--version` is *pinned*: `update` and auto-update leave it alone until you run `install` again without `--version`.

If a copy of the plugin already exists next to `qrtx` or on `PATH`, `install` warns and says which copy is used.

## The plugin directory

`$QRTX_PLUGIN_DIR`, else `qrtx/plugins` under your user config directory (`$XDG_CONFIG_HOME` or `~/.config`, `%AppData%` on Windows). qrtx searches the directories described in [Where plugins are found](providers.md#where-plugins-are-found) first, then this one, then `PATH`. The directory holds `plugins.json` (what was installed, at which version, and the auto-update flag), `auto-state.json` and `update.log`.

## list and update

`qrtx plugin list [--json]` shows each plugin as installed (version, `pinned`, `outdated`, path) or not installed. A plugin is *outdated* when its version differs from the running `qrtx`. A development `qrtx` never marks one outdated. `qrtx plugin update [name]` reinstalls the outdated, unpinned, installed ones at the running `qrtx`'s version, and never installs a plugin that is not installed. A plugin that `plugins.json` records but whose binary is gone is named with `run: qrtx plugin install <name>`; delete its entry from `plugins.json` to silence that line.

## Auto-update

Off by default. `qrtx plugin auto on` lets a `qrtx` command that starts while an installed plugin is outdated run `qrtx plugin update --quiet` in the background, at most once in 24 hours. The command does not wait for it and does not fail because of it; the output goes to `update.log`. It only refreshes plugins you already installed, never the sync daemon or a program that embeds qrtx, and not for `plugin`, `sync`, hook calls, `--json` output or help. With auto-update off, such a command prints one line on stderr saying to run `qrtx plugin update`.

## Updating qrtx itself

```bash
qrtx update               # the binary first, then the global install, the project and the plugins
qrtx update --check       # only look up the latest release
qrtx auto status          # core and plugin auto-update
qrtx auto on|off|notify
```

`qrtx self-update` was removed in favour of `qrtx update`, which runs it as its first step (see [Updating every project](config.md#updating-every-project-qrtx-update)). Releases are git tags, so the binary step runs `go install github.com/millerscout/qrtx/src/qrtx@vX.Y.Z` in a hidden `.qrtx-update-*` directory inside the directory `go install` writes to (`GOBIN`, else the first `GOPATH` entry's `bin`). It keeps this binary's cgo setting and build tags, checks that the new binary reports that version and starts with `help`, and only then replaces the running one. Any failure leaves the old binary and prints the manual line. It needs Go on `PATH`, like plugins.

It only replaces a binary that sits in that directory. A copy elsewhere, a package-manager install or a build from a checkout is refused with the directory and the manual line. A development build is refused too. On Windows the running `qrtx.exe` is renamed to `qrtx.exe.old` first, and the next update removes it; that path is covered only by a simulated test, not run on Windows, while Windows releases and Windows CI are deferred. A sync daemon that is running keeps the old binary until it exits; the next one starts the new binary.

`qrtx auto` sets one mode for core and plugins:

- `notify` (the default): a `qrtx` command that starts at most once a day runs `qrtx update --check --quiet` in the background. It asks the Go module proxy (through `go list -m`) for the latest release and records it in `core-state.json`; it sends nothing about you or the project. When that is newer than the running `qrtx`, the next command prints one line on stderr naming both versions and ending `run: qrtx update`. Nothing is installed.
- `on`: the background run is `qrtx update --auto --quiet`: it also installs the newer release, then runs `qrtx plugin update --quiet` with the new binary so the plugins follow. It also turns `plugin auto` on.
- `off`: no check, no notice and no background install of qrtx. It also turns `plugin auto` off.

`qrtx auto notify` leaves the plugin flag as it is, and `qrtx plugin auto on|off` only changes plugins, so a user who ran `plugin auto on` before is not given core installs. `QRTX_NO_UPDATE_CHECK=1` stops the check for one environment. The mode is in `auto.json`, the last check in `core-state.json`, the lock in `self-update.lock` (the binary step's lock keeps its file name), and the background output in `update.log`, all in the plugin directory. As with plugins, none of this runs for `plugin`, `sync`, `update`, `auto`, hook calls, `--json` output or help, or inside a program that embeds qrtx.

A failed install or update changes nothing that was installed, and prints the manual `go install` line. A run that was killed can leave a `staging-*` directory in the plugin directory; the next install removes those older than 30 minutes.
