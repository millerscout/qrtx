package qrtx

import (
	"os"
	"path/filepath"
	"testing"
)

// rotation-phase-boundary S2: the store behind the learned compaction point.
func TestCompactPoint(t *testing.T) {
	root := t.TempDir()
	rec := func(model string, sizes ...int) {
		t.Helper()
		for _, s := range sizes {
			if err := RecordCompactPoint(root, model, s); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := CompactPoint(root, "m"); got != DefaultCompactPoint {
		t.Fatalf("nothing recorded: %d", got)
	}
	rec("m", 352000, 355000, 359000)
	if got := CompactPoint(root, "m"); got != 355000 {
		t.Errorf("three sizes: %d, want 355000", got)
	}
	if got := CompactPoint(root, "other"); got != DefaultCompactPoint {
		t.Errorf("another model: %d, want the default", got)
	}
	// six sizes: the oldest is dropped
	rec("m", 360000, 361000, 362000)
	raw := readCompactPoints(StateDir(root))["m"]
	if len(raw) != 5 || raw[0] != 355000 {
		t.Errorf("kept sizes %v, want the last five", raw)
	}
	// two windows under one model id: the far ones are left out
	rec("w", 167000, 168000, 366000, 368000)
	if got := CompactPoint(root, "w"); got != 367000 {
		t.Errorf("two windows: %d, want 367000", got)
	}
	// nothing useful to record
	rec("z", 0, -5)
	if _, ok := readCompactPoints(StateDir(root))["z"]; ok {
		t.Errorf("a size of 0 was recorded")
	}
}

func TestCompactPointBrokenFile(t *testing.T) {
	root := t.TempDir()
	dir, err := EnsureStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"", "not json", "[1,2]", `{"m": "x"}`} {
		if err := os.WriteFile(filepath.Join(dir, CompactPointsFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := CompactPoint(root, "m"); got != DefaultCompactPoint {
			t.Errorf("%q: %d, want the default", body, got)
		}
	}
	// a broken file is replaced by the next record
	if err := RecordCompactPoint(root, "m", 350000); err != nil {
		t.Fatal(err)
	}
	if got := CompactPoint(root, "m"); got != 350000 {
		t.Errorf("after a record over a broken file: %d", got)
	}
}

func TestCompactPointHeldLock(t *testing.T) {
	root := t.TempDir()
	dir, err := EnsureStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := lockWithin(filepath.Join(dir, "compact-points.lock"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordCompactPoint(root, "m", 350000); err == nil {
		t.Errorf("a held lock did not drop the size")
	}
	unlock()
	if got := CompactPoint(root, "m"); got != DefaultCompactPoint {
		t.Errorf("dropped size was recorded: %d", got)
	}
	if err := RecordCompactPoint(root, "m", 350000); err != nil {
		t.Errorf("after unlock: %v", err)
	}
}

func TestCompactPointOutsideGit(t *testing.T) {
	root := t.TempDir()
	if err := RecordCompactPoint(root, "m", 350000); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdd", ".gitignore")); err != nil {
		t.Errorf("state folder has no .gitignore: %v", err)
	}
	if got := CompactPoint(root, "m"); got != 350000 {
		t.Errorf("outside git: %d", got)
	}
}
