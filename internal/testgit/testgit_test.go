package testgit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// S6: the wrapper is replaced by a folder that holds only a working git.
func TestUseReplacesWrapper(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the git wrapper exists on macOS only")
	}
	if err := exec.Command("xcrun", "-f", "git").Run(); err != nil {
		t.Skip("no developer tools")
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Chdir(t.TempDir())
	if err := os.Mkdir("rel", 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", "rel")
	stale := filepath.Join(os.TempDir(), folder+"old")
	fresh := filepath.Join(os.TempDir(), folder+"new")
	for _, d := range []string{stale, fresh} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	cleanup := Use()
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("the folder of a killed run was kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("the folder of a run in progress was removed")
	}
	git, err := exec.LookPath("git")
	if err != nil || git == wrapper {
		t.Fatalf("git is %q, %v", git, err)
	}
	bin := filepath.Dir(git)
	entries, err := os.ReadDir(bin)
	if err != nil || len(entries) != 1 {
		t.Fatalf("the folder on PATH holds %v, %v; want git only", entries, err)
	}
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "info", "exclude")); err != nil {
		t.Errorf("git did not find its templates: %v", err)
	}

	before := os.Getenv("PATH")
	Use()()
	if os.Getenv("PATH") != before {
		t.Error("a nested call changed PATH")
	}

	cleanup()
	if os.Getenv("PATH") != "/usr/bin:/bin" {
		t.Errorf("PATH is %q after cleanup", os.Getenv("PATH"))
	}
	if _, err := os.Stat(filepath.Dir(bin)); !os.IsNotExist(err) {
		t.Errorf("cleanup left %s", filepath.Dir(bin))
	}
}

// S7: another git first on PATH is the developer's choice.
func TestUseKeepsOtherGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows: needs a shell script")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := strings.Join([]string{dir, "/usr/bin", "/bin"}, string(os.PathListSeparator))
	t.Setenv("PATH", path)
	defer Use()()
	if os.Getenv("PATH") != path {
		t.Errorf("PATH changed to %q", os.Getenv("PATH"))
	}
}

// A prefix that does not work is refused, so PATH stays as it is.
func TestLinkRefusesBrokenGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows: needs symlinks")
	}
	if link(t.TempDir(), filepath.Join(t.TempDir(), "bin", "git")) {
		t.Error("a missing git was accepted")
	}
}
