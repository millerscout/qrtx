package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Hand-written diagram specs live with the change they describe, in
// sdd/changes/<slug>/diagrams/*.json (or the archived copy of the change).

// handSpecDir is the folder of a change that holds its hand-written specs.
const handSpecDir = "diagrams"

// HandSpec is one hand-written spec and the repository-relative file it came
// from.
type HandSpec struct {
	File string
	Spec DocSpec
}

// findChangeDir returns the folder of a change: under sdd/changes or, once
// archived, the newest archived copy.
func findChangeDir(repoRoot, slug string) (string, error) {
	dir := changeDir(repoRoot, slug)
	if _, err := os.Stat(dir); err == nil {
		return dir, nil
	}
	all, _ := filepath.Glob(filepath.Join(changesRoot(repoRoot), archiveDirName, "*-"+slug))
	var matches []string
	for _, m := range all {
		if archivedNameRE.MatchString(filepath.Base(m)) && archivedNameRE.ReplaceAllString(filepath.Base(m), "") == slug {
			matches = append(matches, m)
		}
	}
	if len(matches) == 0 {
		return "", os.ErrNotExist
	}
	sort.Strings(matches)
	return matches[len(matches)-1], nil
}

// IsHandSpecPath reports whether path is a JSON file inside a diagrams folder,
// which is checked against the hand-written limits.
func IsHandSpecPath(path string) bool {
	return filepath.Base(filepath.Dir(path)) == handSpecDir && strings.HasSuffix(path, ".json")
}

// LoadHandSpecs reads, parses and lints every diagrams/*.json of a change, in
// file name order. A change with no such folder has no specs and no error. Every
// problem is reported, each starting with the file it is in; the specs are
// returned only when there is none.
func LoadHandSpecs(repoRoot, slug string) ([]HandSpec, error) {
	dir, err := findChangeDir(repoRoot, slug)
	if err != nil {
		return nil, nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, handSpecDir, "*.json"))
	sort.Strings(files)
	var out []HandSpec
	var problems []string
	ids := map[string]string{}
	for _, f := range files {
		rel, rerr := filepath.Rel(repoRoot, f)
		if rerr != nil {
			rel = f
		}
		rel = filepath.ToSlash(rel)
		raw, err := os.ReadFile(f)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		spec, err := ParseSpec(raw)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		for _, p := range LintSpecLimits(spec, MaxHandSpecNodes, MaxHandSpecFlows) {
			problems = append(problems, fmt.Sprintf("%s: %s", rel, p))
		}
		if !specIDRE.MatchString(spec.ID) {
			problems = append(problems, fmt.Sprintf("%s: spec id %q must be snake_case", rel, spec.ID))
		} else if first, dup := ids[spec.ID]; dup {
			problems = append(problems, fmt.Sprintf("%s: spec id %q is already used by %s", rel, spec.ID, first))
		}
		ids[spec.ID] = rel
		out = append(out, HandSpec{File: rel, Spec: spec})
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return out, nil
}
