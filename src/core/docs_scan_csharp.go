package qrtx

import (
	"path"
	"regexp"
	"strings"
)

// The C# scanner: a package is the directory of a .csproj, and a .cs file
// belongs to the deepest project above it (a .cs file under no project is a
// package of its own directory). An edge is a ProjectReference between two
// projects, or a `using` of a namespace another package declares.

var (
	csNamespaceRE = regexp.MustCompile(`(?m)^\s*namespace\s+([A-Za-z_][\w.]*)`)
	csUsingRE     = regexp.MustCompile(`(?m)^\s*(?:global\s+)?using\s+(?:static\s+)?([A-Za-z_][\w.]*)\s*;`)
	csProjRefRE   = regexp.MustCompile(`<ProjectReference\s+[^>]*?Include\s*=\s*"([^"]+)"`)
)

type csharpScanner struct{}

func (csharpScanner) Name() string { return "csharp" }

func (csharpScanner) Classify(name string) (source, project bool) {
	switch {
	case strings.HasSuffix(name, ".cs") && !strings.HasSuffix(name, ".g.cs") && !strings.HasSuffix(name, ".Designer.cs"):
		return true, false
	case strings.HasSuffix(name, ".csproj"):
		return false, true
	}
	return false, false
}

func (csharpScanner) Scan(repoRoot string, files []string) []GoPackage {
	projects := map[string]bool{} // dirs of .csproj files
	var projFiles, srcFiles []string
	for _, f := range files {
		if strings.HasSuffix(f, ".csproj") {
			projects[path.Dir(f)] = true
			projFiles = append(projFiles, f)
		} else {
			srcFiles = append(srcFiles, f)
		}
	}
	pkgs := map[string]map[string]bool{}
	for d := range projects {
		pkgs[d] = map[string]bool{}
	}
	owner := map[string]string{} // source file to its package dir
	for _, f := range srcFiles {
		o := ownerOf(projects, path.Dir(f))
		if o == "" {
			o = path.Dir(f)
		}
		if pkgs[o] == nil {
			pkgs[o] = map[string]bool{}
		}
		owner[f] = o
	}
	// namespaces: which package declares each one
	nsOwner := map[string]string{}
	text := map[string]string{}
	for _, f := range srcFiles {
		text[f] = readLangFile(repoRoot, f)
		for _, m := range csNamespaceRE.FindAllStringSubmatch(text[f], -1) {
			if cur, ok := nsOwner[m[1]]; !ok || owner[f] < cur {
				nsOwner[m[1]] = owner[f]
			}
		}
	}
	for _, f := range srcFiles {
		for _, m := range csUsingRE.FindAllStringSubmatch(text[f], -1) {
			for ns := m[1]; ns != ""; {
				if o, ok := nsOwner[ns]; ok {
					pkgs[owner[f]][o] = true
					break
				}
				i := strings.LastIndex(ns, ".")
				if i < 0 {
					break
				}
				ns = ns[:i]
			}
		}
	}
	for _, pf := range projFiles {
		dir := path.Dir(pf)
		for _, m := range csProjRefRE.FindAllStringSubmatch(readLangFile(repoRoot, pf), -1) {
			ref := path.Clean(path.Join(dir, strings.ReplaceAll(m[1], `\`, "/")))
			pkgs[dir][path.Dir(ref)] = true
		}
	}
	return finishPackages("csharp", pkgs)
}
