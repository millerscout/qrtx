package qrtx

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

var compactBase = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

// recordAt records one compaction, minute minutes after compactBase.
func recordAt(t *testing.T, root, model string, minute, size int) {
	t.Helper()
	if err := RecordCompactPoint(root, model, compactBase.Add(time.Duration(minute)*time.Minute), size); err != nil {
		t.Fatal(err)
	}
}

// The store behind the learned compaction point.
func TestCompactLimit(t *testing.T) {
	root := t.TempDir()
	if got := CompactPoint(root, "m"); got != DefaultCompactPoint {
		t.Fatalf("nothing recorded: %d", got)
	}
	recordAt(t, root, "m", 1, 352000)
	recordAt(t, root, "m", 2, 355000)
	recordAt(t, root, "m", 3, 359000)
	if got := CompactPoint(root, "m"); got != 355000 {
		t.Errorf("three sizes: %d, want 355000", got)
	}
	if got := CompactPoint(root, "other"); got != DefaultCompactPoint {
		t.Errorf("another model: %d, want the default", got)
	}
	// six sizes: the oldest is dropped
	recordAt(t, root, "m", 4, 360000)
	recordAt(t, root, "m", 5, 361000)
	recordAt(t, root, "m", 6, 362000)
	got := readCompactLimits(StateDir(root))["m"]
	if len(got) != 5 || got[0].Tokens != 355000 || got[4].Tokens != 362000 {
		t.Errorf("kept sizes %v, want the last five", got)
	}
	// two windows under one model id: the far ones are left out
	for i, n := range []int{167000, 168000, 366000, 368000} {
		recordAt(t, root, "w", i, n)
	}
	if got := CompactPoint(root, "w"); got != 367000 {
		t.Errorf("two windows: %d, want 367000", got)
	}
	// a boundary seen late does not become the newest
	recordAt(t, root, "late", 10, 368000)
	recordAt(t, root, "late", 1, 100000)
	if got := CompactPoint(root, "late"); got != 368000 {
		t.Errorf("late older boundary: %d, want 368000", got)
	}
	// nothing useful to record
	recordAt(t, root, "z", 1, 0)
	recordAt(t, root, "z", 2, -5)
	if err := RecordCompactPoint(root, "z", time.Time{}, 350000); err != nil {
		t.Fatal(err)
	}
	if _, ok := readCompactLimits(StateDir(root))["z"]; ok {
		t.Errorf("a size without a use was recorded")
	}
	if _, err := os.Stat(filepath.Join(root, ".sdd", ".gitignore")); err != nil {
		t.Errorf("state folder has no .gitignore: %v", err)
	}
	// a broken file reads as empty and is replaced by the next record
	path := filepath.Join(StateDir(root), CompactLimitsFile)
	for _, body := range []string{"", "not json", "[1,2]", `{"m": "x"}`, `{"m": [355000]}`} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := CompactPoint(root, "m"); got != DefaultCompactPoint {
			t.Errorf("%q: %d, want the default", body, got)
		}
	}
	recordAt(t, root, "m", 1, 350000)
	if got := CompactPoint(root, "m"); got != 350000 {
		t.Errorf("after a record over a broken file: %d", got)
	}
}

// S3: the sizes of earlier versions are not used, and they may keep writing.
func TestCompactLimitOldFile(t *testing.T) {
	root := t.TempDir()
	dir, err := EnsureStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, compactPointsFile)
	writeOld := func() {
		t.Helper()
		if err := os.WriteFile(old, []byte(`{"m": [254907]}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeOld()
	if got := CompactPoint(root, "m"); got != 367000 {
		t.Errorf("old file only: %d, want 367000", got)
	}
	recordAt(t, root, "m", 1, 0)
	if _, err := os.Stat(old); err != nil {
		t.Errorf("old file removed with nothing written: %v", err)
	}
	recordAt(t, root, "m", 1, 368097)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("old file still there: %v", err)
	}
	writeOld()
	if got := CompactPoint(root, "m"); got != 368097 {
		t.Errorf("after an earlier version wrote: %d, want 368097", got)
	}
}

// S4: one compaction is stored once.
func TestCompactLimitDedup(t *testing.T) {
	root := t.TempDir()
	count := func() int { return len(readCompactLimits(StateDir(root))["m"]) }
	for range 5 {
		recordAt(t, root, "m", 10, 360000)
	}
	// the same instant written in another zone is the same compaction
	if err := RecordCompactPoint(root, "m", compactBase.Add(10*time.Minute).In(time.FixedZone("x", 3600)), 360000); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatalf("one boundary stored %d times", count())
	}
	// two sessions at the same time, with different boundaries
	var wg sync.WaitGroup
	for _, minute := range []int{11, 12} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := RecordCompactPoint(root, "m", compactBase.Add(time.Duration(minute)*time.Minute), 360000); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if count() != 3 {
		t.Fatalf("stored %d, want 3", count())
	}
	recordAt(t, root, "m", 13, 361000)
	recordAt(t, root, "m", 14, 362000)
	recordAt(t, root, "m", 1, 200000)
	got := readCompactLimits(StateDir(root))["m"]
	if len(got) != 5 || got[0].Tokens != 360000 {
		t.Errorf("an older boundary was added: %v", got)
	}
}

// S4: a held lock records nothing, and a later call records it.
func TestCompactLimitHeldLock(t *testing.T) {
	root := t.TempDir()
	dir, err := EnsureStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := lockWithin(filepath.Join(dir, compactLimitsLock), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordCompactPoint(root, "m", compactBase, 350000); !errors.Is(err, ErrCompactLimitsBusy) {
		t.Errorf("a held lock: %v, want ErrCompactLimitsBusy", err)
	}
	unlock()
	if got := CompactPoint(root, "m"); got != DefaultCompactPoint {
		t.Errorf("dropped size was recorded: %d", got)
	}
	recordAt(t, root, "m", 0, 350000)
	if got := CompactPoint(root, "m"); got != 350000 {
		t.Errorf("after unlock: %d", got)
	}
	// a lock that cannot be opened is not busy: a retry would not help
	broken := t.TempDir()
	dir, err = EnsureStateDir(broken)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, compactLimitsLock), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return // windows: a folder at the lock's path reads as a held lock
	}
	if err := RecordCompactPoint(broken, "m", compactBase, 350000); err == nil || errors.Is(err, ErrCompactLimitsBusy) {
		t.Errorf("an unusable lock: %v, want another error", err)
	}
}
