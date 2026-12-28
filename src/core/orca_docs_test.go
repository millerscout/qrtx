package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrcaDocs(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		return string(data)
	}
	page := read("docs/orca.md")
	for _, want := range []string{
		"--run-hooks",
		"primary checkout",
		"bin/qrtx",
		"/Applications/Orca.app/Contents/Resources/bin",
		"qrtx change list",
		"qrtx sync inbox --hook",
		"task root",
		"silent",
		"unverified",
		"qrtx workspace start",
		"You run it yourself",
		"Settings → Agents",
		"without asking",
		"qrtx change cleanup",
		"orca worktree rm",
		"Orchestrate sessions",
		"qrtx config set orchestrator on",
		"qrtx orchestrate start",
		"qrtx orchestrate status",
		"qrtx orchestrate level",
		"qrtx orchestrate launch",
		"qrtx orchestrate wait",
		"claude --agent qrtx-orchestrator",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("docs/orca.md does not mention %q", want)
		}
	}
	if !strings.Contains(read("README.md"), "docs/orca.md") {
		t.Error("README.md does not link docs/orca.md")
	}
}
