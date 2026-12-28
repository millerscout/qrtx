package main

import (
	"context"
	"io"
	"os"
	"os/exec"
)

// lockRun takes no lock on Windows.
func lockRun(context.Context, io.Writer, string) (*os.File, error) { return nil, nil }

var stopSignals = []os.Signal{os.Interrupt}

// groupStop keeps the default: a cancelled command is killed.
func groupStop(*exec.Cmd) {}
