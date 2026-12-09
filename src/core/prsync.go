package qrtx

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Sync base: `qrtx change sync-base` brings the current branch up to date with
// the default branch before a PR opens, as .sdd.yaml `pr_sync` says.

// Modes of .sdd.yaml `pr_sync`.
const (
	prSyncOff    = "off"
	prSyncRebase = "rebase"
	prSyncMerge  = "merge"
)

// gitRun runs a git command that may write, and returns its combined output.
func gitRun(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	// A fetch that asks for credentials must fail, not hang an agent session.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// unmergedFiles lists the files git reports as unmerged: a sync that stopped
// on a conflict.
func unmergedFiles(dir string) []string {
	out, err := gitOut(dir, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil
	}
	var files []string
	for _, f := range strings.Split(out, "\n") {
		if f = strings.TrimSpace(f); f != "" {
			files = append(files, f)
		}
	}
	return files
}

// syncInProgress names the git operation left unfinished ("rebase" or
// "merge"), or "" when none is. It asks git for the paths, so a linked
// worktree, whose .git is a file, is read correctly.
func syncInProgress(dir string) string {
	exists := func(gitPath string) bool {
		out, err := gitOut(dir, "rev-parse", "--git-path", gitPath)
		if err != nil {
			return false
		}
		p := strings.TrimSpace(out)
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		_, err = os.Stat(p)
		return err == nil
	}
	switch {
	case exists("rebase-merge"), exists("rebase-apply"):
		return "rebase"
	case exists("MERGE_HEAD"):
		return "merge"
	}
	return ""
}

// syncBaseRef names the ref to sync with: the remote-tracking form of the
// default branch when it exists, so a stale local branch is never the base.
func syncBaseRef(dir string) string {
	ref := defaultBranchRef(dir)
	if ref == "" || strings.HasPrefix(ref, "origin/") {
		return ref
	}
	remote := "origin/" + ref
	if _, err := gitOut(dir, "rev-parse", "--verify", "--quiet", remote+"^{commit}"); err == nil {
		return remote
	}
	return ref
}

func conflictError(files []string, mode string) error {
	abort := "git merge --abort"
	cont := "git commit"
	if mode == prSyncRebase {
		abort, cont = "git rebase --abort", "git rebase --continue"
	}
	return fmt.Errorf("sync-base: %s conflicts in %d file(s):\n  %s\nfix them, run `%s`, then run qrtx change sync-base again; `%s` undoes the sync",
		mode, len(files), strings.Join(files, "\n  "), cont, abort)
}

// SyncBase brings the current branch up to date with the default branch using
// the pr_sync mode. A conflict leaves git in its conflicted state and returns
// an error that lists the files; skips print one line and return nil.
func SyncBase(repoRoot string, stdout, stderr io.Writer) error {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return err
	}
	mode := strings.TrimSpace(cfg.PRSync)
	switch mode {
	case "":
		mode = prSyncOff
	case prSyncOff, prSyncRebase, prSyncMerge:
	default:
		return fmt.Errorf("%s: pr_sync must be off, rebase or merge, not %q", RepoConfigFile, cfg.PRSync)
	}
	if mode == prSyncOff {
		_, _ = fmt.Fprintln(stdout, "pr_sync: off, nothing to do")
		return nil
	}
	skip := func(reason string) error {
		_, _ = fmt.Fprintf(stdout, "sync-base: skipped (%s)\n", reason)
		return nil
	}
	if _, err := gitOut(repoRoot, "rev-parse", "--is-inside-work-tree"); err != nil {
		return skip("not a git repository")
	}
	if files := unmergedFiles(repoRoot); len(files) > 0 {
		return conflictError(files, mode)
	}
	if kind := syncInProgress(repoRoot); kind != "" {
		return fmt.Errorf("sync-base: a %s is still in progress; finish it with `%s` (or undo it with `%s`), then run qrtx change sync-base again",
			kind, map[string]string{"rebase": "git rebase --continue", "merge": "git commit"}[kind],
			map[string]string{"rebase": "git rebase --abort", "merge": "git merge --abort"}[kind])
	}
	branchOut, err := gitOut(repoRoot, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return skip("detached HEAD")
	}
	branch := strings.TrimSpace(branchOut)
	if dirty, _ := gitOut(repoRoot, "status", "--porcelain", "--untracked-files=no"); strings.TrimSpace(dirty) != "" {
		return fmt.Errorf("sync-base: the working tree has uncommitted changes; commit or stash first")
	}
	if out, err := gitRun(repoRoot, "fetch", "origin"); err != nil {
		return skip("fetch failed: " + firstLine(out) + "; the base may be stale")
	}
	ref := syncBaseRef(repoRoot)
	if ref == "" {
		return skip("no default branch")
	}
	if branch == strings.TrimPrefix(ref, "origin/") {
		return skip("the current branch is the default branch")
	}
	if mode == prSyncRebase {
		if _, err := gitOut(repoRoot, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch); err == nil {
			return fmt.Errorf("sync-base: branch already pushed; use pr_sync: merge")
		}
	}
	if _, err := gitOut(repoRoot, "merge-base", "--is-ancestor", ref, "HEAD"); err == nil {
		_, _ = fmt.Fprintf(stdout, "up to date with %s\n", ref)
		return nil
	}
	args := []string{"merge", "--no-edit", ref}
	done := "merged " + ref
	if mode == prSyncRebase {
		args = []string{"rebase", ref}
		done = "rebased onto " + ref
	}
	out, err := gitRun(repoRoot, args...)
	if err != nil {
		if files := unmergedFiles(repoRoot); len(files) > 0 {
			return conflictError(files, mode)
		}
		return fmt.Errorf("sync-base: git %s failed: %s", args[0], out)
	}
	_, _ = fmt.Fprintf(stdout, "%s\n(undo with: git reset --hard ORIG_HEAD)\n", done)
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}
