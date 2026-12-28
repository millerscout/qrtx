package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

func withHookStdin(t *testing.T, body string) {
	t.Helper()
	prev := hookStdin
	hookStdin = strings.NewReader(body)
	t.Cleanup(func() { hookStdin = prev })
}

func TestSyncHeartbeatCLI(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), nil, 0o644) // hooks act only in qrtx projects
	t.Setenv(qrtx.EnvRepo, root)
	hookJSON, _ := json.Marshal(map[string]string{"session_id": "abc", "cwd": root, "hook_event_name": "UserPromptSubmit"})
	withHookStdin(t, string(hookJSON)) // json.Marshal escapes Windows backslashes
	if out, _, err := run(t, "sync", "heartbeat", "--hook"); err != nil || !strings.Contains(out, "abc: lease until") {
		t.Fatalf("%q %v", out, err)
	}
	out, _, _ := run(t, "sync", "status", "--json")
	var st qrtx.SyncStatus
	if err := json.Unmarshal([]byte(out), &st); err != nil || len(st.Sessions) != 1 || st.Sessions[0].ID != "abc" || !st.Sessions[0].Live {
		t.Fatalf("status %s %v", out, err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	// An unwritable state dir warns and still exits 0.
	r2 := t.TempDir()
	t.Setenv(qrtx.EnvRepo, r2)
	_ = os.MkdirAll(filepath.Join(r2, ".sdd"), 0o755)
	_ = os.Chmod(filepath.Join(r2, ".sdd"), 0o500)
	defer os.Chmod(filepath.Join(r2, ".sdd"), 0o755)
	_, errOut, err := run(t, "sync", "heartbeat", "--session", "x")
	if err != nil || !strings.Contains(errOut, "warning") {
		t.Fatalf("unwritable: %q %v", errOut, err)
	}
}

func TestSyncClaimCLI(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if out, _, err := run(t, "sync", "claim", "demo/1.1", "--session", "A"); err != nil || !strings.Contains(out, "sync not enabled; claim skipped") {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".sdd")); err == nil {
		t.Fatal("claim created the state dir")
	}
	run(t, "sync", "heartbeat", "--session", "A")
	run(t, "sync", "heartbeat", "--session", "B")
	if out, _, err := run(t, "sync", "claim", "demo/1.1", "--session", "A"); err != nil || !strings.Contains(out, "claimed demo/1.1 for A") {
		t.Fatalf("%q %v", out, err)
	}
	if _, _, err := run(t, "sync", "claim", "demo/1.1", "--session", "B"); err == nil || !strings.Contains(err.Error(), "claimed by session A") {
		t.Fatalf("conflict: %v", err)
	}
}

func TestSyncInboxCLI(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), nil, 0o644) // hooks act only in qrtx projects
	t.Setenv(qrtx.EnvRepo, root)
	run(t, "sync", "heartbeat", "--session", "A")
	run(t, "sync", "heartbeat", "--session", "B")
	for i := 0; i < 25; i++ {
		run(t, "sync", "claim", "task/"+string(rune('a'+i)), "--session", "A")
	}
	cwd, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	hook := `{"session_id":"B","cwd":` + string(cwd) + `}`
	withHookStdin(t, hook)
	out, _, err := run(t, "sync", "inbox", "--hook", "--brief")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 12 || !strings.HasPrefix(lines[11], "…and 15 more") {
		t.Fatalf("brief:\n%s", out)
	}
	rest, _, err := run(t, "sync", "inbox", "--session", "B")
	if err != nil || strings.Count(rest, "claimed task/") != 15 || !strings.Contains(rest, "task/k") || strings.Contains(rest, "task/j ") {
		t.Fatalf("remainder: %v\n%s", err, rest)
	}
	withHookStdin(t, hook)
	if out, _, _ := run(t, "sync", "inbox", "--hook", "--brief"); strings.TrimSpace(out) != "" {
		t.Fatalf("nothing new should print nothing: %q", out)
	}
}

func TestSyncWatch(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	run(t, "sync", "heartbeat", "--session", "A")
	run(t, "sync", "claim", "old/1", "--session", "A")
	watchStop = make(chan struct{})
	watchPoll = 20 * time.Millisecond
	defer func() { watchStop = nil; watchPoll = 500 * time.Millisecond }()
	var out lockedBuf
	done := make(chan error)
	go func() { done <- Run([]string{"sync", "watch"}, &out, &bytes.Buffer{}) }()
	time.Sleep(100 * time.Millisecond)
	run(t, "sync", "claim", "new/1", "--session", "A")
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(out.String(), "new/1") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	close(watchStop)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s := out.String(); !strings.Contains(s, "A claimed new/1") || strings.Contains(s, "old/1") {
		t.Fatalf("watch output %q", s)
	}
}

type lockedBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func TestHooksCLI(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if out, _, err := run(t, "skills", "install", "--hooks"); err != nil || !strings.Contains(out, "updated "+filepath.Join(root, ".claude", "settings.local.json")) {
		t.Fatalf("%q %v", out, err)
	}
	if out, _, _ := run(t, "skills", "install", "--hooks"); !strings.Contains(out, "unchanged "+filepath.Join(root, ".claude", "settings.local.json")) {
		t.Fatalf("re-run: %q", out)
	}
	if out, _, err := run(t, "skills", "install", "--hooks", "--shared"); err != nil || !strings.Contains(out, filepath.Join(root, ".claude", "settings.json")) {
		t.Fatalf("shared: %q %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "settings.json")); err != nil {
		t.Fatal("--shared did not write settings.json")
	}
}

func TestSyncUnattributedCLI(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), nil, 0o644) // hooks act only in qrtx projects
	t.Setenv(qrtx.EnvRepo, root)
	t.Setenv("QRTX_SESSION", "")
	t.Setenv("QRTX_NO_DAEMON", "1")
	const warning = "warning: no session id; set QRTX_SESSION or run inside a qrtx-hooked session"
	warns := func(want bool, args ...string) {
		t.Helper()
		_, errOut, err := run(t, args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if got := strings.Contains(errOut, warning); got != want {
			t.Errorf("%v: warning %v, want %v (%q)", args, got, want, errOut)
		}
	}
	// A hook without a session id falls back silently, and is flagged.
	defer func(r io.Reader) { hookStdin = r }(hookStdin)
	for _, cmd := range []string{"begin", "heartbeat", "inbox", "end"} {
		hookStdin = strings.NewReader("{}")
		if cmd == "end" {
			out, _, err := run(t, "sync", "status")
			if err != nil || !strings.Contains(out, " (unattributed)") {
				t.Fatalf("hook fallback not flagged: %q %v", out, err)
			}
		}
		warns(false, "sync", cmd, "--hook")
	}
	for _, args := range [][]string{{"heartbeat"}, {"begin"}, {"claim", "demo/1.1", "--release"}, {"inbox"}, {"end"}} {
		warns(true, append([]string{"sync"}, args...)...)
		warns(false, append(append([]string{"sync"}, args...), "--session", "A")...)
		t.Setenv("QRTX_SESSION", "B")
		warns(false, append([]string{"sync"}, args...)...)
		t.Setenv("QRTX_SESSION", "")
	}
	run(t, "sync", "heartbeat")
	run(t, "sync", "heartbeat", "--session", "A")
	warns(false, "sync", "status")
	defer func(c chan struct{}) { watchStop = c }(watchStop)
	watchStop = make(chan struct{})
	close(watchStop)
	warns(false, "sync", "watch")
	out, _, err := run(t, "sync", "status")
	if err != nil || strings.Count(out, "(unattributed)") != 1 || strings.Contains(out, "session A (unattributed)") {
		t.Fatalf("status: %q %v", out, err)
	}
	if out, _, err := run(t, "sync", "status", "--json"); err != nil || strings.Count(out, `"unattributed": true`) != 1 || strings.Contains(out, `"unattributed": false`) {
		t.Fatalf("status json: %q %v", out, err)
	}
}

func TestSyncStatusOutboxWithoutSync(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	out, _, err := run(t, "sync", "status")
	if err != nil || !strings.Contains(out, "sync not enabled here") || !strings.Contains(out, "outbox: 0 pending") {
		t.Fatalf("status: %q %v", out, err)
	}
}

func TestSyncInboxProposals(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), nil, 0o644)
	t.Setenv(qrtx.EnvRepo, root)
	cwd, _ := json.Marshal(root)
	hook := `{"session_id":"B","cwd":` + string(cwd) + `}`
	withHookStdin(t, hook)
	if out, _, _ := run(t, "sync", "inbox", "--hook", "--brief"); strings.TrimSpace(out) != "" {
		t.Fatalf("no proposals should print nothing: %q", out)
	}
	if _, _, err := run(t, "constitution", "propose", "Alpha rule", "--body", "do alpha", "--evidence", "ev one"); err != nil {
		t.Fatal(err)
	}
	withHookStdin(t, hook)
	if out, _, _ := run(t, "sync", "inbox", "--json", "--session", "B"); strings.Contains(out, "Constitution") {
		t.Fatalf("--json printed proposals: %q", out)
	}
	if out, _, _ := run(t, "sync", "inbox", "--session", "B"); strings.Contains(out, "Constitution") {
		t.Fatalf("no --hook printed proposals: %q", out)
	}
	withHookStdin(t, hook)
	out, _, _ := run(t, "sync", "inbox", "--hook", "--brief")
	if !strings.Contains(out, "Constitution proposals waiting:") || !strings.Contains(out, "P1 Alpha rule — do alpha (evidence: ev one)") {
		t.Fatalf("offer: %q", out)
	}
	withHookStdin(t, hook)
	if out, _, _ := run(t, "sync", "inbox", "--hook", "--brief"); strings.TrimSpace(out) != "" {
		t.Fatalf("offered twice within the hour: %q", out)
	}
}

func TestSyncInboxProposalsAfterCappedEvents(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), nil, 0o644)
	t.Setenv(qrtx.EnvRepo, root)
	run(t, "sync", "heartbeat", "--session", "A")
	run(t, "sync", "heartbeat", "--session", "B")
	for i := 0; i < 25; i++ {
		run(t, "sync", "claim", "task/"+string(rune('a'+i)), "--session", "A")
	}
	if _, _, err := run(t, "constitution", "propose", "Alpha rule", "--evidence", "ev"); err != nil {
		t.Fatal(err)
	}
	cwd, _ := json.Marshal(root)
	withHookStdin(t, `{"session_id":"B","cwd":`+string(cwd)+`}`)
	out, _, err := run(t, "sync", "inbox", "--hook", "--brief")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 15 || !strings.HasPrefix(lines[11], "…and 15 more") || lines[12] != "Constitution proposals waiting:" || !strings.HasPrefix(lines[13], "- P1 ") || !strings.Contains(lines[14], "Never cite a proposal by ID alone") {
		t.Fatalf("order:\n%s", out)
	}
}

func TestSyncInboxProposalsOutsideProject(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, qrtx.RepoConfigFile)
	_ = os.WriteFile(cfg, nil, 0o644)
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "constitution", "propose", "Alpha rule", "--evidence", "ev"); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(cfg)
	cwd, _ := json.Marshal(root)
	withHookStdin(t, `{"session_id":"B","cwd":`+string(cwd)+`}`)
	if out, _, _ := run(t, "sync", "inbox", "--hook", "--brief"); strings.TrimSpace(out) != "" {
		t.Fatalf("printed outside a project: %q", out)
	}
	if out, _, _ := run(t, "constitution", "list", "--json"); !strings.Contains(out, `"offered_at": "0001-01-01T00:00:00Z"`) {
		t.Fatalf("marked offered outside a project: %s", out)
	}
}

// A repository root that does not exist gets no state and no daemon.
func TestSyncMissingRoot(t *testing.T) {
	tmp := t.TempDir()
	missing := filepath.Join(tmp, "gone", "wt")
	t.Setenv(qrtx.EnvRepo, missing)
	untouched := func(what string) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(tmp, "gone")); err == nil {
			t.Fatalf("%s created %s", what, filepath.Join(tmp, "gone"))
		}
	}

	hookJSON, _ := json.Marshal(map[string]string{"session_id": "abc", "cwd": missing, "hook_event_name": "UserPromptSubmit"})
	withHookStdin(t, string(hookJSON))
	out, errOut, err := run(t, "sync", "heartbeat", "--hook")
	if err != nil || strings.Contains(out, "started sync daemon") {
		t.Fatalf("hook: %q %q %v", out, errOut, err)
	}
	untouched("hook heartbeat")

	out, _, err = run(t, "sync", "status")
	if err != nil || !strings.Contains(out, "sync not enabled here") {
		t.Fatalf("status: %q %v", out, err)
	}
	untouched("status")

	out, errOut, err = run(t, "sync", "heartbeat", "--session", "x")
	if err != nil || strings.Contains(out, "started sync daemon") || !strings.Contains(errOut, missing) {
		t.Fatalf("heartbeat: %q %q %v", out, errOut, err)
	}
	untouched("heartbeat")
}
