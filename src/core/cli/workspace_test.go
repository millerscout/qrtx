package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func writeWorkspaceFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConstitutionShowWorkspace(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	// No licence file, no git, no network: reading the lock needs none of them.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	writeWorkspaceFile(t, root, qrtx.RepoConfigFile, "workspace: {name: qrtx}\n")
	writeWorkspaceFile(t, root, qrtx.DefaultConstitutionFile, "# C\n\n## Rule 1: Tests first\n")
	writeWorkspaceFile(t, root, qrtx.DefaultWorkspaceLockFile, "# Shared\n\n## Rule 1: Safe\n")

	out, errOut, err := run(t, "constitution", "show")
	if err != nil {
		t.Fatal(err)
	}
	repoAt, wsAt := strings.Index(out, "Rule 1: Tests first"), strings.Index(out, "qrtx/Rule 1: Safe")
	if repoAt < 0 || wsAt < repoAt || !strings.Contains(out, qrtx.DefaultWorkspaceLockFile+" (workspace)") {
		t.Fatalf("repo rules, then the lock path with its scope and the prefixed rule:\n%s", out)
	}
	if strings.Contains(errOut, "warning") {
		t.Fatalf("a hand-kept lock must not warn: %q", errOut)
	}

	out, _, err = run(t, "constitution", "show", "--json")
	var docs []map[string]any
	if err != nil || json.Unmarshal([]byte(out), &docs) != nil || len(docs) != 2 {
		t.Fatalf("json: %q %v", out, err)
	}
	if _, has := docs[0]["scope"]; has || docs[1]["scope"] != "workspace" {
		t.Fatalf("scope only on the workspace document: %v", docs)
	}
}

func TestWorkspaceGateChangeNew(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	writeWorkspaceFile(t, root, qrtx.RepoConfigFile, "workspace: {name: qrtx}\n")

	// The lock is missing: each command still works and says so on stderr.
	if _, errOut, err := run(t, "change", "new", "add-thing"); err != nil || !strings.Contains(errOut, "warning: workspace lock "+qrtx.DefaultWorkspaceLockFile+" is missing") {
		t.Fatalf("change new: %q %v", errOut, err)
	}
	if _, errOut, err := run(t, "constitution", "show"); err != nil || !strings.Contains(errOut, "warning: workspace lock") {
		t.Fatalf("constitution show: %q %v", errOut, err)
	}
	if _, errOut, err := run(t, "change", "propose-context", "--change", "add-thing"); err != nil || !strings.Contains(errOut, "warning: workspace lock") {
		t.Fatalf("propose-context: %q %v", errOut, err)
	}
	if _, errOut, err := run(t, "change", "review-packet", "--change", "add-thing"); err != nil || !strings.Contains(errOut, "warning: workspace lock") {
		t.Fatalf("review-packet: %q %v", errOut, err)
	}
	// A repository with no workspace stays quiet.
	plain := t.TempDir()
	t.Setenv(qrtx.EnvRepo, plain)
	if _, errOut, err := run(t, "change", "new", "other"); err != nil || strings.Contains(errOut, "workspace lock") {
		t.Fatalf("no workspace: %q %v", errOut, err)
	}
}
