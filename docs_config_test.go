package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocsConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(y string) {
		if err := os.WriteFile(filepath.Join(dir, RepoConfigFile), []byte(y), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, root, err := OpenDocsWiki(dir)
	if err != nil || root != filepath.Join(dir, "docs", "wiki") {
		t.Fatalf("default: %q %v", root, err)
	}
	write("docs:\n  wiki:\n    driver: fs\n    root: out/wiki\n")
	if _, root, err = OpenDocsWiki(dir); err != nil || root != filepath.Join(dir, "out", "wiki") {
		t.Fatalf("custom: %q %v", root, err)
	}
	write("docs:\n  wiki:\n    driver: s3\n")
	if _, _, err = OpenDocsWiki(dir); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("unknown driver: %v", err)
	}
	write("docs:\n  wiki:\n    root: ../outside\n")
	if _, _, err = OpenDocsWiki(dir); err == nil {
		t.Fatal("root outside the repository accepted")
	}
}
