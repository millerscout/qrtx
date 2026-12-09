package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/skills"
)

// runSkillsRefresh updates the sdd skills already installed in this project to
// the ones bundled with this binary, then asks about each .sdd.yaml option the
// file does not set yet. It asks only on a terminal and without --no-prompt;
// otherwise it changes no config and prints what is waiting.
func runSkillsRefresh(args []string, stdout io.Writer) error {
	noPrompt := false
	for _, a := range args {
		if a != "--no-prompt" {
			return fmt.Errorf("skills refresh: unexpected %q (usage: skills refresh [--no-prompt])", a)
		}
		noPrompt = true
	}
	interactive := !noPrompt && isTerminal()
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, ".claude", "skills")
	if !skills.Installed(dir) {
		_, _ = fmt.Fprintf(stdout, "no sdd skills installed in %s; run: %s init\n", root, qrtx.CLIName)
		return nil
	}
	var confirm func(name, path string) skills.Answer
	if interactive {
		confirm = func(name, path string) skills.Answer {
			answer := ask(stdout, fmt.Sprintf("%s differs from the bundled skill and has no record of what wrote it (older install, or edited). Replace it? [y/N] ", path))
			switch {
			case promptEOF():
				return skills.NoAnswer
			case strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes"):
				return skills.Replace
			}
			return skills.Keep
		}
	}
	res, err := skills.Refresh(dir, qrtx.CurrentVersion(), confirm)
	skipped := false
	for _, r := range res {
		what := r.Path
		if r.Action == "skipped" {
			if info, err := os.Lstat(r.Path); err == nil && info.Mode()&os.ModeSymlink != 0 {
				what += " (a symlink; not written through)"
			} else {
				skipped = true
				what += " (local edits; kept)"
			}
		}
		_, _ = fmt.Fprintf(stdout, "%s %s\n", r.Action, what)
	}
	if err != nil {
		return err
	}
	if skipped {
		_, _ = fmt.Fprintf(stdout, "note: %s skills install --force replaces a kept skill with the bundled one\n", qrtx.CLIName)
	}

	missing, err := qrtx.MissingConfigOptions(root)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		if why := qrtx.ConfigAppendable(root); why != nil {
			for _, o := range missing {
				_, _ = fmt.Fprintf(stdout, "new option not set in %s: %s (%s, default %s); %v, so add `%s: %s` by hand\n",
					qrtx.RepoConfigFile, o.Key, strings.Join(o.Values, "|"), o.Default, why, o.Key, o.Default)
			}
			return nil
		}
	}
	for _, o := range missing {
		if !interactive {
			_, _ = fmt.Fprintf(stdout, "new option not set in %s: %s (%s, default %s); run: %s skills refresh\n",
				qrtx.RepoConfigFile, o.Key, strings.Join(o.Values, "|"), o.Default, qrtx.CLIName)
			continue
		}
		answer := ask(stdout, fmt.Sprintf("%s (%s) [%s]: ", o.Question, strings.Join(o.Values, "|"), o.Default))
		if promptEOF() {
			_, _ = fmt.Fprintf(stdout, "\nno answer; %s left unset\n", o.Key)
			return nil
		}
		if answer == "" {
			answer = o.Default
		}
		if err := qrtx.SetConfigOption(root, o.Key, answer); err != nil {
			_, _ = fmt.Fprintf(stdout, "%v; %s left unset\n", err, o.Key)
			continue
		}
		_, _ = fmt.Fprintf(stdout, "set %s: %s in %s\n", o.Key, answer, qrtx.RepoConfigFile)
	}
	return nil
}

// staleSkillsNote returns a one-line notice when the project's sdd skills were
// written by another qrtx version than the running one. A refresh rewrites the
// stamp, so the notice stops after one run.
func staleSkillsNote() string {
	root, err := qrtx.RepoRoot()
	if err != nil {
		return ""
	}
	dir := filepath.Join(root, ".claude", "skills")
	if !skills.Installed(dir) {
		return ""
	}
	v := skills.StampVersion(dir)
	if v == qrtx.CurrentVersion() {
		return ""
	}
	if v == "" {
		v = "an older qrtx"
	}
	return fmt.Sprintf("note: the sdd skills here are from %s, this is qrtx %s; run: %s skills refresh", v, qrtx.CurrentVersion(), qrtx.CLIName)
}
