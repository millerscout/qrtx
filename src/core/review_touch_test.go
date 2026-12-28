package qrtx

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

// S6: every index once, never more workers than GOMAXPROCS, and a return only after the last call.
func TestParallelEach(t *testing.T) {
	for _, n := range []int{0, 1, 2, 1000} {
		hits := make([]int32, n)
		var cur, peak atomic.Int32
		parallelEach(n, func(i int) {
			c := cur.Add(1)
			for {
				p := peak.Load()
				if c <= p || peak.CompareAndSwap(p, c) {
					break
				}
			}
			atomic.AddInt32(&hits[i], 1)
			cur.Add(-1)
		})
		for i, h := range hits {
			if h != 1 {
				t.Fatalf("n=%d: index %d called %d times", n, i, h)
			}
		}
		if int(peak.Load()) > runtime.GOMAXPROCS(0) {
			t.Fatalf("n=%d: %d calls at once, GOMAXPROCS is %d", n, peak.Load(), runtime.GOMAXPROCS(0))
		}
		if cur.Load() != 0 {
			t.Fatalf("n=%d: returned with %d calls running", n, cur.Load())
		}
	}
}

// loadSourcesSequential is loadSources as it was: one file at a time.
func loadSourcesSequential(repoRoot string) []sourceFile {
	var out []sourceFile
	_ = filepath.WalkDir(repoRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != repoRoot && (touchSkip[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !touchExts[filepath.Ext(p)] || generatedBundleRE.MatchString(d.Name()) {
			return nil
		}
		if info, err := d.Info(); err != nil || info.Size() > touchMaxFileSize {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(repoRoot, p)
		rel = filepath.ToSlash(rel)
		out = append(out, sourceFile{path: rel, lines: strings.Split(string(b), "\n"), test: isTestSource(rel)})
		return nil
	})
	return out
}

// goDefsSequential is goDefs as it was: each file parsed from disk, one at a time.
func goDefsSequential(repoRoot string, srcs []sourceFile) map[string][]codeDef {
	out := map[string][]codeDef{}
	for _, s := range srcs {
		if s.test || !strings.HasSuffix(s.path, ".go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(repoRoot, s.path), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			switch decl := d.(type) {
			case *ast.FuncDecl:
				def := codeDef{name: decl.Name.Name, path: s.path, lang: "go"}
				if decl.Recv != nil && len(decl.Recv.List) == 1 {
					def.recv = recvName(decl.Recv.List[0].Type)
				}
				out[def.name] = append(out[def.name], def)
			case *ast.GenDecl:
				for _, sp := range decl.Specs {
					if ts, ok := sp.(*ast.TypeSpec); ok {
						if _, ok := ts.Type.(*ast.StructType); ok {
							out[ts.Name.Name] = append(out[ts.Name.Name], codeDef{name: ts.Name.Name, path: s.path, isType: true, lang: "go"})
						}
					}
				}
			}
		}
	}
	return out
}

func writeSourceTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// S1, S2: the same list as the sequential walk, an unreadable entry skipped.
func TestLoadSourcesEquivalence(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	got, want := loadSources(repo), loadSourcesSequential(repo)
	if len(want) < 100 {
		t.Fatalf("only %d sources in the repository", len(want))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loadSources differs from the sequential walk (%d against %d files)", len(got), len(want))
	}

	root := writeSourceTree(t, map[string]string{"a/a.go": "package a\n", "c/c.go": "package c\n", "b.py": "x = 1\n"})
	if err := os.MkdirAll(filepath.Join(root, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing.go"), filepath.Join(root, "b", "x.go")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	got, want = loadSources(root), loadSourcesSequential(root)
	if len(want) != 3 {
		t.Fatalf("reference read %d files, want 3 (the dangling link is skipped)", len(want))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("with a dangling link: got %v, want %v", got, want)
	}
}

// S3, S4, S5: the same map as parsing from disk, a bad file costing only itself, and no read of the files.
func TestGoDefsEquivalence(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	srcs := loadSources(repo)
	got, want := goDefs(repo, srcs), goDefsSequential(repo, srcs)
	if len(want) < 100 {
		t.Fatalf("only %d names defined in the repository", len(want))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("goDefs differs from the sequential parse of the repository")
	}

	root := writeSourceTree(t, map[string]string{
		"a/a.go":   "package a\n\ntype T struct{}\n\nfunc (t *T) Run() {}\n\nfunc Same() {}\n",
		"b/bad.go": "package b\n\nfunc Broken( {\n",
		"c/c.go":   "package c\n\nfunc Same() {}\n\ntype U struct{ n int }\n",
	})
	srcs = loadSources(root)
	want = goDefsSequential(root, srcs)
	if _, ok := want["Broken"]; ok || len(want["Same"]) != 2 || len(want["Run"]) != 1 || len(want["U"]) != 1 {
		t.Fatalf("reference is not what the tree should give: %v", want)
	}
	if got = goDefs(root, srcs); !reflect.DeepEqual(got, want) {
		t.Fatalf("with a bad file: got %v, want %v", got, want)
	}
	// S5: the text loadSources holds is enough.
	if err := os.RemoveAll(filepath.Join(root, "a")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "c")); err != nil {
		t.Fatal(err)
	}
	if got = goDefs(root, srcs); !reflect.DeepEqual(got, want) {
		t.Fatalf("after the files were removed: got %v, want %v", got, want)
	}
}
