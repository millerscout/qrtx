package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func TestChangeTickCLI(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "change", "new", "demo"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "change", "defer", "--change", "demo", "which", "format?"); err != nil {
		t.Fatal(err)
	}

	// S4: a missing slug or missing ids is refused.
	if _, _, err := run(t, "change", "tick", "1.2"); err == nil {
		t.Fatal("tick without --change should fail")
	}
	if _, _, err := run(t, "change", "tick", "--change", "demo"); err == nil {
		t.Fatal("tick without ids should fail")
	}
	if _, _, err := run(t, "change", "tick", "--change", "nope", "1.2"); err == nil {
		t.Fatal("tick on a missing change should fail")
	}

	// A normal run ticks, names the id, and --undo reverses it.
	out, _, err := run(t, "change", "tick", "--change", "demo", "1.2")
	if err != nil || !strings.Contains(out, "1.2") {
		t.Fatalf("tick: %q %v", out, err)
	}
	path := filepath.Join(root, "sdd", "changes", "demo", "change.sdd.md")
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "- [x] 1.2 ask later:") {
		t.Fatalf("task not ticked:\n%s", raw)
	}
	if _, _, err := run(t, "change", "tick", "--change", "demo", "--undo", "1.2"); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(path)
	if !strings.Contains(string(raw), "- [ ] 1.2 ask later:") {
		t.Fatalf("task not unticked:\n%s", raw)
	}
}
