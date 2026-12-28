//go:build !windows

package qrtx

import (
	"errors"
	"syscall"
)

// pidRunning probes the process with signal 0: it exists when the call
// succeeds or is refused for lack of permission.
func pidRunning(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
