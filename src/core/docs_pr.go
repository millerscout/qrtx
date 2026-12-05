package qrtx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
)

// Pull-request publishing: with docs.wiki.mode: pr, the generated pages and
// assets are committed on a branch docs/<slug> in a temporary git worktree,
// pushed, and proposed as a draft pull request with gh. The user's checkout,
// index and current branch are never touched.

// Wiki modes.
const (
	WikiModeDirect = "direct"
	WikiModePR     = "pr"
)

// WikiMode returns docs.wiki.mode from .sdd.yaml: direct (the default) or pr.
func WikiMode(repoRoot string) (string, error) {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return "", err
	}
	if err := checkWikiModeDriver(cfg.Docs.Wiki); err != nil {
		return "", err
	}
	switch m := strings.TrimSpace(cfg.Docs.Wiki.Mode); m {
	case "", WikiModeDirect:
		return WikiModeDirect, nil
	case WikiModePR:
		return WikiModePR, nil
	default:
		return "", fmt.Errorf("%s: docs.wiki.mode %q must be %s or %s", RepoConfigFile, m, WikiModeDirect, WikiModePR)
	}
}

// PRResult says what PublishDocsPR did.
type PRResult struct {
	// URL is the pull request, empty when nothing needed one.
	URL string
	// Branch is the branch that holds (or held) the content.
	Branch string
	// UpToDate is true when the content already equals the base.
	UpToDate bool
	// Pages and Assets written to the branch.
	Pages, Assets int
}

func runCmd(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return string(out), fmt.Errorf("%s %s: %s", name, strings.Join(args, " "), msg)
	}
	return strings.TrimSpace(string(out)), nil
}

// wikiPRBase resolves the base branch: docs.wiki.base, else the branch
// origin/HEAD points at. There is no main/master guess.
func wikiPRBase(repoRoot string, cfg RepoConfig) (string, error) {
	if b := strings.TrimSpace(cfg.Docs.Wiki.Base); b != "" {
		return b, nil
	}
	if out, err := gitOut(repoRoot, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if b := strings.TrimPrefix(strings.TrimSpace(out), "origin/"); b != "" {
			return b, nil
		}
	}
	return "", fmt.Errorf("%s: set docs.wiki.base: origin/HEAD does not name a base branch", RepoConfigFile)
}

type ghPR struct {
	URL   string `json:"url"`
	State string `json:"state"`
	Title string `json:"title"`
}

func prTitle(slug string) string { return "docs: generated docs for " + slug }

func commitSubject(slug string) string { return "docs: update generated docs for " + slug }

func ghPRs(repoRoot, branch string) ([]ghPR, error) {
	out, err := runCmd(repoRoot, "gh", "pr", "list", "--head", branch, "--state", "all", "--json", "url,state,title")
	if err != nil {
		return nil, err
	}
	var prs []ghPR
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return nil, fmt.Errorf("gh pr list: %w", err)
	}
	return prs, nil
}

func remoteHasBranch(repoRoot, branch string) bool {
	_, err := runCmd(repoRoot, "git", "ls-remote", "--exit-code", "--heads", "origin", branch)
	return err == nil
}

// ownedBranch reports whether an existing remote branch with no pull request
// is one qrtx made for slug: its last commit has qrtx's subject and its diff
// from the base stays under the wiki root.
func ownedBranch(repoRoot, base, branch, slug, wikiRoot string) bool {
	if _, err := runCmd(repoRoot, "git", "fetch", "origin", branch); err != nil {
		return false
	}
	subj, err := runCmd(repoRoot, "git", "log", "-1", "--format=%s", "FETCH_HEAD")
	if err != nil || subj != commitSubject(slug) {
		return false
	}
	names, err := runCmd(repoRoot, "git", "diff", "--name-only", "origin/"+base+"...FETCH_HEAD")
	if err != nil {
		return false
	}
	for _, f := range strings.Fields(names) {
		if !strings.HasPrefix(f, wikiRoot+"/") {
			return false
		}
	}
	return true
}

// pickBranch chooses the branch for slug among docs/<slug>[-n]: the first
// whose open pull request qrtx titled for this slug (reused), or one with no
// pull request that qrtx made for this slug (a failed gh pr create), or the
// first name free on the remote. A branch with another slug's pull request, a
// closed or merged one, or foreign content is skipped.
func pickBranch(repoRoot, base, slug, wikiRoot string) (branch, openURL string, exists bool, err error) {
	for n := 1; n <= 200; n++ {
		b := "docs/" + slug
		if n > 1 {
			b = fmt.Sprintf("docs/%s-%d", slug, n)
		}
		if !remoteHasBranch(repoRoot, b) {
			return b, "", false, nil
		}
		prs, err := ghPRs(repoRoot, b)
		if err != nil {
			return "", "", false, err
		}
		if len(prs) == 0 {
			if ownedBranch(repoRoot, base, b, slug, wikiRoot) {
				return b, "", true, nil
			}
			continue
		}
		for _, p := range prs {
			if strings.EqualFold(p.State, "OPEN") && p.Title == prTitle(slug) {
				return b, p.URL, true, nil
			}
		}
	}
	return "", "", false, fmt.Errorf("no free branch name docs/%s-<n>", slug)
}

// PublishDocsPR writes out to a branch and proposes it as a draft pull request.
func PublishDocsPR(repoRoot, slug string, out DocsOutput, w io.Writer) (PRResult, error) {
	var res PRResult
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return res, err
	}
	if err := checkWikiModeDriver(cfg.Docs.Wiki); err != nil {
		return res, err
	}
	root := strings.TrimSpace(cfg.Docs.Wiki.Root)
	if root == "" {
		return res, fmt.Errorf("%s: docs.wiki.mode %s needs docs.wiki.root, a directory git does not ignore", RepoConfigFile, WikiModePR)
	}
	clean := filepath.ToSlash(filepath.Clean(root))
	if filepath.IsAbs(root) || clean == ".." || strings.HasPrefix(clean, "../") {
		return res, fmt.Errorf("%s: docs.wiki.root %q must stay inside the repository", RepoConfigFile, root)
	}
	if _, err := runCmd(repoRoot, "git", "check-ignore", "-q", "--", clean+"/pages/x.md"); err == nil {
		return res, fmt.Errorf("%s: docs.wiki.root %q is ignored by git; docs.wiki.mode %s needs a root git tracks (set docs.wiki.root to another directory)", RepoConfigFile, clean, WikiModePR)
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return res, fmt.Errorf("gh is not on PATH; docs.wiki.mode %s opens the pull request with it", WikiModePR)
	}
	base, err := wikiPRBase(repoRoot, cfg)
	if err != nil {
		return res, err
	}
	if _, err := runCmd(repoRoot, "git", "fetch", "origin", base); err != nil {
		return res, err
	}
	baseRef := "origin/" + base
	branch, openURL, exists, err := pickBranch(repoRoot, base, slug, clean)
	if err != nil {
		return res, err
	}
	res.Branch = branch
	if exists {
		if _, err := runCmd(repoRoot, "git", "fetch", "origin", branch); err != nil {
			return res, err
		}
	}

	dropStaleWorktrees(repoRoot)
	tmp, err := os.MkdirTemp("", "qrtx-docs-pr-")
	if err != nil {
		return res, err
	}
	wt := filepath.Join(tmp, "wt")
	defer func() {
		_, _ = runCmd(repoRoot, "git", "worktree", "remove", "--force", wt)
		_ = os.RemoveAll(tmp)
		_, _ = runCmd(repoRoot, "git", "worktree", "prune")
	}()
	start := baseRef
	if exists {
		start = "origin/" + branch
	}
	if _, err := runCmd(repoRoot, "git", "worktree", "add", "--detach", wt, start); err != nil {
		return res, err
	}
	store, err := wikifs.New(filepath.Join(wt, filepath.FromSlash(clean)))
	if err != nil {
		return res, err
	}
	rep, err := PublishDocs(store, out)
	if err != nil {
		return res, err
	}
	res.Pages, res.Assets = rep.Pages, rep.Assets
	committed := rep.Pages+rep.Assets > 0
	if committed {
		if _, err := runCmd(wt, "git", "add", "--", clean); err != nil {
			return res, err
		}
		if _, err := runCmd(wt, "git", "commit", "-q", "-m", commitSubject(slug)); err != nil {
			return res, err
		}
		if _, err := runCmd(wt, "git", "push", "origin", "HEAD:refs/heads/"+branch); err != nil {
			return res, err
		}
	}
	ahead, err := runCmd(wt, "git", "rev-list", "--count", baseRef+"..HEAD")
	if err != nil {
		return res, err
	}
	if ahead == "0" {
		res.UpToDate = true
		return res, nil
	}
	if openURL != "" {
		res.URL = openURL
		return res, nil
	}
	url, err := runCmd(repoRoot, "gh", "pr", "create", "--draft", "--base", base, "--head", branch,
		"--title", prTitle(slug),
		"--body", "Generated by `qrtx docs` for the change `"+slug+"`. Only text between the qrtx markers changes.")
	if err != nil {
		return res, err
	}
	if i := strings.LastIndex(url, "\n"); i >= 0 {
		url = strings.TrimSpace(url[i+1:])
	}
	res.URL = url
	return res, nil
}

// dropStaleWorktrees removes worktrees a killed run left behind (temporary
// directories named qrtx-docs-pr-*) and prunes the ones whose directory is gone.
func dropStaleWorktrees(repoRoot string) {
	if out, err := runCmd(repoRoot, "git", "worktree", "list", "--porcelain"); err == nil {
		for _, line := range strings.Split(out, "\n") {
			if p, ok := strings.CutPrefix(line, "worktree "); ok && strings.Contains(p, "qrtx-docs-pr-") {
				_, _ = runCmd(repoRoot, "git", "worktree", "remove", "--force", p)
			}
		}
	}
	_, _ = runCmd(repoRoot, "git", "worktree", "prune")
}
