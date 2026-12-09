package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// S13: the installed skills name `qrtx change sync-base` (archive) and
// `qrtx change defer` (all three).
func TestSkillsNameSyncBaseAndDefer(t *testing.T) {
	dir := t.TempDir()
	if _, err := Install(dir, false); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join(dir, name, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if !strings.Contains(read("sdd-archive"), "qrtx change sync-base") {
		t.Error("sdd-archive does not name qrtx change sync-base")
	}
	for _, name := range Names {
		if !strings.Contains(read(name), "qrtx change defer") {
			t.Errorf("%s does not name qrtx change defer", name)
		}
	}
}
