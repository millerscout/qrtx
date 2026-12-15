//go:build windows

package qrtx

import (
	"os/exec"
	"testing"
)

// S4: on Windows hideWindow hides the window and keeps flags already set.
func TestHideWindow(t *testing.T) {
	cmd := exec.Command("git", "rev-parse")
	hideWindow(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow || cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("hideWindow did not hide the window: %+v", cmd.SysProcAttr)
	}
	detach(cmd)
	hideWindow(cmd)
	if cmd.SysProcAttr.CreationFlags&createNewProcessGroup == 0 {
		t.Fatalf("hideWindow dropped flags already set: %#x", cmd.SysProcAttr.CreationFlags)
	}
}
