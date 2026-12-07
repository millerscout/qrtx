package qrtx

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// goModule is one Go module of the repository: its directory relative to the
// repository root ("." for the root) and the module path of its go.mod.
type goModule struct {
	Dir  string
	Path string
}

// findGoModules lists the Go modules `docs gen` reads. A go.mod at the root
// wins: it is the only module, as before. Without one, every go.mod below the
// root is a module, except under dot directories, vendor, node_modules and
// testdata. Modules are sorted by directory; a module path declared twice is
// kept once (the first directory) with a warning.
func findGoModules(repoRoot string) ([]goModule, []string) {
	if _, err := os.Stat(filepath.Join(repoRoot, "go.mod")); err == nil {
		if p := goModulePath(repoRoot); p != "" {
			return []goModule{{Dir: ".", Path: p}}, nil
		}
		return nil, nil
	}
	var found []goModule
	_ = filepath.WalkDir(repoRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			n := d.Name()
			if p != repoRoot && (strings.HasPrefix(n, ".") || n == "vendor" || n == "node_modules" || n == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "go.mod" {
			return nil
		}
		dir := filepath.Dir(p)
		mp := goModulePath(dir)
		if mp == "" {
			return nil
		}
		rel, _ := filepath.Rel(repoRoot, dir)
		found = append(found, goModule{Dir: filepath.ToSlash(rel), Path: mp})
		return nil
	})
	sort.Slice(found, func(i, j int) bool { return found[i].Dir < found[j].Dir })
	var mods []goModule
	var warns []string
	first := map[string]string{}
	for _, m := range found {
		if prev, dup := first[m.Path]; dup {
			warns = append(warns, "modules: "+m.Dir+" declares module "+m.Path+", which "+prev+" already declares; "+m.Dir+" is skipped")
			continue
		}
		first[m.Path] = m.Dir
		mods = append(mods, m)
	}
	return mods, warns
}

// moduleDirIn returns the repository-relative dir of an import path that lies
// in one of mods (the module with the longest matching path wins), or "".
func moduleDirIn(mods []goModule, imp string) string {
	best, rest := -1, ""
	for i, m := range mods {
		var r string
		switch {
		case m.Path == "":
			continue
		case imp == m.Path:
		case strings.HasPrefix(imp, m.Path+"/"):
			r = strings.TrimPrefix(imp, m.Path+"/")
		default:
			continue
		}
		if best < 0 || len(m.Path) > len(mods[best].Path) {
			best, rest = i, r
		}
	}
	if best < 0 {
		return ""
	}
	return path.Join(mods[best].Dir, rest)
}

// inModules reports whether dir lies in the directory of one of mods.
func inModules(mods []goModule, dir string) bool {
	for _, m := range mods {
		if m.Dir == "." || dir == m.Dir || strings.HasPrefix(dir, m.Dir+"/") {
			return true
		}
	}
	return false
}
