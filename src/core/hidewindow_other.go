//go:build !windows

package qrtx

import "os/exec"

// hideWindow does nothing outside Windows, where a child opens no window.
func hideWindow(cmd *exec.Cmd) {}
