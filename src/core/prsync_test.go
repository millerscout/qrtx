package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// syncTemplate is the repositories syncFixture copies, built once per process.
// dir stays empty until they are complete.
var syncTemplate struct {
	once sync.Once
	dir  string
}

// buildSyncTemplate makes, in base, an origin with one commit on main, a clone
// (work) on a feature branch with one commit of its own, then advances
// origin/main by one commit (ahead.go) that work has not fetched. Both clones
// name their origin by a relative path, so a copy of base pushes to itself.
func buildSyncTemplate(t *testing.T, base string) {
	t.Helper()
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
	for _, clone := range []string{work, seed} {
		gitT(t, clone, "remote", "set-url", "origin", "../origin.git")
	}
}

// syncFixture returns the clone of a fresh copy of the sync template, with
// pr_sync set to mode. The copy's seed and origin.git are beside it.
func syncFixture(t *testing.T, mode string) string {
	t.Helper()
	// SyncBase runs git itself, and a merge commit needs an identity.
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t", "GIT_CONFIG_GLOBAL": "/dev/null"} {
		t.Setenv(k, v)
	}
	syncTemplate.once.Do(func() {
		dir := filepath.Join(testDir, "sync-template")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		buildSyncTemplate(t, dir)
		syncTemplate.dir = dir
	})
	if syncTemplate.dir == "" {
		t.Fatal("the shared repositories were not built; see the first failure")
	}
	base := t.TempDir()
	if err := os.CopyFS(base, os.DirFS(syncTemplate.dir)); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(base, "work")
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
	t.Run("a push stays in its own copy", func(t *testing.T) {
		root := syncFixture(t, "")
		base := filepath.Dir(root)
		seed, own := filepath.Join(base, "seed"), filepath.Join(base, "origin.git")
		shared := filepath.Join(syncTemplate.dir, "origin.git")
		rev := func(repo, ref string) string {
			out, _ := gitOut(repo, "rev-parse", "--verify", "-q", ref)
			return strings.TrimSpace(out)
		}
		sharedMain := rev(shared, "main")

		writeT(t, seed, "more.txt", "more\n")
		gitT(t, seed, "add", ".")
		gitT(t, seed, "commit", "-q", "-m", "more")
		gitT(t, seed, "push", "-q", "origin", "HEAD:main")
		gitT(t, root, "push", "-q", "origin", "feature")

		if got := rev(own, "main"); got != headOf(t, seed) {
			t.Errorf("the seed did not push to its copy's origin: main is %q", got)
		}
		if got := rev(own, "feature"); got != headOf(t, root) {
			t.Errorf("the clone did not push to its copy's origin: feature is %q", got)
		}
		if got := rev(shared, "main"); got == "" || got != sharedMain || rev(shared, "feature") != "" {
			t.Errorf("a push reached the template: main %q (was %q), feature %q", got, sharedMain, rev(shared, "feature"))
		}
	})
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
