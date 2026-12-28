package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// freshPlaces gives a test an empty memory, no discovery variables and no git
// config of the developer's, and counts the git processes of the lookup.
func freshPlaces(t *testing.T) *atomic.Int32 {
	t.Helper()
	for _, name := range gitDiscoveryEnv {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	forgetPlaces()
	var starts atomic.Int32
	ask, now := gitRevParse, gitPlacesNow
	gitRevParse = func(root string, args ...string) ([]byte, error) {
		starts.Add(1)
		return ask(root, args...)
	}
	t.Cleanup(func() {
		gitRevParse, gitPlacesNow = ask, now
		forgetPlaces()
	})
	return &starts
}

func forgetPlaces() {
	gitPlacesMemory.Lock()
	defer gitPlacesMemory.Unlock()
	clear(gitPlacesMemory.m)
}

// oldPlaces is the code the lookup replaced, kept as the reference. It shares
// nothing with the production code but canonicalRoot.
func oldPlaces(root string) (stateDir, top string) {
	ask := func(flag string) (string, bool) {
		cmd := exec.Command("git", "rev-parse", flag)
		cmd.Dir = root
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err == nil
	}
	stateDir = filepath.Join(root, ".sdd")
	if common, ok := ask("--git-common-dir"); ok && common != "" {
		if !filepath.IsAbs(common) {
			common = filepath.Join(root, common)
		}
		stateDir = filepath.Join(common, "sdd")
	}
	if t, ok := ask("--show-toplevel"); ok {
		return stateDir, t
	}
	return stateDir, canonicalRoot(root)
}

// samePlaces compares the lookup with the old code.
func samePlaces(t *testing.T, root string) {
	t.Helper()
	wantDir, wantTop := oldPlaces(root)
	dir, _ := trackerStateDir(root)
	if dir != wantDir {
		t.Errorf("state folder of %q is %q, git says %q", root, dir, wantDir)
	}
	if top := gitToplevel(root); top != wantTop {
		t.Errorf("top of %q is %q, git says %q", root, top, wantTop)
	}
}

func mkdirT(t *testing.T, parts ...string) string {
	t.Helper()
	dir := filepath.Join(parts...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func symlinkT(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
}

func worktreeT(t *testing.T, repo string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, repo, "worktree", "add", "-q", "-b", "side", wt)
	return wt
}

func bareT(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitT(t, dir, "init", "-q", "--bare", "-b", "main")
	return dir
}

func submoduleT(t *testing.T) string {
	t.Helper()
	inner := newGitRepoT(t)
	outer := newGitRepoT(t)
	gitT(t, outer, "-c", "protocol.file.allow=always", "submodule", "add", "-q", inner, "mod")
	return filepath.Join(outer, "mod")
}

func TestGitPlacesLayouts(t *testing.T) {
	cases := []struct {
		name string
		root func(t *testing.T) string
		// starts is how many processes ten lookups of both answers may
		// cost; -1 when the layout is one that asks each time.
		starts int32
	}{
		{"plain", newGitRepoT, 1},
		{"subfolder", func(t *testing.T) string { return mkdirT(t, newGitRepoT(t), "a", "b") }, 1},
		{"linked worktree", func(t *testing.T) string { return worktreeT(t, newGitRepoT(t)) }, 1},
		{"linked worktree subfolder", func(t *testing.T) string { return mkdirT(t, worktreeT(t, newGitRepoT(t)), "a") }, 1},
		{"bare", bareT, 1},
		{"bare with a dangling HEAD symlink", func(t *testing.T) string {
			dir := bareT(t)
			if err := os.Remove(filepath.Join(dir, "HEAD")); err != nil {
				t.Fatal(err)
			}
			symlinkT(t, "refs/heads/main", filepath.Join(dir, "HEAD"))
			return dir
		}, 1},
		{"inside .git", func(t *testing.T) string { return filepath.Join(newGitRepoT(t), ".git") }, 1},
		{"submodule", submoduleT, 1},
		{"separate git dir", func(t *testing.T) string {
			dir := t.TempDir()
			gitT(t, dir, "init", "-q", "--separate-git-dir="+filepath.Join(dir, "store"), filepath.Join(dir, "work"))
			return filepath.Join(dir, "work")
		}, 1},
		{"path with a line break", func(t *testing.T) string {
			if runtime.GOOS == "windows" {
				t.Skip("windows: no line break in a name")
			}
			dir := mkdirT(t, t.TempDir(), "a\nb")
			gitT(t, dir, "init", "-q")
			return dir
		}, -1},
		{"outside git", func(t *testing.T) string { return t.TempDir() }, 0},
		{"missing root", func(t *testing.T) string { return filepath.Join(t.TempDir(), "gone") }, -1},
		{"folder that cannot be searched", func(t *testing.T) string {
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("permissions do not stop this user")
			}
			dir := mkdirT(t, t.TempDir(), "closed")
			if err := os.Chmod(dir, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
			return dir
		}, -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			starts := freshPlaces(t)
			root := c.root(t)
			samePlaces(t, root) // first call
			samePlaces(t, root) // from memory
			for range 8 {
				trackerStateDir(root)
				gitToplevel(root)
			}
			got := starts.Load()
			if c.starts >= 0 && got != c.starts {
				t.Errorf("git started %d times, want %d", got, c.starts)
			}
			if c.starts < 0 && got < 20 {
				t.Errorf("git started %d times; this layout asks every time", got)
			}
		})
	}

	values := map[string]func(repo string) string{
		"GIT_DIR":                         func(r string) string { return filepath.Join(r, ".git") },
		"GIT_COMMON_DIR":                  func(r string) string { return filepath.Join(r, ".git") },
		"GIT_WORK_TREE":                   func(r string) string { return r },
		"GIT_CEILING_DIRECTORIES":         filepath.Dir,
		"GIT_DISCOVERY_ACROSS_FILESYSTEM": func(string) string { return "1" },
	}
	if len(values) != len(gitDiscoveryEnv) {
		t.Fatal("a discovery variable has no case")
	}
	for _, name := range gitDiscoveryEnv {
		for _, empty := range []bool{false, true} {
			t.Run(name+map[bool]string{false: " set", true: " empty"}[empty], func(t *testing.T) {
				starts := freshPlaces(t)
				repo := newGitRepoT(t)
				root := mkdirT(t, repo, "a")
				samePlaces(t, root) // remembered before the variable is set
				value := values[name](repo)
				if empty {
					value = ""
				}
				t.Setenv(name, value)
				starts.Store(0)
				samePlaces(t, root)
				samePlaces(t, root)
				if got := starts.Load(); got < 4 {
					t.Errorf("git started %d times, want one for each of 4 questions", got)
				}
			})
		}
	}

	t.Run("refused owner", func(t *testing.T) {
		starts := freshPlaces(t)
		repo := newGitRepoT(t)
		t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
		if dir, _ := oldPlaces(repo); dir != filepath.Join(repo, ".sdd") {
			t.Skip("this git does not refuse on demand")
		}
		samePlaces(t, repo)
		samePlaces(t, repo)
		if got := starts.Load(); got != 4 {
			t.Errorf("git started %d times, want 4: a refusal is not remembered", got)
		}
		os.Unsetenv("GIT_TEST_ASSUME_DIFFERENT_OWNER")
		if dir, _ := trackerStateDir(repo); dir != filepath.Join(repo, ".git", "sdd") {
			t.Errorf("after the refusal was fixed the state folder is %q", dir)
		}
	})

	t.Run("no git on PATH", func(t *testing.T) {
		freshPlaces(t)
		repo := newGitRepoT(t)
		path := os.Getenv("PATH")
		t.Setenv("PATH", t.TempDir())
		samePlaces(t, repo)
		if dir, _ := trackerStateDir(repo); dir != filepath.Join(repo, ".sdd") {
			t.Errorf("without git the state folder is %q", dir)
		}
		t.Setenv("PATH", path)
		if dir, _ := trackerStateDir(repo); dir != filepath.Join(repo, ".git", "sdd") {
			t.Errorf("with git back the state folder is %q", dir)
		}
	})
}

func TestGitPlacesLifeCycle(t *testing.T) {
	removeGit := func(t *testing.T, root string) {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("created, removed and made again", func(t *testing.T) {
		freshPlaces(t)
		root := t.TempDir()
		samePlaces(t, root)
		gitT(t, root, "init", "-q")
		samePlaces(t, root)
		removeGit(t, root)
		samePlaces(t, root)
		gitT(t, root, "init", "-q")
		samePlaces(t, root)
		removeGit(t, root)
		gitT(t, root, "init", "-q")
		samePlaces(t, root)
	})

	for name, stray := range map[string]bool{"repository between": false, "repository between, stray HEAD": true} {
		t.Run(name, func(t *testing.T) {
			freshPlaces(t)
			repo := newGitRepoT(t)
			mid := mkdirT(t, repo, "a")
			root := mkdirT(t, mid, "b")
			if stray {
				writeT(t, root, "HEAD", "stray\n")
			}
			samePlaces(t, root)
			gitT(t, mid, "init", "-q")
			samePlaces(t, root)
			if dir, _ := trackerStateDir(root); !strings.HasSuffix(filepath.ToSlash(dir), "a/.git/sdd") {
				t.Errorf("state folder is %q, want the nearer repository's", dir)
			}
		})
	}

	for name, gone := range map[string]func(repo string) string{
		"common folder gone":         func(repo string) string { return filepath.Join(repo, ".git") },
		"worktree's own folder gone": func(repo string) string { return filepath.Join(repo, ".git", "worktrees", "wt") },
	} {
		t.Run(name, func(t *testing.T) {
			starts := freshPlaces(t)
			repo := newGitRepoT(t)
			wt := worktreeT(t, repo)
			samePlaces(t, wt)
			if err := os.RemoveAll(gone(repo)); err != nil {
				t.Fatal(err)
			}
			starts.Store(0)
			samePlaces(t, wt)
			if starts.Load() == 0 {
				t.Error("the remembered answer was used")
			}
		})
	}

	t.Run("older than 30 seconds", func(t *testing.T) {
		starts := freshPlaces(t)
		repo := newGitRepoT(t)
		at := time.Now()
		gitPlacesNow = func() time.Time { return at }
		trackerStateDir(repo)
		for _, step := range []struct {
			later time.Duration
			total int32
		}{{29 * time.Second, 1}, {30 * time.Second, 2}, {59 * time.Second, 2}, {61 * time.Second, 3}} {
			gitPlacesNow = func() time.Time { return at.Add(step.later) }
			trackerStateDir(repo)
			if got := starts.Load(); got != step.total {
				t.Errorf("after %s git had started %d times, want %d", step.later, got, step.total)
			}
		}
	})
}

func TestGitPlacesConcurrent(t *testing.T) {
	freshPlaces(t)
	roots := []string{newGitRepoT(t), worktreeT(t, newGitRepoT(t))}
	var want [2]string
	for i, r := range roots {
		want[i], _ = oldPlaces(r)
	}
	var wg sync.WaitGroup
	for n := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 10 {
				k := (n + i) % 2
				if dir, _ := trackerStateDir(roots[k]); dir != want[k] {
					t.Errorf("state folder %q, want %q", dir, want[k])
				}
				gitToplevel(roots[k])
			}
		}()
	}
	wg.Wait()
}

func TestGitPlacesSymlinks(t *testing.T) {
	link := func(t *testing.T, target string) string {
		t.Helper()
		l := filepath.Join(t.TempDir(), "link")
		symlinkT(t, target, l)
		return l
	}

	t.Run("subfolder of a plain repository", func(t *testing.T) {
		freshPlaces(t)
		repo := newGitRepoT(t)
		root := link(t, mkdirT(t, repo, "a", "b"))
		want := filepath.Join(canonicalRoot(repo), ".git", "sdd")
		for range 2 {
			if dir, inGit := trackerStateDir(root); dir != want || !inGit {
				t.Errorf("state folder %q, want %q", dir, want)
			}
		}
	})

	for name, target := range map[string]func(t *testing.T) string{
		"top of a repository":            newGitRepoT,
		"subfolder of a linked worktree": func(t *testing.T) string { return mkdirT(t, worktreeT(t, newGitRepoT(t)), "a") },
		"subfolder of a submodule":       func(t *testing.T) string { return mkdirT(t, submoduleT(t), "a") },
	} {
		t.Run(name, func(t *testing.T) {
			freshPlaces(t)
			root := link(t, target(t))
			samePlaces(t, root)
			samePlaces(t, root)
		})
	}
}

// gitBranchNow is what gitBranch did before headBranch: the reference.
func gitBranchNow(root string) string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if b := strings.TrimSpace(string(out)); err == nil && b != "HEAD" {
		return b
	}
	return ""
}

// headT is a repository whose HEAD names a branch git would not write.
func headT(name string) func(t *testing.T) string {
	return func(t *testing.T) string {
		r := newGitRepoT(t)
		writeT(t, r, ".git/HEAD", "ref: refs/heads/"+name+"\n")
		return r
	}
}

func TestHeadBranch(t *testing.T) {
	cases := []struct {
		name string
		root func(t *testing.T) string
		read bool // answered without asking git for the branch
	}{
		{"branch", newGitRepoT, true},
		{"subfolder", func(t *testing.T) string { return mkdirT(t, newGitRepoT(t), "a") }, true},
		{"slashed", func(t *testing.T) string {
			r := newGitRepoT(t)
			gitT(t, r, "checkout", "-q", "-b", "feat/x")
			return r
		}, true},
		{"linked worktree", func(t *testing.T) string { return worktreeT(t, newGitRepoT(t)) }, true},
		{"submodule on a branch", submoduleT, true},
		{"packed ref", func(t *testing.T) string {
			r := newGitRepoT(t)
			gitT(t, r, "pack-refs", "--all")
			return r
		}, true},
		{"detached", func(t *testing.T) string {
			r := newGitRepoT(t)
			gitT(t, r, "checkout", "-q", "--detach")
			return r
		}, false},
		{"unborn", func(t *testing.T) string {
			r := t.TempDir()
			gitT(t, r, "init", "-q", "-b", "main")
			return r
		}, false},
		{"tag of the same name", func(t *testing.T) string {
			r := newGitRepoT(t)
			gitT(t, r, "tag", "main")
			return r
		}, false},
		{"packed tag of the same name", func(t *testing.T) string {
			r := newGitRepoT(t)
			gitT(t, r, "tag", "main")
			gitT(t, r, "pack-refs", "--all")
			return r
		}, false},
		{"remote of the same name", func(t *testing.T) string {
			r := newGitRepoT(t)
			gitT(t, r, "update-ref", "refs/remotes/main/HEAD", "HEAD")
			return r
		}, false},
		{"symbolic branch", func(t *testing.T) string {
			r := newGitRepoT(t)
			gitT(t, r, "symbolic-ref", "refs/heads/alias", "refs/heads/main")
			gitT(t, r, "symbolic-ref", "HEAD", "refs/heads/alias")
			return r
		}, false},
		{"symlinked HEAD", func(t *testing.T) string {
			r := newGitRepoT(t)
			head := filepath.Join(r, ".git", "HEAD")
			if err := os.Remove(head); err != nil {
				t.Fatal(err)
			}
			symlinkT(t, "refs/heads/main", head)
			return r
		}, false},
		{"bare", bareT, false},
		{"HEAD with ..", headT("a/../main"), false},
		{"HEAD with .", headT("./main"), false},
		{"HEAD with an empty part", headT("/main"), false},
		{"outside git", func(t *testing.T) string { return t.TempDir() }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			freshPlaces(t)
			root := c.root(t)
			want := gitBranchNow(root)
			got, ok := headBranch(root)
			if ok != c.read || ok && got != want {
				t.Errorf("headBranch = %q, %v; git says %q, read want %v", got, ok, want, c.read)
			}
			if got := gitBranch(root); got != want {
				t.Errorf("gitBranch = %q, git says %q", got, want)
			}
		})
	}
}
