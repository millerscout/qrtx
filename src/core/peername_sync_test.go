package qrtx

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestReadSyncStatusPeerNames(t *testing.T) {
	dir := sessionsDir(t)
	writeSessionFile(t, dir, os.Getpid(), "A", "leben-ab", 1)
	root := t.TempDir()
	now := time.Now()
	_, _ = Heartbeat(root, who("A"), now, false)
	_, _ = Heartbeat(root, who("B"), now, false)
	if err := Claim(root, who("A"), "demo/2.1", false, now, false); err != nil {
		t.Fatal(err)
	}
	before := stateBytes(t, root)
	st, err := ReadSyncStatus(root, now)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, s := range st.Sessions {
		names[s.ID] = s.Name
	}
	if names["A"] != "leben-ab" || names["B"] != "" {
		t.Fatalf("session names %v", names)
	}
	if len(st.Claims) != 1 || st.Claims[0].Peer != "leben-ab" || st.Claims[0].Session != "A" {
		t.Fatalf("claims %+v", st.Claims)
	}
	raw, _ := json.Marshal(st.Claims[0])
	for _, k := range []string{`"session":"A"`, `"key":"demo/2.1"`, `"peer":"leben-ab"`} {
		if !strings.Contains(string(raw), k) {
			t.Fatalf("claim json lacks %s: %s", k, raw)
		}
	}
	if string(stateBytes(t, root)) != string(before) {
		t.Fatal("reading the status rewrote the state")
	}
}

// Without sync state the read creates nothing and names nobody.
func TestReadSyncStatusPeerNamesCreatesNothing(t *testing.T) {
	dir := sessionsDir(t)
	writeSessionFile(t, dir, os.Getpid(), "A", "leben-ab", 1)
	root := t.TempDir()
	st, err := ReadSyncStatus(root, time.Now())
	if err != nil || st.Enabled || len(st.Sessions) != 0 || len(st.Claims) != 0 {
		t.Fatalf("%+v %v", st, err)
	}
	if left, _ := os.ReadDir(root); len(left) != 0 {
		t.Fatalf("status created %v", left)
	}
}

// The stored claim keeps its keys: the peer name is never persisted.
func TestSyncStateClaimKeys(t *testing.T) {
	dir := sessionsDir(t)
	writeSessionFile(t, dir, os.Getpid(), "A", "leben-ab", 1)
	root := t.TempDir()
	now := time.Now()
	_, _ = Heartbeat(root, who("A"), now, false)
	if err := Claim(root, who("A"), "demo/2.1", false, now, false); err != nil {
		t.Fatal(err)
	}
	_, _ = ReadSyncStatus(root, now)
	var state struct {
		Claims map[string]map[string]any `json:"claims"`
	}
	if err := json.Unmarshal(stateBytes(t, root), &state); err != nil || len(state.Claims) != 1 {
		t.Fatalf("state: %v %s", err, stateBytes(t, root))
	}
	for _, c := range state.Claims {
		for k := range c {
			switch k {
			case "session", "root", "key", "worktree", "branch", "at":
			default:
				t.Fatalf("claim stores unexpected key %q: %v", k, c)
			}
		}
	}
}

func TestClaimHeldNamesPeer(t *testing.T) {
	dir := sessionsDir(t)
	writeSessionFile(t, dir, os.Getpid(), "A", "leben-ab", 1)
	root := t.TempDir()
	now := time.Now()
	_, _ = Heartbeat(root, who("A"), now, false)
	_, _ = Heartbeat(root, who("B"), now, false)
	if err := Claim(root, who("A"), "demo/2.1", false, now, false); err != nil {
		t.Fatal(err)
	}
	err := Claim(root, who("B"), "demo/2.1", false, now, false)
	var held *ClaimHeldError
	if !errors.As(err, &held) || held.Peer != "leben-ab" || !strings.Contains(err.Error(), "session A (leben-ab) (worktree") {
		t.Fatalf("refusal: %v", err)
	}
	// A shared name is marked, and an unknown holder prints as before.
	writeSessionFile(t, dir, os.Getppid(), "C", "leben-ab", 2)
	if err := Claim(root, who("B"), "demo/2.1", false, now, false); err == nil || !strings.Contains(err.Error(), "[name shared by 2 running sessions]") {
		t.Fatalf("shared: %v", err)
	}
	t.Setenv("QRTX_CLAUDE_SESSIONS_DIR", t.TempDir())
	err = Claim(root, who("B"), "demo/2.1", false, now, false)
	if err == nil || !strings.Contains(err.Error(), "claimed by session A (worktree") {
		t.Fatalf("no file: %v", err)
	}
}
