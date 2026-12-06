package qrtx

import (
	"fmt"
	"strings"
	"testing"
)

func goFile(name string, exported int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n", name)
	for i := 0; i < exported; i++ {
		fmt.Fprintf(&b, "func F%d() {}\n", i)
	}
	b.WriteString("func hidden() {}\n")
	return b.String()
}

// S1, S7: a package lists its non-test files with the exported declarations of
// each, and an error inside a body still counts the file.
func TestScanGoPackages(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"svc/a.go":      "package svc\n\ntype T struct{}\n\nfunc (T) M() {}\n\nconst C, d = 1, 2\n\nvar V = 1\n\nfunc F() {}\n\nfunc g() {}\n",
		"svc/b.go":      goFile("svc", 2),
		"svc/b_test.go": "package svc\n\nfunc TestX() {}\n",
		"svc/broken.go": "package svc\n\nfunc Broken() { x := }\n",
	})
	files, warns := codeFilesOf(root, "svc")
	if len(warns) != 0 {
		t.Errorf("a body error is not a warning of the code diagram: %v", warns)
	}
	var got []string
	for _, f := range files {
		got = append(got, fmt.Sprintf("%s=%d", f.Name, f.Exported))
	}
	if want := "a.go=5 b.go=2 broken.go=1"; strings.Join(got, " ") != want {
		t.Errorf("files %v, want %s", got, want)
	}
}

// S5: a file with a broken package clause is left out and named; a package
// that has no readable file gets no diagram and its box opens nothing, and the
// scan no longer fails for it.
func TestCodeDiagramUnreadablePackage(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go": pkgSrc("main", "svc", "bad"),
		"svc/svc.go":      pkgSrc("svc"),
		"bad/bad.go":      "pakage bad\n",
	})
	v, err := BuildArchView(root)
	if err != nil {
		t.Fatalf("the scan must not fail: %v", err)
	}
	var codeIDs []string
	for _, s := range v.Code {
		codeIDs = append(codeIDs, s.ID)
	}
	if strings.Join(codeIDs, ",") != "code_cmd_app,code_svc" {
		t.Errorf("code diagrams %v", codeIDs)
	}
	warned := strings.Join(v.Warnings, "\n")
	if !strings.Contains(warned, "bad/bad.go") {
		t.Errorf("no warning names the file:\n%s", warned)
	}
	for _, n := range v.Specs[0].Nodes {
		if n.Label == "bad" && n.Opens != "" {
			t.Errorf("the box of bad opens %q", n.Opens)
		}
		if n.Label == "svc" && n.Opens != "code_svc" {
			t.Errorf("the box of svc opens %q", n.Opens)
		}
	}
}

// S3, S10: 15 files give 11 boxes and a count box; names that normalise alike
// get different ids.
func TestCodeSpec(t *testing.T) {
	var files []codeFile
	for i := 0; i < 15; i++ {
		files = append(files, codeFile{Name: fmt.Sprintf("f%02d.go", i), Exported: i})
	}
	s := codeSpec("code_big", "big", files)
	if len(s.Nodes) != MaxSpecNodes || s.Nodes[11].Label != "4 more files" || s.Nodes[0].Label != "(0) f00.go" {
		t.Fatalf("nodes %+v", s.Nodes)
	}
	if p := LintSpec(s); len(p) != 0 {
		t.Errorf("lint: %v", p)
	}
	one := codeSpec("code_one", "one", []codeFile{{Name: "only.go", Exported: 2}})
	if len(one.Nodes) != 1 || one.Flows != nil {
		t.Errorf("one file, one box: %+v", one)
	}
	same := codeSpec("code_x", "x", []codeFile{{Name: "a-b.go"}, {Name: "a_b.go"}})
	if same.Nodes[0].ID == same.Nodes[1].ID {
		t.Errorf("a-b.go and a_b.go share the id %q", same.Nodes[0].ID)
	}
	if p := LintSpec(same); len(p) != 0 {
		t.Errorf("lint: %v", p)
	}
	exact := make([]codeFile, MaxSpecNodes)
	for i := range exact {
		exact[i] = codeFile{Name: fmt.Sprintf("f%02d.go", i)}
	}
	if got := codeSpec("code_e", "e", exact); len(got.Nodes) != MaxSpecNodes || strings.Contains(got.Nodes[11].Label, "more") {
		t.Errorf("12 files are 12 boxes: %+v", got.Nodes)
	}
}

// S8: two directories that normalise to one id get different code specs, each
// box opens its own.
func TestCodeSpecIDsDoNotClash(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go":   pkgSrc("main", "src/core-cli", "src/core_cli"),
		"src/core-cli/a.go": pkgSrc("a"),
		"src/core_cli/b.go": pkgSrc("b"),
	})
	v, err := BuildArchView(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range v.Specs {
		if p := LintSpec(s); len(p) != 0 {
			t.Errorf("architecture %s: %v", s.ID, p)
		}
	}
	if _, err := GenerateDocs(root, nil); err != nil {
		t.Fatalf("docs gen must accept both directories: %v", err)
	}
	ids := map[string]string{}
	for _, s := range v.Code {
		if p := LintSpec(s); len(p) != 0 {
			t.Errorf("%s: %v", s.ID, p)
		}
		ids[s.Title] = s.ID
	}
	if ids["Code: src/core-cli"] == "" || ids["Code: src/core-cli"] == ids["Code: src/core_cli"] {
		t.Errorf("ids %v", ids)
	}
	opens := map[string]string{}
	for _, n := range v.Specs[0].Nodes {
		opens[n.Label] = n.Opens
	}
	if opens["src/core-cli"] != ids["Code: src/core-cli"] || opens["src/core_cli"] != ids["Code: src/core_cli"] {
		t.Errorf("boxes open %v, diagrams %v", opens, ids)
	}
}

// S6: 400 packages get 60 diagrams, the most imported first, and the output
// says how many were left out.
func TestCodeSpecsLimit(t *testing.T) {
	files := map[string]string{}
	var pkgs []GoPackage
	for i := 0; i < 400; i++ {
		dir := fmt.Sprintf("p%03d", i)
		files[dir+"/x.go"] = pkgSrc("x")
		p := GoPackage{Dir: dir}
		if i >= 380 { // the last 20 import p399, p398, ... so those are the most imported
			p.Imports = []string{"p399"}
		}
		if i >= 390 {
			p.Imports = append(p.Imports, "p398")
		}
		pkgs = append(pkgs, p)
	}
	root := fixtureModule(t, files)
	v, err := archViewOf(pkgs, "syntactic")
	if err != nil {
		t.Fatal(err)
	}
	addCodeSpecs(root, pkgs, &v)
	if len(v.Code) != MaxCodeSpecs {
		t.Fatalf("%d code diagrams", len(v.Code))
	}
	has := map[string]bool{}
	for _, s := range v.Code {
		has[s.ID] = true
	}
	if !has["code_p399"] || !has["code_p398"] || !has["code_p000"] || has["code_p100"] {
		t.Errorf("the most imported come first, then path: p399 %v p398 %v p000 %v p100 %v", has["code_p399"], has["code_p398"], has["code_p000"], has["code_p100"])
	}
	if w := strings.Join(v.Warnings, "\n"); !strings.Contains(w, "60 of 400") || !strings.Contains(w, "340 package boxes open nothing") {
		t.Errorf("warnings: %q", w)
	}
	opened := 0
	for _, s := range v.Specs {
		for _, n := range s.Nodes {
			if n.Opens != "" {
				opened++
			}
		}
	}
	if opened != MaxCodeSpecs {
		t.Errorf("%d boxes open a diagram, want %d", opened, MaxCodeSpecs)
	}
}

// S2, S4, S9: the page holds the code diagrams and links the boxes to them,
// twice the same, and the specs the prose step reads hold none.
func TestDocsGenCodePage(t *testing.T) {
	root := smallFixture(t)
	a, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := GenerateDocs(root, nil)
	page := a.HTML["architecture.html"]
	if !strings.Contains(page, `id="v-code_svc-d"`) || !strings.Contains(page, `data-opens=`) || !strings.Contains(page, `&#34;svc&#34;:&#34;v-code_svc-d&#34;`) {
		t.Errorf("the page lacks the code diagram or the link to it")
	}
	if page != b.HTML["architecture.html"] || a.Pages["generated/architecture.md"] != b.Pages["generated/architecture.md"] {
		t.Error("two runs differ")
	}
	if _, ok := a.Assets["generated/code_svc.svg"]; !ok {
		t.Error("no SVG asset for the code diagram")
	}
	for _, s := range a.Arch.Specs {
		if strings.HasPrefix(s.ID, "code_") {
			t.Errorf("the prose step would read %s", s.ID)
		}
	}
	if len(a.Arch.Specs) != 1 {
		t.Errorf("Specs changed: %d", len(a.Arch.Specs))
	}
}
