// Package testroot finds the repository root for tests that read files outside
// their own package (docs, examples, scripts), so no test counts "../" levels.
package testroot

import (
	"os"
	"path/filepath"
	"testing"
)

// Dir returns the directory that holds go.mod, found by walking up from the
// test's working directory.
func Dir(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test's directory")
		}
		dir = parent
	}
}
