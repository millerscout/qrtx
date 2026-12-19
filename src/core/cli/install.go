package cli

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/install"
)

const installUsage = "Usage: %[1]s install [--tools claude] [--dry-run] [--check] [--plan-writes]\n" +
	"       %[1]s remove  [--tools claude] [--dry-run]\n" +
	"  install puts the sdd skills, the sync hooks and the plan-with-qrtx instruction where the\n" +
	"  tool reads them (Claude Code: its config dir, $CLAUDE_CONFIG_DIR or ~/.claude). Run it again\n" +
	"  to repair or refresh. --check changes nothing and exits non-zero when something is missing.\n" +
	"  remove takes out only what qrtx owns and leaves every other hook and setting alone.\n" +
	"  --dry-run prints what would change and writes nothing.\n" +
	"  install also lets the read-only qrtx commands run without a prompt (permissions.allow);\n" +
	"  --plan-writes adds `change new`, so a plan can be scaffolded in plan mode.\n" +
	"  install --heal [--hook] repairs clear breakage (every hook gone, stale skills, a hook that runs a\n" +
	"  deleted binary) and only reports a part you may have removed; qrtx runs it at each session start\n" +
	"  and prints one line when something is wrong. %[1]s remove turns it off; QRTX_NO_SELF_HEAL=1 does too.\n"

// installFlags are the flags install and remove share.
type installFlags struct {
	tools  []string
	dryRun bool
	check  bool
	// planWrites also lets `qrtx change new` run without a prompt.
	planWrites bool
	// heal repairs clear breakage and reports the rest; hook makes it exit 0.
	heal, hook bool
}

// noSelfHealEnv turns the repair and the one-line notice off for one environment.
const noSelfHealEnv = "QRTX_NO_SELF_HEAL"

// maintainHeal is the self-repair that runs with every qrtx command from main:
// at a surviving `sync begin --hook` it repairs clear breakage, and on any other
// command it only prints one line (at most once a day) when something is broken.
// It prints to stderr, never fails, and writes nothing on a healthy install.
func maintainHeal(args []string, stderr io.Writer) {
	if len(args) == 0 || os.Getenv(noSelfHealEnv) != "" || os.Getenv(pluginChildEnv) != "" {
		return
	}
	switch args[0] {
	case "install", "remove", "update", "help", "-h", "--help":
		return
	}
	mode := install.HealNotice
	switch {
	case len(args) > 1 && args[0] == "sync" && args[1] == "begin" && hasFlag(args, "--hook"):
		mode = install.HealSkills
	case hasFlag(args, "--hook") || hasFlag(args, "--json") || helpRequested(args[1:]):
		return // machine-read output and hook calls stay clean
	}
	env, err := installEnv(false)
	if err != nil {
		return
	}
	if msg, err := install.Heal(env, mode); err == nil && msg != "" {
		fmt.Fprintln(stderr, msg)
	}
}

func parseInstallFlags(cmd string, args []string, installing bool) (installFlags, error) {
	allowCheck := installing
	f := installFlags{tools: []string{install.ToolClaude}}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dry-run":
			f.dryRun = true
		case "--plan-writes":
			if !installing {
				return f, fmt.Errorf("%s: unknown flag: %s", cmd, args[i])
			}
			f.planWrites = true
		case "--heal", "--hook":
			if !installing {
				return f, fmt.Errorf("%s: unknown flag: %s", cmd, args[i])
			}
			if args[i] == "--heal" {
				f.heal = true
			} else {
				f.hook = true
			}
		case "--check":
			if !allowCheck {
				return f, fmt.Errorf("%s: unknown flag: %s", cmd, args[i])
			}
			f.check = true
		case "--tools":
			i++
			if i >= len(args) {
				return f, fmt.Errorf("%s: --tools needs a value", cmd)
			}
			f.tools = nil
			for _, t := range strings.Split(args[i], ",") {
				t = strings.TrimSpace(t)
				if !slices.Contains(install.Tools, t) {
					return f, fmt.Errorf("%s: unsupported tool %q; supported: %s", cmd, t, strings.Join(install.Tools, ", "))
				}
				if !slices.Contains(f.tools, t) {
					f.tools = append(f.tools, t)
				}
			}
		default:
			return f, fmt.Errorf("%s: unknown flag: %s", cmd, args[i])
		}
	}
	if f.dryRun && f.check {
		return f, fmt.Errorf("%s: --check already writes nothing; drop --dry-run", cmd)
	}
	if f.hook && !f.heal {
		return f, fmt.Errorf("%s: --hook goes with --heal", cmd)
	}
	if f.heal && (f.check || f.dryRun || f.planWrites) {
		return f, fmt.Errorf("%s: --heal takes no other flag but --hook", cmd)
	}
	return f, nil
}

func installEnv(dryRun bool) (install.Env, error) {
	cfg, err := claudeConfigDir()
	if err != nil {
		return install.Env{}, err
	}
	return install.Env{ConfigDir: cfg, QrtxCmd: hookCommand(), Version: qrtx.CurrentVersion(), DryRun: dryRun, StateDir: qrtx.PluginInstallDir()}, nil
}

func printItems(stdout io.Writer, items []install.Item) {
	for _, it := range items {
		suffix := it.Name
		if it.Note != "" && it.Name != "skills" {
			suffix += ", " + it.Note
		}
		_, _ = fmt.Fprintf(stdout, "%s %s (%s)\n", it.Action, it.Path, suffix)
	}
}

// runInstall installs qrtx into the chosen AI tools, or checks the install.
func runInstall(args []string, stdout, stderr io.Writer) error {
	f, err := parseInstallFlags("install", args, true)
	if err != nil {
		fmt.Fprintf(stderr, installUsage, qrtx.CLIName)
		return err
	}
	env, err := installEnv(f.dryRun)
	if err != nil {
		return err
	}
	if f.heal {
		// Repairs clear breakage and reports the rest. From a hook it never
		// fails the caller.
		msg, err := install.Heal(env, install.HealAll)
		if msg != "" {
			fmt.Fprintln(stdout, msg)
		}
		if err != nil && f.hook {
			fmt.Fprintf(stderr, "qrtx install --heal: %v\n", err)
			return nil
		}
		return err
	}
	env.PlanWrites = f.planWrites
	if f.check {
		// A check compares with how this machine was installed.
		if m, err := install.ReadManifest(env.ConfigDir); err == nil {
			env.PlanWrites = m.Tools[install.ToolClaude].PlanWrites
		}
		items, ok, err := install.CheckClaude(env)
		printItems(stdout, items)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("install --check: something is missing or stale; run `%s install`", qrtx.CLIName)
		}
		return nil
	}
	if refusesTempBuild(env) {
		return fmt.Errorf("install: %s is not on PATH and this binary is a temporary build; install it first (go install github.com/millerscout/qrtx/src/qrtx@latest)", qrtx.CLIName)
	}
	items, err := installGlobal(env, f.dryRun, stderr)
	printItems(stdout, items)
	return err
}

// refusesTempBuild reports whether the hooks would name a temporary build
// (go run, go test) because qrtx is not on PATH: such an install would break
// as soon as the build is removed.
func refusesTempBuild(env install.Env) bool {
	return env.QrtxCmd != qrtx.CLIName && isTempBuild(strings.TrimFunc(env.QrtxCmd, func(r rune) bool { return r == '"' }))
}

// installGlobal writes the global Claude Code install (skills, hooks,
// permissions, note) and returns what it did. `qrtx install` and `qrtx update`
// share it; the caller has checked refusesTempBuild and set env.PlanWrites.
func installGlobal(env install.Env, dryRun bool, stderr io.Writer) ([]install.Item, error) {
	if !dryRun {
		ensureHookShim(stderr)
		env.QrtxCmd = hookCommand()
	}
	return install.InstallClaude(env)
}

// runRemove takes qrtx out of the chosen AI tools.
func runRemove(args []string, stdout, stderr io.Writer) error {
	f, err := parseInstallFlags("remove", args, false)
	if err != nil {
		fmt.Fprintf(stderr, installUsage, qrtx.CLIName)
		return err
	}
	env, err := installEnv(f.dryRun)
	if err != nil {
		return err
	}
	items, err := install.RemoveClaude(env)
	printItems(stdout, items)
	return err
}
