//go:build windows

package qrtx

import "os/exec"

// killGroupOnCancel does nothing on Windows: the direct child is killed on
// timeout, as exec.CommandContext does.
func killGroupOnCancel(cmd *exec.Cmd) {}
