package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// slim-skills S9: an ignored value prints the default alone on stdout and says
// so on stderr.
func TestSkillBuilderModelIgnoredNote(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte("apply_builder_model: claude-opus-5-5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut, err := run(t, "config", "get", "apply_builder_model")
	if err != nil || out != "sonnet\n" || !strings.Contains(errOut, "ignored") {
		t.Fatalf("out %q, stderr %q, %v", out, errOut, err)
	}
}

// slim-skills S7, S8: skills list says how each skill stands, a missing
// reference shows as stale, install --check fails on it in the global folder and
// refresh writes it in the project.
func TestSkillsListState(t *testing.T) {
	cfg := installSetup(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	list := func() string {
		t.Helper()
		out, _, err := run(t, "skills", "list")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := list(); !strings.Contains(got, "sdd-apply\tmissing\n") {
		t.Fatalf("nothing installed: %q", got)
	}

	for _, c := range []struct {
		dir     string
		install []string
	}{
		{filepath.Join(cfg, "skills"), []string{"install"}},
		{filepath.Join(root, ".claude", "skills"), []string{"skills", "install"}},
	} {
		if out, _, err := run(t, c.install...); err != nil {
			t.Fatalf("%v: %q %v", c.install, out, err)
		}
		if got := list(); got != "sdd-propose\tok\nsdd-apply\tok\nsdd-archive\tok\n" {
			t.Fatalf("after %v: %q", c.install, got)
		}
		ref := filepath.Join(c.dir, "sdd-apply", "references", "handoff.md")
		if err := os.Remove(ref); err != nil {
			t.Fatal(err)
		}
		if got := list(); !strings.Contains(got, "sdd-apply\tstale\n") {
			t.Fatalf("missing reference after %v: %q", c.install, got)
		}
		if c.install[0] == "install" {
			if out, _, err := run(t, "install", "--check"); err == nil {
				t.Fatalf("check passed with a reference missing: %q", out)
			}
			continue
		}
		if out, _, err := run(t, "skills", "refresh", "--no-prompt"); err != nil {
			t.Fatalf("refresh: %q %v", out, err)
		}
		if _, err := os.Stat(ref); err != nil {
			t.Fatal("refresh did not write the reference:", err)
		}
	}
}
