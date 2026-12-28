package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/skills"
)

// refreshMode says whether refreshProject may ask, may write, or only reports.
type refreshMode int

const (
	modePrompt   refreshMode = iota // ask on a terminal
	modeNoPrompt                    // write skills, ask nothing, write no config
	modeDryRun                      // write nothing at all
)

// projectResult is what refreshProject did for one project.
type projectResult struct {
	Root       string
	NoSkills   bool   // no sdd skill is installed there
	SkipReason string // the whole project was skipped
	Updated    int
	Unchanged  int
	Kept       int // edited, or reached through a link that cannot be written
	Set        int // options written
	Unset      int // options still not set
	Err        error
}

// summary is the one line `qrtx update` prints for the project.
func (r projectResult) summary(dry bool) string {
	switch {
	case r.SkipReason != "":
		return fmt.Sprintf("%s: skipped (%s)", r.Root, r.SkipReason)
	case r.Err != nil:
		return fmt.Sprintf("%s: failed: %v", r.Root, r.Err)
	case dry:
		return fmt.Sprintf("%s: would update %d, unchanged %d, would keep %d, would set %d", r.Root, r.Updated, r.Unchanged, r.Kept, r.Unset)
	}
	return fmt.Sprintf("%s: updated %d, unchanged %d, kept %d, options set %d, unset %d", r.Root, r.Updated, r.Unchanged, r.Kept, r.Set, r.Unset)
}

// skillsDir is the project's skills directory, or a reason it cannot be used:
// it resolves outside the project root.
func skillsDir(root string) (dir, skip string) {
	dir = filepath.Join(root, ".claude", "skills")
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return dir, ""
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return dir, ""
	}
	if rel, err := filepath.Rel(realRoot, realDir); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return dir, "skills directory resolves outside the project"
	}
	return dir, ""
}

// listSkills prints one "<name>\t<state>" line per bundled skill, for the folder
// that applies here: the project's when it holds skills, else the global one,
// else the project's (every skill missing). The folder goes to stderr, so the
// name stays the first field of every stdout line.
func listSkills(stdout, stderr io.Writer) {
	dir := ""
	if root, err := qrtx.RepoRoot(); err == nil && !isGlobalSkillsRoot(root) {
		if d, skip := skillsDir(root); skip == "" {
			dir = d
		}
	}
	if dir == "" || !skills.Installed(dir) {
		if g := globalSkillsDir(); g != "" {
			dir = g
		}
	}
	if dir == "" {
		for _, name := range skills.Names {
			_, _ = fmt.Fprintf(stdout, "%s\tmissing\n", name)
		}
		return
	}
	_, _ = fmt.Fprintf(stderr, "skills in %s\n", dir)
	for _, s := range skills.States(dir, runningVersion()) {
		_, _ = fmt.Fprintf(stdout, "%s\t%s\n", s.Name, s.State)
	}
}

// refreshProject updates the sdd skills already installed in root to the ones
// bundled with this binary, then handles each .sdd.yaml option the file does
// not set yet: it asks on a terminal in modePrompt, and otherwise lists what is
// waiting. Detail lines go to w.
func refreshProject(root string, mode refreshMode, w io.Writer) projectResult {
	res := projectResult{Root: root}
	dir, skip := skillsDir(root)
	if skip != "" {
		res.SkipReason = skip
		return res
	}
	if !skills.Installed(dir) {
		res.NoSkills = true
		return res
	}
	interactive := mode == modePrompt && isTerminal()
	var confirm func(name, path string) skills.Answer
	if interactive {
		confirm = func(name, path string) skills.Answer {
			answer := ask(w, fmt.Sprintf("%s differs from the bundled skill and has no record of what wrote it (older install, or edited). Replace it? [y/N] ", path))
			switch {
			case promptEOF():
				return skills.NoAnswer
			case strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes"):
				return skills.Replace
			}
			return skills.Keep
		}
	}
	rr, err := skills.RefreshWith(dir, skills.RefreshOptions{
		Root: root, DryRun: mode == modeDryRun, Version: runningVersion(), Ask: confirm,
	})
	editedKept := false
	for _, r := range rr {
		what := r.Path
		if r.Action != "updated" && r.Action != "would update" && r.Action != "unchanged" {
			switch {
			case r.Note == "local edits":
				editedKept = true
				what += " (local edits; kept)"
			case r.Note != "":
				what += " (" + r.Note + ")"
			}
		}
		_, _ = fmt.Fprintf(w, "%s %s\n", r.Action, what)
	}
	// The totals count skills, not files.
	for _, r := range skills.Summary(rr) {
		switch r.Action {
		case "updated", "would update":
			res.Updated++
		case "unchanged":
			res.Unchanged++
		default:
			res.Kept++
		}
	}
	if err != nil {
		res.Err = err
		return res
	}
	if editedKept && mode != modeDryRun {
		_, _ = fmt.Fprintf(w, "note: %s skills install --force replaces a kept skill with the bundled one\n", qrtx.CLIName)
	}

	missing, err := qrtx.MissingConfigOptions(root)
	if err != nil {
		res.Err = err
		return res
	}
	if len(missing) > 0 {
		if why := qrtx.ConfigAppendable(root); why != nil {
			for _, o := range missing {
				res.Unset++
				_, _ = fmt.Fprintf(w, "new option not set in %s: %s (%s, default %s); %v, so add `%s: %s` by hand\n",
					qrtx.RepoConfigFile, o.Key, strings.Join(o.Values, "|"), o.Default, why, o.Key, o.Default)
			}
			return res
		}
	}
	for i, o := range missing {
		switch {
		case mode == modeDryRun:
			res.Unset++
			_, _ = fmt.Fprintf(w, "would set option %s (%s, default %s)\n", o.Key, strings.Join(o.Values, "|"), o.Default)
			continue
		case !interactive:
			res.Unset++
			_, _ = fmt.Fprintf(w, "new option not set in %s: %s (%s, default %s); run: %s skills refresh\n",
				qrtx.RepoConfigFile, o.Key, strings.Join(o.Values, "|"), o.Default, qrtx.CLIName)
			continue
		}
		answer := ask(w, fmt.Sprintf("%s (%s) [%s]: ", o.Question, strings.Join(o.Values, "|"), o.Default))
		if promptEOF() {
			_, _ = fmt.Fprintf(w, "\nno answer; %s left unset\n", o.Key)
			res.Unset += len(missing) - i
			return res
		}
		if answer == "" {
			answer = o.Default
		}
		if err := qrtx.SetConfigOption(root, o.Key, answer); err != nil {
			res.Unset++
			_, _ = fmt.Fprintf(w, "%v; %s left unset\n", err, o.Key)
			continue
		}
		res.Set++
		_, _ = fmt.Fprintf(w, "set %s: %s in %s\n", o.Key, answer, qrtx.RepoConfigFile)
	}
	return res
}

// rememberProject adds root to the user's project list. A list that cannot be
// used is reported and never fails the command. The root whose .claude/skills
// is the global skills directory is no project and is never remembered.
func rememberProject(root string, w io.Writer) {
	if isGlobalSkillsRoot(root) {
		return
	}
	if err := qrtx.RememberProject(root); err != nil {
		if errors.Is(err, qrtx.ErrProjectsInvalid) {
			_, _ = fmt.Fprintf(w, "note: %v; left as it was, so %s is not remembered\n", err, root)
			return
		}
		_, _ = fmt.Fprintf(w, "note: could not remember %s: %v\n", root, err)
	}
}

// runSkillsRefresh is `qrtx skills refresh`: refreshProject for the current
// project. It asks only on a terminal and without --no-prompt; otherwise it
// changes no config and prints what is waiting.
func runSkillsRefresh(args []string, stdout io.Writer) error {
	mode := modePrompt
	for _, a := range args {
		if a != "--no-prompt" {
			return fmt.Errorf("skills refresh: unexpected %q (usage: skills refresh [--no-prompt])", a)
		}
		mode = modeNoPrompt
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	if isGlobalSkillsRoot(root) {
		_, _ = fmt.Fprintf(stdout, "%s: %s; nothing to refresh here, the global skills are refreshed by: %s update\n", root, notProject, qrtx.CLIName)
		return nil
	}
	res := refreshProject(root, mode, stdout)
	switch {
	case res.SkipReason != "":
		_, _ = fmt.Fprintf(stdout, "%s\n", res.summary(false))
		return nil
	case res.NoSkills:
		if g := globalSkillsDir(); g != "" {
			_, _ = fmt.Fprintf(stdout, "no project sdd skills in %s; the global ones in %s apply, nothing to refresh here\n", root, g)
			return nil
		}
		_, _ = fmt.Fprintf(stdout, "no sdd skills installed in %s; run: %s init\n", root, qrtx.CLIName)
		return nil
	}
	if res.Err == nil {
		rememberProject(root, stdout)
	}
	return res.Err
}

// staleSkillsNote returns a one-line notice when the project's sdd skills were
// written by another qrtx version than the running one. A refresh rewrites the
// stamp, so the notice stops after one run.
func staleSkillsNote() string {
	root, err := qrtx.RepoRoot()
	if err != nil {
		return ""
	}
	// The global skills are not a project's: update and install --check report them.
	if isGlobalSkillsRoot(root) {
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
