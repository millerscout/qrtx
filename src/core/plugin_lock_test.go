package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// agedLock writes a lock file at path last touched two hours ago.
func agedLock(t *testing.T, path, token string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
	ageLock(t, path)
}

func ageLock(t *testing.T, path string) {
	t.Helper()
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

// onceBeforeRemove runs fn the first time a lock file is about to be removed.
func onceBeforeRemove(t *testing.T, fn func()) {
	t.Helper()
	pluginLockBeforeRemove = func() {
		pluginLockBeforeRemove = nil
		fn()
	}
	t.Cleanup(func() { pluginLockBeforeRemove = nil })
}

func lockContent(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Two runs see the same stale lock; the second takes it over between the first
// one's check and its removal.
func TestPluginLockTakeoverRace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	agedLock(t, path, "999 x")
	var second string
	var secondErr error
	onceBeforeRemove(t, func() {
		_, secondErr = takePluginLock(path, 0, time.Hour)
		if secondErr == nil {
			second = lockContent(t, path)
		}
	})
	_, firstErr := takePluginLock(path, 0, time.Hour)
	if secondErr != nil {
		t.Fatalf("second run: %v", secondErr)
	}
	if firstErr == nil || !strings.Contains(firstErr.Error(), "held by another qrtx run") {
		t.Fatalf("both runs hold the lock; first run: %v", firstErr)
	}
	if got := lockContent(t, path); got != second {
		t.Fatalf("the holder's lock changed: %q, want %q", got, second)
	}
}

// A holder past the stale time releases while another run takes the lock over.
func TestPluginLockReleaseRace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	release, err := takePluginLock(path, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ageLock(t, path)
	var second string
	onceBeforeRemove(t, func() {
		if _, err := takePluginLock(path, 0, time.Hour); err != nil {
			t.Fatalf("takeover: %v", err)
		}
		second = lockContent(t, path)
	})
	release()
	if got := lockContent(t, path); got != second {
		t.Fatalf("the new holder's lock changed: %q, want %q", got, second)
	}
}

func TestPluginLockLeftoverGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	agedLock(t, path, "999 x")
	if err := os.WriteFile(path+".guard", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	release, err := takePluginLock(path, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("lock not released: %v", err)
	}
}

func TestPluginLockGuardBusy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	agedLock(t, path, "999 x")
	unlock, ok, err := tryLockGuard(path + ".guard")
	if err != nil || !ok {
		t.Fatalf("guard: %v %v", ok, err)
	}
	defer unlock()
	start := time.Now()
	_, err = takePluginLock(path, 100*time.Millisecond, time.Hour)
	if err == nil || !strings.Contains(err.Error(), "held by another qrtx run") {
		t.Fatalf("want held, got %v", err)
	}
	if d := time.Since(start); d < 100*time.Millisecond {
		t.Fatalf("did not wait: %v", d)
	}
	if got := lockContent(t, path); got != "999 x" {
		t.Fatalf("lock changed: %q", got)
	}
}

func TestPluginLockGuardError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	agedLock(t, path, "999 x")
	if err := os.Mkdir(path+".guard", 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := takePluginLock(path, 0, time.Hour)
	if err == nil || !strings.Contains(err.Error(), "x.lock.guard") {
		t.Fatalf("want the guard's open error, got %v", err)
	}
}

func TestPluginLockReleaseWaitsForGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	release, err := takePluginLock(path, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	unlock, ok, err := tryLockGuard(path + ".guard")
	if err != nil || !ok {
		t.Fatalf("guard: %v %v", ok, err)
	}
	freed := make(chan struct{})
	onceBeforeRemove(t, func() {
		go func() {
			defer close(freed)
			time.Sleep(50 * time.Millisecond)
			unlock()
		}()
	})
	release()
	<-freed
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("lock not released: %v", err)
	}
}

func TestPluginLockRefreshOnlyOwn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	release, err := takePluginLock(path, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ageLock(t, path)
	refreshPluginLock(path)
	if !lockHeld(path, time.Hour) {
		t.Fatal("own lock not refreshed")
	}
	// Another process took it over.
	agedLock(t, path, "0 1\n")
	refreshPluginLock(path)
	if lockHeld(path, time.Hour) {
		t.Fatal("refreshed a lock that is not ours")
	}
}
