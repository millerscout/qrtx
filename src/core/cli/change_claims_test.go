package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	qrtx "github.com/millerscout/qrtx/src/core"
)

// claimsProject is a project with the changes a and b, read by session "me".
func claimsProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	t.Setenv("QRTX_SESSION", "me")
	t.Setenv("QRTX_CLAUDE_SESSIONS_DIR", t.TempDir())
	t.Setenv("ORCA_AGENT_SESSION_ID", "")
	claimsWrite(t, filepath.Join(root, qrtx.RepoConfigFile), "sync:\n  interval: 1ms\n")
	for _, slug := range []string{"a", "b"} {
		claimsWrite(t, filepath.Join(root, "sdd", "changes", slug, "change.sdd.md"),
			"```change\nname: "+slug+"\nstatus: planning\n```\n")
	}
	return root
}

func claimsWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func claimsHold(t *testing.T, root, session, key string) {
	t.Helper()
	who := qrtx.SessionInfo{ID: session, Worktree: "/w", Branch: "br"}
	if _, err := qrtx.Heartbeat(root, who, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	if err := qrtx.Claim(root, who, key, false, time.Now(), false); err != nil {
		t.Fatal(err)
	}
}

func claimsStatus(t *testing.T, args ...string) (map[string]any, string) {
	t.Helper()
	out, errOut, err := run(t, append([]string{"change", "status"}, args...)...)
	if err != nil {
		t.Fatalf("status: %v %s", err, errOut)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("status: %q %v", out, err)
	}
	return got, errOut
}

// S1, S2, S17.
func TestChangeListClaims(t *testing.T) {
	root := claimsProject(t)
	sessions := os.Getenv("QRTX_CLAUDE_SESSIONS_DIR")
	claimsHold(t, root, "0123456789ab", "a/1.1")
	claimsHold(t, root, "0123456789ab", "a/1.2")

	list := func(args ...string) string {
		out, errOut, err := run(t, append([]string{"change", "list"}, args...)...)
		if err != nil || errOut != "" {
			t.Fatalf("list %v: %v %q", args, err, errOut)
		}
		return out
	}
	if got := list(); got != "a\nb\n" {
		t.Errorf("plain list: %q", got)
	}
	if got := list("--claims"); got != "a\tclaimed by 0123456789ab\nb\n" {
		t.Errorf("unnamed: %q", got)
	}
	named := func(file, id string) {
		claimsWrite(t, filepath.Join(sessions, file), `{"pid":`+strconv.Itoa(os.Getpid())+`,"sessionId":"`+id+`","name":"bob"}`)
	}
	named("1.json", "0123456789ab")
	if got := list("--claims"); got != "a\tclaimed by bob (01234567)\nb\n" {
		t.Errorf("named: %q", got)
	}
	named("2.json", "another")
	if got := list("--claims"); got != "a\tclaimed by bob (01234567, shared name)\nb\n" {
		t.Errorf("shared: %q", got)
	}
	status, _ := claimsStatus(t, "--change", "a")
	if h := status["claimed_by"].([]any)[0].(map[string]any); h["name_shared"] != true {
		t.Errorf("claimed_by does not mark the shared name: %v", h)
	}
}

// S3, S5, S6, S16.
func TestChangeStatusClaims(t *testing.T) {
	root := claimsProject(t)
	claimsHold(t, root, "me", "a/1.1")
	if got, errOut := claimsStatus(t); got["slug"] != "a" || got["claimed_by"] != nil || errOut != "" {
		t.Errorf("own claim: %v %q", got, errOut)
	}
	if err := qrtx.Claim(root, qrtx.SessionInfo{ID: "me"}, "a/1.1", true, time.Now(), false); err != nil {
		t.Fatal(err)
	}

	claimsHold(t, root, "other", "a/1.1")
	got, _ := claimsStatus(t, "--change", "a")
	want := map[string]any{"session": "other", "key": "a/1.1", "worktree": "/w", "branch": "br"}
	holders, _ := got["claimed_by"].([]any)
	if len(holders) != 1 {
		t.Fatalf("claimed_by: %v", got)
	}
	for k, v := range want {
		if holders[0].(map[string]any)[k] != v {
			t.Errorf("claimed_by %s: %v", k, holders[0])
		}
	}

	got, errOut := claimsStatus(t)
	if got["slug"] != "b" || got["claimed_by"] != nil || !strings.Contains(errOut, "skipped a, claimed by other") {
		t.Errorf("skip: %v %q", got, errOut)
	}

	// S16: without a session id nothing is skipped.
	t.Setenv("QRTX_SESSION", "")
	if got, errOut := claimsStatus(t); got["slug"] != "a" || got["claimed_by"] == nil || errOut != "" {
		t.Errorf("no session id: %v %q", got, errOut)
	}
	t.Setenv("QRTX_SESSION", "me")

	claimsHold(t, root, "other", "b/1.1")
	got, errOut = claimsStatus(t)
	if got["slug"] != "a" || got["claimed_by"] == nil || !strings.Contains(errOut, "every active change is held") {
		t.Errorf("all held: %v %q", got, errOut)
	}
}

// S7.
func TestChangeStatusClaimsUnreadableState(t *testing.T) {
	root := claimsProject(t)
	claimsWrite(t, filepath.Join(root, ".sdd", "state.json"), "{nope")
	for _, args := range [][]string{{"change", "list", "--claims"}, {"change", "status"}} {
		out, errOut, err := run(t, args...)
		if err != nil || strings.Count(errOut, "\n") != 1 || !strings.Contains(errOut, "cannot read claims") || strings.Contains(out, "claimed") {
			t.Errorf("%v: %q %q %v", args, out, errOut, err)
		}
	}
}

// S18.
func TestOrcaChatClaimInListAndStatus(t *testing.T) {
	root := claimsProject(t)
	t.Setenv("PATH", t.TempDir())
	prev := qrtx.OrcaBundleCLI
	qrtx.OrcaBundleCLI = filepath.Join(root, "no-orca")
	t.Cleanup(func() { qrtx.OrcaBundleCLI = prev })
	who := qrtx.SessionInfo{ID: "other", OrcaChat: "chat-1"}
	if _, err := qrtx.Heartbeat(root, who, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	if err := qrtx.Claim(root, who, "a/1.1", false, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "change", "list", "--claims")
	if err != nil || out != "a\tclaimed by other, orca chat chat-1\nb\n" {
		t.Errorf("list: %q %v", out, err)
	}
	got, _ := claimsStatus(t, "--change", "a")
	if h := got["claimed_by"].([]any)[0].(map[string]any); h["orca_chat"] != "chat-1" {
		t.Errorf("claimed_by: %v", h)
	}
}
