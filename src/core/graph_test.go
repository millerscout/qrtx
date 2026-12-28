package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildGraphIncludesDogfoodEdge(t *testing.T) {
	root, err := RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	g, err := BuildGraph(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Packages) < 2 {
		t.Fatalf("packages=%v", g.Packages)
	}
}

func TestWriteGraph(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "internal", "pkgok")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("testdata/pkgok/contract.sdd.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, contractFileName), src, 0o644); err != nil {
		t.Fatal(err)
	}
	path, err := WriteGraph(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestFindContractPackagesSkipsHiddenDirs(t *testing.T) {
	root := t.TempDir()
	src, err := os.ReadFile("testdata/pkgok/contract.sdd.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		filepath.Join("internal", "pkgok"),
		filepath.Join(".claude", "worktrees", "old", "internal", "pkgok"),
		filepath.Join(".theia", "pkg"),
	} {
		dir := filepath.Join(root, rel)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, contractFileName), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkgs, err := FindContractPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 || pkgs[0] != "internal/pkgok" {
		t.Fatalf("packages=%v, want [internal/pkgok]", pkgs)
	}
}

func TestFindContractPackagesWalk(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"a", "b/c", "vendor/x", "node_modules/y", ".hidden/z", "d/vendor/w",
	} {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, contractFileName), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkgs, err := FindContractPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(pkgs, ","), "a,b/c"; got != want {
		t.Fatalf("packages=%q, want %q", got, want)
	}
	if _, err := FindContractPackages(filepath.Join(root, "missing")); err == nil {
		t.Fatal("a missing root returned no error")
	}
}
