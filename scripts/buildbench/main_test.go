package main

import (
	"crypto/sha256"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// hashes is the content of every file under dir.
func hashes(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		out[path] = sha256.Sum256(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func bench(args ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// lean-build-sessions S13: one row per session that ticked the change, builder
// requests apart, a request stored twice counted once, no file changed.
func TestRows(t *testing.T) {
	before := hashes(t, "testdata")
	code, out, errOut := bench("--dir", "testdata", "--change", "demo")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	var rows [][]string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if f := strings.Fields(l); f[0] == "1" || f[0] == "2" || f[0] == "total" {
			rows = append(rows, f)
		}
	}
	// session first peak at-edit requests output read create builder(req out
	// read create) other(req tokens) all
	want := [][]string{
		strings.Fields("1 1010 1710 1510 3 65 2500 1700 0 0 0 0 0 0 4295"),
		strings.Fields("2 2001 2001 - 2 40 2000 2100 1 60 0 300 1 410 4914"),
		strings.Fields("total - - - 5 105 4500 3800 1 60 0 300 1 410 9209"),
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows:\n%v\nwant:\n%v\noutput:\n%s", rows, want, out)
	}
	if !reflect.DeepEqual(before, hashes(t, "testdata")) {
		t.Error("the run changed a file under testdata")
	}
}

// lean-build-sessions S14: a line that is not JSON is skipped and counted, and
// a change no session worked on is said so with a non-zero exit.
func TestSkippedAndNone(t *testing.T) {
	_, out, _ := bench("--dir", "testdata", "--change", "demo")
	if !strings.Contains(out, "skipped lines that are not JSON: 1\n") {
		t.Errorf("no skipped count:\n%s", out)
	}
	code, out, errOut := bench("--dir", "testdata", "--change", "absent")
	if code == 0 || !strings.Contains(errOut, "no session") || strings.Contains(out, "total") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, _ := bench("--dir", "testdata"); code != 2 {
		t.Errorf("no --change: exit %d, want 2", code)
	}
}
