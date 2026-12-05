//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// detach puts the child in its own session, so a hook timeout or Ctrl-C in the
// parent's terminal does not kill it.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
