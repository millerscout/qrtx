package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

// Tests for sync notice scope when sessions move, QRTX_REPO is set, and for
// a session's own events (change sync-notice-scope).

// scopeEnv isolates a test from the caller's repository and session.
func scopeEnv(t *testing.T) {
	t.Helper()
	clearRepoEnv(t)
	t.Setenv("QRTX_SESSION", "")
	t.Setenv("CLAUDE_ENV_FILE", "")
	chdir(t, t.TempDir())
}

func scopeProject(t *testing.T) string {
	t.Helper()
	root := newGitRepo(t, nil)
	if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte("sync:\n  lease: 1h\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, root, "add", "-A")
	mustGit(t, root, "commit", "-q", "-m", "project")
	return root
}

// scopeHook runs a sync hook command for session id working in cwd.
func scopeHook(t *testing.T, id, cwd string, args ...string) string {
	t.Helper()
	withHookStdin(t, hookJSON(id, cwd))
	out, errOut, err := run(t, append(append([]string{"sync"}, args...), "--hook")...)
	if err != nil || errOut != "" {
		t.Fatalf("sync %v in %s: %v %s", args, cwd, err, errOut)
	}
	return out
}

// scopeKeys reads id's inbox from cwd and returns "kind key" per notice.
func scopeKeys(t *testing.T, id, cwd string) []string {
	t.Helper()
	var evs []qrtx.SyncEvent
	if out := scopeHook(t, id, cwd, "inbox", "--json"); out != "" {
		if err := json.Unmarshal([]byte(out), &evs); err != nil {
			t.Fatalf("inbox json: %v\n%s", err, out)
		}
	}
	keys := []string{}
	for _, e := range evs {
		keys = append(keys, e.Kind+" "+e.Key)
	}
	return keys
}

func scopeWant(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

// scopePeer claims key in root as another session, through the library.
func scopePeer(t *testing.T, root, id, key string) {
	t.Helper()
	who := qrtx.ResolveSession(root, id, "")
	if _, err := qrtx.Heartbeat(root, who, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	if err := qrtx.Claim(root, who, key, false, time.Now(), false); err != nil {
		t.Fatal(err)
	}
}

// S6: one cursor follows a session across the worktrees of a repository.
func TestSyncScopeCwdAcrossWorktrees(t *testing.T) {
	scopeEnv(t)
	main := scopeProject(t)
	wt := filepath.Join(t.TempDir(), "wt")
	mustGit(t, main, "worktree", "add", "-q", "-b", "feature", wt)
	scopeHook(t, "A", main, "begin")

	scopePeer(t, main, "B", "k/1")
	scopeWant(t, "in the other worktree", scopeKeys(t, "A", wt), "claim k/1")
	scopePeer(t, main, "B", "k/2")
	scopeWant(t, "back in main", scopeKeys(t, "A", main), "claim k/2")
	scopeWant(t, "moving again", scopeKeys(t, "A", wt))

	// Releases are shown once too, whichever worktree A is in.
	who := qrtx.ResolveSession(main, "B", "")
	if err := qrtx.Claim(main, who, "k/1", true, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	scopeWant(t, "release in the other worktree", scopeKeys(t, "A", wt), "release k/1")
	if err := qrtx.Claim(main, who, "k/2", true, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	scopeWant(t, "release back in main", scopeKeys(t, "A", main), "release k/2")
	scopeWant(t, "after the releases", scopeKeys(t, "A", wt))
}

// S7: each repository has its own cursor. A first visit gets no history and
// a return gets only that repository's backlog.
func TestSyncScopeCwdAcrossRepos(t *testing.T) {
	scopeEnv(t)
	r1, r2, r3 := scopeProject(t), scopeProject(t), scopeProject(t)
	scopeHook(t, "A", r1, "begin")
	scopePeer(t, r2, "B2", "two/old")
	scopePeer(t, r3, "B3", "three/old")

	// The two first visits start the cursor in the two possible ways.
	scopeWant(t, "first visit, inbox first", scopeKeys(t, "A", r2))
	scopeHook(t, "A", r2, "heartbeat", "--quiet")
	scopeWant(t, "after the heartbeat", scopeKeys(t, "A", r2))
	scopeHook(t, "A", r3, "heartbeat", "--quiet")
	scopeWant(t, "first visit, heartbeat first", scopeKeys(t, "A", r3))

	scopePeer(t, r1, "B1", "one/new")
	scopePeer(t, r2, "B2", "two/new")
	scopeWant(t, "second repository", scopeKeys(t, "A", r2), "claim two/new")
	scopePeer(t, r3, "B3", "three/new")
	scopeWant(t, "back in the first", scopeKeys(t, "A", r1), "claim one/new")
	scopeWant(t, "third repository", scopeKeys(t, "A", r3), "claim three/new")
}

// S8: QRTX_REPO wins over the hook's cwd when both are projects
// (global-session-hooks D3).
func TestSyncScopeRepoEnvWins(t *testing.T) {
	scopeEnv(t)
	a, b := scopeProject(t), scopeProject(t)
	chdir(t, a)
	t.Setenv(qrtx.EnvRepo, b)
	scopeHook(t, "S", a, "begin")

	st, err := qrtx.ReadSyncStatus(b, time.Now())
	if err != nil || len(st.Sessions) != 1 || st.Sessions[0].ID != "S" {
		t.Fatalf("S should have joined B: %+v %v", st.Sessions, err)
	}
	if exists(filepath.Join(a, ".git", "sdd")) {
		t.Fatal("A got sync state")
	}
	scopePeer(t, b, "PB", "b/1")
	scopePeer(t, a, "PA", "a/1")
	scopeWant(t, "with QRTX_REPO", scopeKeys(t, "S", a), "claim b/1")

	// Without it the cwd decides again.
	t.Setenv(qrtx.EnvRepo, "")
	scopeHook(t, "S", a, "heartbeat", "--quiet")
	scopePeer(t, a, "PA", "a/2")
	scopeWant(t, "without QRTX_REPO", scopeKeys(t, "S", a), "claim a/2")
}

// S9: a session never hears its own claim, release, expiry or end, including
// those made with the session id the SessionStart hook exports.
func TestSyncScopeOwnEventsHidden(t *testing.T) {
	scopeEnv(t)
	root := scopeProject(t)
	scopeHook(t, "watcher", root, "begin")
	envFile := filepath.Join(t.TempDir(), "env")
	t.Setenv("CLAUDE_ENV_FILE", envFile)
	scopeHook(t, "own", root, "begin")
	t.Setenv("CLAUDE_ENV_FILE", "")
	raw, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	exported, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "export QRTX_SESSION=")
	if !ok {
		t.Fatalf("env file %q", raw)
	}

	// The agent's commands carry only the exported variable.
	chdir(t, root)
	t.Setenv("QRTX_SESSION", exported)
	agent := func(args ...string) {
		t.Helper()
		if _, errOut, err := run(t, append([]string{"sync", "claim"}, args...)...); err != nil || errOut != "" {
			t.Fatalf("claim %v: %v %s", args, err, errOut)
		}
	}
	agent("k/release")
	agent("k/release", "--release")
	// A claim made with a lease already over expires at the next command.
	own := qrtx.ResolveSession(root, "", "")
	if own.ID != "own" {
		t.Fatalf("agent session %q", own.ID)
	}
	if err := qrtx.EndSession(root, own, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := qrtx.Claim(root, own, "k/expire", false, time.Now().Add(-48*time.Hour), false); err != nil {
		t.Fatal(err)
	}
	scopePeer(t, root, "peer", "k/peer")
	t.Setenv("QRTX_SESSION", "")

	scopeWant(t, "own session", scopeKeys(t, "own", root), "claim k/peer")
	scopeWant(t, "another session", scopeKeys(t, "watcher", root),
		"claim k/release", "release k/release", "session_end ", "claim k/expire", "claim_expired k/expire", "claim k/peer")
}
