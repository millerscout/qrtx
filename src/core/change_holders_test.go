package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// holdersRepo is a project with the changes a and b; b links the card
// local:card1.
func holdersRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("QRTX_CLAUDE_SESSIONS_DIR", t.TempDir())
	t.Setenv(orcaSessionEnv, "")
	root := t.TempDir()
	writeAt(t, filepath.Join(root, RepoConfigFile), scopeConfig)
	for slug, issues := range map[string]string{"a": "[]", "b": `["local:card1"]`} {
		writeAt(t, changeFilePath(root, slug), "```change\nname: "+slug+"\nstatus: planning\nissues: "+issues+"\n```\n")
	}
	return root
}

// holdersClaim switches sync on, as a session's first heartbeat does, and
// claims key.
func holdersClaim(t *testing.T, root string, who SessionInfo, key string, at time.Time) {
	t.Helper()
	if _, err := Heartbeat(root, who, at, false); err != nil {
		t.Fatal(err)
	}
	scopeClaim(t, root, who, key, false, at)
}

func holdersOf(t *testing.T, root, caller string, at time.Time) map[string][]ChangeHolder {
	t.Helper()
	held, warnings, err := ChangeHolders(root, []string{"a", "b"}, SessionInfo{ID: caller}, at)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("ChangeHolders: %v %v", err, warnings)
	}
	return held
}

func TestChangeHoldersTaskAndCardClaims(t *testing.T) {
	root, now := holdersRepo(t), time.Now()
	holdersClaim(t, root, SessionInfo{ID: "s-task", Worktree: "/w", Branch: "br"}, "a/1.1", now)
	holdersClaim(t, root, SessionInfo{ID: "s-card"}, "local:card1", now)

	held := holdersOf(t, root, "me", now)
	want := ChangeHolder{Session: "s-task", Key: "a/1.1", Worktree: "/w", Branch: "br"}
	if len(held["a"]) != 1 || held["a"][0] != want {
		t.Errorf("a: %+v", held["a"])
	}
	if len(held["b"]) != 1 || held["b"][0].Session != "s-card" {
		t.Errorf("b: %+v", held["b"])
	}
}

// S4: the caller's own claim, an expired lease and a sync that never ran mark
// nothing, and no state file is created.
func TestChangeHoldersMarksNothing(t *testing.T) {
	root, now := holdersRepo(t), time.Now()
	if held := holdersOf(t, root, "me", now); len(held) != 0 {
		t.Errorf("never synced: %+v", held)
	}
	dir, _ := trackerStateDir(root)
	if _, err := os.Stat(filepath.Join(dir, syncStateFile)); !os.IsNotExist(err) {
		t.Errorf("state file created: %v", err)
	}
	holdersClaim(t, root, SessionInfo{ID: "me"}, "a/1.1", now)
	if held := holdersOf(t, root, "me", now); len(held) != 0 {
		t.Errorf("own claim: %+v", held)
	}
	if held := holdersOf(t, root, "other", now.Add(48*time.Hour)); len(held) != 0 {
		t.Errorf("expired lease: %+v", held)
	}
}

func TestChangeHoldersUnreadableState(t *testing.T) {
	root := holdersRepo(t)
	dir, _ := trackerStateDir(root)
	writeAt(t, filepath.Join(dir, syncStateFile), "{nope")
	if _, _, err := ChangeHolders(root, []string{"a"}, SessionInfo{ID: "me"}, time.Now()); err == nil {
		t.Fatal("want an error")
	}
}

// S13 and D8: a planning claim holds its change until its lease ends, and a
// released one does not say which change a session builds.
func TestChangeHoldersPlanClaim(t *testing.T) {
	root, now := holdersRepo(t), time.Now()
	planner := SessionInfo{ID: "planner", Worktree: gitToplevel(root)}
	holdersClaim(t, root, planner, "a/plan", now)
	if held := holdersOf(t, root, "me", now); len(held["a"]) != 1 || held["a"][0].Key != "a/plan" {
		t.Errorf("held: %+v", held)
	}
	if held := holdersOf(t, root, "me", now.Add(48*time.Hour)); len(held) != 0 {
		t.Errorf("expired: %+v", held)
	}
	if _, slug, ok := SessionChange(root, planner); !ok || slug != "a" {
		t.Errorf("planning session's change: %q %v", slug, ok)
	}

	scopeClaim(t, root, planner, "a/plan", true, now)
	scopeClaim(t, root, planner, "b/1.1", false, now)
	if _, slug, ok := SessionChange(root, planner); !ok || slug != "b" {
		t.Errorf("released planning claim still counted: %q %v", slug, ok)
	}

	scopeClaim(t, root, planner, "a/plan", false, now)
	if err := EndSession(root, planner, now); err != nil {
		t.Fatal(err)
	}
	if held := holdersOf(t, root, "me", now); len(held) != 0 {
		t.Errorf("ended: %+v", held)
	}
}

// S20: the Orca chat id is recorded only on the caller's own claims.
func TestOrcaChatClaimOnlyForCaller(t *testing.T) {
	root := holdersRepo(t)
	t.Setenv(orcaSessionEnv, "chat-1")
	t.Setenv("QRTX_SESSION", "me")
	for flag, want := range map[string]string{"": "chat-1", "me": "chat-1", "somebody-else": ""} {
		if got := ResolveSession(root, flag, "").OrcaChat; got != want {
			t.Errorf("flag %q: chat %q, want %q", flag, got, want)
		}
	}
}

// Q7: a session that claims its key again from an Orca chat keeps that chat's
// id, and a later claim without one does not erase it.
func TestOrcaChatClaimAgain(t *testing.T) {
	root, now := holdersRepo(t), time.Now()
	newFakeOrca(t, root)
	holdersClaim(t, root, SessionInfo{ID: "chatty"}, "a/1.1", now)
	for _, chat := range []string{"chat-1", ""} {
		holdersClaim(t, root, SessionInfo{ID: "chatty", OrcaChat: chat}, "a/1.1", now)
		if h := holdersOf(t, root, "me", now)["a"][0]; h.OrcaChat != "chat-1" {
			t.Errorf("after claiming with %q: chat %q, want chat-1", chat, h.OrcaChat)
		}
	}
}

// S18 and S19: the chat id is shown with the name `orca agent list` gives, and
// alone when Orca does not answer; without an id Orca is not asked.
func TestOrcaChatClaimNames(t *testing.T) {
	root, now := holdersRepo(t), time.Now()
	orca := newFakeOrca(t, root)
	holdersClaim(t, root, SessionInfo{ID: "plain"}, "b/1.1", now)
	holdersOf(t, root, "me", now)
	if calls := orca.calls(); len(calls) != 0 {
		t.Errorf("asked Orca without a chat id: %v", calls)
	}

	holdersClaim(t, root, SessionInfo{ID: "chatty", OrcaChat: "chat-1"}, "a/1.1", now)
	orca.answer("agent_list", `{"agents":[{"orcaSessionId":"chat-1","kind":"chat","title":"a · build"}]}`)
	if h := holdersOf(t, root, "me", now)["a"][0]; h.OrcaChat != "chat-1" || h.OrcaChatName != "a · build" {
		t.Errorf("named: %+v", h)
	} else if !strings.HasSuffix(h.Label(), ", orca chat a · build chat-1") {
		t.Errorf("label: %q", h.Label())
	}

	for name, break_ := range map[string]func(){
		"not listed":  func() { orca.answer("agent_list", `{"agents":[]}`) },
		"orca fails":  func() { orca.file("agent_list.exit", "1") },
		"orca absent": func() { OrcaBundleCLI = "/nonexistent"; t.Setenv("PATH", t.TempDir()) },
	} {
		break_()
		h := holdersOf(t, root, "me", now)["a"][0]
		if h.OrcaChat != "chat-1" || h.OrcaChatName != "" || !strings.HasSuffix(h.Label(), ", orca chat chat-1") {
			t.Errorf("%s: %+v %q", name, h, h.Label())
		}
	}
}

func TestChangeHoldersLabel(t *testing.T) {
	for _, c := range []struct {
		h    ChangeHolder
		want string
	}{
		{ChangeHolder{Session: "0123456789", Name: "bob"}, "bob (01234567)"},
		{ChangeHolder{Session: "0123456789", Name: "bob", NameShared: true}, "bob (01234567, shared name)"},
		{ChangeHolder{Session: "0123456789"}, "0123456789"},
	} {
		if got := c.h.Label(); got != c.want {
			t.Errorf("Label(%+v) = %q, want %q", c.h, got, c.want)
		}
	}
}
