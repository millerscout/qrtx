package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// holdIssue makes the file backend's issue ref look assigned, the way a plugin
// would report it: qrtx never writes an assignee into the committed file.
func holdIssue(t *testing.T, root, ref, name, id string) {
	t.Helper()
	path := filepath.Join(root, qrtx.IssuesFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var is qrtx.Issue
		if err := json.Unmarshal(line, &is); err != nil {
			t.Fatal(err)
		}
		if "file:"+is.ID == ref {
			is.Assignee, is.AssigneeIDs = name, []string{id}
		}
		b, err := json.Marshal(is)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	if err := os.WriteFile(path, append(bytes.Join(out, []byte("\n")), '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func identityEnv(t *testing.T, id string) {
	t.Helper()
	t.Setenv("QRTX_IDENTITY", filepath.Join(t.TempDir(), "none.yaml"))
	t.Setenv("QRTX_ASSIGNEE_FILE", id)
}

// S3: start refuses an issue someone else holds, naming both flags.
func TestTrackerAssigneeStartRefusal(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	identityEnv(t, "a")
	ref := addIssue(t, "Dark mode")
	holdIssue(t, root, ref, "Bea", "b")
	_, _, err := run(t, "tracker", "start", ref, "dark-mode")
	if err == nil || !strings.Contains(err.Error(), "Bea") || !strings.Contains(err.Error(), "--force") || !strings.Contains(err.Error(), "--take") {
		t.Fatalf("want a refusal naming Bea and both flags: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "sdd", "changes", "dark-mode")); err == nil {
		t.Fatal("a refused start created the change")
	}
	out, _, err := run(t, "tracker", "start", ref, "dark-mode", "--force")
	if err != nil || !strings.Contains(out, "left as it is") {
		t.Fatalf("force: %q %v", out, err)
	}
	// The file backend cannot assign, so --take fails before creating anything.
	_, _, err = run(t, "tracker", "start", ref, "other", "--take")
	if err == nil || !strings.Contains(err.Error(), "assign support") {
		t.Fatalf("take on a backend that cannot assign: %v", err)
	}
}

// S7: assign and unassign say what is missing.
func TestTrackerAssigneeAssignCommands(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	identityEnv(t, "a")
	ref := addIssue(t, "Dark mode")
	for _, cmd := range []string{"assign", "unassign"} {
		if _, _, err := run(t, "tracker", cmd, ref); err == nil || !strings.Contains(err.Error(), "assign support") {
			t.Fatalf("%s on the file backend: %v", cmd, err)
		}
	}
	if _, _, err := run(t, "tracker", "assign"); err == nil {
		t.Fatal("assign needs a ref")
	}
}

// S8: list and get show the assignee, and print as before without one.
func TestTrackerShowsAssignee(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	identityEnv(t, "")
	held := addIssue(t, "Held")
	free := addIssue(t, "Free")
	holdIssue(t, root, held, "Bea", "b")
	out, _, err := run(t, "tracker", "list")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		switch {
		case strings.HasPrefix(line, held):
			if !strings.HasSuffix(line, "\tassignee Bea") {
				t.Fatalf("held line: %q", line)
			}
		case strings.HasPrefix(line, free):
			if strings.Contains(line, "assignee") {
				t.Fatalf("free line: %q", line)
			}
		}
	}
	if out, _, err = run(t, "tracker", "get", held); err != nil || !strings.Contains(out, "  assignee: Bea\n") {
		t.Fatalf("get: %q %v", out, err)
	}
	if out, _, err = run(t, "tracker", "get", free); err != nil || strings.Contains(out, "assignee") {
		t.Fatalf("get free: %q %v", out, err)
	}
}
