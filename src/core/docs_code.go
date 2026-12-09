package qrtx

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MaxCodeSpecs is how many packages of the architecture get a code diagram.
const MaxCodeSpecs = 60

// codeFile is one non-test Go file of a package and how many exported
// declarations it holds at the top level.
type codeFile struct {
	Name     string
	Exported int
}

// codeFilesOf reads the non-test Go files of one package directory, in name
// order. A file that does not parse at all (a broken package clause) is left
// out and named in the warnings; a file with an error inside a function body
// still counts, because the parser returns the declarations it read.
func codeFilesOf(repoRoot, dir string) ([]codeFile, []string) {
	full := filepath.Join(repoRoot, filepath.FromSlash(dir))
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, []string{fmt.Sprintf("code diagram of %s: %v", dir, err)}
	}
	fset := token.NewFileSet()
	var files []codeFile
	var warns []string
	for _, ent := range entries {
		n := ent.Name()
		if ent.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(full, n), nil, parser.SkipObjectResolution)
		if f == nil || !f.Package.IsValid() { // the parser returns a bare file when the package clause is broken
			warns = append(warns, fmt.Sprintf("code diagram of %s: %s/%s is left out: %v", dir, dir, n, err))
			continue
		}
		files = append(files, codeFile{Name: n, Exported: exportedDecls(f)})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, warns
}

// exportedDecls counts the exported top-level names of f: functions, methods,
// types, constants and variables.
func exportedDecls(f *ast.File) int {
	n := 0
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Name.IsExported() {
				n++
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					if s.Name.IsExported() {
						n++
					}
				case *ast.ValueSpec:
					for _, name := range s.Names {
						if name.IsExported() {
							n++
						}
					}
				}
			}
		}
	}
	return n
}

// goImportsLenient is goImportsInPackage that skips a file whose import block
// does not parse and says which, so one bad file costs only its own imports.
func goImportsLenient(dir string) ([]string, []string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	seen := map[string]bool{}
	var out, warns []string
	for _, ent := range entries {
		n := ent.Name()
		if ent.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.ImportsOnly)
		if f == nil || err != nil { // ImportsOnly stops after the imports, so an error is in the package clause or the import block
			warns = append(warns, fmt.Sprintf("%s: imports not read: %v", n, err))
			continue
		}
		for _, im := range f.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out, warns, nil
}

// uniqueID returns id, or id with the first free numeric suffix, and marks it
// taken.
func uniqueID(id string, taken map[string]bool) string {
	base := id
	for n := 2; taken[id]; n++ {
		id = fmt.Sprintf("%s_%d", base, n)
	}
	taken[id] = true
	return id
}

// codeSpec is the diagram of one package: a box per file, no wires. With more
// than MaxSpecNodes files the first MaxSpecNodes-1 are boxes and the last box
// counts the rest.
func codeSpec(id, dir string, files []codeFile) DocSpec {
	title := "Code: " + dir
	if dir == "." {
		title = "Code: (root)"
	}
	spec := DocSpec{ID: id, Title: title}
	shown := files
	if len(files) > MaxSpecNodes {
		shown = files[:MaxSpecNodes-1]
	}
	taken := map[string]bool{}
	for _, f := range shown {
		src := dir + "/" + f.Name
		if dir == "." {
			src = f.Name
		}
		spec.Nodes = append(spec.Nodes, DocNode{
			ID:     uniqueID(docNodeID(f.Name), taken),
			Label:  fmt.Sprintf("(%d) %s", f.Exported, f.Name),
			Role:   "compute",
			Source: src,
		})
	}
	if rest := len(files) - len(shown); rest > 0 {
		spec.Nodes = append(spec.Nodes, DocNode{
			ID:     uniqueID("more_files", taken),
			Label:  fmt.Sprintf("%d more files", rest),
			Role:   "compute",
			Source: dir,
		})
	}
	return spec
}

// addCodeSpecs writes the code diagrams of v: one for each of the
// MaxCodeSpecs packages with the most importers (ties by path), and sets the
// opens of the package boxes of v.Specs that have one. The code specs go to
// v.Code, not to v.Specs, so the prose step does not see them.
func addCodeSpecs(repoRoot string, pkgs []GoPackage, v *ArchView) {
	importers := map[string]int{}
	for _, p := range pkgs {
		for _, t := range p.Imports {
			importers[t]++
		}
	}
	ranked := append([]GoPackage(nil), pkgs...)
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if importers[a.Dir] != importers[b.Dir] {
			return importers[a.Dir] > importers[b.Dir]
		}
		return a.Dir < b.Dir
	})
	// read down the ranking until MaxCodeSpecs diagrams are written; a package
	// with no readable file is warned about and takes no slot
	type written struct {
		dir   string
		files []codeFile
	}
	var picked []written
	unreadable := 0
	for _, p := range ranked {
		if len(picked) == MaxCodeSpecs {
			break
		}
		if !p.isGo() { // the code diagram reads Go files
			unreadable++
			continue
		}
		files, warns := codeFilesOf(repoRoot, p.Dir)
		v.Warnings = append(v.Warnings, warns...)
		if len(files) == 0 {
			unreadable++
			continue
		}
		picked = append(picked, written{p.Dir, files})
	}
	if left := len(ranked) - len(picked) - unreadable; left > 0 {
		boxes := "boxes open"
		if left == 1 {
			boxes = "box opens"
		}
		v.Warnings = append(v.Warnings, fmt.Sprintf("code diagrams: %d of %d packages, those with the most importers; the other %d package %s nothing", len(picked), len(ranked), left, boxes))
	}
	sort.Slice(picked, func(i, j int) bool { return picked[i].dir < picked[j].dir })
	taken := map[string]bool{}
	opens := map[string]string{} // box label of a package to the id of its code diagram
	for _, w := range picked {
		id := uniqueID("code_"+docNodeID(w.dir), taken)
		v.Code = append(v.Code, codeSpec(id, w.dir, w.files))
		label := w.dir
		if w.dir == "." {
			label = "(root)"
		}
		opens[label] = id
	}
	for i := range v.Specs {
		for j := range v.Specs[i].Nodes {
			if id, ok := opens[v.Specs[i].Nodes[j].Label]; ok {
				v.Specs[i].Nodes[j].Opens = id
			}
		}
	}
}
