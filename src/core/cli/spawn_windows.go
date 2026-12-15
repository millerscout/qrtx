//go:build windows

package cli

import (
	"os/exec"
	"syscall"
)

// detach starts the child with a hidden console of its own and in its own
// process group.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windowsDetachFlags}
}
