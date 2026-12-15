//go:build !windows

package qrtx

import (
	"os/exec"
	"testing"
)

// S11: outside Windows hideWindow leaves the command exactly as it was.
func TestHideWindow(t *testing.T) {
	cmd := exec.Command("git", "rev-parse")
	hideWindow(cmd)
	if cmd.SysProcAttr != nil {
		t.Fatalf("hideWindow set SysProcAttr: %+v", cmd.SysProcAttr)
	}
}
