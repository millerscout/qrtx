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
	write("docs:\n  wiki:\n    driver: s3\n    config:\n      bucket: b\n      prefix: p/\n")
	if _, loc, err := OpenDocsWiki(dir); err != nil || loc != "s3://b/p/" {
		t.Fatalf("plugin driver: %q %v", loc, err)
	}
	write("docs:\n  wiki:\n    driver: s3\n    config:\n      bucket: b\n      prefix: p\n")
	if _, loc, err := OpenDocsWiki(dir); err != nil || loc != "s3://b/p/" {
		t.Fatalf("prefix label: %q %v", loc, err)
	}
	for _, n := range []string{"-5", "99999999999"} {
		write("docs:\n  wiki:\n    driver: s3\n    timeout: " + n + "\n")
		if _, _, err = OpenDocsWiki(dir); err == nil || !strings.Contains(err.Error(), "docs.wiki.timeout") {
			t.Fatalf("timeout %s: %v", n, err)
		}
	}
	write("docs:\n  wiki:\n    driver: Bad_Name\n")
	if _, _, err = OpenDocsWiki(dir); err == nil || !strings.Contains(err.Error(), "docs.wiki.driver") {
		t.Fatalf("bad driver name: %v", err)
	}
	write("docs:\n  wiki:\n    driver: s3\n    mode: pr\n")
	for name, f := range map[string]func() error{
		"open": func() error { _, _, e := OpenDocsWiki(dir); return e },
		"mode": func() error { _, e := WikiMode(dir); return e },
	} {
		if err := f(); err == nil || !strings.Contains(err.Error(), "docs.wiki.mode") || !strings.Contains(err.Error(), "docs.wiki.driver") {
			t.Fatalf("%s: pr with s3: %v", name, err)
		}
	}
	write("docs:\n  wiki:\n    root: ../outside\n")
	if _, _, err = OpenDocsWiki(dir); err == nil {
		t.Fatal("root outside the repository accepted")
	}
}
