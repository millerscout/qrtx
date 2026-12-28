//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// lockRun waits until no other run holds the lock at path, and takes it. The
// lock goes with the last process that has the file open.
func lockRun(ctx context.Context, out io.Writer, path string) (*os.File, error) {
	if path == "" {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for waiting := false; ; waiting = true {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			_ = f.Close()
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if !waiting {
			fmt.Fprintf(out, "waiting for another shorttest run to end (%s)\n", path)
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, errors.New("interrupted")
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// stopSignals end the run; SIGHUP is a closed terminal.
var stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// groupStop makes a cancelled command take its children with it: `go test`
// killed alone would leave its test binary running. An interrupt, not a kill,
// so that the go command removes its own work folder.
func groupStop(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGINT) }
}
