package qrtx

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The change cleanup tests share their repositories: git builds each distinct
// fixture once per test process, and every test gets a copy of it.

// cleanupRepos names one fixture: the project folder rel, the change's branch,
// whether the manifest is on main before the branch is cut, and how the branch
// is merged into origin's main, empty for not yet.
type cleanupRepos struct {
	rel, branch string
	planned     bool
	merged      string
}

var (
	// gitFixtureDir holds the templates; TestMain removes it.
	gitFixtureDir string
	// gitFixtures maps a fixture to its template. No test of this package runs
	// in parallel, so it needs no lock.
	gitFixtures = map[cleanupRepos]string{}
)

// at is the fixture's layout below dir.
func (k cleanupRepos) at(land *landEnv, dir string) *cleanupEnv {
	land.top = filepath.Join(dir, "top")
	land.root = filepath.Join(land.top, k.rel)
	land.bare = filepath.Join(dir, "origin.git")
	land.other = filepath.Join(dir, "other")
	e := &cleanupEnv{landEnv: land, branch: k.branch, wtTop: filepath.Join(dir, "wt")}
	e.wt = filepath.Join(e.wtTop, k.rel)
	return e
}

// build makes the fixture below dir with git.
func (k cleanupRepos) build(t *testing.T, dir string) {
	t.Helper()
	e := k.at(&landEnv{t: t, rel: k.rel}, dir)
	e.buildRepos(landYAML)
	writeT(t, e.top, ".gitignore", cleanupIgnore)
	if k.planned {
		writeT(t, e.root, cleanupActive, manifest("demo", "fake:F-1"))
	}
	gitT(t, e.top, "add", ".")
	gitT(t, e.top, "commit", "-q", "-m", "ignore")
	gitT(t, e.top, "push", "-q")
	gitT(t, e.top, "worktree", "add", "-q", "-b", k.branch, e.wtTop, "main")
	writeT(t, e.wt, "work.txt", "work\n")
	writeT(t, e.wt, cleanupActive, manifest("demo", "fake:F-1"))
	e.commit("work")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(e.wt, cleanupArchived)), 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, e.wtTop, "mv", filepath.Join(k.rel, cleanupActive), filepath.Join(k.rel, cleanupArchived))
	e.commit("archive")
	if k.merged != "" {
		e.mergePR(k.merged)
	}
}

// into puts the fixture below dir, a canonical folder: a copy of the template,
// which it builds the first time. On Windows git builds it in place.
func (k cleanupRepos) into(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		k.build(t, dir)
		return
	}
	template, ok := gitFixtures[k]
	if !ok {
		if gitFixtureDir == "" {
			made, err := os.MkdirTemp("", "qrtx-gitfixture-")
			if err != nil {
				t.Fatal(err)
			}
			gitFixtureDir = canonicalRoot(made)
		}
		made, err := os.MkdirTemp(gitFixtureDir, "")
		if err != nil {
			t.Fatal(err)
		}
		k.build(t, made)
		template, gitFixtures[k] = made, made
	}
	if err := copyFixture(template, dir); err != nil {
		t.Fatal(err)
	}
}

// copyFixture copies the tree at from to to and replaces from with to in every
// file outside the object folders, where git keeps its absolute paths.
func copyFixture(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(filepath.ToSlash(rel), "/objects/") {
			data = bytes.ReplaceAll(data, []byte(from), []byte(to))
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

// faster-test-suite S15, S16.
func TestGitFixtureCopies(t *testing.T) {
	skipOnWindows(t, "copied git fixtures")
	k := cleanupRepos{branch: "demo", merged: "squash"}
	first, second := canonicalRoot(t.TempDir()), canonicalRoot(t.TempDir())
	k.into(t, first)
	template := gitFixtures[k]
	k.into(t, second)
	if template == "" || gitFixtures[k] != template {
		t.Fatalf("built again: %q then %q", template, gitFixtures[k])
	}

	err := filepath.WalkDir(second, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte(template)) {
			t.Errorf("%s names the template", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	a := k.at(&landEnv{t: t}, first)
	b := k.at(&landEnv{t: t}, second)
	list, err := listWorktrees(a.top)
	if err != nil || len(list) != 2 || list[1].Path != a.wtTop {
		t.Fatalf("worktrees of the copy: %+v %v", list, err)
	}
	others := []string{b.top, filepath.Join(template, "top")}
	var before []string
	for _, dir := range others {
		out, err := gitOut(dir, "for-each-ref")
		if err != nil {
			t.Fatal(err)
		}
		before = append(before, out)
	}

	writeT(t, a.wt, "more.txt", "more\n")
	a.commit("more")
	gitT(t, a.wtTop, "push", "-q", "origin", "demo")
	a.mainCommit("elsewhere")
	gitT(t, a.top, "fetch", "-q")
	gitT(t, a.top, "worktree", "remove", a.wtTop)

	for i, dir := range others {
		if out, err := gitOut(dir, "for-each-ref"); err != nil || out != before[i] {
			t.Errorf("%s changed: %v\n%s", dir, err, out)
		}
	}
	if !exists(b.wtTop) || !exists(filepath.Join(template, "wt")) {
		t.Error("another worktree went")
	}
}
