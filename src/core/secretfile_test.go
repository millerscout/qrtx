package qrtx

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// S20: the outbox is 0600, even over a stale wide file, and the state
// directory is 0700.
func TestSecretFileModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "outbox.jsonl")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p+".tmp", []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeOutbox(p, []OutboxEntry{{Seq: 1, Key: "k"}}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("outbox mode %v", fi.Mode())
	}
	root := t.TempDir()
	sd, err := ensureTrackerStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(sd); fi.Mode().Perm() != 0o700 {
		t.Fatalf("state dir mode %v", fi.Mode())
	}
}
