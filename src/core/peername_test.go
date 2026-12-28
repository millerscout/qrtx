package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const deadPID = 2147483646

// writeSessionFile writes one fake Claude Code session file.
func writeSessionFile(t *testing.T, dir string, pid int, id, name string, updated int64) {
	t.Helper()
	body := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"name":%q,"updatedAt":%d,"kind":"interactive"}`, pid, id, name, updated)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d-%d.json", pid, updated)), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sessionsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("QRTX_CLAUDE_SESSIONS_DIR", dir)
	return dir
}

func TestPeerNamesFindsName(t *testing.T) {
	dir := sessionsDir(t)
	writeSessionFile(t, dir, os.Getpid(), "375c1042-aaaa", "leben-ab", 10)
	got := PeerNames([]string{"375c1042-aaaa", "unknown"})
	if got["375c1042-aaaa"].Name != "leben-ab" || got["375c1042-aaaa"].IsShared() {
		t.Fatalf("got %+v", got)
	}
	if _, ok := got["unknown"]; ok {
		t.Fatalf("unknown id named: %+v", got)
	}
}

func TestPeerNamesFallsBackSilently(t *testing.T) {
	t.Setenv("QRTX_CLAUDE_SESSIONS_DIR", filepath.Join(t.TempDir(), "missing"))
	if got := PeerNames([]string{"a"}); len(got) != 0 {
		t.Fatalf("missing dir: %+v", got)
	}
	dir := sessionsDir(t)
	if err := os.WriteFile(filepath.Join(dir, "1.json"), []byte(`{"sessionId":"a","na`), 0o644); err != nil {
		t.Fatal(err)
	}
	writeSessionFile(t, dir, os.Getpid(), "a", "", 5)
	if got := PeerNames([]string{"a"}); len(got) != 0 {
		t.Fatalf("partial file or no name: %+v", got)
	}
}

func TestPeerNamesPrefersRunningThenNewest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no pid probe on Windows")
	}
	dir := sessionsDir(t)
	writeSessionFile(t, dir, deadPID, "a", "old-name", 99)
	writeSessionFile(t, dir, os.Getpid(), "a", "live-name", 1)
	if got := PeerNames([]string{"a"}); got["a"].Name != "live-name" {
		t.Fatalf("running process should win: %+v", got)
	}
	dir = sessionsDir(t)
	writeSessionFile(t, dir, deadPID, "b", "older", 1)
	writeSessionFile(t, dir, deadPID-1, "b", "newer", 2)
	if got := PeerNames([]string{"b"}); got["b"].Name != "newer" {
		t.Fatalf("newest updatedAt should win: %+v", got)
	}
}

func TestPeerNamesMarksSharedName(t *testing.T) {
	dir := sessionsDir(t)
	writeSessionFile(t, dir, os.Getpid(), "a", "sdd-e3", 1)
	writeSessionFile(t, dir, os.Getppid(), "b", "sdd-e3", 2)
	got := PeerNames([]string{"a", "b"})
	if got["a"].Shared != 2 || got["b"].Shared != 2 || !got["a"].IsShared() {
		t.Fatalf("got %+v", got)
	}
}

func TestPeerNamesStaleFileDoesNotShare(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no pid probe on Windows")
	}
	dir := sessionsDir(t)
	writeSessionFile(t, dir, os.Getpid(), "a", "x", 1)
	writeSessionFile(t, dir, deadPID, "b", "x", 2)
	got := PeerNames([]string{"a", "b"})
	if got["a"].IsShared() || got["b"].IsShared() {
		t.Fatalf("a dead pid must not make the name shared: %+v", got)
	}
}

func TestPeerNamesReadsEachCall(t *testing.T) {
	dir := sessionsDir(t)
	writeSessionFile(t, dir, os.Getpid(), "a", "first", 1)
	if PeerNames([]string{"a"})["a"].Name != "first" {
		t.Fatal("first name")
	}
	writeSessionFile(t, dir, os.Getpid(), "a", "second", 2)
	if got := PeerNames([]string{"a"})["a"].Name; got != "second" {
		t.Fatalf("rename not seen: %q", got)
	}
}
