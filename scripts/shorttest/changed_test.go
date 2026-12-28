package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tests is a test file of package pkg that declares names.
func tests(pkg string, names ...string) string {
	body := "package " + pkg + "\n\nimport \"testing\"\n\n"
	for _, n := range names {
		body += "func " + n + "(t *testing.T) {}\n"
	}
	return body
}

// repo is a committed module with a split package ./big, a small package
// ./small that embeds a document, and an origin/main at that commit.
func repo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":                  "module example.com/m\n\ngo 1.24\n",
		"big/sync.go":             "package big\n",
		"big/sync_daemon.go":      "package big\n",
		"big/bare.go":             "package big\n",
		"big/sync_test.go":        tests("big", "TestSync") + "func TestMain(m *testing.M) { m.Run() }\nfunc Testify() {}\n",
		"big/sync_claim_test.go":  tests("big", "TestSyncClaim"),
		"big/sync_daemon_test.go": tests("big", "TestSyncDaemon"),
		"big/helper_test.go":      "package big\n",
		"big/docs/note.md":        "note\n",
		"small/small.go":          "package small\n\nimport _ \"embed\"\n\n//go:embed skill/SKILL.md\nvar Skill string\n",
		"small/small_test.go":     tests("small", "TestSmall"),
		"small/skill/SKILL.md":    "skill\n",
		"small/testdata/x/x.go":   "package x\n",
		"idle/idle.go":            "package idle\n",
		"idle/idle_test.go":       tests("idle", "TestIdle"),
		"e2e/e2e_test.go":         "//go:build e2e\n\n" + tests("e2e", "TestEnd"),
		"README.md":               "readme\n",
		"sdd/plan.md":             "plan\n",
	} {
		put(t, root, name, body)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "."},
		{"commit", "-q", "-m", "base"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"},
		{"checkout", "-q", "-b", "work"},
	} {
		gitIn(t, root, args...)
	}
	return root
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL="+os.DevNull)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func selected(t *testing.T, root string) selection {
	t.Helper()
	t.Setenv("GOFLAGS", "")
	files, err := changedFiles(context.Background(), root, "origin/main")
	if err != nil {
		t.Fatal(err)
	}
	s, err := selectTests(context.Background(), root, files, []string{"./big"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func runNames(s selection) []string {
	var out []string
	for _, r := range s.runs {
		out = append(out, r.names...)
	}
	return out
}

func wantLeft(t *testing.T, s selection, file string) {
	t.Helper()
	if !slices.ContainsFunc(s.left, func(l string) bool { return strings.HasPrefix(l, file+" (") }) {
		t.Errorf("%s is not left to CI: %q", file, s.left)
	}
}

// faster-test-suite S1: a source selects its own test files, committed or not.
func TestChangedSource(t *testing.T) {
	for _, how := range []string{"committed", "staged", "unstaged", "deleted"} {
		t.Run(how, func(t *testing.T) {
			root := repo(t)
			if how == "deleted" {
				if err := os.Remove(filepath.Join(root, "big", "sync.go")); err != nil {
					t.Fatal(err)
				}
			} else {
				put(t, root, "big/sync.go", "package big\n\n// changed\n")
			}
			if how == "staged" || how == "committed" {
				gitIn(t, root, "add", ".")
			}
			if how == "committed" {
				gitIn(t, root, "commit", "-q", "-m", "c")
			}
			s := selected(t, root)
			if got, want := runNames(s), []string{"TestSync", "TestSyncClaim"}; !slices.Equal(got, want) || s.whole != nil {
				t.Errorf("run %v, whole %v; want %v", got, s.whole, want)
			}
		})
	}
}

// S2: a test file selects its own tests only; an untracked one counts.
func TestChangedTestFile(t *testing.T) {
	root := repo(t)
	put(t, root, "big/sync_new_test.go", tests("big", "TestSyncNew"))
	if got := runNames(selected(t, root)); !slices.Equal(got, []string{"TestSyncNew"}) {
		t.Errorf("run %v", got)
	}
}

// S3: a small package runs whole and the unchanged ones do not run.
func TestChangedSmallPackage(t *testing.T) {
	root := repo(t)
	put(t, root, "small/small_test.go", tests("small", "TestSmall", "TestMore"))
	s := selected(t, root)
	if !slices.Equal(s.whole, []string{"./small"}) || s.runs != nil || s.left != nil {
		t.Errorf("%+v", s)
	}
}

// S4: documents and plans test nothing.
func TestChangedNothing(t *testing.T) {
	for _, file := range []string{"", "README.md", "sdd/plan.md", "big/docs/note.md"} {
		root := repo(t)
		if file != "" {
			put(t, root, file, "changed\n")
		}
		var out bytes.Buffer
		if err := check(context.Background(), &out, root, options{base: "origin/main", split: []string{"./big"}}); err != nil || out.String() != "nothing to test\n" {
			t.Errorf("%q: %v\n%s", file, err, out.String())
		}
	}
}

// S7: what yields no test is listed, and no empty -run is issued.
func TestChangedLeftToCI(t *testing.T) {
	root := repo(t)
	other := "windows"
	if runtime.GOOS == "windows" {
		other = "linux"
	}
	put(t, root, "go.mod", "module example.com/m\n\ngo 1.24\n\n// changed\n")
	put(t, root, "big/bare.go", "package big\n\n// changed\n")
	put(t, root, "big/helper_test.go", "package big\n\n// changed\n")
	put(t, root, "big/sync_"+other+".go", "package big\n")
	put(t, root, "e2e/e2e_test.go", "//go:build e2e\n\n"+tests("e2e", "TestEnd", "TestTwo"))
	s := selected(t, root)
	for _, f := range []string{"go.mod", "big/bare.go", "big/helper_test.go", "big/sync_" + other + ".go", "e2e/e2e_test.go"} {
		wantLeft(t, s, f)
	}
	if len(s.commands()) != 0 {
		t.Errorf("commands %v", s.commands())
	}
}

// S13: an embedded file and testdata run the owning package.
func TestChangedEmbeddedAndTestdata(t *testing.T) {
	for _, file := range []string{"small/skill/SKILL.md", "small/testdata/x/x.go"} {
		root := repo(t)
		put(t, root, file, "package x\n\n// changed\n")
		if s := selected(t, root); !slices.Equal(s.commands()[0], []string{"test", "-short", "-p", "2", "./small"}) {
			t.Errorf("%s: %+v", file, s)
		}
	}
	root := repo(t)
	put(t, root, "big/testdata/in.json", "{}\n")
	s := selected(t, root)
	wantLeft(t, s, "big/testdata/in.json")
	if len(s.commands()) != 0 {
		t.Errorf("commands %v", s.commands())
	}
}

// S8: over the limit only the changed test files run, and a package that still
// does not fit fails the check.
func TestChangedLimit(t *testing.T) {
	many := func(prefix string) []string {
		var out []string
		for i := range maxSelected + 1 {
			out = append(out, fmt.Sprintf("%s%d", prefix, i))
		}
		return out
	}
	root := repo(t)
	put(t, root, "big/sync_many_test.go", tests("big", many("TestMany")...))
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "many")
	gitIn(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	put(t, root, "big/sync.go", "package big\n\n// changed\n")
	put(t, root, "big/sync_daemon_test.go", tests("big", "TestSyncDaemon", "TestSecond"))
	s := selected(t, root)
	if got := runNames(s); !slices.Equal(got, []string{"TestSecond", "TestSyncDaemon"}) || s.over != nil {
		t.Errorf("run %v, over %v", got, s.over)
	}

	put(t, root, "big/sync_many_test.go", tests("big", many("TestOther")...))
	var out bytes.Buffer
	err := check(context.Background(), &out, root, options{base: "origin/main", split: []string{"./big"}})
	if err == nil || !strings.Contains(err.Error(), "not run") || strings.Contains(out.String(), "testing ./big") {
		t.Errorf("%v\n%s", err, out.String())
	}
}

// S1, S5, S9, S14: the printed commands, the caps, a failure and a pass.
func TestChangedRun(t *testing.T) {
	root := repo(t)
	t.Setenv("GOFLAGS", "")
	o := options{base: "origin/main", split: []string{"./big"}}
	put(t, root, "big/sync.go", "package big\n\n// changed\n")
	put(t, root, "small/small_test.go", "package small\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestCaps(t *testing.T) {\n\tif !testing.Short() || os.Getenv(\"GOMAXPROCS\") != \"2\" {\n\t\tt.Fatal(\"not capped\")\n\t}\n}\n")

	var dry bytes.Buffer
	o.dry = true
	if err := check(context.Background(), &dry, root, o); err != nil {
		t.Fatal(err)
	}
	want := "go test -short -p 2 ./small\ngo test -short -p 2 -run '^(TestSync|TestSyncClaim)$' ./big\n"
	if dry.String() != want {
		t.Errorf("printed\n%swant\n%s", dry.String(), want)
	}

	var out bytes.Buffer
	o.dry = false
	err := check(context.Background(), &out, root, o)
	if err != nil || !strings.HasSuffix(strings.TrimSpace(out.String()), "the rest is left to CI") || !strings.Contains(out.String(), "-short") {
		t.Errorf("%v\n%s", err, out.String())
	}

	for name, body := range map[string]string{
		"failing":          "func TestBad(t *testing.T) { t.Fatal(\"own message\") }\n",
		"does not compile": "func TestBad(t *testing.T) { own_message() }\n",
	} {
		put(t, root, "small/small_test.go", "package small\n\nimport \"testing\"\n\n"+body)
		out.Reset()
		err := check(context.Background(), &out, root, o)
		if err == nil || !strings.Contains(err.Error(), "failed") || !strings.Contains(out.String(), "own") || strings.Contains(out.String(), "passed:") {
			t.Errorf("%s: %v\n%s", name, err, out.String())
		}
	}
}

// S6: a second run waits for the lock, and gets it when the holder is gone.
func TestChangedLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no lock on Windows")
	}
	path := filepath.Join(t.TempDir(), "qrtx", "shorttest.lock")
	held, err := lockRun(context.Background(), &bytes.Buffer{}, path)
	if err != nil {
		t.Fatal(err)
	}
	// A child that inherited the file keeps the lock after its parent let go,
	// as a test keeps it when shorttest is killed.
	child := exec.Command("sleep", "2")
	child.ExtraFiles = []*os.File{held}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill() }()
	_ = held.Close()

	var out bytes.Buffer
	start := time.Now()
	second, err := lockRun(context.Background(), &out, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if !strings.Contains(out.String(), "waiting") || time.Since(start) < time.Second {
		t.Errorf("did not wait: %v %q", time.Since(start), out.String())
	}
	_ = child.Wait()
}
