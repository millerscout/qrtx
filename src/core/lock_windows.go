//go:build windows

package qrtx

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Windows has no flock in the standard library. A lock is a file created
// exclusively that holds "<pid> <nonce>". A holder refreshes or removes only
// a file that still carries its own nonce. A file whose owner process has
// exited is taken over at once. So is, whatever it holds, a file older than
// 60s: every short operation under it is one file rewrite, and long-lived
// holders (the sync daemon) refresh it every 30s. That rule also covers an
// owner whose pid another process has taken.

var lockNonces = map[string]string{}

// lockOwnerRE matches a completely written owner, capturing its pid.
var lockOwnerRE = regexp.MustCompile(`^([0-9]+) [0-9a-f]{16}$`)

const (
	// processQueryLimitedInformation is the least access GetExitCodeProcess
	// needs; package syscall does not name it.
	processQueryLimitedInformation = 0x1000
	// stillActive is the exit code of a process that has not exited.
	stillActive = 259
)

// ownerExited reports whether owner is a complete owner string naming a
// process that has exited. Anything else is not known to be dead.
func ownerExited(owner string) bool {
	m := lockOwnerRE.FindStringSubmatch(owner)
	if m == nil {
		return false
	}
	pid, err := strconv.ParseUint(m[1], 10, 32)
	if err != nil {
		return false
	}
	// os.FindProcess would not do: it succeeds for an exited process while
	// any handle to it stays open.
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return true
	}
	defer syscall.CloseHandle(h)
	var code uint32
	return syscall.GetExitCodeProcess(h, &code) == nil && code != stillActive
}

func lockOwner() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%d %s", os.Getpid(), hex.EncodeToString(b))
}

func ownsLock(path, owner string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.TrimSpace(string(b)) == owner
}

func tryCreateLock(path string) (owner string, ok bool, err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err == nil {
		owner = lockOwner()
		_, _ = f.WriteString(owner)
		_ = f.Close()
		return owner, true, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return "", false, err
	}
	if b, rerr := os.ReadFile(path); rerr == nil {
		if dead := strings.TrimSpace(string(b)); ownerExited(dead) {
			// Remove it only while it still names that owner: another
			// process may have taken it over meanwhile.
			if !ownsLock(path, dead) || os.Remove(path) != nil {
				return "", false, nil
			}
			return tryCreateLock(path)
		}
	}
	if info, serr := os.Stat(path); serr == nil && time.Since(info.ModTime()) > 60*time.Second {
		_ = os.Remove(path)
		return tryCreateLock(path)
	}
	return "", false, nil
}

// releaseWait bounds how long a release retries removing its lock file.
const releaseWait = time.Second

// releaser removes the lock while it still names owner. Windows refuses to
// delete a file that is open, and a waiter reads the owner on every attempt,
// so a failed removal is retried.
func releaser(path, owner string) func() {
	return func() {
		deadline := time.Now().Add(releaseWait)
		for ownsLock(path, owner) {
			if os.Remove(path) == nil || time.Now().After(deadline) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
}

// lockFile creates path exclusively, retrying for 10s.
func lockFile(path string) (func(), error) {
	deadline := time.Now().Add(10 * time.Second)
	for {
		owner, ok, err := tryCreateLock(path)
		if err != nil {
			return nil, err
		}
		if ok {
			return releaser(path, owner), nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("lock %s is held by another qrtx process", path)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// tryLockFile makes one attempt to take path.
func tryLockFile(path string) (func(), bool, error) {
	owner, ok, err := tryCreateLock(path)
	if err != nil || !ok {
		return nil, false, err
	}
	lockNonces[path] = owner
	return releaser(path, owner), true, nil
}

// refreshLock touches a long-held lock this process owns, so the 60s stale
// rule never takes it over.
func refreshLock(path string) {
	if owner, ok := lockNonces[path]; ok && ownsLock(path, owner) {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
}
