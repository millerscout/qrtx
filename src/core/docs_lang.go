package qrtx

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// The architecture view reads Go through go/parser and the call finders. Other
// languages are read from their imports alone, with regular expressions and
// project files, so a build without cgo (no tree-sitter) reads them the same:
// C# by project and namespace, JS/TS by package.json, Python by directory,
// Rust by crate. A language that is a small part of the repository is left out.

// LangScanner reads the packages of one language family from the source files
// of that family (repository-relative, slash-separated). Each package it
// returns has Lang set and the in-repo package directories it imports.
type LangScanner interface {
	Name() string
	// Classify says whether a file name is a source file of the language, or
	// a project file that groups sources (a .csproj, a package.json).
	Classify(name string) (source, project bool)
	// Scan reads the source and project files it was given, sorted.
	Scan(repoRoot string, files []string) []GoPackage
}

// langScanners are the scanners run after Go. Go itself is read by
// scanGoPackages.
var langScanners = []LangScanner{csharpScanner{}, jsScanner{}, pyScanner{}, rustScanner{}}

// langBuildDirs are directories of generated or built output that the
// non-Go scanners never enter.
var langBuildDirs = map[string]bool{"bin": true, "obj": true, "dist": true, "target": true, ".next": true, "__pycache__": true, "site-packages": true}

// minorLang is the share of the code files below which a language is left out
// of the architecture: it is tooling beside the real system. The count is also
// at least minorFiles.
const (
	minorShare = 10 // percent
	minorFiles = 3
)

// scanOtherLangs reads every non-Go language that is a real part of the
// repository. It returns the packages, a warning naming the languages left out
// as minor, and no error: an unreadable file only costs its edges.
func scanOtherLangs(repoRoot string, excl excludeMatcher) ([]GoPackage, []string) {
	byLang := map[string][]string{}
	counts := map[string]int{}
	_ = filepath.WalkDir(repoRoot, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		n := d.Name()
		if d.IsDir() {
			if p == repoRoot {
				return nil
			}
			if strings.HasPrefix(n, ".") || docsSkipNames[n] || langBuildDirs[n] {
				return filepath.SkipDir
			}
			if rel, rerr := filepath.Rel(repoRoot, p); rerr == nil && excl.match(filepath.ToSlash(rel)) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(repoRoot, p)
		if rerr != nil || excl.match(filepath.ToSlash(rel)) {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if strings.EqualFold(filepath.Ext(n), ".go") {
			if !strings.HasSuffix(n, "_test.go") {
				counts["go"]++
			}
			return nil
		}
		for _, s := range langScanners {
			src, proj := s.Classify(n)
			if src {
				counts[s.Name()]++
			}
			if src || proj {
				byLang[s.Name()] = append(byLang[s.Name()], rel)
			}
		}
		return nil
	})
	total := 0
	for _, c := range counts {
		total += c
	}
	var out []GoPackage
	var left []string
	for _, s := range langScanners {
		c := counts[s.Name()]
		if c == 0 {
			continue
		}
		if c < minorFiles || c*100 < total*minorShare {
			left = append(left, fmt.Sprintf("%s (%d of %d code files)", s.Name(), c, total))
			continue
		}
		files := byLang[s.Name()]
		sort.Strings(files)
		out = append(out, s.Scan(repoRoot, files)...)
	}
	var warns []string
	if len(left) > 0 {
		warns = append(warns, "languages: left out as a small part of the repository: "+strings.Join(left, ", ")+"; the architecture view reads the others")
	}
	return out, warns
}

// readLangFile reads a source file for its imports, at most 1 MiB of it.
func readLangFile(repoRoot, rel string) string {
	f, err := os.Open(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 1<<20)
	n, _ := f.Read(buf)
	return string(buf[:n])
}

// ownerOf is the deepest directory of owners that holds p (p itself counts),
// or "" when none does. "." owns everything.
func ownerOf(owners map[string]bool, p string) string {
	for d := path.Clean(p); ; {
		if owners[d] {
			return d
		}
		if d == "." || d == "/" || d == "" {
			return ""
		}
		d = path.Dir(d)
	}
}

// finishPackages turns the package set and its import sets into sorted
// GoPackage values with no self-import and no import of an unknown package.
func finishPackages(lang string, pkgs map[string]map[string]bool) []GoPackage {
	dirs := make([]string, 0, len(pkgs))
	for d := range pkgs {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	out := make([]GoPackage, 0, len(dirs))
	for _, d := range dirs {
		var imps []string
		for t := range pkgs[d] {
			if t != d {
				if _, ok := pkgs[t]; ok {
					imps = append(imps, t)
				}
			}
		}
		sort.Strings(imps)
		out = append(out, GoPackage{Dir: d, Imports: imps, Lang: lang})
	}
	return out
}
