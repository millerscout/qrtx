package qrtx

import (
	"fmt"
	"strings"
	"testing"
)

// S5: one file with a broken import block costs only its own imports: the
// wires of the package stay, and the file is named.
func TestScanKeepsImportsOfReadableFiles(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go": pkgSrc("main"),
		"svc/good.go":     pkgSrc("svc", "util"),
		"svc/bad.go":      "pakage svc\n",
		"svc/block.go":    "package svc\n\nimport (\n\t\"example.com/m/cmd\"\n",
		"util/util.go":    pkgSrc("util"),
	})
	pkgs, warns, err := scanGoPackages(root, SyntacticFinder)
	if err != nil {
		t.Fatalf("the scan must not fail: %v", err)
	}
	var svc GoPackage
	for _, p := range pkgs {
		if p.Dir == "svc" {
			svc = p
		}
	}
	if len(svc.Imports) != 1 || svc.Imports[0] != "util" {
		t.Errorf("svc imports %v, want [util]", svc.Imports)
	}
	w := strings.Join(warns, "\n")
	for _, name := range []string{"svc/bad.go", "svc/block.go"} {
		if !strings.Contains(w, name) {
			t.Errorf("no warning names %s:\n%s", name, w)
		}
	}
}

// S6, S5: a package with no readable file takes no slot of the 60.
func TestCodeSpecsSkipUnreadableInRanking(t *testing.T) {
	files := map[string]string{}
	var pkgs []GoPackage
	for i := 0; i < 62; i++ {
		dir := fmt.Sprintf("p%02d", i)
		src := pkgSrc("x")
		if i == 0 {
			src = "pakage x\n" // the first of the ranking by path has nothing readable
		}
		files[dir+"/x.go"] = src
		pkgs = append(pkgs, GoPackage{Dir: dir})
	}
	root := fixtureModule(t, files)
	v, err := archViewOf(pkgs, "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	addCodeSpecs(root, pkgs, &v)
	if len(v.Code) != MaxCodeSpecs {
		t.Fatalf("%d code diagrams, want %d", len(v.Code), MaxCodeSpecs)
	}
	for _, s := range v.Code {
		if s.ID == "code_p00" {
			t.Error("an unreadable package got a diagram")
		}
	}
	w := strings.Join(v.Warnings, "\n")
	if !strings.Contains(w, "the other 1 package box opens nothing") || !strings.Contains(w, "p00/x.go") {
		t.Errorf("warnings:\n%s", w)
	}
}
