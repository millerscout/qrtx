package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	qrtx "github.com/millerscout/qrtx/src/core"
	kit "github.com/millerscout/qrtx/src/qrtx-kit"
	kaneofake "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

// globalRig is pickerRig with its own rules file and a repository whose origin
// is github.com/acme/<name>.
func globalRig(t *testing.T, name string) (fake *kaneofake.Server, root, creds, rules string) {
	t.Helper()
	fake, root, creds = pickerRig(t)
	rules = filepath.Join(t.TempDir(), "trackers.yaml")
	t.Setenv("QRTX_TRACKERS", rules)
	setOrigin(t, root, "https://github.com/acme/"+name+".git")
	return fake, root, creds, rules
}

func setOrigin(t *testing.T, root, url string) {
	t.Helper()
	for _, a := range [][]string{{"init", "-q"}, {"remote", "add", "origin", url}} {
		cmd := exec.Command("git", a...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", a, err, out)
		}
	}
}

// readIf is path's text, "" when there is none.
func readIf(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func hostScopes(t *testing.T, creds string, fake *kaneofake.Server) string {
	t.Helper()
	m, err := kit.LoadBindings(creds)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(m[strings.TrimPrefix(fake.URL, "http://")].Scopes, ",")
}

func globalArgs(fake *kaneofake.Server, extra ...string) []string {
	return append([]string{"tracker", "setup", "kaneo", "--global", "--match", "github.com/acme/*", "--url", fake.URL, "--workspace", "ws1"}, extra...)
}

// S15: the rule is written or replaced, other rules and comments stay, the
// workspace joins the host's scopes and no repository is touched.
func TestSetupGlobal(t *testing.T) {
	noTerminal(t)
	fake, root, creds, rules := globalRig(t, "foo")
	other := "# mine\nrules:\n  # the other one\n  - match: github.com/zed/*\n    backend: kaneo\n    config: {url: \"http://other\", workspace: w9}\n  - match: github.com/acme/*\n    backend: kaneo\n    mirror: phases\n"
	if err := os.WriteFile(rules, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	// An unbound host needs a key source, and nothing is written without it.
	if _, _, err := run(t, globalArgs(fake)...); err == nil || !strings.Contains(err.Error(), "--token-env") {
		t.Fatalf("unbound: %v", err)
	}
	// No terminal and no --yes: nothing is written.
	if _, _, err := run(t, globalArgs(fake, "--token-env", "KANEO_API_KEY")...); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("no --yes: %v", err)
	}
	if readIf(t, rules) != other || readIf(t, creds) != "" {
		t.Fatal("a refused run wrote")
	}
	out, _ := mustRun(t, globalArgs(fake, "--token-env", "KANEO_API_KEY", "--yes")...)
	got := readIf(t, rules)
	for _, want := range []string{"# mine", "# the other one", "github.com/zed/*", "mirror: phases", "workspace: ws1", "url: " + fake.URL, "timeout: 90"} {
		if !strings.Contains(got, want) {
			t.Errorf("rules missing %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "github.com/acme/*") != 1 {
		t.Errorf("the rule was not replaced:\n%s\n%s", got, out)
	}
	if s := hostScopes(t, creds, fake); s != "ws1" {
		t.Errorf("scopes %q", s)
	}
	if _, err := os.Stat(filepath.Join(root, qrtx.RepoConfigFile)); !os.IsNotExist(err) {
		t.Errorf("%s written: %v", qrtx.RepoConfigFile, err)
	}
	// A rerun changes nothing; another workspace keeps the first scope.
	before := readIf(t, rules)
	out, _ = mustRun(t, globalArgs(fake)...)
	if readIf(t, rules) != before || !strings.Contains(out, "unchanged") {
		t.Errorf("rerun:\n%s", out)
	}
	mustRun(t, "tracker", "setup", "kaneo", "--global", "--match", "github.com/beta/*", "--url", fake.URL, "--workspace", "ws2", "--yes")
	if s := hostScopes(t, creds, fake); s != "ws1,ws2" {
		t.Errorf("scopes %q", s)
	}
	// Refusals.
	for want, args := range map[string][]string{
		"host and owner": {"tracker", "setup", "kaneo", "--global", "--match", "github.com/*/x", "--url", fake.URL, "--workspace", "ws1"},
		"--match, --url": {"tracker", "setup", "kaneo", "--global", "--workspace", "ws1"},
		"--config":       {"tracker", "setup", "jira", "--global", "--match", "github.com/acme/*"},
		"with --global":  {"tracker", "setup", "kaneo", "--match", "github.com/acme/*"},
	} {
		if _, _, err := run(t, args...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
}

// S12, S17: check names where the rule's tracker points; --forget drops the
// stored project unless writes are queued for it.
func TestSetupGlobalForgetAndTrackerCheck(t *testing.T) {
	noTerminal(t)
	fake, root, _, rules := globalRig(t, "widget")
	// The fake serves the tasks of one project, so the rule adopts that one.
	fake.AddProject("ws1", "Acme", "projw", "widget", false)
	fake.ProjectID = "projw"
	mustRun(t, globalArgs(fake, "--token-env", "KANEO_API_KEY", "--yes")...)
	out, _ := mustRun(t, "tracker", "setup", "--global", "--forget", "github.com/acme/widget")
	if !strings.Contains(out, "no project is kept") {
		t.Fatalf("nothing stored:\n%s", out)
	}
	mustRun(t, "tracker", "list")
	stored, ok, err := qrtx.StoredTrackerPlace(root)
	if err != nil || !ok || stored.Name != "widget" {
		t.Fatalf("stored %+v %v %v", stored, ok, err)
	}
	out, _, err = run(t, "tracker", "check", "--read-only")
	if err != nil {
		t.Fatalf("check: %v\n%s", err, out)
	}
	for _, want := range []string{"pass  place  kaneo " + fake.URL + " project " + stored.ID, "rule github.com/acme/*", rules} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	out, _ = mustRun(t, "tracker", "check", "--read-only", "--json")
	var results []map[string]any
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	found := 0
	for _, r := range results {
		if r["op"] == "place" {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("place entries %d:\n%s", found, out)
	}

	// Another repository's name is refused.
	if _, _, err := run(t, "tracker", "setup", "--global", "--forget", "github.com/acme/other"); err == nil || !strings.Contains(err.Error(), "github.com/acme/widget") {
		t.Fatalf("other repository: %v", err)
	}
	outbox := filepath.Join(root, ".git", "sdd", "outbox.jsonl")
	entry, _ := json.Marshal(qrtx.OutboxEntry{Seq: 1, Key: "k", RepoRoot: realPath(t, root), Op: "comment", Backend: "kaneo",
		Scope: strings.TrimPrefix(fake.URL, "http://") + "/" + stored.ID, IssueID: "x"})
	if err := os.MkdirAll(filepath.Dir(outbox), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outbox, append(entry, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "tracker", "setup", "--global", "--forget", "github.com/acme/widget"); err == nil || !strings.Contains(err.Error(), "1 queued writes") || !strings.Contains(err.Error(), "tracker outbox") {
		t.Fatalf("queued: %v", err)
	}
	if err := os.Remove(outbox); err != nil {
		t.Fatal(err)
	}
	plan := filepath.Join(root, "sdd", "changes", "thing", "change.sdd.md")
	if err := os.MkdirAll(filepath.Dir(plan), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan, []byte("```change\nname: thing\nstatus: planning\nissues: [\"kaneo:abc\"]\n```\n\n## Why\n\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _ = mustRun(t, "tracker", "setup", "--global", "--forget", "github.com/acme/widget")
	for _, want := range []string{"removed", stored.ID, "thing"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if _, ok, _ := qrtx.StoredTrackerPlace(root); ok {
		t.Fatal("still stored")
	}
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
