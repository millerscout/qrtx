package qrtx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// StateDir is trackerStateDir for callers outside this package: the folder
// for per-machine state that is never committed. It is not created here.
func StateDir(repoRoot string) string {
	dir, _ := trackerStateDir(repoRoot)
	return dir
}

// trackerStateDir is where qrtx keeps tracker state that is never committed:
// the outbox and lock files. Inside git it is <git common dir>/sdd, shared by
// every worktree; outside git it is <repoRoot>/.sdd. It is not created here.
func trackerStateDir(repoRoot string) (dir string, inGit bool) {
	cmd := exec.Command("git", "rev-parse", "--git-common-dir")
	cmd.Dir = repoRoot
	hideWindow(cmd)
	out, err := cmd.Output()
	if err == nil {
		common := strings.TrimSpace(string(out))
		if common != "" {
			if !filepath.IsAbs(common) {
				common = filepath.Join(repoRoot, common)
			}
			return filepath.Join(common, "sdd"), true
		}
	}
	return filepath.Join(repoRoot, ".sdd"), false
}

// errRepoRootMissing is returned when a state directory is asked for under a
// root that is not an existing directory.
var errRepoRootMissing = errors.New("repository root does not exist")

// requireRepoRoot returns errRepoRootMissing, naming the path, unless
// repoRoot is an existing directory.
func requireRepoRoot(repoRoot string) error {
	if fi, err := os.Stat(repoRoot); err != nil || !fi.IsDir() {
		return fmt.Errorf("%w: %s", errRepoRootMissing, repoRoot)
	}
	return nil
}

// ensureTrackerStateDir creates the state directory on first use. Outside
// git it also writes a .gitignore so the folder is never committed.
func ensureTrackerStateDir(repoRoot string) (string, error) {
	if err := requireRepoRoot(repoRoot); err != nil {
		return "", err
	}
	dir, inGit := trackerStateDir(repoRoot)
	// os.Mkdir, not MkdirAll: a root removed after the check must fail
	// here instead of being rebuilt with its parents.
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		return "", err
	}
	if !inGit {
		ign := filepath.Join(dir, ".gitignore")
		if _, err := os.Stat(ign); os.IsNotExist(err) {
			if err := os.WriteFile(ign, []byte("*\n"), 0o600); err != nil {
				return "", err
			}
		}
	}
	return dir, nil
}

// rootKey names per-root files inside the shared state directory.
func rootKey(repoRoot string) string {
	abs, err := filepath.Abs(repoRoot)
	if err == nil {
		if r, err := filepath.EvalSymlinks(abs); err == nil {
			abs = r
		}
		repoRoot = abs
	}
	sum := sha256.Sum256([]byte(repoRoot))
	return hex.EncodeToString(sum[:])[:12]
}

// withStateLock runs fn while holding the named lock in the state directory.
func withStateLock(repoRoot, name string, fn func() error) error {
	dir, err := ensureTrackerStateDir(repoRoot)
	if err != nil {
		return err
	}
	unlock, err := lockFile(filepath.Join(dir, name+".lock"))
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}
