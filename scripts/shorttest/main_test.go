package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// S1: every test, example and fuzz target is in exactly one batch.
func TestBatchesCoverEveryNameOnce(t *testing.T) {
	names := runnable("TestA\nBenchmarkB\nExampleC\nFuzzD\nTestÉchec\nTest_2\nok  \tpkg\t0.1s\n")
	if want := []string{"TestA", "ExampleC", "FuzzD", "TestÉchec", "Test_2"}; !slices.Equal(names, want) {
		t.Fatalf("runnable = %v, want %v", names, want)
	}
	for size := 1; size <= 5; size++ {
		if got := slices.Concat(batches(names, size)...); !slices.Equal(got, names) {
			t.Errorf("size %d: batches hold %v", size, got)
		}
	}
	if got := pattern([]string{"TestA", "TestE"}); got != "^(TestA|TestE)$" {
		t.Errorf("pattern = %s", got)
	}
}

// module writes a small module whose package ./slow is the split one and
// whose test files are given, and returns its root.
func module(t *testing.T, slow, other string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":              "module example.com/m\n\ngo 1.24\n",
		"slow/slow.go":        "package slow\n",
		"slow/slow_test.go":   "package slow\n\nimport (\n\t\"os\"\n\t\"os/exec\"\n\t\"testing\"\n\t\"time\"\n)\n\nvar _, _, _ = os.Args, time.Now, exec.Command\n\n" + slow,
		"other/other.go":      "package other\n",
		"other/other_test.go": "package other\n\nimport \"testing\"\n\n" + other,
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// S2 to S5 on small modules: what is printed, the result, and the cleanup.
func TestRun(t *testing.T) {
	const pass = "func TestPass(t *testing.T) {}\n"
	for _, tc := range []struct {
		name, slow, other string
		want              []string // in the output
		fails             string   // in the error, "" when the run passes
	}{
		{"pass", pass + "func TestShort(t *testing.T) { if !testing.Short() { t.Fatal(\"not short\") } }\n", pass,
			[]string{"ok  \texample.com/m/slow\t2 tests", "example.com/m/other", "all passed"}, ""},
		{"failing test", pass + "func TestBad(t *testing.T) { t.Fatal(\"own message\") }\n", pass,
			[]string{"own message", "FAIL\texample.com/m/slow", "rerun: go test -short example.com/m/slow"}, "example.com/m/slow"},
		{"crash", "func TestCrash(t *testing.T) { panic(\"went down\") }\n", pass,
			[]string{"went down", "FAIL\texample.com/m/slow"}, "example.com/m/slow"},
		{"crash before the tests", "func init() { panic(\"init went down\") }\n" + pass, pass,
			[]string{"init went down", "FAIL\texample.com/m/slow"}, "example.com/m/slow"},
		{"child keeps the output open", "func TestChild(t *testing.T) {\n\tc := exec.Command(\"sleep\", \"6\")\n\tc.Stdout = os.Stdout\n\tif err := c.Start(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n", pass,
			[]string{"ok  \texample.com/m/slow\t1 tests"}, ""},
		{"exit 0 in a test", "func TestExit(t *testing.T) { os.Exit(0) }\n", pass,
			[]string{"unexpected call to os.Exit(0)", "FAIL\texample.com/m/slow"}, "example.com/m/slow"},
		{"does not compile", "func TestNo(t *testing.T) { undefinedName() }\n", pass,
			[]string{"undefinedName", "FAIL\texample.com/m/slow [build failed]"}, "example.com/m/slow"},
		{"other package fails", pass, "func TestBad(t *testing.T) { t.Fatal(\"other message\") }\n",
			[]string{"other message"}, "other packages"},
		{"vet", "func TestVet(t *testing.T) { t.Logf(\"%d\", \"text\") }\n", pass,
			[]string{"wrong type", "FAIL\texample.com/m/slow"}, "example.com/m/slow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.Contains(tc.slow, "sleep") {
				t.Skip("windows: needs sleep")
			}
			root := module(t, tc.slow, tc.other)
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			t.Setenv("TMP", tmp)
			t.Setenv("GOFLAGS", "")
			var out bytes.Buffer
			err := run(context.Background(), &out, root, []string{"./slow"}, 2)
			if (err == nil) != (tc.fails == "") || err != nil && !strings.Contains(err.Error(), tc.fails) {
				t.Errorf("err = %v, want %q\n%s", err, tc.fails, out.String())
			}
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("the output lacks %q:\n%s", want, out.String())
				}
			}
			if left, _ := filepath.Glob(filepath.Join(tmp, "go-build-shorttest-*")); len(left) > 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}

// A relative TMPDIR works, as it does under go test.
func TestRunRelativeTemp(t *testing.T) {
	root := module(t, "func TestPass(t *testing.T) {}\n", "func TestPass(t *testing.T) {}\n")
	t.Chdir(t.TempDir())
	if err := os.Mkdir("rel", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOTMPDIR", t.TempDir()) // the go command's own folder stays elsewhere
	t.Setenv("TMPDIR", "rel")
	t.Setenv("TMP", "rel")
	var out bytes.Buffer
	if err := run(context.Background(), &out, root, []string{"./slow"}, 1); err != nil {
		t.Errorf("%v\n%s", err, out.String())
	}
	if left, _ := filepath.Glob("rel/*"); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

// S5: an interrupted run says so, fails, cleans up, and takes the test
// binaries of both kinds of package with it.
func TestRunInterrupted(t *testing.T) {
	wait := func(name string) string {
		return "func TestWait(t *testing.T) {\n\t_ = os.WriteFile(os.Getenv(\"STARTED\")+\"" + name + "\", []byte(strconv.Itoa(os.Getpid())), 0o644)\n\ttime.Sleep(time.Minute)\n}\n"
	}
	root := module(t, "", "")
	for _, name := range []string{"slow", "other"} {
		body := "package " + name + "\n\nimport (\n\t\"os\"\n\t\"strconv\"\n\t\"testing\"\n\t\"time\"\n)\n\n" + wait(name)
		if err := os.WriteFile(filepath.Join(root, name, name+"_test.go"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("STARTED", started)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			a, _ := os.ReadFile(started + "slow")
			b, _ := os.ReadFile(started + "other")
			if len(a) > 0 && len(b) > 0 {
				cancel()
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	var out bytes.Buffer
	err := run(ctx, &out, root, []string{"./slow"}, 2)
	if err == nil || !strings.Contains(err.Error(), "interrupted") || strings.Contains(out.String(), "ok  \texample.com/m/slow") {
		t.Errorf("err = %v\n%s", err, out.String())
	}
	if runtime.GOOS == "windows" {
		return
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "go-build*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	for _, name := range []string{"slow", "other"} {
		pid, _ := os.ReadFile(started + name)
		if exec.Command("kill", "-0", string(pid)).Run() == nil {
			t.Errorf("the test of %s still runs", name)
		}
	}
}
