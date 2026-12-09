package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

func nextRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	t.Setenv("QRTX_SESSION", "")
	return root
}

// S7: an empty queue prints nothing, says so on stderr and exits 0; --json
// prints [] and not null.
func TestTrackerNextEmpty(t *testing.T) {
	nextRepo(t)
	out, errOut, err := run(t, "tracker", "next")
	if err != nil || out != "" || !strings.Contains(errOut, "no ready task") {
		t.Fatalf("%q %q %v", out, errOut, err)
	}
	out, _, err = run(t, "tracker", "next", "--json")
	if err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("json: %q %v", out, err)
	}
}

// S9: --count and --json; the issues have the shape tracker list --json gives.
func TestTrackerNextCountJSON(t *testing.T) {
	nextRepo(t)
	a := addIssue(t, "Low")
	b := addIssue(t, "Urgent")
	mustRun(t, "tracker", "priority", b, "1")
	mustRun(t, "tracker", "priority", a, "3")
	out, _ := mustRun(t, "tracker", "next")
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 1 || !strings.HasPrefix(lines[0], b+"\t") || !strings.Contains(lines[0], "Urgent") {
		t.Fatalf("top: %q", out)
	}
	out, _ = mustRun(t, "tracker", "next", "--count", "2", "--json")
	var got []qrtx.Issue
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 2 || got[0].Title != "Urgent" || got[1].Title != "Low" {
		t.Fatalf("json: %q %v", out, err)
	}
	var listed []qrtx.Issue
	list, _ := mustRun(t, "tracker", "list", "--json")
	if err := json.Unmarshal([]byte(list), &listed); err != nil || len(listed) != 2 || listed[0].ID != got[0].ID {
		t.Fatalf("list shape differs: %q", list)
	}
	for _, bad := range []string{"0", "-1", "two"} {
		if _, _, err := run(t, "tracker", "next", "--count", bad); err == nil || !strings.Contains(err.Error(), bad) {
			t.Fatalf("--count %s: %v", bad, err)
		}
	}
	if _, _, err := run(t, "tracker", "next", "--count"); err == nil {
		t.Fatal("a trailing --count must be an error")
	}
}

// S5, S11, S15: another live session's claim hides the issue; the caller's own
// does when named by --session or QRTX_SESSION, and the flag wins.
func TestTrackerNextSession(t *testing.T) {
	nextRepo(t)
	a := addIssue(t, "First")
	mustRun(t, "tracker", "priority", a, "1")
	addIssue(t, "Second")
	mustRun(t, "sync", "heartbeat", "--session", "A", "--no-daemon")
	mustRun(t, "sync", "claim", a, "--session", "A", "--no-daemon")
	first := func(args ...string) string {
		t.Helper()
		out, _ := mustRun(t, append([]string{"tracker", "next"}, args...)...)
		return strings.TrimSpace(strings.SplitN(out, "\t", 2)[0])
	}
	if got := first("--session", "B"); got == a || got == "" {
		t.Fatalf("B was offered %q", got)
	}
	if got := first("--session", "A"); got != a {
		t.Fatalf("A not offered its own claim: %q", got)
	}
	t.Setenv("QRTX_SESSION", "A")
	if got := first(); got != a {
		t.Fatalf("QRTX_SESSION=A: %q", got)
	}
	if got := first("--session", "B"); got == a {
		t.Fatalf("the flag must win over QRTX_SESSION: %q", got)
	}
	// S11: neither flag nor env, so the id is <worktree>:<ppid> and differs from A.
	t.Setenv("QRTX_SESSION", "")
	if got := first(); got == a {
		t.Fatalf("unattributed caller was offered a live claim: %q", got)
	}
}

// S8: a tracker that cannot be opened fails the command, prints nothing and
// leaves no claim, card or change behind.
func TestTrackerNextAuth(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script plugin")
	}
	root := nextRepo(t)
	bin := t.TempDir()
	script := "#!/bin/sh\ncat >/dev/null\necho '{\"error\":{\"code\":\"auth\",\"message\":\"no login\"}}'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "qrtx-tracker-stub"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte("tracker:\n  backend: stub\n  timeout: 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "tracker", "next")
	if err == nil || out != "" {
		t.Fatalf("want a failure with no output: %q %v", out, err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "sdd", "changes")); statErr == nil {
		t.Fatal("a change directory appeared")
	}
	if st, _ := qrtx.ReadSyncStatus(root, time.Now()); len(st.Claims) != 0 {
		t.Fatalf("claims: %v", st.Claims)
	}
}
