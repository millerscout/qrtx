package qrtx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dirsOf(pkgs []GoPackage) string {
	var d []string
	for _, p := range pkgs {
		d = append(d, p.Dir)
	}
	return strings.Join(d, " ")
}

// S1: docs.exclude leaves a matched directory, and what is below it, out.
func TestScanExclude(t *testing.T) {
	root := treeOf(t, map[string]string{
		"go.mod":             modFile("x.io/m"),
		".sdd.yaml":          "docs:\n  exclude:\n    - \"legacy/**\"\n    - \"gen\"\n",
		"app/a.go":           "package app\n",
		"legacy/x/main.go":   "package main\n",
		"legacy/y/deep/d.go": "package deep\n",
		"gen/z/z.go":         "package z\n",
		"third_party/t/t.go": "package t\n",
	})
	pkgs, err := ScanGoPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirsOf(pkgs); got != "app" {
		t.Errorf("packages = %q, want only app", got)
	}
}

func TestExcludeMatcher(t *testing.T) {
	m := newExcludeMatcher([]string{"**/plugins/**", "a/*/b", "*.gen"})
	for path, want := range map[string]bool{
		"Content/plugins/x/y": true, "plugins": false, "a/q/b": true, "a/q/r/b": false,
		"a/q/b/c": true, "x.gen": true, "src/x": false,
	} {
		if got := m.match(path); got != want {
			t.Errorf("match(%q) = %v, want %v", path, got, want)
		}
	}
}

// S2: Go under no go.mod is left out with one warning that counts it.
func TestScanOutsideModule(t *testing.T) {
	root := treeOf(t, map[string]string{
		"svc/go.mod":                            modFile("x.io/svc"),
		"svc/main.go":                           "package main\n",
		"Content/plugins/up/server/app/main.go": "package app\n",
		"tools/a/a.go":                          "package a\n",
	})
	pkgs, warns, err := scanGoPackages(root, SyntacticFinder)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirsOf(pkgs); got != "svc" {
		t.Errorf("packages = %q, want svc", got)
	}
	if !strings.Contains(strings.Join(warns, "\n"), "2 Go directories under no go.mod left out") {
		t.Errorf("warnings = %v", warns)
	}
}

// S3: a repo whose only Go is a stray sample gets no architecture page.
func TestDocsGenNoArch(t *testing.T) {
	root := treeOf(t, map[string]string{
		"src/Web/A.cs": "namespace Web { class A {} }\n",
		"Content/plugins/jQuery-File-Upload/server/gae-go/app/main.go": "package app\n",
	})
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(out.ArchErr, ErrNoComponents) {
		t.Errorf("ArchErr = %v", out.ArchErr)
	}
	if _, ok := out.Pages["generated/architecture.md"]; ok {
		t.Error("an architecture page was written")
	}
	if !strings.Contains(strings.Join(out.Arch.Warnings, "\n"), "under no go.mod left out") {
		t.Errorf("warnings = %v", out.Arch.Warnings)
	}
	if _, ok := out.Pages["generated/workflow.md"]; !ok {
		t.Error("the workflow page is missing")
	}
}

// S4: a single-package Go module still gets its page.
func TestDocsGenSinglePackage(t *testing.T) {
	root := treeOf(t, map[string]string{"go.mod": modFile("x.io/one"), "main.go": "package main\nfunc main() {}\n"})
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.ArchErr != nil || out.Arch.Packages != 1 {
		t.Fatalf("ArchErr %v, packages %d", out.ArchErr, out.Arch.Packages)
	}
	if _, ok := out.Pages["generated/architecture.md"]; !ok {
		t.Error("no architecture page")
	}
}

// S15: the other users of the scan accept a repo with no first-party package.
func TestScanZeroPackages(t *testing.T) {
	root := treeOf(t, map[string]string{
		"stray/main.go":                "package main\n",
		"sdd/changes/c1/change.sdd.md": "```change\nname: c1\nstatus: planning\npackages: []\n```\n\n## Scenarios\n\n- S1 (Q1) WHEN a THEN b\n\n## Tasks\n\n- [ ] 1.1 do it covers S1\n",
	})
	pkgs, err := ScanGoPackages(root)
	if err != nil || len(pkgs) != 0 {
		t.Fatalf("packages %v, err %v", pkgs, err)
	}
	if _, err := BuildBDDView(root, "c1"); err != nil {
		t.Errorf("BDD view of a repo with no packages: %v", err)
	}
}

// S16: a long path makes a short, unique id.
func TestDocNodeIDLength(t *testing.T) {
	a := "Content/plugins/jQuery-File-Upload/server/gae-go/app/with/a/very/long/path/one"
	b := "Content/plugins/jQuery-File-Upload/server/gae-go/app/with/a/very/long/path/two"
	ia, ib := docNodeID(a), docNodeID(b)
	if len(ia) > maxNodeIDLen || len(ib) > maxNodeIDLen {
		t.Errorf("ids too long: %d, %d", len(ia), len(ib))
	}
	if ia == ib {
		t.Errorf("two paths share the id %q", ia)
	}
	if docNodeID("src/core") != "src_core" || docNodeID(".") != "root" {
		t.Error("short ids changed")
	}
}

// S11, S12: a change folder with no plan is skipped with a warning; an unknown slug fails.
func TestDocsGenChangeNoBDD(t *testing.T) {
	root := treeOf(t, map[string]string{"go.mod": modFile("x.io/one"), "main.go": "package main\n", "sdd/changes/empty/notes.txt": "x\n"})
	out, err := GenerateDocs(root, []string{"empty"})
	if err != nil {
		t.Fatalf("a change with no plan failed docs gen: %v", err)
	}
	if !strings.Contains(strings.Join(out.Warnings, "\n"), "empty") || !strings.Contains(strings.Join(out.Warnings, "\n"), "change.sdd.md") {
		t.Errorf("warnings = %v", out.Warnings)
	}
	noScen := treeOf(t, map[string]string{"go.mod": modFile("x.io/one"), "main.go": "package main\n", "sdd/changes/e2/change.sdd.md": "```change\nname: e2\nstatus: planning\npackages: []\n```\n\n## Tasks\n\n- [ ] 1.1 x\n"})
	out2, err := GenerateDocs(noScen, []string{"e2"})
	if err != nil || !strings.Contains(strings.Join(out2.Warnings, "\n"), "no scenarios") {
		t.Errorf("a manifest with no scenarios: err %v, warnings %v", err, out2.Warnings)
	}
	if _, err := GenerateDocs(root, []string{"nope"}); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unknown slug: err = %v", err)
	}
}

// S13: every emitted spec passes lint, hand-written views with the hand limits.
func TestDocsGenEmitSpecs(t *testing.T) {
	root := treeOf(t, map[string]string{"go.mod": modFile("x.io/one"), "main.go": "package main\nfunc main() {}\n"})
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "specs")
	files, err := WriteDocsSpecs(out, dir)
	if err != nil || len(files) == 0 {
		t.Fatalf("files %v, err %v", files, err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s, err := ParseSpec(raw)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		lim, flows := MaxSpecNodes, MaxSpecFlows
		if IsHandView(strings.SplitN(filepath.Base(f), "__", 2)[0]) {
			lim, flows = MaxHandSpecNodes, MaxHandSpecFlows
		}
		if p := LintSpecLimits(s, lim, flows); len(p) != 0 {
			t.Errorf("%s: %v", f, p)
		}
	}
}
