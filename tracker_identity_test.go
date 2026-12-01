package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeIdentity(t *testing.T, body string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "identity.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_IDENTITY", p)
}

// S1: the environment wins, a place key beats a backend key, and a place
// with no key gets none.
func TestAssigneeIdentityResolution(t *testing.T) {
	writeIdentity(t, "github: a\nkaneo@host/p: b\n")
	t.Setenv("QRTX_ASSIGNEE_GITHUB", "c")
	for _, tc := range []struct{ backend, scope, want string }{
		{"github", "o/r", "c"},
		{"kaneo", "host/p", "b"},
		{"kaneo", "host/q", ""},
		{"jira", "", ""},
	} {
		got, err := Identity(tc.backend, tc.scope)
		if err != nil || got != tc.want {
			t.Errorf("Identity(%s,%s) = %q, %v; want %q", tc.backend, tc.scope, got, err, tc.want)
		}
	}
	t.Setenv("QRTX_ASSIGNEE_GITHUB", "")
	if got, _ := Identity("github", "o/r"); got != "a" {
		t.Errorf("file backend key: got %q", got)
	}
}

func TestAssigneeIdentityEnvName(t *testing.T) {
	if got := identityEnvName("my-plugin"); got != "QRTX_ASSIGNEE_MY_PLUGIN" {
		t.Errorf("got %s", got)
	}
}

// S1: a repeated key or a non-string value names its line.
func TestAssigneeIdentityErrors(t *testing.T) {
	writeIdentity(t, "github: a\ngithub: b\n")
	if _, err := Identity("github", ""); err == nil || !strings.Contains(err.Error(), ":2:") {
		t.Errorf("repeated key: %v", err)
	}
	writeIdentity(t, "github: a\njira: [x]\n")
	if _, err := Identity("jira", ""); err == nil || !strings.Contains(err.Error(), ":2:") {
		t.Errorf("non-string: %v", err)
	}
	writeIdentity(t, "github: 12\n")
	if _, err := Identity("github", ""); err == nil {
		t.Errorf("a number is not a string id; quote it")
	}
	t.Setenv("QRTX_IDENTITY", filepath.Join(t.TempDir(), "none.yaml"))
	if got, err := Identity("github", ""); got != "" || err != nil {
		t.Errorf("missing file: %q %v", got, err)
	}
}

// S1: .sdd.yaml cannot supply an identity.
func TestAssigneeIdentityIgnoresRepoConfig(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("tracker:\n  backend: github\n  assignee: me\n"), 0o644)
	t.Setenv("QRTX_IDENTITY", filepath.Join(t.TempDir(), "none.yaml"))
	if got, _ := Identity("github", ""); got != "" {
		t.Errorf("got %q", got)
	}
}

// S2: qrtx sends set_assignee only to a plugin that declares assign.
func TestAssigneeUnsupportedWithoutCapability(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-1", Title: "a", Status: IssueStatus{Category: CategoryBacklog}})
	tr := openT(t, root)
	me := "a"
	_ = os.Remove(filepath.Join(dir, "log"))
	_, err := tr.UpdateIssue("F-1", UpdateIssueInput{SetAssignee: &me})
	if adapterCode(err) != ErrCodeUnsupported {
		t.Fatalf("want unsupported: %v", err)
	}
	for _, op := range fakeLog(dir) {
		if op == OpUpdateIssue {
			t.Fatal("update_issue reached a plugin that does not declare assign")
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "assign"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tr = openT(t, root)
	got, err := tr.UpdateIssue("F-1", UpdateIssueInput{SetAssignee: &me})
	if err != nil || !got.HoldsAssignee("a") {
		t.Fatalf("declared assign: %+v %v", got, err)
	}
	none := ""
	if got, err = tr.UpdateIssue("F-1", UpdateIssueInput{SetAssignee: &none}); err != nil || len(got.AssigneeIDs) != 0 {
		t.Fatalf("clearing: %+v %v", got, err)
	}
}

// S2/S9: the file backend never writes a user id into the committed store.
func TestAssigneeFileBackendRefuses(t *testing.T) {
	root := t.TempDir()
	tr := openT(t, root)
	is, err := tr.CreateIssue(CreateIssueInput{Title: "x", ClientRef: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	me := "a"
	if _, err := tr.UpdateIssue(is.ID, UpdateIssueInput{SetAssignee: &me}); adapterCode(err) != ErrCodeUnsupported {
		t.Fatalf("want unsupported: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(root, IssuesFile))
	if strings.Contains(string(b), `"a"`) && strings.Contains(string(b), "assignee") {
		t.Fatalf("store holds an assignee: %s", b)
	}
}
