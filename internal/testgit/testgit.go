// Package testgit makes the git calls of a test run cheaper on macOS. There
// /usr/bin/git is a wrapper that looks up the developer toolchain on every
// call and costs about three times what git itself does. Only tests and
// developer scripts import this package.
package testgit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	wrapper = "/usr/bin/git"
	folder  = "qrtx-testgit-" // prefix of the temporary folder's name
)

// Use puts the real git first on PATH when git resolves to the macOS wrapper,
// and returns a function that restores PATH and removes the folder it made.
// Child processes inherit PATH, so a nested call does nothing. Whenever
// something is missing PATH is left as it is: the wrapper works, only slower.
func Use() (cleanup func()) {
	none := func() {}
	if runtime.GOOS != "darwin" {
		return none
	}
	if p, err := exec.LookPath("git"); err != nil || p != wrapper {
		return none
	}
	out, err := exec.Command("xcrun", "-f", "git").Output()
	if err != nil {
		return none
	}
	removeStale()
	dir, err := os.MkdirTemp("", folder)
	if err != nil {
		return none
	}
	// Tests change directory, and exec refuses a relative folder on PATH.
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	remove := func() { _ = os.RemoveAll(dir) }
	if !link(dir, strings.TrimSpace(string(out))) {
		remove()
		return none
	}
	old := os.Getenv("PATH")
	if err := os.Setenv("PATH", filepath.Join(dir, "bin")+string(os.PathListSeparator)+old); err != nil {
		remove()
		return none
	}
	return func() {
		_ = os.Setenv("PATH", old)
		remove()
	}
}

// removeStale removes folders left by runs that were killed before their
// cleanup. A day is far longer than any test run.
func removeStale() {
	dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), folder+"*"))
	for _, dir := range dirs {
		if fi, err := os.Lstat(dir); err == nil && fi.IsDir() && time.Since(fi.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(dir) // symlinks are removed, not followed
		}
	}
}

// link builds a git installation prefix in dir out of symlinks to the one that
// holds the binary real, and reports whether git works from it. Git finds its
// helpers and templates next to its own bin folder, so a link to the binary
// alone is not enough. The toolchain's bin folder is not exposed: it also
// holds clang, which does not find the SDK when it is called directly.
func link(dir, real string) bool {
	prefix := filepath.Dir(filepath.Dir(real))
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		return false
	}
	git := filepath.Join(bin, "git")
	if os.Symlink(real, git) != nil ||
		os.Symlink(filepath.Join(prefix, "libexec"), filepath.Join(dir, "libexec")) != nil ||
		os.Symlink(filepath.Join(prefix, "share"), filepath.Join(dir, "share")) != nil {
		return false
	}
	out, err := exec.Command(git, "--exec-path").Output()
	if err != nil {
		return false
	}
	helpers := strings.TrimSpace(string(out))
	fi, err := os.Stat(helpers)
	return err == nil && fi.IsDir() && strings.HasPrefix(helpers, dir)
}
