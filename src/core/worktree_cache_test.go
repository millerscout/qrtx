package qrtx

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// The list is asked of git once, and again only when the files it comes from change.
func TestWorktreesOfCachedAsksGitOnlyOnChange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	gitIn(t, root, "commit", "-q", "--allow-empty", "-m", "first")

	calls := 0
	old := listWorktreesFn
	listWorktreesFn = func(r string) ([]worktree, error) {
		calls++
		return old(r)
	}
	t.Cleanup(func() { listWorktreesFn = old })

	if got := worktreesOfCached(root); len(got) != 1 {
		t.Fatalf("first list: %+v, want 1 worktree", got)
	}
	worktreesOfCached(root)
	worktreesOfCached(root)
	if calls != 1 {
		t.Fatalf("git asked %d times for 3 unchanged ticks, want 1", calls)
	}

	// A new linked worktree changes the list.
	other := filepath.Join(t.TempDir(), "wt")
	gitIn(t, root, "worktree", "add", "-q", "-b", "side", other)
	if got := worktreesOfCached(root); len(got) != 2 {
		t.Fatalf("after worktree add: %+v, want 2", got)
	}
	if calls != 2 {
		t.Fatalf("git asked %d times after add, want 2", calls)
	}

	// A branch switch in the linked worktree changes its Branch.
	gitIn(t, other, "switch", "-q", "-c", "renamed")
	got := worktreesOfCached(root)
	if calls != 3 {
		t.Fatalf("git asked %d times after switch, want 3", calls)
	}
	branch := ""
	for _, wt := range got {
		if canonicalRoot(wt.Path) == canonicalRoot(other) {
			branch = wt.Branch
		}
	}
	if branch != "renamed" {
		t.Fatalf("linked branch %q, want renamed", branch)
	}

	// Removing the worktree changes the list again.
	gitIn(t, root, "worktree", "remove", "--force", other)
	if got := worktreesOfCached(root); len(got) != 1 {
		t.Fatalf("after remove: %+v, want 1", got)
	}
	if calls != 4 {
		t.Fatalf("git asked %d times after remove, want 4", calls)
	}
}
