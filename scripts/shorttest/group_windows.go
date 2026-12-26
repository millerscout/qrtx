package main

import (
	"os"
	"os/exec"
)

var stopSignals = []os.Signal{os.Interrupt}

// groupStop keeps the default: a cancelled command is killed.
func groupStop(*exec.Cmd) {}
