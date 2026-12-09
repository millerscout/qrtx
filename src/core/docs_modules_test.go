package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// treeOf writes files under a new temporary directory and returns it.
func treeOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, src := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func modFile(path string) string { return "module " + path + "\n\ngo 1.22\n" }

// S1, S3, S5, S9: which go.mod files are modules.
func TestFindGoModules(t *testing.T) {
	nested := treeOf(t, map[string]string{
		"workers/reply/go.mod":        modFile("x.io/reply"),
		"workers/dss/go.mod":          modFile("x.io/dss"),
		"web/node_modules/p/go.mod":   modFile("x.io/np"),
		"vendor/v/go.mod":             modFile("x.io/v"),
		".hidden/go.mod":              modFile("x.io/h"),
		"workers/dss/testdata/go.mod": modFile("x.io/td"),
	})
	mods, warns := findGoModules(nested)
	if len(warns) != 0 {
		t.Errorf("warnings %v", warns)
	}
	want := []goModule{{"workers/dss", "x.io/dss"}, {"workers/reply", "x.io/reply"}}
	if len(mods) != 2 || mods[0] != want[0] || mods[1] != want[1] {
		t.Errorf("modules = %v, want %v", mods, want)
	}

	both := treeOf(t, map[string]string{"go.mod": modFile("x.io/root"), "examples/x/go.mod": modFile("x.io/ex")})
	if mods, _ := findGoModules(both); len(mods) != 1 || mods[0] != (goModule{".", "x.io/root"}) {
		t.Errorf("a root go.mod must be the only module, got %v", mods)
	}

	if mods, warns := findGoModules(treeOf(t, map[string]string{"a.go": "package a\n"})); len(mods) != 0 || len(warns) != 0 {
		t.Errorf("no go.mod: %v %v", mods, warns)
	}

	dup := treeOf(t, map[string]string{"b/go.mod": modFile("x.io/m"), "a/go.mod": modFile("x.io/m")})
	mods, warns = findGoModules(dup)
	if len(mods) != 1 || mods[0].Dir != "a" {
		t.Errorf("a repeated path keeps the first directory, got %v", mods)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "a") || !strings.Contains(warns[0], "b") {
		t.Errorf("warnings %v", warns)
	}
}

func TestModuleDirIn(t *testing.T) {
	mods := []goModule{{"a", "x.io/a"}, {"a/b", "x.io/a/b"}, {".", "x.io/root"}}
	for imp, want := range map[string]string{
		"x.io/a":         "a",
		"x.io/a/core":    "a/core",
		"x.io/a/b":       "a/b",
		"x.io/a/b/inner": "a/b/inner",
		"x.io/root":      ".",
		"x.io/root/pkg":  "pkg",
		"x.io/other":     "",
		"x.io/ab/core":   "",
		"fmt":            "",
	} {
		if got := moduleDirIn(mods, imp); got != want {
			t.Errorf("moduleDirIn(%q) = %q, want %q", imp, got, want)
		}
	}
	if moduleDirIn(nil, "x.io/a") != "" {
		t.Error("no modules resolve nothing")
	}
	if moduleDirOf("x.io/m", "x.io/m/sub") != "sub" || moduleDirOf("", "x.io/m") != "" {
		t.Error("moduleDirOf changed")
	}
}

func flowTitles(v ArchView) []string {
	var out []string
	for _, s := range v.Specs {
		for _, f := range s.Flows {
			out = append(out, f.Title)
		}
	}
	return out
}

func archHasFlow(v ArchView, title string) bool {
	for _, t := range flowTitles(v) {
		if strings.HasPrefix(t, title) {
			return true
		}
	}
	return false
}

// S1, S2, S4, S9, S10, S11: imports resolve against the module of each directory.
func TestDocsNestedModule(t *testing.T) {
	root := treeOf(t, map[string]string{
		"workers/dss/go.mod":              modFile("x.io/dss"),
		"workers/dss/cmd/api/main.go":     "package main\nimport (\n\t\"x.io/dss/internal/gates\"\n\t\"x.io/reply/core\"\n)\nfunc main() { gates.Run(); core.Do() }\n",
		"workers/dss/internal/gates/g.go": "package gates\nfunc Run() {}\n",
		"workers/reply/go.mod":            modFile("x.io/reply"),
		"workers/reply/core/c.go":         "package core\nfunc Do() {}\n",
		"tools/x.go":                      "package tools\nimport \"x.io/dss/internal/gates\"\nfunc F() { gates.Run() }\n",
		"web/node_modules/p/go.mod":       modFile("x.io/np"),
		"web/node_modules/p/n.go":         "package n\n",
	})
	pkgs, err := ScanGoPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	imports := map[string][]string{}
	for _, p := range pkgs {
		imports[p.Dir] = p.Imports
	}
	if got := strings.Join(imports["workers/dss/cmd/api"], " "); got != "workers/dss/internal/gates workers/reply/core" {
		t.Errorf("api imports %q, want the gates and the reply core", got)
	}
	if len(imports["tools"]) != 0 {
		t.Errorf("a directory under no module resolved %v", imports["tools"])
	}
	v, err := BuildArchView(root)
	if err != nil {
		t.Fatal(err)
	}
	if !archHasFlow(v, "Calls from workers/dss/cmd/api") {
		t.Errorf("no calls flow from workers/dss/cmd/api in %v", flowTitles(v))
	}
	again, _ := BuildArchView(root)
	if RenderHTML("x", v.Specs) != RenderHTML("x", again.Specs) {
		t.Error("two runs differ")
	}

	// a root go.mod wins over a nested one: the nested module's packages resolve nothing
	rooted := treeOf(t, map[string]string{
		"go.mod":              modFile("x.io/root"),
		"app/a.go":            "package app\nimport \"x.io/root/lib\"\nfunc A() { lib.L() }\n",
		"lib/l.go":            "package lib\nfunc L() {}\n",
		"examples/x/go.mod":   modFile("x.io/ex"),
		"examples/x/main.go":  "package main\nimport \"x.io/ex/sub\"\nfunc main() { sub.S() }\n",
		"examples/x/sub/s.go": "package sub\nfunc S() {}\n",
	})
	pkgs, err = ScanGoPackages(rooted)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		switch p.Dir {
		case "app":
			if strings.Join(p.Imports, " ") != "lib" {
				t.Errorf("app imports %v", p.Imports)
			}
		case "examples/x":
			if len(p.Imports) != 0 {
				t.Errorf("a module under a root module resolved %v", p.Imports)
			}
		}
	}

	// no go.mod at all: Go under no module is not first-party, so it is left out with one warning, no error
	bare := treeOf(t, map[string]string{"a/a.go": "package a\nimport \"x.io/m/b\"\nfunc A() { b.B() }\n", "b/b.go": "package b\nfunc B() {}\n"})
	pkgs, bareWarns, err := scanGoPackages(bare, SyntacticFinder)
	if err != nil || len(pkgs) != 0 || !strings.Contains(strings.Join(bareWarns, "\n"), "2 Go directories under no go.mod left out") {
		t.Errorf("bare tree: %v %v %v", pkgs, bareWarns, err)
	}
	// a file that does not parse is still reported
	broken := treeOf(t, map[string]string{"go.mod": modFile("x.io/b"), "a/ok.go": "package a\n", "a/bad.go": "package a\nfunc {\n"})
	_, warns, err := scanGoPackages(broken, SyntacticFinder)
	if err != nil || !strings.Contains(strings.Join(warns, "\n"), "a/bad.go") {
		t.Errorf("warnings %v, err %v", warns, err)
	}
}

// S6, S11: the type-checked finder loads each module from its own directory,
// also when modules nest.
func TestCallgraphTypesNestedModules(t *testing.T) {
	if testing.Short() {
		t.Skip("loads the modules with the go command")
	}
	root := treeOf(t, map[string]string{
		"a/go.mod":        modFile("x.io/a"),
		"a/cmd/main.go":   "package main\nimport \"x.io/a/lib\"\nfunc main() { lib.L() }\n",
		"a/lib/l.go":      "package lib\nfunc L() {}\n",
		"a/b/go.mod":      modFile("x.io/a/b"),
		"a/b/cmd/main.go": "package main\nimport \"x.io/a/b/inner\"\nfunc main() { inner.I() }\n",
		"a/b/inner/i.go":  "package inner\nfunc I() {}\n",
	})
	v, err := BuildArchViewWith(root, TypesFinder)
	if err != nil {
		t.Fatal(err)
	}
	if v.Finder != "type-checked" {
		t.Errorf("Finder = %q", v.Finder)
	}
	if got := strings.Join(callFlowSteps(t, v, "Calls from a/b/cmd"), " "); !strings.Contains(got, "a_b_inner:calls I") {
		t.Errorf("flow from a/b/cmd = %q", got)
	}
	if got := strings.Join(callFlowSteps(t, v, "Calls from a/cmd"), " "); !strings.Contains(got, "a_lib:calls L") {
		t.Errorf("flow from a/cmd = %q", got)
	}
}

// S7, S8: a module that does not load is a warning while another loads, and an
// error only when none loads.
func TestCallgraphTypesOneModuleFails(t *testing.T) {
	if testing.Short() {
		t.Skip("loads the modules with the go command")
	}
	root := treeOf(t, map[string]string{
		"good/go.mod":      modFile("x.io/good"),
		"good/cmd/main.go": "package main\nimport \"x.io/good/lib\"\nfunc main() { lib.L() }\n",
		"good/lib/l.go":    "package lib\nfunc L() {}\n",
		"bad/go.mod":       "module x.io/bad\n\nthis is not a directive\n",
		"bad/p/p.go":       "package p\nfunc P() {}\n",
	})
	mods, _ := findGoModules(root)
	dirs := []string{"good/cmd", "good/lib", "bad/p"}
	edges, warns, err := typedCalls(root, mods, dirs)
	if err != nil {
		t.Fatalf("one good module must be enough: %v", err)
	}
	if edges["good/cmd"]["good/lib"] != "L" {
		t.Errorf("edges %v", edges)
	}
	if !strings.Contains(strings.Join(warns, "\n"), "bad") {
		t.Errorf("no warning names the module that failed: %v", warns)
	}
	if _, _, err := typedCalls(root, mods[:1], []string{"bad/p"}); err == nil || mods[0].Dir != "bad" {
		t.Error("when no module loads the finder must fail")
	}
}
