package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	qrtx "github.com/millerscout/qrtx/src/core"
)

// S1-S3: `change new` makes the card itself, and never fails because of it.
func TestChangeNewCard(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)

	// The file backend makes no card: no line, exit 0.
	out, errs, err := run(t, "change", "new", "plain")
	if err != nil || strings.Contains(out, "card") || strings.Contains(errs, "card") {
		t.Fatalf("file backend: %q %q %v", out, errs, err)
	}

	// auto_card on: a started card, linked, with no extra command.
	cfg := "tracker:\n  auto_card: true\n"
	if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err = run(t, "change", "new", "dark-mode")
	if err != nil || !strings.Contains(out, "created sdd/changes/dark-mode/") || !strings.Contains(out, "started for dark-mode") {
		t.Fatalf("change new with a card: %q %v", out, err)
	}
	list, _, _ := run(t, "tracker", "list", "--json")
	if strings.Count(list, "Dark mode") != 1 || !strings.Contains(list, `"started"`) {
		t.Fatalf("want one started card: %s", list)
	}
	// The manual command is a no-op after it.
	if out, _, err := run(t, "tracker", "card", "dark-mode"); err != nil || !strings.Contains(out, "already links") {
		t.Fatalf("tracker card after change new: %q %v", out, err)
	}
}
