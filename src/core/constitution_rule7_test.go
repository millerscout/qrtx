package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// S13: the repository's constitution has Rule 9 and it names the command.
func TestConstitutionRule7(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(testroot.Dir(t), "sdd", "constitution.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "## Rule 9: Sync the base before the PR") || !strings.Contains(text, "qrtx change sync-base") {
		t.Fatal("sdd/constitution.md has no Rule 9 naming qrtx change sync-base")
	}
}
