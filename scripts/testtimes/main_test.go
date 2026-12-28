package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// events runs `go test -json` on a module with one package per body.
func events(t *testing.T, bodies map[string]string, args ...string) string {
	t.Helper()
	root := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.24\n")
	for pkg, body := range bodies {
		write(pkg+"/x_test.go", "package "+pkg+"\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nvar _ = time.Now\n\n"+body)
	}
	cmd := exec.Command("go", append(append([]string{"test", "-json", "-count=1"}, args...), "./...")...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOFLAGS=")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	_ = cmd.Run()
	return out.String()
}

// faster-test-suite S10: a line per package and the slowest tests, also in the
// job summary.
func TestPassing(t *testing.T) {
	in := events(t, map[string]string{
		"a": "func TestQuick(t *testing.T) { t.Log(\"quiet\") }\nfunc TestSlow(t *testing.T) { t.Run(\"sub\", func(*testing.T) { time.Sleep(50 * time.Millisecond) }) }\n",
		"b": "func TestOther(t *testing.T) {}\n",
	})
	var out bytes.Buffer
	table, failed, err := report(&out, strings.NewReader(in))
	if err != nil || failed {
		t.Fatalf("%v %v\n%s", err, failed, out.String())
	}
	log := out.String()
	for _, want := range []string{"ok  \texample.com/m/a", "ok  \texample.com/m/b", "Slowest 3 tests:"} {
		if !strings.Contains(log, want) {
			t.Errorf("lacks %q:\n%s", want, log)
		}
	}
	if strings.Contains(log, "quiet") || strings.Contains(log, "=== RUN") {
		t.Errorf("passing output shown:\n%s", log)
	}
	if len(table) != 3 || table[0].test != "TestSlow" {
		t.Errorf("table %+v", table)
	}
	path := filepath.Join(t.TempDir(), "summary.md")
	if err := summary(path, table); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "| example.com/m/a | TestSlow |") {
		t.Errorf("%v\n%s", err, b)
	}
}

// S11: a failure, a build failure, a panic and a timeout keep their output.
func TestFailing(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		args             []string
	}{
		{"failure", "func TestBad(t *testing.T) { t.Fatal(\"own message\") }\n", "own message", nil},
		{"build", "func TestNo(t *testing.T) { undefinedName() }\n", "undefinedName", nil},
		{"panic", "func TestPanic(t *testing.T) { panic(\"went down\") }\n", "went down", nil},
		{"crash outside a test", "func init() { panic(\"init went down\") }\nfunc TestNever(t *testing.T) {}\n", "init went down", nil},
		{"timeout", "func TestHang(t *testing.T) { t.Log(\"started\"); time.Sleep(time.Minute) }\n", "test timed out", []string{"-timeout=1s"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			_, failed, err := report(&out, strings.NewReader(events(t, map[string]string{"a": tc.body}, tc.args...)))
			if err != nil || !failed || !strings.Contains(out.String(), tc.want) {
				t.Errorf("%v %v, want %q:\n%s", err, failed, tc.want, out.String())
			}
		})
	}
}

// S11: lines of any length, lines that are no event, and a cut input.
func TestOddInput(t *testing.T) {
	long := strings.Repeat("x", 200_000)
	in := "plain text\n" + fmt.Sprintf(`{"Action":"output","Package":"p","Test":"TestCut","Output":"%s\n"}`, long)
	var out bytes.Buffer
	if _, failed, err := report(&out, strings.NewReader(in)); err != nil || failed {
		t.Fatalf("%v %v", err, failed)
	}
	if got := out.String(); !strings.Contains(got, "plain text\n") || !strings.Contains(got, long) {
		t.Errorf("lost output: %d bytes", len(got))
	}
}
