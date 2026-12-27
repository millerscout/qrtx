//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// stopSignals end the run; SIGHUP is a closed terminal.
var stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// groupStop makes a cancelled command take its children with it: `go test`
// killed alone would leave its test binary running. An interrupt, not a kill,
// so that the go command removes its own work folder.
func groupStop(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGINT) }
}
