package qrtx

import (
	"errors"
	"fmt"
	"go/ast"
	"go/types"
	"io"
	"path/filepath"
	"sort"
	"time"

	"golang.org/x/tools/go/packages"
)

// CallFinderTypes is the name of the type-checked finder.
const CallFinderTypes = "type-checked"

// TypesFinder resolves every call with the type checker, so a call through a
// method or an interface counts toward the package that declares it. It needs
// a module the go command can load; a package with type errors is reported as
// a warning and its other calls are still used.
var TypesFinder = CallFinder{Name: CallFinderTypes, Find: typedCalls}

func typedCalls(repoRoot string, mods []goModule, dirs []string) (CallEdges, []string, error) {
	dirSet := map[string]bool{}
	for _, d := range dirs {
		dirSet[d] = true
	}
	var warns []string
	edges := CallEdges{}
	used := 0
	var firstErr error
	for _, m := range mods {
		// each module is loaded from its own directory, and a package belongs to
		// the module it was loaded from
		cfg := &packages.Config{
			Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes |
				packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
			Dir: filepath.Join(repoRoot, filepath.FromSlash(m.Dir)),
		}
		loaded, err := packages.Load(cfg, "./...")
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			warns = append(warns, "calls: module "+m.Dir+" did not load: "+err.Error())
			continue
		}
		before := used
		for _, p := range loaded {
			d := moduleDirIn([]goModule{m}, p.PkgPath)
			if d == "" || !dirSet[d] || p.TypesInfo == nil {
				continue
			}
			used++
			if len(p.Errors) > 0 {
				warns = append(warns, fmt.Sprintf("calls: %s has type errors: %s", d, p.Errors[0].Msg))
			}
			for _, f := range p.Syntax {
				ast.Inspect(f, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					var id *ast.Ident
					switch fn := call.Fun.(type) {
					case *ast.SelectorExpr:
						id = fn.Sel
					case *ast.Ident:
						id = fn
					}
					if id == nil {
						return true
					}
					fn, ok := p.TypesInfo.Uses[id].(*types.Func)
					if !ok || fn.Pkg() == nil {
						return true
					}
					target := moduleDirIn(mods, fn.Pkg().Path())
					if target == "" || target == d || !dirSet[target] {
						return true
					}
					if edges[d] == nil {
						edges[d] = map[string]string{}
					}
					if cur, had := edges[d][target]; !had || fn.Name() < cur {
						edges[d][target] = fn.Name()
					}
					return true
				})
			}
		}
		if used == before {
			warns = append(warns, "calls: no package of module "+m.Dir+" could be loaded")
		}
	}
	if used == 0 {
		if firstErr != nil && len(mods) == 1 {
			return nil, nil, fmt.Errorf("type-checked call finder: %w", firstErr)
		}
		return nil, nil, errors.New("type-checked call finder: no package of the module could be loaded")
	}
	sort.Strings(warns)
	return edges, warns, nil
}

// GenerateDocsCallgraph is GenerateDocs with the call finder chosen the way
// `docs gen` chooses it. requested is "types" (always the type-checked
// finder), "syntactic", or "" (the default finder, except that the
// type-checked one runs when the automatic run is on and due). A failed
// type-checked run falls back to the default finder, says why on stdout and
// counts as a run for the window.
func GenerateDocsCallgraph(repoRoot string, slugs []string, requested string, now time.Time, stdout io.Writer, opts ...DocsOption) (DocsOutput, error) {
	auto, window, err := CallgraphSettings(repoRoot)
	if err != nil {
		return DocsOutput{}, err
	}
	finder := SyntacticFinder
	switch requested {
	case "types":
		finder = TypesFinder
	case "syntactic":
	case "":
		if auto {
			st, _, lerr := LoadDocsState(repoRoot)
			if lerr != nil {
				fmt.Fprintf(stdout, "docs: warning: could not read the docs state (%v); treating the type-checked finder as never run\n", lerr)
				st = DocsState{}
			}
			if due, _ := TypesDue(st, window, now); due {
				finder = TypesFinder
			}
		}
	default:
		return DocsOutput{}, fmt.Errorf("docs gen: --callgraph wants types or syntactic, not %q", requested)
	}
	out, err := GenerateDocsWith(repoRoot, slugs, finder, opts...)
	if finder.Name != CallFinderTypes {
		return out, err
	}
	if err != nil {
		fmt.Fprintf(stdout, "docs: the type-checked call finder failed (%v); used the syntactic one\n", err)
		if rerr := RecordTypesRun(repoRoot, false, now); rerr != nil {
			fmt.Fprintf(stdout, "docs: warning: could not record the run: %v\n", rerr)
		}
		return GenerateDocsWith(repoRoot, slugs, SyntacticFinder, opts...)
	}
	if rerr := RecordTypesRun(repoRoot, true, now); rerr != nil {
		fmt.Fprintf(stdout, "docs: warning: could not record the run: %v\n", rerr)
	}
	return out, nil
}
