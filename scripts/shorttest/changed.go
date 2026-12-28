package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxSelected is the most tests of one split package a changed run selects.
const maxSelected = 300

// selection is what a changed run tests and what it leaves to CI.
type selection struct {
	whole []string   // packages to test whole
	runs  []splitRun // split packages, with the tests of each
	left  []string   // "file (reason)"
	over  []string   // split packages the size limit keeps from running
}

type splitRun struct {
	pkg   string
	names []string
}

// listed is what `go list` says of one package.
type listed struct {
	Dir                                               string
	GoFiles, CgoFiles, TestGoFiles, XTestGoFiles      []string
	EmbedFiles, TestEmbedFiles, XTestEmbedFiles       []string
	IgnoredGoFiles, IgnoredOtherFiles, CFiles, SFiles []string
}

// changedFiles are the files below root that differ from the merge base of
// base and HEAD: committed, staged, unstaged, deleted and untracked ones.
func changedFiles(ctx context.Context, root, base string) ([]string, error) {
	git := func(args ...string) (string, error) {
		cmd := command(ctx, root, "git", args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, stderr.String())
		}
		return string(out), nil
	}
	fork, err := git("merge-base", base, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("no common commit with %s (pass -base): %w", base, err)
	}
	diff, err := git("diff", "-z", "--name-only", "--no-renames", "--relative", strings.TrimSpace(fork))
	if err != nil {
		return nil, err
	}
	untracked, err := git("ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	files := strings.FieldsFunc(diff+untracked, func(r rune) bool { return r == 0 })
	slices.Sort(files)
	return slices.Compact(files), nil
}

// listPackages returns the packages of the module at root by folder, relative
// to it and with slashes.
func listPackages(ctx context.Context, root string) (map[string]listed, error) {
	cmd := command(ctx, root, "go", "list", "-e", "-json", "./...")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}
	if root, err = filepath.Abs(root); err != nil {
		return nil, err
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return nil, err
	}
	pkgs := map[string]listed{}
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p listed
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		dir, err := filepath.EvalSymlinks(p.Dir)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			return nil, err
		}
		pkgs[filepath.ToSlash(rel)] = p
	}
}

// pattern of a package folder, as `go test` takes it.
func pkgArg(dir string) string {
	if dir == "." {
		return "."
	}
	return "./" + dir
}

// selectTests maps the changed files to the tests to run. split names the
// packages, as folders such as "./src/core", that never run whole.
func selectTests(ctx context.Context, root string, files, split []string) (selection, error) {
	var s selection
	pkgs, err := listPackages(ctx, root)
	if err != nil {
		return s, err
	}
	big := map[string]bool{}
	for _, p := range split {
		big[path.Clean(p)] = true
	}
	embedded := map[string][]string{} // file to the folders that embed it
	ignored := map[string]bool{}
	for dir, p := range pkgs {
		for _, f := range slices.Concat(p.EmbedFiles, p.TestEmbedFiles, p.XTestEmbedFiles) {
			embedded[path.Join(dir, f)] = append(embedded[path.Join(dir, f)], dir)
		}
		for _, f := range p.IgnoredGoFiles {
			ignored[path.Join(dir, f)] = true
		}
	}

	whole := map[string]bool{}
	changed := map[string][]string{} // split package folder to its changed Go files
	leave := func(file, why string) { s.left = append(s.left, file+" ("+why+")") }
	// owned tests a small package whole for a file of its own that is not Go.
	owned := func(file, dir string) {
		if big[dir] {
			leave(file, "used by "+pkgArg(dir)+", which never runs whole")
		} else {
			whole[dir] = true
		}
	}
	for _, f := range files {
		if owners, ok := embedded[f]; ok {
			for _, dir := range owners {
				owned(f, dir)
			}
			continue
		}
		dir := path.Dir(f)
		p, isPkg := pkgs[dir]
		if parts := strings.Split(f, "/"); slices.Contains(parts[:len(parts)-1], "testdata") {
			owner := path.Join(".", path.Join(parts[:slices.Index(parts, "testdata")]...))
			if _, ok := pkgs[owner]; ok {
				owned(f, owner)
			} else {
				leave(f, "no package owns it")
			}
			continue
		}
		switch {
		case strings.HasSuffix(f, ".go") && ignored[f]:
			leave(f, "excluded by build constraints")
		case strings.HasSuffix(f, ".go") && !isPkg:
			leave(f, "no package here builds it")
		case strings.HasSuffix(f, ".go") && big[dir]:
			changed[dir] = append(changed[dir], f)
		case strings.HasSuffix(f, ".go") && len(p.TestGoFiles)+len(p.XTestGoFiles) == 0:
			leave(f, "its package has no tests")
		case strings.HasSuffix(f, ".go"):
			whole[dir] = true
		case strings.HasPrefix(f, "sdd/"), strings.HasSuffix(f, ".md") && !isPkg:
			// Plans and documents: no test reads them.
		default:
			leave(f, "no package maps to it")
		}
	}

	for _, dir := range slices.Sorted(maps.Keys(changed)) {
		if err := s.selectSplit(root, dir, pkgs[dir], changed[dir]); err != nil {
			return s, err
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(whole)) {
		s.whole = append(s.whole, pkgArg(dir))
	}
	return s, nil
}

// selectSplit picks tests of one split package by file name: those of its
// changed test files, and those of the test files named after its changed
// sources.
func (s *selection) selectSplit(root, dir string, p listed, files []string) error {
	stem := func(f string) string {
		return strings.TrimSuffix(strings.TrimSuffix(path.Base(f), ".go"), "_test")
	}
	sources := map[string]bool{}
	for _, f := range slices.Concat(p.GoFiles, p.CgoFiles, p.IgnoredGoFiles, files) {
		if !strings.HasSuffix(f, "_test.go") {
			sources[stem(f)] = true
		}
	}
	// The longest source stem that a test file's name starts with owns it.
	owner := func(test string) (best string) {
		name := stem(test)
		for src := range sources {
			if (name == src || strings.HasPrefix(name, src+"_")) && len(src) > len(best) {
				best = src
			}
		}
		return best
	}
	tests := slices.Concat(p.TestGoFiles, p.XTestGoFiles)
	names := map[string][]string{}
	namesOf := func(test string) ([]string, error) {
		if n, ok := names[test]; ok {
			return n, nil
		}
		n, err := testNames(filepath.Join(root, filepath.FromSlash(dir), test))
		names[test] = n
		return n, err
	}

	var fromTests, all []string
	for _, f := range files {
		base := path.Base(f)
		var from []string
		if strings.HasSuffix(base, "_test.go") {
			if slices.Contains(tests, base) {
				from = []string{base}
			}
		} else {
			for _, t := range tests {
				if owner(t) == stem(base) {
					from = append(from, t)
				}
			}
		}
		found := 0
		for _, t := range from {
			n, err := namesOf(t)
			if err != nil {
				return err
			}
			found += len(n)
			all = append(all, n...)
			if strings.HasSuffix(base, "_test.go") {
				fromTests = append(fromTests, n...)
			}
		}
		if found == 0 {
			s.left = append(s.left, f+" (no test selected for it by name)")
		}
	}
	unique := func(n []string) []string { slices.Sort(n); return slices.Compact(n) }
	all, fromTests = unique(all), unique(fromTests)
	if len(all) > maxSelected {
		s.left = append(s.left, fmt.Sprintf("%s (%d tests selected, over %d: only those of changed test files run)", pkgArg(dir), len(all), maxSelected))
		if len(fromTests) == 0 || len(fromTests) > maxSelected {
			s.over = append(s.over, pkgArg(dir))
			return nil
		}
		all = fromTests
	}
	if len(all) > 0 {
		s.runs = append(s.runs, splitRun{pkg: pkgArg(dir), names: all})
	}
	return nil
}

// testNames are the tests, examples and fuzz targets declared in a test file.
func testNames(file string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && isTest(fn.Name.Name) {
			names = append(names, fn.Name.Name)
		}
	}
	return names, nil
}

// isTest is go test's rule: the prefix is not followed by a lower-case letter.
func isTest(name string) bool {
	for _, prefix := range []string{"Test", "Example", "Fuzz"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok && name != "TestMain" {
			r, _ := utf8.DecodeRuneInString(rest)
			return rest == "" || !unicode.IsLower(r)
		}
	}
	return false
}

// commands are the `go test` arguments of the selection, in the order they run.
func (s selection) commands() [][]string {
	base := []string{"test", "-short", "-p", "2"}
	var out [][]string
	if len(s.whole) > 0 {
		out = append(out, slices.Concat(base, s.whole))
	}
	for _, r := range s.runs {
		out = append(out, slices.Concat(base, []string{"-run", pattern(r.names), r.pkg}))
	}
	return out
}
