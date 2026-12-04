package qrtx

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Call detection for the architecture view. A finder returns, for each
// package, the other in-repo packages it calls and the first function it calls
// in each, in sorted order. The default finder reads source files only.

// CallEdges maps a package dir to the package dirs it calls, each with the
// first (sorted) function name called there.
type CallEdges map[string]map[string]string

// CallFinder is one way of finding calls between packages. Find gets the
// module path and the repository-relative dirs of the packages in the diagram
// and returns the calls, plus warnings for anything it had to skip.
type CallFinder struct {
	Name string
	Find func(repoRoot, module string, dirs []string) (CallEdges, []string, error)
}

// CallFinderSyntactic is the name of the default finder.
const CallFinderSyntactic = "syntactic"

// SyntacticFinder reads package-qualified calls, such as wiki.Open(), from
// source with go/parser. It needs no build and misses calls through methods
// and interfaces. A file with a syntax error is skipped with a warning.
var SyntacticFinder = CallFinder{Name: CallFinderSyntactic, Find: syntacticCalls}

// moduleDirOf returns the repository-relative dir of an in-module import path,
// or "" when the import is outside the module.
func moduleDirOf(module, imp string) string {
	switch {
	case module == "":
		return ""
	case imp == module:
		return "."
	case strings.HasPrefix(imp, module+"/"):
		return strings.TrimPrefix(imp, module+"/")
	}
	return ""
}

func syntacticCalls(repoRoot, module string, dirs []string) (CallEdges, []string, error) {
	dirSet := map[string]bool{}
	for _, d := range dirs {
		dirSet[d] = true
	}
	fset := token.NewFileSet()
	pkgName := map[string]string{}
	files := map[string][]*ast.File{}
	var warns []string
	for _, d := range dirs {
		entries, err := os.ReadDir(filepath.Join(repoRoot, filepath.FromSlash(d)))
		if err != nil {
			return nil, nil, err
		}
		for _, ent := range entries {
			name := ent.Name()
			if ent.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			rel := path.Join(d, name)
			f, err := parser.ParseFile(fset, filepath.Join(repoRoot, filepath.FromSlash(rel)), nil, 0)
			if err != nil {
				warns = append(warns, "calls: skipped "+rel+": "+err.Error())
				continue
			}
			if pkgName[d] == "" {
				pkgName[d] = f.Name.Name
			}
			files[d] = append(files[d], f)
		}
	}
	edges := CallEdges{}
	for _, d := range dirs {
		for _, f := range files[d] {
			names := map[string]string{} // import name in this file -> package dir
			for _, im := range f.Imports {
				target := moduleDirOf(module, strings.Trim(im.Path.Value, `"`))
				if target == "" || target == d || !dirSet[target] {
					continue
				}
				name := pkgName[target]
				if im.Name != nil {
					name = im.Name.Name
				}
				if name == "" || name == "_" || name == "." {
					continue
				}
				names[name] = target
			}
			if len(names) == 0 {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				// An identifier the parser resolved to a declaration is a
				// variable, not an import name.
				if !ok || id.Obj != nil {
					return true
				}
				target, ok := names[id.Name]
				if !ok {
					return true
				}
				if edges[d] == nil {
					edges[d] = map[string]string{}
				}
				if cur, had := edges[d][target]; !had || sel.Sel.Name < cur {
					edges[d][target] = sel.Sel.Name
				}
				return true
			})
		}
	}
	sort.Strings(warns)
	return edges, warns, nil
}

// callTargets returns the keys of m in order.
func callTargets(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// callChain starts at dir and follows the first unvisited called package in
// sorted order until none is left, so a cycle ends the chain.
func callChain(dir string, in map[string]GoPackage) []string {
	chain := []string{dir}
	seen := map[string]bool{dir: true}
	for cur := dir; ; {
		next := ""
		for _, t := range callTargets(in[cur].Calls) {
			if _, ok := in[t]; ok && !seen[t] {
				next = t
				break
			}
		}
		if next == "" {
			return chain
		}
		seen[next] = true
		chain = append(chain, next)
		cur = next
	}
}
