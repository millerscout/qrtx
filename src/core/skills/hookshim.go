package skills

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// hookShimSource is the launcher the hooks call on Windows so no console
// window opens. It is built at install time, not shipped, because qrtx is
// installed with `go install` and has no release binaries.
//
//go:embed hookshim/main.go
var hookShimSource string

// hookShimMarker is the line of the launcher source that BuildHookShim
// replaces with the absolute path of qrtx.
const hookShimMarker = `var target = ""`

// BuildRunner runs `go <args>` in dir with env added to the environment. Tests
// replace it.
type BuildRunner func(dir string, env []string, args ...string) error

// goBuild is the BuildRunner that runs the go tool.
func goBuild(dir string, env []string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("go build: %s", msg)
	}
	return nil
}

// BuildHookShim builds the launcher as dir/qrtx-hook.exe, running qrtxPath,
// and returns its path. The path is written into a copy of the source as a Go
// string constant, so a path with spaces needs no flag quoting. run is the
// `go` runner; nil means the go tool. On any failure it returns an error, a
// launcher already in dir is left as it was, and no temporary directory stays.
func BuildHookShim(dir, qrtxPath string, run BuildRunner) (string, error) {
	if run == nil {
		run = goBuild
	}
	if qrtxPath == "" {
		return "", fmt.Errorf("hook launcher: no qrtx path")
	}
	if !strings.Contains(hookShimSource, hookShimMarker) {
		return "", fmt.Errorf("hook launcher: source has no %q line", hookShimMarker)
	}
	src := strings.Replace(hookShimSource, hookShimMarker, "var target = "+strconv.Quote(qrtxPath), 1)

	work, err := os.MkdirTemp("", "qrtx-hook-build-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	if err := os.WriteFile(filepath.Join(work, "main.go"), []byte(src), 0o600); err != nil {
		return "", err
	}
	built := filepath.Join(work, HookShimName)
	env := []string{"GOOS=windows", "CGO_ENABLED=0", "GOFLAGS="}
	if err := run(work, env, "build", "-ldflags", "-H=windowsgui -s -w", "-o", built, "main.go"); err != nil {
		return "", fmt.Errorf("hook launcher: %w", err)
	}
	bin, err := os.ReadFile(built)
	if err != nil {
		return "", fmt.Errorf("hook launcher: build left no file: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// Write beside the target and rename, so a failed write never leaves a
	// half launcher that a hook would call.
	final := filepath.Join(dir, HookShimName)
	tmp := final + ".new"
	if err := os.WriteFile(tmp, bin, 0o700); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return final, nil
}
