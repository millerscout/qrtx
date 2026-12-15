//go:build ignore

// Command qrtx-hook starts qrtx without opening a console window and passes
// its standard streams and exit code through. qrtx builds it on Windows with
// -ldflags "-H=windowsgui" (a GUI program has no console of its own), after
// writing the absolute path of qrtx into target. Hook commands call it in
// place of qrtx, because a console program started by a parent with no
// console (the Claude Code desktop app) would open a window on every call.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// createNoWindow gives qrtx a console without a window, which its own
// children (git) inherit.
const createNoWindow = 0x08000000

// target is the qrtx to run; BuildHookShim replaces the empty string.
var target = ""

func main() {
	prog := target
	if prog == "" {
		p, err := exec.LookPath("qrtx")
		if err != nil {
			fmt.Fprintln(os.Stderr, "qrtx-hook: qrtx not found:", err)
			os.Exit(1)
		}
		prog = p
	}
	cmd := exec.Command(prog, os.Args[1:]...)
	if usable(os.Stdin) {
		cmd.Stdin = os.Stdin
	}
	if usable(os.Stdout) {
		cmd.Stdout = os.Stdout
	}
	if usable(os.Stderr) {
		cmd.Stderr = os.Stderr
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			os.Exit(ee.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "qrtx-hook:", err)
		os.Exit(1)
	}
}

// usable reports whether the parent passed f as a valid handle: a GUI program
// started without a standard handle has an invalid one.
func usable(f *os.File) bool {
	if f == nil {
		return false
	}
	_, err := f.Stat()
	return err == nil
}
