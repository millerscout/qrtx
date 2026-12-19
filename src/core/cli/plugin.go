package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const pluginUsage = `Usage: %[1]s plugin install <name> [--version <v>]
       %[1]s plugin list [--json]
       %[1]s plugin update [<name>] [--quiet]
       %[1]s plugin auto on|off|status

install builds a first-party plugin (tracker-github, tracker-jira, tracker-kaneo,
tracker-planka, wiki-gcs, wiki-github, wiki-http, wiki-s3) with go install at this qrtx's
version and puts it in the plugin directory. --version pins another version.
update reinstalls the outdated ones. auto on lets a qrtx command refresh
outdated installed plugins in the background; it is off by default.
`

// pluginChildEnv marks the background update child so it starts no further one.
const pluginChildEnv = "QRTX_PLUGIN_CHILD"

func runPluginCmd(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, pluginUsage, qrtx.CLIName)
		return fmt.Errorf("qrtx plugin: missing subcommand")
	}
	rest := args[1:]
	switch args[0] {
	case "install":
		var name, version string
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--version" && i+1 < len(rest):
				i++
				version = rest[i]
			case len(rest[i]) > 0 && rest[i][0] != '-' && name == "":
				name = rest[i]
			default:
				return fmt.Errorf("qrtx plugin install: unexpected %q (usage: plugin install <name> [--version <v>])", rest[i])
			}
		}
		if name == "" {
			return fmt.Errorf("qrtx plugin install: pass a plugin name (one of %v)", qrtx.PluginCatalog)
		}
		return qrtx.InstallPlugin(name, version, stdout)
	case "list":
		rows, err := qrtx.ListPlugins()
		if err != nil {
			return err
		}
		if hasFlag(rest, "--json") {
			return writeJSON(stdout, rows)
		}
		for _, r := range rows {
			switch {
			case r.Installed:
				line := fmt.Sprintf("%-16s %s", r.Name, r.Version)
				if r.Pinned {
					line += " pinned"
				}
				if r.Outdated {
					line += " outdated"
				}
				fmt.Fprintf(stdout, "%s  %s\n", line, r.Path)
			case r.OnPath != "":
				fmt.Fprintf(stdout, "%-16s not installed (found on PATH: %s)\n", r.Name, r.OnPath)
			default:
				fmt.Fprintf(stdout, "%-16s not installed\n", r.Name)
			}
		}
		return nil
	case "update":
		name := ""
		quiet := false
		for _, a := range rest {
			switch {
			case a == "--quiet":
				quiet = true
			case len(a) > 0 && a[0] != '-' && name == "":
				name = a
			default:
				return fmt.Errorf("qrtx plugin update: unexpected %q", a)
			}
		}
		w := stdout
		if quiet {
			w = io.Discard
		}
		return qrtx.UpdatePlugins(name, w)
	case "auto":
		if len(rest) != 1 {
			return fmt.Errorf("qrtx plugin auto: pass on, off or status")
		}
		switch rest[0] {
		case "on", "off":
			if err := qrtx.SetPluginAutoUpdate(rest[0] == "on"); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "plugin auto-update: %s\n", rest[0])
		case "status":
			on, err := qrtx.PluginAutoStatus()
			if err != nil {
				return err
			}
			state := "off"
			if on {
				state = "on"
			}
			fmt.Fprintf(stdout, "plugin auto-update: %s\n", state)
		default:
			return fmt.Errorf("qrtx plugin auto: pass on, off or status")
		}
		return nil
	}
	fmt.Fprintf(stderr, pluginUsage, qrtx.CLIName)
	return fmt.Errorf("qrtx plugin: unknown subcommand %q", args[0])
}

// Maintain is called by the qrtx binary's main before a command runs. It
// prints a one-line notice when a newer qrtx release is known or an installed
// plugin is older than qrtx, and starts the background checks and updates the
// auto-update mode asks for (`qrtx update --check|--auto`, `qrtx plugin update
// --quiet`). It never waits, fails or prints anything else. It is not part of
// Run, so a host that embeds qrtx never starts an update. When it starts a
// background install of qrtx itself it leaves the plugins to that child, which
// updates them with the new binary.
func Maintain(args []string, stderr io.Writer) {
	maintainHeal(args, stderr)
	if skipMaintenance(args) {
		return
	}
	note, installing := qrtx.CoreMaintenance(time.Now(), spawnChild)
	if note != "" {
		fmt.Fprintln(stderr, note)
	}
	if args[0] != "skills" && args[0] != "init" {
		if n := staleSkillsNote(); n != "" {
			fmt.Fprintln(stderr, n)
		}
	}
	if installing {
		return
	}
	if note := qrtx.AutoUpdatePlugins(time.Now(), func() error { return spawnChild("plugin", "update", "--quiet") }); note != "" {
		fmt.Fprintln(stderr, note)
	}
}

// skipMaintenance is true for the commands that never check plugins: none, the
// plugin, sync, update (and the removed self-update) and auto commands, help, hook calls, JSON output, and the background
// update child itself.
func skipMaintenance(args []string) bool {
	if len(args) == 0 || os.Getenv(pluginChildEnv) != "" {
		return true
	}
	switch args[0] {
	case "plugin", "sync", "self-update", "update", "auto", "help", "-h", "--help", "version", "--version":
		return true
	}
	for _, a := range args {
		switch a {
		case "--json", "--hook", "-h", "--help":
			return true
		}
	}
	return false
}

// spawnChild starts this qrtx with args, detached, with its output in
// update.log in the plugin directory and the child marker set.
func spawnChild(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := qrtx.PluginInstallDir()
	logf, err := os.OpenFile(filepath.Join(dir, "update.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), pluginChildEnv+"=1")
	cmd.Stdout, cmd.Stderr = logf, logf
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
