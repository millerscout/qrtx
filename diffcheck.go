package qrtx

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Diff check: compares the files a change touched in git with the files its
// tasks name. See sdd/changes/diff-vs-tasks.

// DiffCheck modes of .sdd.yaml `diff_check`.
const (
	diffCheckWarn = "warn"
	diffCheckFail = "fail"
	diffCheckOff  = "off"
)

// gitOut runs git in dir and returns its stdout. It never writes: callers pass
// read-only subcommands, and optional locks are off so the index is not
// refreshed under a running editor or another worktree.
func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return string(out), err
}

// defaultBranchRef names the repository's default branch: the target of
// origin/HEAD, else a local or remote main, else master.
func defaultBranchRef(dir string) string {
	if out, err := gitOut(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if ref := strings.TrimSpace(out); ref != "" {
			return ref
		}
	}
	for _, ref := range []string{"main", "master", "origin/main", "origin/master"} {
		if _, err := gitOut(dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return ref
		}
	}
	return ""
}

// touchedFiles lists the files the change touched, relative to repoRoot and
// slash-separated: those that differ from the merge-base of HEAD and the
// default branch (committed, staged or edited) and untracked ones. A non-empty
// reason means the check cannot run, and the files are nil.
func touchedFiles(repoRoot string) (files []string, skip string) {
	if _, err := gitOut(repoRoot, "rev-parse", "--is-inside-work-tree"); err != nil {
		return nil, "not a git repository"
	}
	def := defaultBranchRef(repoRoot)
	if def == "" {
		return nil, "no default branch (main or master) found"
	}
	baseOut, err := gitOut(repoRoot, "merge-base", "HEAD", def)
	if err != nil {
		return nil, "no merge-base with " + def
	}
	base := strings.TrimSpace(baseOut)
	seen := map[string]bool{}
	add := func(out string) {
		for _, f := range strings.Split(out, "\x00") {
			f = filepath.ToSlash(strings.TrimSpace(f))
			if f != "" && !seen[f] {
				seen[f] = true
				files = append(files, f)
			}
		}
	}
	diff, err := gitOut(repoRoot, "diff", "--name-only", "-z", "--no-renames", "--relative", base)
	if err != nil {
		return nil, "git diff failed"
	}
	add(diff)
	untracked, err := gitOut(repoRoot, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, "git ls-files failed"
	}
	add(untracked)
	if len(files) == 0 {
		return nil, "no changes against " + def
	}
	sort.Strings(files)
	return files, ""
}

// diffClaim is one task item and the file paths it names.
type diffClaim struct {
	Task   string
	Paths  []string
	Done   bool
	NoDiff bool
}

var diffPathRE = regexp.MustCompile(`([A-Za-z0-9_.][A-Za-z0-9_./-]*\.(?:go|md|py|ts|tsx|js|jsx|mjs|vue|sh|json|jsonl|yaml|yml|toml|sql|rs|swift|txt|mod|sum|html|css))\b`)

var noDiffRE = regexp.MustCompile(`\bnodiff\b`)

// claimPaths returns the repository-relative file paths named in text.
func claimPaths(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range diffPathRE.FindAllStringSubmatch(text, -1) {
		p := path.Clean(strings.TrimPrefix(m[1], "./"))
		if p == "." || strings.HasPrefix(p, "../") || strings.Contains(p, "/../") || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// parseTaskClaims reads the task items of one markdown text. An item is its
// checkbox line plus the blank, indented and `{:` attribute lines after it;
// any other unindented line ends it, and a nested checkbox starts its own item.
// This is the boundary rule of checkedScenarioCitations.
func parseTaskClaims(text string) []diffClaim {
	var out []diffClaim
	cur := -1
	inFence := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := sddCheckboxRE.FindStringSubmatch(trimmed); m != nil {
			id := taskID(trimmed)
			if id == "" {
				id = truncateRunes(m[2], 40)
			}
			out = append(out, diffClaim{Task: id, Done: strings.EqualFold(m[1], "x")})
			cur = len(out) - 1
			out[cur].Paths = claimPaths(m[2])
			continue
		}
		if cur < 0 {
			continue
		}
		if strings.HasPrefix(trimmed, "{:") {
			if noDiffRE.MatchString(trimmed) {
				out[cur].NoDiff = true
			}
			continue
		}
		if trimmed != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			cur = -1
			continue
		}
		for _, p := range claimPaths(trimmed) {
			if !containsString(out[cur].Paths, p) {
				out[cur].Paths = append(out[cur].Paths, p)
			}
		}
	}
	return out
}

// taskClaims reads the claims of a change from its Tasks section and
// phases/*.md.
func taskClaims(repoRoot, slug string) ([]diffClaim, error) {
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return nil, err
	}
	claims := parseTaskClaims(sectionMarkdown(string(raw), "Tasks"))
	files, _ := filepath.Glob(filepath.Join(changeDir(repoRoot, slug), "phases", "*.md"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		claims = append(claims, parseTaskClaims(string(b))...)
	}
	return claims, nil
}

// claimedFinding is a ticked task that names a file the diff leaves alone.
type claimedFinding struct {
	Task string
	Path string
}

// diffFindings is the result of comparing claims with the touched files.
type diffFindings struct {
	ClaimedUntouched []claimedFinding
	Unclaimed        []string
	// RiddenTests are _test.go files that no task names but whose .go file is
	// claimed. They never fail the check; they are listed in one warning, since
	// tests are where agents over-edit most.
	RiddenTests []string
}

func (f diffFindings) count() int { return len(f.ClaimedUntouched) + len(f.Unclaimed) }

// matchTouched returns the touched files a claimed path stands for: the file of
// that exact path, or every touched file whose path ends in the claim at a
// folder boundary, so a bare name or a path written from a subfolder matches
// but "a.go" does not match "data.go".
func matchTouched(claim string, touched []string) []string {
	var out []string
	for _, t := range touched {
		if t == claim || strings.HasSuffix(t, "/"+claim) {
			out = append(out, t)
		}
	}
	return out
}

// diffExcluded reports whether a touched file is outside the unclaimed check.
func diffExcluded(f string) bool {
	if strings.HasPrefix(f, "sdd/") {
		return true
	}
	switch path.Base(f) {
	case "contract.sdd.md", "CHANGELOG.md", "go.sum":
		return true
	}
	for _, seg := range strings.Split(f, "/") {
		if seg == "testdata" {
			return true
		}
	}
	return false
}

// compareDiff finds the ticked tasks whose files the diff leaves alone and the
// touched files that no task names.
func compareDiff(claims []diffClaim, touched []string) diffFindings {
	var res diffFindings
	claimed := map[string]bool{}
	for _, c := range claims {
		for _, p := range c.Paths {
			matches := matchTouched(p, touched)
			for _, m := range matches {
				claimed[m] = true
			}
			if c.Done && !c.NoDiff && len(matches) == 0 {
				res.ClaimedUntouched = append(res.ClaimedUntouched, claimedFinding{Task: c.Task, Path: p})
			}
		}
	}
	for _, f := range touched {
		if claimed[f] || diffExcluded(f) {
			continue
		}
		if strings.HasSuffix(f, "_test.go") && claimed[strings.TrimSuffix(f, "_test.go")+".go"] {
			res.RiddenTests = append(res.RiddenTests, f)
			continue
		}
		res.Unclaimed = append(res.Unclaimed, f)
	}
	sort.Strings(res.Unclaimed)
	sort.Strings(res.RiddenTests)
	return res
}

// diffFindingLines renders each finding as one line.
func diffFindingLines(f diffFindings) []string {
	var lines []string
	for _, c := range f.ClaimedUntouched {
		lines = append(lines, fmt.Sprintf("task %s is ticked and names %s, which the diff does not change", c.Task, c.Path))
	}
	for _, u := range f.Unclaimed {
		lines = append(lines, fmt.Sprintf("%s changed but no task names it", u))
	}
	return lines
}

// checkDiff runs the diff check of a change. In warn mode findings go to
// stderr and the result is nil; in fail mode they are returned as an error;
// off runs nothing. A check that cannot run prints one skip line.
func checkDiff(repoRoot, slug string, cfg RepoConfig, stderr io.Writer) error {
	mode := strings.TrimSpace(cfg.DiffCheck)
	switch mode {
	case "":
		mode = diffCheckWarn
	case diffCheckWarn, diffCheckFail, diffCheckOff:
	default:
		return fmt.Errorf("%s: diff_check must be warn, fail or off, not %q", RepoConfigFile, cfg.DiffCheck)
	}
	if mode == diffCheckOff {
		return nil
	}
	touched, skip := touchedFiles(repoRoot)
	if skip != "" {
		_, _ = fmt.Fprintf(stderr, "diff check: skipped (%s)\n", skip)
		// In fail mode a check that could not run must not pass silently. An
		// empty diff is the one skip that is not a failure to look.
		if mode == diffCheckFail && !strings.HasPrefix(skip, "no changes against") {
			return fmt.Errorf("diff check: could not run (%s); set diff_check: warn or off to allow this", skip)
		}
		return nil
	}
	claims, err := taskClaims(repoRoot, slug)
	if err != nil {
		return err
	}
	found := compareDiff(claims, touched)
	if len(found.RiddenTests) > 0 {
		_, _ = fmt.Fprintf(stderr, "warning: diff check: %d test file(s) changed that no task names (their .go file is claimed): %s\n", len(found.RiddenTests), strings.Join(found.RiddenTests, ", "))
	}
	lines := diffFindingLines(found)
	if len(lines) == 0 {
		return nil
	}
	if mode == diffCheckFail {
		return fmt.Errorf("diff check: %s", strings.Join(lines, "; "))
	}
	for _, l := range lines {
		_, _ = fmt.Fprintf(stderr, "warning: diff check: %s\n", l)
	}
	return nil
}
