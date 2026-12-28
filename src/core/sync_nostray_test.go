package qrtx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pollT waits up to d for cond.
func pollT(d time.Duration, cond func() bool) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return true
		}
	}
	return cond()
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// strayRepo is a git repository with a fast tick and lease, plus helpers.
func strayRepo(t *testing.T, lease string) string {
	t.Helper()
	root := newGitRepoT(t)
	writeT(t, root, RepoConfigFile, "sync:\n  tick: 100ms\n  lease: "+lease+"\n")
	gitT(t, root, "add", ".")
	gitT(t, root, "commit", "-q", "-m", "cfg")
	return root
}

type testDaemon struct {
	log  *lockedBuffer
	done chan error
}

func (d *testDaemon) running() bool {
	select {
	case <-d.done:
		return false
	default:
		return true
	}
}

// startTestDaemon runs RunDaemon(root) and stops it (via stopRoot) at cleanup.
func startTestDaemon(t *testing.T, root, stopRoot string) *testDaemon {
	t.Helper()
	d := &testDaemon{log: &lockedBuffer{}, done: make(chan error)}
	go func() {
		if err := RunDaemon(root, d.log); err != nil {
			d.log.Write([]byte("RunDaemon error: " + err.Error() + "\n"))
		}
		close(d.done)
	}()
	t.Cleanup(func() {
		if d.running() {
			_, _ = StopDaemon(stopRoot, 10*time.Second)
			select {
			case <-d.done:
			case <-time.After(10 * time.Second):
				t.Errorf("daemon did not stop:\n%s", d.log)
			}
		}
	})
	if !pollT(5*time.Second, func() bool { return strings.Contains(d.log.String(), "started (") }) {
		t.Fatalf("daemon did not start:\n%s", d.log)
	}
	return d
}

func TestEnsureStateDirMissingRoot(t *testing.T) {
	tmp := t.TempDir()
	missing := filepath.Join(tmp, "gone", "wt")
	_, err := ensureTrackerStateDir(missing)
	if !errors.Is(err, errRepoRootMissing) || !strings.Contains(err.Error(), missing) {
		t.Fatalf("err = %v", err)
	}
	if exists(filepath.Join(tmp, "gone")) {
		t.Fatal("a parent of the missing root was created")
	}
	file := filepath.Join(tmp, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureTrackerStateDir(file); !errors.Is(err, errRepoRootMissing) {
		t.Fatalf("file root: %v", err)
	}
	if exists(filepath.Join(file, ".sdd")) {
		t.Fatal("state dir created under a file")
	}
}

func TestAppendMoveMissingRoot(t *testing.T) {
	tmp := t.TempDir()
	missing := filepath.Join(tmp, "gone", "wt")
	err := appendMove(missing, moveRecord{})
	if !errors.Is(err, errRepoRootMissing) || !strings.Contains(err.Error(), missing) {
		t.Fatalf("err = %v", err)
	}
	if exists(filepath.Join(tmp, "gone")) {
		t.Fatal("appendMove created the missing root")
	}
}

func TestSyncStateFirstUse(t *testing.T) {
	plain := t.TempDir()
	if _, err := Heartbeat(plain, SessionInfo{ID: "a"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"state.json", ".gitignore"} {
		if !exists(filepath.Join(plain, ".sdd", f)) {
			t.Errorf("outside git: .sdd/%s missing", f)
		}
	}
	repo := newGitRepoT(t)
	if _, err := Heartbeat(repo, SessionInfo{ID: "a"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(repo, ".git", "sdd", "state.json")) {
		t.Error("in git: state not under .git/sdd")
	}
	if exists(filepath.Join(repo, ".sdd")) {
		t.Error("in git: .sdd appeared in the work tree")
	}
}

func TestDaemonSurvivesStartRootRemoval(t *testing.T) {
	a := strayRepo(t, "1h")
	b := filepath.Join(t.TempDir(), "B")
	gitT(t, a, "worktree", "add", "-q", "-b", "other", b, "main")
	now := time.Now()
	for root, id := range map[string]string{a: "sa", b: "sb"} {
		if _, err := Heartbeat(root, SessionInfo{ID: id}, now, false); err != nil {
			t.Fatal(err)
		}
	}
	d := startTestDaemon(t, b, a)
	gitT(t, a, "worktree", "remove", "--force", b)
	time.Sleep(600 * time.Millisecond) // several ticks
	if exists(b) {
		t.Fatalf("removed worktree came back:\n%s", d.log)
	}
	if !d.running() {
		t.Fatalf("daemon exited:\n%s", d.log)
	}
	st, err := ReadSyncStatus(a, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	live := false
	for _, s := range st.Sessions {
		live = live || (s.ID == "sa" && s.Live)
	}
	if !live || !exists(filepath.Join(a, ".git", "sdd", "state.json")) {
		t.Fatalf("status %+v", st)
	}

	// S11: an unreadable state is logged and retried, not fatal.
	statePath := filepath.Join(a, ".git", "sdd", "state.json")
	good, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	logged := pollT(3*time.Second, func() bool { return strings.Contains(d.log.String(), "tick:") })
	time.Sleep(300 * time.Millisecond)
	if err := os.WriteFile(statePath, good, 0o644); err != nil {
		t.Fatal(err)
	}
	if !logged || !d.running() {
		t.Fatalf("logged=%v running=%v:\n%s", logged, d.running(), d.log)
	}
	if n := strings.Count(d.log.String(), "tick:"); n > 12 {
		t.Fatalf("tick errors spin: %d lines", n)
	}
}

func TestDaemonSkipsMissingRoot(t *testing.T) {
	// S4: a secondary root is removed; the daemon keeps draining the other.
	a := strayRepo(t, "1h")
	b := filepath.Join(t.TempDir(), "B")
	gitT(t, a, "worktree", "add", "-q", "-b", "other", b, "main")
	now := time.Now()
	for root, id := range map[string]string{a: "sa", b: "sb"} {
		if _, err := Heartbeat(root, SessionInfo{ID: id}, now, false); err != nil {
			t.Fatal(err)
		}
	}
	d := startTestDaemon(t, a, a)
	gitT(t, a, "worktree", "remove", "--force", b)
	entry, err := queueEntry(a, "k", OpCreateIssue, fileBackendName, "", "", CreateIssueInput{Title: "queued"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(a, []OutboxEntry{entry}); err != nil {
		t.Fatal(err)
	}
	if !pollT(5*time.Second, func() bool { l, _ := ListOutbox(a); return len(l) == 0 }) {
		t.Fatalf("outbox not drained:\n%s", d.log)
	}
	if exists(b) || !d.running() {
		t.Fatalf("b exists=%v running=%v:\n%s", exists(b), d.running(), d.log)
	}

	// S5: every live root removed; nothing returns, the daemon exits once
	// the leases end.
	a2 := strayRepo(t, "1s")
	b2 := filepath.Join(t.TempDir(), "B2")
	gitT(t, a2, "worktree", "add", "-q", "-b", "other2", b2, "main")
	if _, err := Heartbeat(b2, SessionInfo{ID: "sb2"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	d2 := startTestDaemon(t, a2, a2)
	gitT(t, a2, "worktree", "remove", "--force", b2)
	select {
	case <-d2.done:
	case <-time.After(10 * time.Second):
		t.Fatalf("daemon did not exit:\n%s", d2.log)
	}
	if exists(b2) || !strings.Contains(d2.log.String(), "exiting: no live sessions") {
		t.Fatalf("b2 exists=%v:\n%s", exists(b2), d2.log)
	}
}

// removeAllRetry is os.RemoveAll that tries again every 10 ms until it works or
// limit has passed, and returns the last error. A daemon that is still writing
// under the folder can add a file between RemoveAll's read of a directory and
// its removal, which fails with "directory not empty" and is gone on the next try.
func removeAllRetry(path string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		err := os.RemoveAll(path)
		if err == nil || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// fix-daemon-state-dir-test-flake S3: a folder that cannot be removed ends in
// its own error once the limit has passed, and one that can is removed.
func TestRemoveAllRetry(t *testing.T) {
	skipOnWindows(t, "directory permissions")
	if os.Geteuid() == 0 {
		t.Skip("root removes folders whatever their permissions")
	}
	ok := filepath.Join(t.TempDir(), "ok")
	writeT(t, ok, "a/b.txt", "x")
	if err := removeAllRetry(ok, time.Second); err != nil || exists(ok) {
		t.Fatalf("removable folder: err %v exists %v", err, exists(ok))
	}

	stuck := filepath.Join(t.TempDir(), "stuck")
	writeT(t, stuck, "locked/file.txt", "x")
	if err := os.Chmod(filepath.Join(stuck, "locked"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(stuck, "locked"), 0o700) })
	start := time.Now()
	if err := removeAllRetry(stuck, 100*time.Millisecond); err == nil {
		t.Fatal("a folder that cannot be removed returned no error")
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Fatal("it gave up before the limit")
	}
}

func TestDaemonExitsWhenStateDirGone(t *testing.T) {
	root := t.TempDir()
	writeT(t, root, RepoConfigFile, "sync:\n  tick: 100ms\n")
	if _, err := Heartbeat(root, SessionInfo{ID: "a"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	d := startTestDaemon(t, root, root)
	// The daemon keeps ticking while its folder goes, so a write can race the removal.
	if err := removeAllRetry(root, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.done:
	case <-time.After(2 * time.Second):
		t.Fatalf("daemon did not exit:\n%s", d.log)
	}
	if exists(root) {
		t.Fatalf("root came back:\n%s", d.log)
	}
	if n := strings.Count(d.log.String(), "\n"); n > 5 {
		t.Fatalf("hot loop, %d log lines:\n%s", n, d.log)
	}
}
