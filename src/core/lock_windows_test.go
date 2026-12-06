//go:build windows

package qrtx

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestLockOwnerExited(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	const nonce = "0123456789abcdef"
	hold := func(owner string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(owner), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	taken := func() bool {
		t.Helper()
		unlock, ok, err := tryLockFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			unlock()
		}
		return ok
	}
	// A child that has exited: its lock is taken over at once, even while a
	// handle to it stays open.
	child := exec.Command(os.Args[0], "-test.run=^$")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	pid := child.Process.Pid
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
	hold(fmt.Sprintf("%d %s", pid, nonce))
	if !taken() {
		t.Fatal("the lock of an exited process (handle open) was not taken over")
	}
	_ = syscall.CloseHandle(h)
	hold(fmt.Sprintf("%d %s", pid, nonce))
	if !taken() {
		t.Fatal("the lock of an exited process was not taken over")
	}
	// A live owner keeps its lock.
	hold(fmt.Sprintf("%d %s", os.Getpid(), nonce))
	if taken() {
		t.Fatal("the lock of a live process was taken over")
	}
	// An incomplete owner waits for the 60s rule.
	for _, owner := range []string{"12", "", fmt.Sprintf("%d 0123", pid)} {
		hold(owner)
		if taken() {
			t.Fatalf("half-written owner %q was taken over at once", owner)
		}
		old := time.Now().Add(-2 * time.Minute)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		if !taken() {
			t.Fatalf("half-written owner %q outlived the 60s rule", owner)
		}
	}
}

// A waiter reads the lock file on every attempt, and Windows refuses to
// delete an open file: the release must still remove it.
func TestLockReleaseWhileRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	unlock, ok, err := tryLockFile(path)
	if err != nil || !ok {
		t.Fatalf("lock: %v %v", ok, err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	released := make(chan struct{})
	go func() {
		defer close(released)
		unlock()
	}()
	time.Sleep(100 * time.Millisecond)
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	<-released
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("lock file left behind after release: %v", err)
	}
}
