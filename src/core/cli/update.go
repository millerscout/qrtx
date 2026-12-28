package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/install"
	"github.com/millerscout/qrtx/src/core/skills"
)

const updateUsage = "Usage: %[1]s update [<dir>...] [--all] [--list] [--dry-run] [--no-prompt] [--no-binary] [--no-install] [--no-plugins]\n" +
	"       %[1]s update --check [--quiet]\n" +
	"  One command after a release. It updates, in this order and with one line per step:\n" +
	"  1. the qrtx binary (go install of the latest release; skipped with a reason when this\n" +
	"     build cannot be replaced), after which the new binary runs the rest;\n" +
	"  2. the global Claude Code install (skills, hooks, permissions, note): refreshed and checked\n" +
	"     when it is complete (recorded, or every part found on disk, which update then records).\n" +
	"     A partial install gains nothing: update refreshes its untouched older skills and names\n" +
	"     what is missing; `%[1]s install` adds it. No install, or one taken out with\n" +
	"     `%[1]s remove`, is left alone;\n" +
	"  3. the projects: the sdd skills already installed there (never one you edited), then a\n" +
	"     question about each .sdd.yaml option not set yet. With no <dir> it covers the current\n" +
	"     project (outside one it only says so); --all covers every project qrtx remembers;\n" +
	"  4. the installed plugins.\n" +
	"  --no-binary, --no-install and --no-plugins leave that step out. --list shows the remembered\n" +
	"  projects and whether each is behind (global: it holds no sdd skills, so the global ones apply). --dry-run does the release lookup and writes nothing\n" +
	"  else. --no-prompt asks nothing and sets no option. --check only looks up the latest release\n" +
	"  and records it; --auto (what the background install runs) installs the binary and updates\n" +
	"  the plugins and nothing else; --quiet, with either, prints no progress lines. It never runs\n" +
	"  git or commits.\n"

// updatePlugins, runningVersion, updateBinary and handOver are replaced by tests.
var (
	updatePlugins  = qrtx.UpdatePlugins
	runningVersion = qrtx.CurrentVersion

	// checkInstall is the check `qrtx install --check` runs.
	checkInstall = install.CheckClaude

	// updateBinary is the binary step: SelfUpdate.
	updateBinary = qrtx.SelfUpdate

	// handOver starts the new binary with args, on the caller's terminal, and
	// returns its error.
	handOver = func(exe string, args []string, stdout, stderr io.Writer) error {
		cmd := exec.Command(exe, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
		return cmd.Run()
	}
)

func runUpdate(args []string, stdout, stderr io.Writer) error {
	var dirs []string
	var all, list, dry, noPrompt, noPlugins, noBinary, noInstall, check, auto, quiet bool
	for _, a := range args {
		switch a {
		case "--all":
			all = true
		case "--list":
			list = true
		case "--dry-run":
			dry = true
		case "--no-prompt":
			noPrompt = true
		case "--no-plugins":
			noPlugins = true
		case "--no-binary":
			noBinary = true
		case "--no-install":
			noInstall = true
		case "--check":
			check = true
		case "--auto":
			auto = true
		case "--quiet":
			quiet = true
		case "-h", "--help":
			_, _ = fmt.Fprintf(stdout, updateUsage, qrtx.CLIName)
			return nil
		default:
			if len(a) > 0 && a[0] == '-' {
				_, _ = fmt.Fprintf(stderr, updateUsage, qrtx.CLIName)
				return fmt.Errorf("update: unknown flag %q", a)
			}
			dirs = append(dirs, a)
		}
	}
	if list {
		if len(dirs) > 0 || all || dry || noPrompt || noPlugins || noBinary || noInstall || check || auto || quiet {
			return errors.New("update --list takes no other argument")
		}
		return updateList(stdout)
	}
	if check || auto {
		return updateBackground(check, auto, quiet, dirs, all, dry, noPrompt, noPlugins, noBinary, noInstall, stdout)
	}
	if quiet {
		return errors.New("update --quiet goes with --check or --auto")
	}

	mode := modePrompt
	switch {
	case dry:
		mode = modeDryRun
	case noPrompt:
		mode = modeNoPrompt
	}
	failed := 0

	// 1. The binary.
	if !noBinary {
		res, err := updateBinary(io.Discard, qrtx.SelfUpdateOpts{Check: dry, Quiet: dry})
		switch {
		case errors.Is(err, qrtx.ErrNotUpdatable):
			_, _ = fmt.Fprintf(stdout, "qrtx: not updated, %v\n", err)
		case err != nil:
			line := fmt.Sprintf("qrtx: failed: %v", err)
			if res.Manual != "" {
				line += "; run by hand: " + res.Manual
			}
			_, _ = fmt.Fprintln(stdout, line)
			failed++
		case dry && res.Available:
			_, _ = fmt.Fprintf(stdout, "qrtx: would update %s -> %s\n", res.Old, res.New)
		case res.Replaced:
			_, _ = fmt.Fprintf(stdout, "qrtx updated %s -> %s at %s\n", res.Old, res.New, res.Path)
			// The running process still holds the old skills and the old hook
			// list, so the new binary runs the other steps.
			next := append([]string{"update", "--no-binary"}, args...)
			if err := handOver(res.Path, next, stdout, stderr); err != nil {
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					return fmt.Errorf("update: the new qrtx exited with an error (%v)", err)
				}
				_, _ = fmt.Fprintf(stdout, "qrtx: could not start the new binary %s: %v; run: %s update --no-binary\n", res.Path, err, qrtx.CLIName)
				return errors.New("update: could not start the new qrtx")
			}
			return nil
		default:
			_, _ = fmt.Fprintf(stdout, "qrtx %s is up to date\n", res.Old)
		}
	}

	// 2. The global Claude Code install.
	if !noInstall && updateGlobal(stdout, stderr, dry) {
		failed++
	}

	// 3. The projects.
	type target struct {
		root     string
		explicit bool // named as an argument: a missing directory or no skills is a failure
		implicit bool // the current project of a bare `update`
	}
	// A remembered root whose .claude/skills is the global skills directory is
	// no project: it leaves the list before anything reads or counts it.
	if mode != modeDryRun {
		if remembered, err := qrtx.Projects(); err == nil {
			var global []string
			for _, p := range remembered {
				if isGlobalSkillsRoot(p) {
					global = append(global, p)
				}
			}
			if len(global) > 0 {
				if err := qrtx.ForgetProjects(global...); err != nil {
					_, _ = fmt.Fprintf(stdout, "note: %v\n", err)
				} else {
					for _, p := range global {
						_, _ = fmt.Fprintf(stdout, "%s: %s; removed from the list\n", p, notProject)
					}
				}
			}
		}
	}
	var targets []target
	seen := map[string]bool{}
	add := func(root string, explicit, implicit bool) {
		key := qrtx.CanonicalPath(root)
		if !seen[key] {
			seen[key] = true
			targets = append(targets, target{root, explicit, implicit})
		}
	}
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			return err
		}
		add(abs, true, false)
	}
	if all {
		remembered, err := qrtx.Projects()
		if err != nil {
			return fmt.Errorf("update --all: %w (left as it was)", err)
		}
		if len(remembered) == 0 && len(dirs) == 0 {
			_, _ = fmt.Fprintln(stdout, "no remembered projects; run: qrtx update <dir>")
		}
		for _, p := range remembered {
			add(p, false, false)
		}
	}
	here := ""
	if len(dirs) == 0 && !all {
		root, err := qrtx.RepoRoot()
		if err != nil {
			_, _ = fmt.Fprintf(stdout, "project: failed: %v\n", err)
			failed++
		} else {
			here = root
			add(root, false, true)
		}
	}

	changed := false
	var gone []string
	for _, t := range targets {
		if _, err := os.Stat(t.root); errors.Is(err, os.ErrNotExist) {
			if t.explicit {
				_, _ = fmt.Fprintf(stdout, "%s: failed: no such directory\n", t.root)
				failed++
			} else if mode == modeDryRun {
				_, _ = fmt.Fprintf(stdout, "%s: gone (would be removed from the list)\n", t.root)
			} else {
				_, _ = fmt.Fprintf(stdout, "%s: gone (removed from the list)\n", t.root)
				gone = append(gone, t.root)
			}
			continue
		}
		if isGlobalSkillsRoot(t.root) {
			switch {
			case t.implicit:
				_, _ = fmt.Fprintf(stdout, "%s: %s; nothing to refresh here\n", t.root, notProject)
			case t.explicit:
				_, _ = fmt.Fprintf(stdout, "%s: failed: %s\n", t.root, notProject)
				failed++
			default: // remembered, in a dry run: a run that writes has removed it already
				_, _ = fmt.Fprintf(stdout, "%s: %s; would be removed from the list\n", t.root, notProject)
			}
			continue
		}
		res := refreshProject(t.root, mode, stdout)
		switch {
		case res.NoSkills:
			// A named directory asks for project skills; the others may
			// already get the global ones.
			if g := globalSkillsDir(); g != "" && !t.explicit {
				_, _ = fmt.Fprintf(stdout, "%s: no project sdd skills; the global ones in %s apply, nothing to refresh here\n", t.root, g)
				continue
			}
			if t.implicit {
				_, _ = fmt.Fprintf(stdout, "%s: no sdd skills installed here, nothing to refresh; run: %s init\n", t.root, qrtx.CLIName)
				continue
			}
			_, _ = fmt.Fprintf(stdout, "%s: no sdd skills installed; run: %s init\n", t.root, qrtx.CLIName)
			if t.explicit {
				failed++
			}
			continue
		case res.Err != nil:
			failed++
		case res.SkipReason == "":
			if mode != modeDryRun {
				rememberProject(t.root, stdout)
				changed = changed || res.Updated > 0 || res.Set > 0
			}
		}
		_, _ = fmt.Fprintln(stdout, res.summary(mode == modeDryRun))
	}
	if len(gone) > 0 && mode != modeDryRun {
		if err := qrtx.ForgetProjects(gone...); err != nil {
			_, _ = fmt.Fprintf(stdout, "note: %v\n", err)
		}
	}
	// The other remembered projects are only counted, never refreshed here.
	if len(dirs) == 0 && !all {
		if n := qrtx.ProjectsBehind(here, runningVersion()); n > 0 {
			noun := "projects have"
			if n == 1 {
				noun = "project has"
			}
			_, _ = fmt.Fprintf(stdout, "%d other %s older sdd skills; run: %s update --all\n", n, noun, qrtx.CLIName)
		}
	}

	// 4. The plugins.
	if !noPlugins {
		switch {
		case !qrtx.IsReleaseVersion(runningVersion()):
			_, _ = fmt.Fprintf(stdout, "plugins: not updated, this qrtx is a build that is not a release (%s)\n", runningVersion())
		case mode == modeDryRun:
			_, _ = fmt.Fprintf(stdout, "would run: %s plugin update\n", qrtx.CLIName)
		default:
			if err := updatePlugins("", stdout); err != nil {
				_, _ = fmt.Fprintf(stdout, "plugins: failed: %v\n", err)
				failed++
			}
		}
	}
	if changed {
		_, _ = fmt.Fprintln(stdout, "changed files are uncommitted; review with git status")
	}
	if failed > 0 {
		return fmt.Errorf("update: %d failed", failed)
	}
	return nil
}

// updateBackground is `update --check` and `update --auto`: the release lookup
// alone, or the binary and the plugins alone. Neither hands over, asks or
// writes into a project or the config dir.
func updateBackground(check, auto, quiet bool, dirs []string, all, dry, noPrompt, noPlugins, noBinary, noInstall bool, stdout io.Writer) error {
	name := "--check"
	if auto {
		name = "--auto"
	}
	switch {
	case check && auto:
		return errors.New("update: --check and --auto exclude each other")
	case len(dirs) > 0:
		return fmt.Errorf("update %s takes no directory", name)
	case all:
		return fmt.Errorf("update %s does not combine with --all", name)
	case dry:
		return fmt.Errorf("update %s does not combine with --dry-run", name)
	case noPrompt || noPlugins || noBinary || noInstall:
		return fmt.Errorf("update %s takes only --quiet", name)
	}
	_, err := updateBinary(stdout, qrtx.SelfUpdateOpts{Check: check, Quiet: quiet, Chain: auto})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, qrtx.ErrNotUpdatable):
		if !quiet {
			_, _ = fmt.Fprintf(stdout, "qrtx: not updated, %v\n", err)
		}
		return nil
	case !quiet:
		_, _ = fmt.Fprintf(stdout, "qrtx: failed: %v\n", err)
	}
	return fmt.Errorf("update %s: %w", name, err)
}

// notProject is what update says about a root isGlobalSkillsRoot matches.
const notProject = "not a project (its .claude is the global Claude Code config dir)"

// isGlobalSkillsRoot reports whether root/.claude/skills is the global skills
// directory (the home directory, with the default config dir), which is no
// project.
func isGlobalSkillsRoot(root string) bool {
	cfg, err := claudeConfigDir()
	if err != nil {
		return false
	}
	return qrtx.CanonicalPath(filepath.Join(root, ".claude", "skills")) == qrtx.CanonicalPath(filepath.Join(cfg, "skills"))
}

// globalSkillsDir returns the Claude config dir's skills directory when it
// holds a bundled sdd skill, which then reaches every directory; else "".
func globalSkillsDir() string {
	cfg, err := claudeConfigDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(cfg, "skills")
	if !skills.Installed(dir) {
		return ""
	}
	return dir
}

// updateGlobal is step 2: it refreshes the global Claude Code install the way
// `qrtx install` does, but only when the manifest records a complete one. It
// prints one line (two when the hooks changed) and reports whether it failed.
func updateGlobal(stdout, stderr io.Writer, dry bool) (failed bool) {
	env, err := installEnv(dry)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "global install: failed: %v\n", err)
		return true
	}
	inv, err := install.Inventory(env)
	if err != nil {
		if m, merr := install.ReadManifest(env.ConfigDir); merr == nil && !m.Tools[install.ToolClaude].HoldsAll() {
			// Not a complete install: update would write nothing here, so a
			// file it cannot read is reported, not failed (exit 0, Q6).
			_, _ = fmt.Fprintf(stdout, "global install: left alone, cannot read the install in %s: %v; run: %s install --check\n", env.ConfigDir, err, qrtx.CLIName)
			return false
		}
		_, _ = fmt.Fprintf(stdout, "global install: failed: %v\n", err)
		return true
	}
	complete := inv.State.HoldsAll()
	switch {
	case inv.OptedOut():
		_, _ = fmt.Fprintf(stdout, "global install: left alone, qrtx was removed from %s with qrtx remove; run: %s install to add it back\n", env.ConfigDir, qrtx.CLIName)
		return false
	case !complete && inv.Empty():
		_, _ = fmt.Fprintf(stdout, "global install: none in %s; run: %s install\n", env.ConfigDir, qrtx.CLIName)
		return false
	case !complete && !inv.Whole:
		return updatePartial(stdout, env, inv)
	}
	if refusesTempBuild(env) {
		_, _ = fmt.Fprintf(stdout, "global install: not updated, this qrtx is a temporary build and %s is not on PATH\n", qrtx.CLIName)
		return false
	}
	if !complete {
		// Every part is on disk and the manifest does not say so: record it.
		if dry {
			_, _ = fmt.Fprintf(stdout, "global install: would record the install found in %s\n", env.ConfigDir)
		} else {
			_, _ = fmt.Fprintf(stdout, "global install: no manifest held all four parts; recording the install found in %s\n", env.ConfigDir)
		}
	}
	env.PlanWrites = inv.PlanWrites
	env.NoNewAgent = true // update refreshes an agent file and creates none
	items, err := installGlobal(env, dry, stderr)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "global install: failed: %v\n", err)
		return true
	}
	// The same check `qrtx install --check` runs, after a real refresh only: a
	// dry run would report as broken what the real run is about to repair.
	checked := ""
	if !dry {
		env.QrtxCmd = hookCommand()
		checkItems, ok, err := checkInstall(env)
		if err != nil {
			_, _ = fmt.Fprintf(stdout, "global install: failed: %v\n", err)
			return true
		}
		if !ok {
			var bad []string
			for _, it := range checkItems {
				if it.Action == "ok" || it.Action == "edited" || it.Action == "linked" {
					continue
				}
				// update creates no agent file, so its absence is no failure
				if it.Name == "agent" && it.Action == skills.AgentMissing {
					continue
				}
				s := it.Name + " " + it.Action
				if it.Note != "" && it.Name != "skills" {
					s += " (" + it.Note + ")"
				}
				if !slices.Contains(bad, s) {
					bad = append(bad, s)
				}
			}
			if len(bad) > 0 {
				_, _ = fmt.Fprintf(stdout, "global install: failed: still not whole after the update: %s; run: %s install --check\n", strings.Join(bad, ", "), qrtx.CLIName)
				return true
			}
		}
		checked = ", checked"
	}
	var parts []string
	hooks := false
	for _, it := range items {
		if it.Action == "unchanged" || it.Action == "kept" {
			continue
		}
		if !slices.Contains(parts, it.Name) {
			parts = append(parts, it.Name)
		}
		hooks = hooks || it.Name == "hooks"
	}
	switch {
	case len(parts) == 0:
		_, _ = fmt.Fprintf(stdout, "global install: unchanged%s (%s)\n", checked, env.ConfigDir)
	case dry:
		_, _ = fmt.Fprintf(stdout, "global install: would update %s (%s)\n", strings.Join(parts, ", "), env.ConfigDir)
	default:
		_, _ = fmt.Fprintf(stdout, "global install: updated %s%s (%s)\n", strings.Join(parts, ", "), checked, env.ConfigDir)
		if len(inv.Missing) > 0 {
			_, _ = fmt.Fprintf(stdout, "global install: restored %s\n", strings.Join(inv.Missing, ", "))
		}
		if hooks {
			_, _ = fmt.Fprintln(stdout, "global install: Claude Code sessions started from now on load the new hooks")
		}
	}
	return false
}

// updatePartial is step 2 on an install that holds some parts and not all. It
// adds no part and no item: it refreshes the held skills that are untouched
// copies of an older bundle, then says what is held, what is missing and what
// to run. It reports whether the refresh failed.
func updatePartial(stdout io.Writer, env install.Env, inv install.Survey) (failed bool) {
	items, err := install.RefreshHeld(env)
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "global install: failed: %v\n", err)
		return true
	}
	line := fmt.Sprintf("global install: partial in %s: has %s", env.ConfigDir, strings.Join(inv.Present, ", "))
	verb := "refreshed"
	if env.DryRun {
		verb = "would refresh"
	}
	var names []string
	agent := ""
	for _, it := range items {
		if it.Name == "agent" {
			agent = it.Note
			continue
		}
		names = append(names, it.Note)
	}
	if len(names) > 0 {
		line += fmt.Sprintf("; %s skill %s", verb, strings.Join(names, ", "))
	}
	if agent != "" {
		line += fmt.Sprintf("; %s agent %s", verb, agent)
	}
	line += fmt.Sprintf("; missing %s; run: %s install", strings.Join(inv.Gaps, ", "), qrtx.CLIName)
	_, _ = fmt.Fprintln(stdout, line)
	return false
}

// updateList prints each remembered project with its stamp version and whether
// it is behind this qrtx. It writes nothing.
func updateList(stdout io.Writer) error {
	list, err := qrtx.Projects()
	if err != nil {
		return fmt.Errorf("update --list: %w", err)
	}
	if len(list) == 0 {
		_, _ = fmt.Fprintln(stdout, "no remembered projects")
		return nil
	}
	running := runningVersion()
	for _, p := range list {
		stamp, behind := qrtx.ProjectStamp(p, running)
		state := "current"
		_, statErr := os.Stat(p)
		switch {
		case statErr == nil && !skills.Installed(filepath.Join(p, ".claude", "skills")):
			// No project skills: the global ones apply, so nothing is behind.
			// Same test as qrtx.ProjectsBehind. A folder that is gone is not a
			// project using the global skills, so it keeps its old label.
			state, stamp = "global", ""
		case behind:
			state = "behind"
		}
		if stamp == "" {
			stamp = "-"
		}
		_, _ = fmt.Fprintf(stdout, "%s %s %s\n", p, stamp, state)
	}
	return nil
}
