package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func writePeerFile(t *testing.T, dir string, pid int, id, name string) {
	t.Helper()
	body := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"name":%q,"updatedAt":1}`, pid, id, name)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", pid)), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSyncStatusPeerNames(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	dir := t.TempDir()
	t.Setenv("QRTX_CLAUDE_SESSIONS_DIR", dir)
	writePeerFile(t, dir, os.Getpid(), "A", "leben-ab")
	if _, _, err := run(t, "sync", "heartbeat", "--session", "A", "--no-daemon"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "sync", "heartbeat", "--session", "B", "--no-daemon"); err != nil {
		t.Fatal(err)
	}
	if out, _, err := run(t, "sync", "claim", "demo/2.1", "--session", "A"); err != nil {
		t.Fatalf("%q %v", out, err)
	}

	out, _, err := run(t, "sync", "status")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"session A (leben-ab)  live until", "claim demo/2.1  by A (leben-ab)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "session B  live until") {
		t.Fatalf("an unnamed session must print as before:\n%s", out)
	}

	out, _, _ = run(t, "sync", "status", "--json")
	var st qrtx.SyncStatus
	if err := json.Unmarshal([]byte(out), &st); err != nil || len(st.Claims) != 1 || st.Claims[0].Peer != "leben-ab" || st.Claims[0].Session != "A" {
		t.Fatalf("json %s %v", out, err)
	}
	for _, k := range []string{`"name": "leben-ab"`, `"peer": "leben-ab"`, `"lease_until"`, `"session": "A"`} {
		if !strings.Contains(strings.ReplaceAll(out, `":"`, `": "`), k) {
			t.Fatalf("json lacks %s:\n%s", k, out)
		}
	}

	// A second running session with the same name is marked on both sides.
	writePeerFile(t, dir, os.Getppid(), "B", "leben-ab")
	out, _, _ = run(t, "sync", "status")
	if n := strings.Count(out, "[name shared by 2 running sessions]"); n != 3 {
		t.Fatalf("want the marker on 2 sessions and 1 claim, got %d:\n%s", n, out)
	}
	out, _, _ = run(t, "sync", "status", "--json")
	if !strings.Contains(out, `"name_shared"`) || !strings.Contains(out, `"peer_shared"`) {
		t.Fatalf("json lacks the shared flags:\n%s", out)
	}

	// The refusal names the holder.
	_, _, err = run(t, "sync", "claim", "demo/2.1", "--session", "B")
	if err == nil || !strings.Contains(err.Error(), "claimed by session A (leben-ab [name shared by 2 running sessions])") {
		t.Fatalf("refusal: %v", err)
	}
}
