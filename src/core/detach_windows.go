//go:build windows

package qrtx

import (
	"os/exec"
	"syscall"
)

// detach starts the child with a hidden console of its own and in its own
// process group. A child with no console (DETACHED_PROCESS) makes every
// console program it runs, git included, open a new window.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windowsDetachFlags}
}
