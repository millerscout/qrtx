//go:build windows

package qrtx

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a console program the daemon runs from opening a window,
// even when the daemon has no console of its own to lend it. Flags already
// set on cmd stay.
func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
