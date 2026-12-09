package qrtx

import (
	"strings"
	"testing"
)

func csTree() map[string]string {
	return map[string]string{
		"src/Web/Web.csproj":        `<Project><ItemGroup><ProjectReference Include="..\Core\Core.csproj" /></ItemGroup></Project>`,
		"src/Web/Program.cs":        "using Acme.Core;\nnamespace Acme.Web { class P {} }\n",
		"src/Web/Other.cs":          "namespace Acme.Web { class O {} }\n",
		"src/Web/Third.cs":          "namespace Acme.Web { class T {} }\n",
		"src/Core/Core.csproj":      `<Project></Project>`,
		"src/Core/Thing.cs":         "namespace Acme.Core { public class Thing {} }\n",
		"src/Core/Thing2.cs":        "namespace Acme.Core { public class Thing2 {} }\n",
		"src/Core/Thing3.cs":        "namespace Acme.Core { public class Thing3 {} }\n",
		"src/Core/obj/Gen.cs":       "namespace Acme.Gen { }\n",
		"Content/plugins/x/main.go": "package app\n",
	}
}

func pkgByDir(pkgs []GoPackage, dir string) (GoPackage, bool) {
	for _, p := range pkgs {
		if p.Dir == dir {
			return p, true
		}
	}
	return GoPackage{}, false
}

// S5: two C# projects, one referencing the other, are two nodes and one edge,
// and the page's finder is `imports`.
func TestScanCSharp(t *testing.T) {
	root := treeOf(t, csTree())
	pkgs, err := ScanGoPackages(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirsOf(pkgs); got != "src/Core src/Web" {
		t.Fatalf("packages = %q", got)
	}
	web, _ := pkgByDir(pkgs, "src/Web")
	if web.Lang != "csharp" || strings.Join(web.Imports, " ") != "src/Core" {
		t.Errorf("web = %+v", web)
	}
	if core, _ := pkgByDir(pkgs, "src/Core"); len(core.Imports) != 0 {
		t.Errorf("core imports %v", core.Imports)
	}
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	page := out.Pages["generated/architecture.md"]
	if out.ArchErr != nil || out.Arch.Finder != "imports" || !strings.Contains(page, "Call finder: imports") || out.Arch.Packages != 2 {
		t.Fatalf("ArchErr %v, finder %q, packages %d\n%s", out.ArchErr, out.Arch.Finder, out.Arch.Packages, page)
	}
}

// a `using` of a namespace another project declares is an edge with no project file
func TestScanCSharpUsing(t *testing.T) {
	files := map[string]string{}
	for _, n := range []string{"a", "b", "c"} {
		files["svc/A/"+n+".cs"] = "using Acme.B;\nnamespace Acme.A { }\n"
		files["svc/B/"+n+".cs"] = "namespace Acme.B { }\n"
	}
	pkgs, _ := ScanGoPackages(treeOf(t, files))
	a, ok := pkgByDir(pkgs, "svc/A")
	if !ok || strings.Join(a.Imports, " ") != "svc/B" {
		t.Errorf("packages %v, a = %+v", dirsOf(pkgs), a)
	}
}

func tsTree() map[string]string {
	return map[string]string{
		"package.json":              `{"name":"root","private":true}`,
		"packages/ui/package.json":  `{"name":"@acme/ui"}`,
		"packages/ui/index.ts":      "export const x = 1\n",
		"packages/ui/a.ts":          "export const a = 1\n",
		"packages/web/package.json": `{"name":"@acme/web"}`,
		"packages/web/main.ts":      "import { x } from '@acme/ui'\nimport { l } from './lib'\n",
		"packages/web/lib.ts":       "export const l = 2\n",
	}
}

// S5, S6: JS/TS packages and the edge between workspace packages.
func TestScanJSImports(t *testing.T) {
	pkgs, err := ScanGoPackages(treeOf(t, tsTree()))
	if err != nil {
		t.Fatal(err)
	}
	web, ok := pkgByDir(pkgs, "packages/web")
	if !ok || web.Lang != "js" || strings.Join(web.Imports, " ") != "packages/ui" {
		t.Errorf("packages %q, web = %+v", dirsOf(pkgs), web)
	}
}

// S6: the scans use no tree-sitter; this test runs with CGO_ENABLED=0 in Validate
// and reads Python and Rust as well.
func TestScanNoCgo(t *testing.T) {
	files := tsTree()
	for k, v := range map[string]string{
		"py/app/__init__.py": "", "py/app/main.py": "from lib.util import f\n", "py/app/x.py": "import os\n",
		"py/lib/util.py": "def f(): pass\n", "py/lib/more.py": "x = 1\n",
		"rs/a/Cargo.toml": "[package]\nname = \"alpha\"\n", "rs/a/src/lib.rs": "pub fn a() {}\n",
		"rs/b/Cargo.toml": "[package]\nname = \"beta\"\n\n[dependencies]\nalpha = { path = \"../a\" }\n",
		"rs/b/src/lib.rs": "use alpha::a;\n", "rs/b/src/two.rs": "fn b() {}\n",
	} {
		files[k] = v
	}
	pkgs, _ := ScanGoPackages(treeOf(t, files))
	if app, ok := pkgByDir(pkgs, "py/app"); !ok || strings.Join(app.Imports, " ") != "py/lib" {
		t.Errorf("py/app = %+v in %q", app, dirsOf(pkgs))
	}
	if b, ok := pkgByDir(pkgs, "rs/b"); !ok || strings.Join(b.Imports, " ") != "rs/a" {
		t.Errorf("rs/b = %+v in %q", b, dirsOf(pkgs))
	}
	if ui, ok := pkgByDir(pkgs, "packages/web"); !ok || strings.Join(ui.Imports, " ") != "packages/ui" {
		t.Errorf("packages/web = %+v", ui)
	}
}

// S14: docs.exclude applies to every language.
func TestScanExcludeLangs(t *testing.T) {
	files := csTree()
	files[".sdd.yaml"] = "docs:\n  exclude:\n    - \"src/Core/**\"\n    - \"packages/web\"\n"
	for k, v := range tsTree() {
		files[k] = v
	}
	pkgs, _ := ScanGoPackages(treeOf(t, files))
	for _, p := range pkgs {
		if strings.HasPrefix(p.Dir, "src/Core") || p.Dir == "packages/web" {
			t.Errorf("excluded package %s is in the view", p.Dir)
		}
	}
	if _, ok := pkgByDir(pkgs, "src/Web"); !ok {
		t.Errorf("src/Web is missing from %q", dirsOf(pkgs))
	}
}

// S17: a language that is a small part of the repository is left out.
func TestScanMinorLanguage(t *testing.T) {
	files := csTree()
	for i := 0; i < 40; i++ {
		files["src/Core/F"+string(rune('a'+i%26))+string(rune('a'+i/26))+".cs"] = "namespace Acme.Core { }\n"
	}
	files["tools/a/package.json"] = `{"name":"t"}`
	files["tools/a/x.js"] = "x\n"
	files["tools/a/y.js"] = "x\n"
	files["tools/a/z.js"] = "x\n"
	pkgs, warns, err := scanGoPackages(treeOf(t, files), SyntacticFinder)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pkgByDir(pkgs, "tools/a"); ok {
		t.Errorf("the 3 js files of a 40+ file C# repo are in the view: %q", dirsOf(pkgs))
	}
	if !strings.Contains(strings.Join(warns, "\n"), "left out as a small part") {
		t.Errorf("warnings = %v", warns)
	}
}
