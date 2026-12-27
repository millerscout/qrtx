package qrtx

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const oldDaemonInfo = `{"pid":1,"started":"2020-01-01T00:00:00Z","root":"/old"}`

// liveRoot is a root with a live lease and its state folder.
func liveRoot(t *testing.T) (root, dir string) {
	t.Helper()
	root = t.TempDir()
	if _, err := Heartbeat(root, SessionInfo{ID: "A"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, dir
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// runTestDaemon runs RunDaemon in the test and stops it at cleanup, before
// any variable the test replaced earlier is restored.
func runTestDaemon(t *testing.T, root string) (*lockedBuffer, chan struct{}) {
	t.Helper()
	log := &lockedBuffer{}
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		if err := RunDaemon(root, log); err != nil {
			t.Errorf("daemon: %v", err)
		}
	}()
	t.Cleanup(func() {
		dir, _ := trackerStateDir(root)
		_ = os.WriteFile(filepath.Join(dir, daemonStopFile), nil, 0o644)
		select {
		case <-exited:
		case <-time.After(30 * time.Second):
			t.Errorf("daemon did not return:\n%s", log)
		}
	})
	return log, exited
}

func noRootWork(t *testing.T) {
	t.Helper()
	saved, savedSlow := daemonRootWork, daemonSlowWork
	daemonRootWork = []daemonWork{func(string, io.Writer) {}}
	daemonSlowWork = nil
	t.Cleanup(func() { daemonRootWork, daemonSlowWork = saved, savedSlow })
}

func TestDaemonInfoWrittenUnderGuard(t *testing.T) {
	noRootWork(t)
	root, dir := liveRoot(t)
	writeFile(t, dir, daemonInfoFile, oldDaemonInfo)
	runTestDaemon(t, root)
	seen := 0
	eventually(t, "the daemon", func() bool {
		if !daemonRunning(dir) {
			return false
		}
		info, exists, err := readDaemonInfo(dir)
		if err != nil {
			t.Fatalf("running daemon with an unreadable %s: %v", daemonInfoFile, err)
		}
		if exists && info.Proto != daemonProto {
			t.Fatalf("saw the stale %s: %+v", daemonInfoFile, info)
		}
		if exists {
			seen++
		}
		return seen > 20
	})
	info, _, _ := readDaemonInfo(dir)
	if info.PID != os.Getpid() || info.Version == "" || info.Exe == "" {
		t.Errorf("info %+v", info)
	}
	raw, _ := json.Marshal(DaemonInfo{})
	for _, k := range []string{`"proto"`, `"version"`, `"exe"`} {
		if !strings.Contains(string(raw), k) {
			t.Errorf("an empty DaemonInfo lacks %s: %s", k, raw)
		}
	}
}

func TestDaemonInfoWriteFails(t *testing.T) {
	noRootWork(t)
	t.Setenv("CI", "")
	t.Setenv("QRTX_NO_DAEMON", "")
	root, dir := liveRoot(t)
	writeFile(t, dir, daemonInfoFile, oldDaemonInfo)
	// A folder in the temporary file's place makes the write fail.
	if err := os.Mkdir(filepath.Join(dir, daemonInfoFile+".tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	log, _ := runTestDaemon(t, root)
	eventually(t, "the daemon", func() bool { return strings.Contains(log.String(), "started (") })
	if _, err := os.Stat(filepath.Join(dir, daemonInfoFile)); !os.IsNotExist(err) {
		t.Fatalf("stale %s left: %v", daemonInfoFile, err)
	}
	if _, err := Heartbeat(root, SessionInfo{ID: "B"}, time.Now(), true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, daemonStopFile)); !os.IsNotExist(err) {
		t.Fatalf("heartbeat stopped a daemon it knows nothing about: %v", err)
	}
}

func TestDaemonStatus(t *testing.T) {
	root, dir := liveRoot(t)
	st, err := ReadSyncStatus(root, time.Now())
	if err != nil || st.Daemon != nil {
		t.Fatalf("no daemon: %+v %v", st.Daemon, err)
	}
	unlock, ok, err := tryLockFile(filepath.Join(dir, daemonLockName))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	defer unlock()
	for name, body := range map[string]string{"old": oldDaemonInfo, "unreadable": "{", "missing": ""} {
		_ = os.Remove(filepath.Join(dir, daemonInfoFile))
		if body != "" {
			writeFile(t, dir, daemonInfoFile, body)
		}
		st, err := ReadSyncStatus(root, time.Now())
		if err != nil || st.Daemon == nil || st.Daemon.Version != unknownVersion || st.Daemon.Proto != 0 || st.Daemon.Exe != "" {
			t.Errorf("%s: %+v %v", name, st.Daemon, err)
		}
	}
	writeFile(t, dir, daemonInfoFile, `{"pid":2,"proto":1,"version":"v9.0.0","exe":"/bin/qrtx"}`)
	st, _ = ReadSyncStatus(root, time.Now())
	if st.Daemon.Version != "v9.0.0" || st.Daemon.Exe != "/bin/qrtx" || st.Daemon.Proto != 1 {
		t.Errorf("new: %+v", st.Daemon)
	}
}
