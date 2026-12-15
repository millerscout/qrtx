//go:build windows

package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	qrtx "github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/skills"
)

// existingHookShim is the launcher the hooks call so no console window opens,
// or "" when it has not been built. It only looks; building is
// ensureHookShim's job, and only the commands that write hooks run it.
func existingHookShim() string {
	dir := qrtx.PluginInstallDir()
	if dir == "" {
		return ""
	}
	p := filepath.Join(dir, skills.HookShimName)
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return p
	}
	return ""
}

// ensureHookShim builds the launcher for the qrtx on PATH (else this binary),
// so the hook commands written next call it. It builds nothing for a temporary
// build, and on a failure it prints one line and goes on: the hooks then stay
// plain qrtx and open a console window per call.
func ensureHookShim(w io.Writer) {
	target := ""
	if p, err := exec.LookPath(qrtx.CLIName); err == nil && p != "" {
		target = p
	} else if exe, err := os.Executable(); err == nil {
		target = exe
	}
	if target == "" || isTempBuild(target) {
		return
	}
	if abs, err := filepath.Abs(target); err == nil {
		target = abs
	}
	if _, err := skills.BuildHookShim(qrtx.PluginInstallDir(), target, nil); err != nil {
		fmt.Fprintf(w, "qrtx: could not build the hook launcher (%v); the hooks stay plain %s and may open a console window on each call\n", err, qrtx.CLIName)
	}
}
