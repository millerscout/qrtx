package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// orcaFolder makes a task folder with one real git member and one stale
// checkout, and returns the task folder and the member's source path.
func orcaFolder(t *testing.T) (task, src string) {
	t.Helper()
	task = t.TempDir()
	src = filepath.Join(t.TempDir(), "api")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://someone:fake-token@example.com/acme/api.git"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = src
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git: %v\n%s", err, out)
		}
	}
	doc := map[string]any{"members": []map[string]any{{
		"displayName": "api", "kind": "git", "sourcePath": src,
		"checkoutPath": filepath.Join(task, "api"), "relativePath": "api",
	}}}
	data, _ := json.Marshal(doc)
	if err := os.WriteFile(filepath.Join(task, ".orca-task-folder.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return task, src
}

// listing returns every path under dirs with its size and modification time.
func listing(t *testing.T, dirs ...string) string {
	t.Helper()
	var b strings.Builder
	for _, d := range dirs {
		_ = filepath.Walk(d, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				b.WriteString(p + " " + info.ModTime().String() + "\n")
			}
			return nil
		})
	}
	return b.String()
}

// S9, S15, S16 through the command line.
func TestWorkspaceImportOrca(t *testing.T) {
	t.Run("prints the portable list and changes nothing", func(t *testing.T) {
		task, src := orcaFolder(t)
		before := listing(t, task, src)
		out, errOut, err := run(t, "workspace", "import-orca", task)
		if err != nil {
			t.Fatalf("err=%v stderr=%s", err, errOut)
		}
		for _, want := range []string{"repos:", "name: api", "path: api", "kind: git", "remote: https://example.com/acme/api.git"} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "fake-token") || strings.Contains(out, task) || strings.Contains(out, src) {
			t.Errorf("output leaks a credential or an absolute path:\n%s", out)
		}
		if after := listing(t, task, src); after != before {
			t.Errorf("files changed:\n%s\n--- after ---\n%s", before, after)
		}
	})

	t.Run("out writes a file, refuses overwrite and refuses the Orca folder", func(t *testing.T) {
		task, _ := orcaFolder(t)
		dest := filepath.Join(t.TempDir(), "repos.yaml")
		if _, errOut, err := run(t, "workspace", "import-orca", task, "--out", dest); err != nil {
			t.Fatalf("err=%v stderr=%s", err, errOut)
		}
		first, _ := os.ReadFile(dest)
		if !strings.Contains(string(first), "name: api") {
			t.Fatalf("file = %s", first)
		}
		if _, _, err := run(t, "workspace", "import-orca", task, "--out", dest); err == nil {
			t.Error("an existing --out file was overwritten without --force")
		}
		if _, _, err := run(t, "workspace", "import-orca", task, "--out", dest, "--force"); err != nil {
			t.Errorf("--force: %v", err)
		}
		inside := filepath.Join(task, "repos.yaml")
		if _, errOut, err := run(t, "workspace", "import-orca", task, "--out", inside); err == nil || !strings.Contains(errOut+err.Error(), task) {
			t.Errorf("--out inside the task folder: err=%v stderr=%s", err, errOut)
		}
		if _, err := os.Stat(inside); err == nil {
			t.Error("a file was written inside the task folder")
		}
	})

	t.Run("a missing member file prints no manifest", func(t *testing.T) {
		dir := t.TempDir()
		out, _, err := run(t, "workspace", "import-orca", dir)
		if err == nil || out != "" {
			t.Fatalf("out=%q err=%v", out, err)
		}
	})

	t.Run("unknown flag and unknown subcommand print the usage and fail", func(t *testing.T) {
		task, _ := orcaFolder(t)
		for _, args := range [][]string{
			{"workspace", "import-orca", task, "--bogus"},
			{"workspace", "list"},
			{"workspace"},
		} {
			out, errOut, err := run(t, args...)
			if err == nil || out != "" || !strings.Contains(errOut, "Usage:") {
				t.Errorf("%v: out=%q stderr=%q err=%v", args, out, errOut, err)
			}
		}
	})
}
