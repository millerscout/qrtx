# Installing plugins

The tracker plugins (`github`, `jira`, `kaneo`, `planka`) and the wiki plugins (`gcs`, `http`, `s3`) are separate programs, so a project that does not use one never pays for its dependencies. `qrtx plugin` installs them for you. It runs `go install`, so Go must be on `PATH`.

```bash
qrtx plugin install wiki-s3        # also: qrtx-wiki-s3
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

`qrtx plugin list [--json]` shows each plugin as installed (version, `pinned`, `outdated`, path) or not installed. A plugin is *outdated* when its version differs from the running `qrtx`. A development `qrtx` never marks one outdated. `qrtx plugin update [name]` reinstalls the outdated, unpinned, installed ones at the running `qrtx`'s version, and never installs a plugin that is not installed.

## Auto-update

Off by default. `qrtx plugin auto on` lets a `qrtx` command that starts while an installed plugin is outdated run `qrtx plugin update --quiet` in the background, at most once in 24 hours. The command does not wait for it and does not fail because of it; the output goes to `update.log`. It only refreshes plugins you already installed, never the sync daemon or a program that embeds qrtx, and not for `plugin`, `sync`, hook calls, `--json` output or help. With auto-update off, such a command prints one line on stderr saying to run `qrtx plugin update`.

A failed install or update changes nothing that was installed, and prints the manual `go install` line. A run that was killed can leave a `staging-*` directory in the plugin directory; the next install removes those older than 30 minutes.
