//go:build windows

package cli

import (
	"os"
	"testing"
)

// holdLock takes the lock at path as another qrtx process would, and returns
// its release. A lock is there a fresh file.
func holdLock(t *testing.T, path string) func() {
	t.Helper()
	if err := os.WriteFile(path, []byte("held"), 0o644); err != nil {
		t.Fatal(err)
	}
	return func() { _ = os.Remove(path) }
}
