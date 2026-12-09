package qrtx

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"
)

// The JS/TS, Python and Rust scanners. They read imports with the regular
// expressions of codeindex_lang.go, with no parser, so they give the same
// answer with and without cgo.

// ---- JS and TS: a package is a directory with a package.json ----

type jsScanner struct{}

func (jsScanner) Name() string { return "js" }

func (jsScanner) Classify(name string) (source, project bool) {
	if name == "package.json" {
		return false, true
	}
	if strings.HasSuffix(name, ".d.ts") {
		return false, false
	}
	switch path.Ext(name) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".vue":
		return true, false
	}
	return false, false
}

func (jsScanner) Scan(repoRoot string, files []string) []GoPackage {
	roots := map[string]bool{}
	names := map[string]string{} // package.json "name" to its directory
	var srcFiles []string
	for _, f := range files {
		if path.Base(f) != "package.json" {
			srcFiles = append(srcFiles, f)
			continue
		}
		dir := path.Dir(f)
		roots[dir] = true
		var pj struct {
			Name string `json:"name"`
		}
		if json.Unmarshal([]byte(readLangFile(repoRoot, f)), &pj) == nil && pj.Name != "" {
			names[pj.Name] = dir
		}
	}
	owner := func(f string) string {
		if o := ownerOf(roots, path.Dir(f)); o != "" {
			return o
		}
		if i := strings.Index(f, "/"); i > 0 { // no package.json above: the top-level directory
			return f[:i]
		}
		return "."
	}
	pkgs := map[string]map[string]bool{}
	for d := range roots {
		pkgs[d] = map[string]bool{}
	}
	for _, f := range srcFiles {
		if pkgs[owner(f)] == nil {
			pkgs[owner(f)] = map[string]bool{}
		}
	}
	aliases := loadTSAliases(repoRoot)
	pkgDirs := map[string]bool{}
	for d := range pkgs {
		pkgDirs[d] = true
	}
	hit := func(p string) string { return ownerOf(pkgDirs, p) }
	for _, f := range srcFiles {
		from := owner(f)
		for _, m := range matchLines(jsImportRE, readLangFile(repoRoot, f)) {
			spec, to := m[1], ""
			switch {
			case strings.HasPrefix(spec, "."):
				to = hit(path.Join(path.Dir(f), spec))
			default:
				for a, dir := range aliases {
					if strings.HasPrefix(spec, a) {
						to = hit(path.Clean(dir + strings.TrimPrefix(spec, a)))
						break
					}
				}
				if to == "" {
					for n, dir := range names {
						if spec == n || strings.HasPrefix(spec, n+"/") {
							to = dir
							break
						}
					}
				}
			}
			if to != "" {
				pkgs[from][to] = true
			}
		}
	}
	return finishPackages("js", pkgs)
}

// ---- Python: a package is a directory holding .py files ----

type pyScanner struct{}

func (pyScanner) Name() string { return "py" }

func (pyScanner) Classify(name string) (source, project bool) {
	return strings.HasSuffix(name, ".py"), false
}

func (pyScanner) Scan(repoRoot string, files []string) []GoPackage {
	pkgs := map[string]map[string]bool{}
	for _, f := range files {
		pkgs[path.Dir(f)] = map[string]bool{}
	}
	// a dotted module a.b.c names the directory a/b/c, or a/b, or a, under any
	// source root: the directory whose path ends with it
	byTail := map[string]string{}
	for d := range pkgs {
		parts := strings.Split(d, "/")
		for i := range parts {
			t := strings.Join(parts[i:], "/")
			if cur, ok := byTail[t]; !ok || d < cur {
				byTail[t] = d
			}
		}
	}
	for _, f := range files {
		dir := path.Dir(f)
		for _, line := range strings.Split(readLangFile(repoRoot, f), "\n") {
			m := pyImportRE.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			mod := m[1]
			if mod == "" {
				mod = m[2]
			}
			to := ""
			if strings.HasPrefix(mod, ".") { // relative: each extra dot is one directory up
				rest := strings.TrimLeft(mod, ".")
				base := dir
				for i := 1; i < len(mod)-len(rest); i++ {
					base = path.Dir(base)
				}
				if rest != "" {
					base = path.Join(base, strings.ReplaceAll(rest, ".", "/"))
				}
				if _, ok := pkgs[base]; ok {
					to = base
				}
			} else {
				for cand := strings.ReplaceAll(mod, ".", "/"); cand != "" && cand != "."; cand = path.Dir(cand) {
					if d, ok := byTail[cand]; ok {
						to = d
						break
					}
				}
			}
			if to != "" {
				pkgs[dir][to] = true
			}
		}
	}
	return finishPackages("py", pkgs)
}

// ---- Rust: a package is a crate, a directory with a Cargo.toml ----

type rustScanner struct{}

func (rustScanner) Name() string { return "rust" }

func (rustScanner) Classify(name string) (source, project bool) {
	if name == "Cargo.toml" {
		return false, true
	}
	return strings.HasSuffix(name, ".rs"), false
}

var (
	cargoNameRE = regexp.MustCompile(`(?m)^\s*name\s*=\s*"([^"]+)"`)
	cargoPathRE = regexp.MustCompile(`path\s*=\s*"([^"]+)"`)
)

func (rustScanner) Scan(repoRoot string, files []string) []GoPackage {
	roots := map[string]bool{}
	crates := map[string]string{} // crate name (dashes as underscores) to directory
	var srcFiles, manifests []string
	for _, f := range files {
		if path.Base(f) != "Cargo.toml" {
			srcFiles = append(srcFiles, f)
			continue
		}
		manifests = append(manifests, f)
		dir := path.Dir(f)
		roots[dir] = true
		if m := cargoNameRE.FindStringSubmatch(readLangFile(repoRoot, f)); m != nil {
			crates[strings.ReplaceAll(m[1], "-", "_")] = dir
		}
	}
	pkgs := map[string]map[string]bool{}
	for d := range roots {
		pkgs[d] = map[string]bool{}
	}
	for _, f := range srcFiles {
		if o := ownerOf(roots, path.Dir(f)); o != "" {
			for _, m := range matchLines(rsUseRE, readLangFile(repoRoot, f)) {
				if to, ok := crates[strings.SplitN(m[1], "::", 2)[0]]; ok {
					pkgs[o][to] = true
				}
			}
		}
	}
	for _, mf := range manifests {
		dir := path.Dir(mf)
		for _, m := range cargoPathRE.FindAllStringSubmatch(readLangFile(repoRoot, mf), -1) {
			pkgs[dir][path.Clean(path.Join(dir, m[1]))] = true
		}
	}
	return finishPackages("rust", pkgs)
}

// matchLines runs re on each line of text and returns the matches, because the
// import expressions of codeindex_lang.go anchor with ^ and carry no (?m).
func matchLines(re *regexp.Regexp, text string) [][]string {
	var out [][]string
	for _, line := range strings.Split(text, "\n") {
		if m := re.FindStringSubmatch(line); m != nil {
			out = append(out, m)
		}
	}
	return out
}
