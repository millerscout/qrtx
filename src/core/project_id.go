package qrtx

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
)

// ProjectID names the project at repoRoot the same way in every worktree: the
// main checkout's directory name and a hash of the git common directory and
// the project's path inside it.
func ProjectID(repoRoot string) string {
	state, inGit := trackerStateDir(repoRoot)
	common := filepath.Dir(state) // the git common directory, else repoRoot
	if abs, err := filepath.Abs(common); err == nil {
		common = abs
	}
	if resolved, err := filepath.EvalSymlinks(common); err == nil {
		common = resolved
	}
	name, scope := filepath.Base(common), ""
	if inGit {
		name, scope = filepath.Base(filepath.Dir(common)), syncScope(repoRoot)
	}
	sum := sha256.Sum256([]byte(common + "\x00" + scope))
	return fmt.Sprintf("%s-%x", name, sum[:6])
}
