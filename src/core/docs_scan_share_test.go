package qrtx

import (
	"os"
	"path/filepath"
	"testing"
)

func writeGoPkg(t *testing.T, root, dir string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(dir))
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(full, "x.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Inside a docs run the Go scan is made once; outside it every call scans.
func TestScanGoPackagesSharedInRun(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/m\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeGoPkg(t, root, "a")

	count := func() int {
		pkgs, err := ScanGoPackages(root)
		if err != nil {
			t.Fatal(err)
		}
		return len(pkgs)
	}

	// Outside a run: no sharing.
	if got := count(); got != 1 {
		t.Fatalf("first scan: %d packages, want 1", got)
	}
	writeGoPkg(t, root, "b")
	if got := count(); got != 2 {
		t.Fatalf("scan outside a run: %d packages, want 2 (no stale result)", got)
	}

	// Inside a run: the second call reuses the first result.
	end := shareGoScan()
	if got := count(); got != 2 {
		t.Fatalf("scan in a run: %d packages, want 2", got)
	}
	writeGoPkg(t, root, "c")
	if got := count(); got != 2 {
		t.Fatalf("second scan in a run: %d packages, want the shared 2", got)
	}
	end()

	// After the run: the result is dropped.
	if got := count(); got != 3 {
		t.Fatalf("scan after a run: %d packages, want 3", got)
	}
}
