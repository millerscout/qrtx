package qrtx

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// syncFixture makes an origin with one commit on main, a clone on a feature
// branch with one commit of its own, then advances origin/main by one commit
// (ahead.go) that the clone has not fetched. It returns the clone.
func syncFixture(t *testing.T, mode string) string {
	t.Helper()
	// SyncBase runs git itself, and a merge commit needs an identity.
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t", "GIT_CONFIG_GLOBAL": "/dev/null"} {
		t.Setenv(k, v)
	}
	base := t.TempDir()
	origin := filepath.Join(base, "origin.git")
	gitT(t, base, "init", "-q", "--bare", "-b", "main", origin)
	seed := filepath.Join(base, "seed")
	gitT(t, base, "clone", "-q", origin, seed)
	writeT(t, seed, "shared.txt", "one\n")
	gitT(t, seed, "add", ".")
	gitT(t, seed, "commit", "-q", "-m", "base")
	gitT(t, seed, "push", "-q", "origin", "HEAD:main")
	work := filepath.Join(base, "work")
	gitT(t, base, "clone", "-q", origin, work)
	gitT(t, work, "checkout", "-q", "-b", "feature")
	writeT(t, work, "feature.txt", "feature\n")
	gitT(t, work, "add", ".")
	gitT(t, work, "commit", "-q", "-m", "feature")
	writeT(t, seed, "ahead.go", "package x\n")
	gitT(t, seed, "add", ".")
	gitT(t, seed, "commit", "-q", "-m", "ahead")
	gitT(t, seed, "push", "-q", "origin", "HEAD:main")
	if mode != "" {
		writeT(t, work, RepoConfigFile, "pr_sync: "+mode+"\n")
	}
	return work
}

func runSync(t *testing.T, root string) (string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	err := SyncBase(root, &out, &errb)
	return out.String(), err
}

func headOf(t *testing.T, root string) string {
	t.Helper()
	out, err := gitOut(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func TestSyncBase(t *testing.T) {
	t.Run("S1 bad value", func(t *testing.T) {
		root := syncFixture(t, "squash")
		_, err := runSync(t, root)
		if err == nil || !strings.Contains(err.Error(), "pr_sync must be off, rebase or merge") {
			t.Fatalf("err = %v", err)
		}
	})
	for _, mode := range []string{"", "off"} {
		t.Run("S2 off "+mode, func(t *testing.T) {
			root := syncFixture(t, mode)
			before := headOf(t, root)
			out, err := runSync(t, root)
			if err != nil || !strings.Contains(out, "pr_sync: off, nothing to do") || headOf(t, root) != before {
				t.Fatalf("out %q err %v", out, err)
			}
		})
	}
	t.Run("S3 rebase", func(t *testing.T) {
		root := syncFixture(t, "rebase")
		out, err := runSync(t, root)
		if err != nil || !strings.Contains(out, "rebased onto origin/main") {
			t.Fatalf("out %q err %v", out, err)
		}
		if _, e := gitOut(root, "merge-base", "--is-ancestor", "origin/main", "HEAD"); e != nil {
			t.Fatal("origin/main is not under HEAD")
		}
		if log, _ := gitOut(root, "log", "--format=%s", "-3"); !strings.HasPrefix(log, "feature\nahead") {
			t.Fatalf("log = %q", log)
		}
	})
	t.Run("S4 merge", func(t *testing.T) {
		root := syncFixture(t, "merge")
		out, err := runSync(t, root)
		if err != nil || !strings.Contains(out, "merged origin/main") {
			t.Fatalf("out %q err %v", out, err)
		}
		if parents, _ := gitOut(root, "log", "-1", "--format=%p"); len(strings.Fields(parents)) != 2 {
			t.Fatalf("not a merge commit: %q", parents)
		}
	})
	t.Run("S5 up to date", func(t *testing.T) {
		root := syncFixture(t, "rebase")
		if _, err := runSync(t, root); err != nil {
			t.Fatal(err)
		}
		before := headOf(t, root)
		out, err := runSync(t, root)
		if err != nil || !strings.Contains(out, "up to date with origin/main") || headOf(t, root) != before {
			t.Fatalf("out %q err %v", out, err)
		}
	})
	t.Run("S8 dirty tree", func(t *testing.T) {
		root := syncFixture(t, "rebase")
		writeT(t, root, "feature.txt", "edited\n")
		before := headOf(t, root)
		_, err := runSync(t, root)
		if err == nil || !strings.Contains(err.Error(), "commit or stash first") || headOf(t, root) != before {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("S9 rebase after push", func(t *testing.T) {
		root := syncFixture(t, "rebase")
		gitT(t, root, "push", "-q", "origin", "feature")
		before := headOf(t, root)
		_, err := runSync(t, root)
		if err == nil || !strings.Contains(err.Error(), "branch already pushed; use pr_sync: merge") || headOf(t, root) != before {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("S9 rebase after push, already up to date", func(t *testing.T) {
		root := syncFixture(t, "merge")
		if _, err := runSync(t, root); err != nil {
			t.Fatal(err)
		}
		gitT(t, root, "push", "-q", "origin", "feature")
		writeT(t, root, RepoConfigFile, "pr_sync: rebase\n")
		if _, err := runSync(t, root); err == nil || !strings.Contains(err.Error(), "branch already pushed") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("S10 on the default branch", func(t *testing.T) {
		root := syncFixture(t, "merge")
		gitT(t, root, "checkout", "-q", "main")
		out, err := runSync(t, root)
		if err != nil || !strings.Contains(out, "sync-base: skipped (the current branch is the default branch)") {
			t.Fatalf("out %q err %v", out, err)
		}
	})
	t.Run("S10 not a repository", func(t *testing.T) {
		root := t.TempDir()
		writeT(t, root, RepoConfigFile, "pr_sync: merge\n")
		out, err := runSync(t, root)
		if err != nil || !strings.Contains(out, "sync-base: skipped (") {
			t.Fatalf("out %q err %v", out, err)
		}
	})
	t.Run("S14 fetch fails", func(t *testing.T) {
		root := syncFixture(t, "merge")
		gitT(t, root, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
		before := headOf(t, root)
		out, err := runSync(t, root)
		if err != nil || !strings.Contains(out, "sync-base: skipped (fetch failed:") || !strings.Contains(out, "the base may be stale") || headOf(t, root) != before {
			t.Fatalf("out %q err %v", out, err)
		}
	})
}

func TestSyncBaseConflict(t *testing.T) {
	for _, mode := range []string{"rebase", "merge"} {
		t.Run(mode, func(t *testing.T) {
			root := syncFixture(t, mode)
			// Both sides edit shared.txt.
			writeT(t, root, "shared.txt", "feature side\n")
			gitT(t, root, "commit", "-q", "-am", "feature edits shared")
			seed := filepath.Join(filepath.Dir(root), "seed")
			gitT(t, seed, "pull", "-q", "origin", "main")
			writeT(t, seed, "shared.txt", "main side\n")
			gitT(t, seed, "commit", "-q", "-am", "main edits shared")
			gitT(t, seed, "push", "-q", "origin", "HEAD:main")

			// S6: stops mid-sync, lists the file, non-zero.
			_, err := runSync(t, root)
			if err == nil || !strings.Contains(err.Error(), "shared.txt") || !strings.Contains(err.Error(), "--abort") {
				t.Fatalf("err = %v", err)
			}
			if got := unmergedFiles(root); len(got) != 1 || got[0] != "shared.txt" {
				t.Fatalf("unmerged = %v", got)
			}
			// Running again while conflicted still reports it and changes nothing.
			if _, err := runSync(t, root); err == nil {
				t.Fatal("second run during a conflict passed")
			}

			// Resolved and staged but not continued: still not done, so non-zero.
			writeT(t, root, "shared.txt", "resolved\n")
			gitT(t, root, "add", "shared.txt")
			if _, err := runSync(t, root); err == nil || !strings.Contains(err.Error(), "still in progress") {
				t.Fatalf("run before continuing: %v", err)
			}

			// S7: continue, run again.
			if mode == prSyncRebase {
				gitT(t, root, "-c", "core.editor=true", "rebase", "--continue")
			} else {
				gitT(t, root, "commit", "-q", "--no-edit")
			}
			out, err := runSync(t, root)
			if err != nil || !strings.Contains(out, "up to date with origin/main") {
				t.Fatalf("out %q err %v", out, err)
			}
		})
	}
}
