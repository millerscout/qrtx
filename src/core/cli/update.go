package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/millerscout/qrtx/src/core"
)

const updateUsage = "Usage: %s update [<dir>...] [--all] [--list] [--dry-run] [--no-prompt] [--no-plugins]\n" +
	"  Brings projects up to date with this qrtx: refreshes the sdd skills already installed\n" +
	"  there (never one you edited), asks about each .sdd.yaml option not set yet, then updates\n" +
	"  the installed plugins once. With no <dir> it covers the current project; --all covers\n" +
	"  every project qrtx remembers (init, skills install, skills refresh and update add to the\n" +
	"  list). --list shows them and whether each is behind. --dry-run writes nothing. --no-prompt\n" +
	"  asks nothing and sets no option. It never runs git or commits.\n"

// updatePlugins and runningVersion are replaced by tests.
var (
	updatePlugins  = qrtx.UpdatePlugins
	runningVersion = qrtx.CurrentVersion
)

func runUpdate(args []string, stdout, stderr io.Writer) error {
	var dirs []string
	var all, list, dry, noPrompt, noPlugins bool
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
		if len(dirs) > 0 || all || dry || noPrompt || noPlugins {
			return errors.New("update --list takes no other argument")
		}
		return updateList(stdout)
	}

	mode := modePrompt
	switch {
	case dry:
		mode = modeDryRun
	case noPrompt:
		mode = modeNoPrompt
	}

	type target struct {
		root     string
		explicit bool
	}
	var targets []target
	seen := map[string]bool{}
	add := func(root string, explicit bool) {
		key := qrtx.CanonicalPath(root)
		if !seen[key] {
			seen[key] = true
			targets = append(targets, target{root, explicit})
		}
	}
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			return err
		}
		add(abs, true)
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
			add(p, false)
		}
	}
	if len(dirs) == 0 && !all {
		root, err := qrtx.RepoRoot()
		if err != nil {
			return err
		}
		add(root, true)
	}

	failed := 0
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
		res := refreshProject(t.root, mode, stdout)
		switch {
		case res.NoSkills:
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
		if behind {
			state = "behind"
		}
		if stamp == "" {
			stamp = "-"
		}
		_, _ = fmt.Fprintf(stdout, "%s %s %s\n", p, stamp, state)
	}
	return nil
}
