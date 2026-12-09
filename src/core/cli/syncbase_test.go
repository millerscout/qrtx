package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func TestChangeDeferCLI(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "change", "new", "add-winner"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "change", "defer", "--change", "add-winner"); err == nil {
		t.Fatal("an empty question should be refused")
	}
	out, _, err := run(t, "change", "defer", "--change", "add-winner", "which", "format?")
	if err != nil || !strings.Contains(out, "deferred as task ") {
		t.Fatalf("defer: %q %v", out, err)
	}
	// S11: status lists the open question.
	status, _, err := run(t, "change", "status", "--change", "add-winner")
	if err != nil || !strings.Contains(status, "deferred_questions") || !strings.Contains(status, "which format?") {
		t.Fatalf("status: %q %v", status, err)
	}
	// S12: once ticked, status stops listing it.
	path := filepath.Join(root, "sdd", "changes", "add-winner", "change.sdd.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ticked := strings.Replace(string(raw), "- [ ] 1.2 ask later:", "- [x] 1.2 ask later:", 1)
	if err := os.WriteFile(path, []byte(ticked), 0o644); err != nil {
		t.Fatal(err)
	}
	if status, _, err := run(t, "change", "status", "--change", "add-winner"); err != nil || strings.Contains(status, "deferred_questions") {
		t.Fatalf("status after tick: %q %v", status, err)
	}
}

func TestChangeSyncBaseCLI(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)

	// S2: no key, nothing to do.
	if out, _, err := run(t, "change", "sync-base"); err != nil || !strings.Contains(out, "pr_sync: off, nothing to do") {
		t.Fatalf("off: %q %v", out, err)
	}

	// S1: a value that is not off, rebase or merge is an error.
	if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte("pr_sync: squash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "change", "sync-base"); err == nil || !strings.Contains(err.Error(), "pr_sync must be off, rebase or merge") {
		t.Fatalf("bad value: %v", err)
	}
}
