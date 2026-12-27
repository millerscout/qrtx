package qrtx

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	oldInfoA = `{"pid":11,"started":"2020-01-01T00:00:00Z","root":"/a"}`
	oldInfoB = `{"pid":12,"started":"2020-01-02T00:00:00Z","root":"/a"}`
)

// holdOldDaemon stands for a daemon from before proto: the lock is held and
// daemon.json has the three old keys. It returns the release.
func holdOldDaemon(t *testing.T, dir, info string) func() {
	t.Helper()
	unlock, ok, err := tryLockFile(filepath.Join(dir, daemonLockName))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	writeFile(t, dir, daemonInfoFile, info)
	var once sync.Once
	release := func() { once.Do(unlock) }
	t.Cleanup(release)
	return release
}

// ask is a heartbeat of a new session, so no debounce hides it.
func ask(t *testing.T, root, session string) HeartbeatResult {
	t.Helper()
	res, err := Heartbeat(root, SessionInfo{ID: session}, time.Now(), true)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func stopAsked(dir string) bool { return exists(filepath.Join(dir, daemonStopFile)) }

// runSuccessor starts a waiting successor in the test.
func runSuccessor(t *testing.T, root string) (*lockedBuffer, chan struct{}) {
	t.Helper()
	log := &lockedBuffer{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := runDaemon(root, log, true, true); err != nil {
			t.Errorf("successor: %v", err)
		}
	}()
	t.Cleanup(func() {
		select {
		case <-done:
			return
		default:
		}
		_, _ = StopDaemon(root, 10*time.Second)
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Errorf("successor did not return:\n%s", log)
		}
	})
	return log, done
}

func replacedRecord(t *testing.T, dir string) daemonReplaced {
	t.Helper()
	rec, ok, err := readDaemonReplaced(dir)
	if !ok || err != nil {
		t.Fatalf("no %s: %v", daemonReplacedFile, err)
	}
	return rec
}

// replacedWith runs one of S9's two commands against a daemon that is busy in
// a step, and lets its successor take over.
func replacedWith(t *testing.T, command func(root string) error) {
	f := newProgramFake(t)
	root, dir := programRepo(t)
	var steps atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	saved := daemonRootWork
	daemonRootWork = []daemonWork{func(string, io.Writer) {
		if steps.Add(1) == 1 {
			<-release
		}
	}}
	t.Cleanup(func() { daemonRootWork = saved })
	old := startTestDaemon(t, root, root)
	eventually(t, "the blocked step", func() bool { return steps.Load() == 1 })

	var successor chan struct{}
	var envs []string
	startDaemonProcess = func(root, _, _ string, _ []string, env ...string) error {
		f.starts.Add(1)
		envs = env
		_, successor = runSuccessor(t, root)
		return nil
	}
	t.Cleanup(unblock)
	var info DaemonInfo
	eventually(t, "daemon.json", func() bool {
		i, ok, err := readDaemonInfo(dir)
		info = i
		return ok && err == nil
	})
	b, _ := json.Marshal(map[string]any{"pid": info.PID, "started": info.Started, "root": info.Root})
	writeFile(t, dir, daemonInfoFile, string(b))

	if err := command(root); err != nil {
		t.Fatal(err)
	}
	if !old.running() || steps.Load() != 1 {
		t.Fatalf("the command waited for the old daemon:\n%s", old.log)
	}
	if f.starts.Load() != 1 || strings.Join(envs, ",") != envSuccessor+"=1,"+envReplaces+"=1" {
		t.Fatalf("starts %d, env %v", f.starts.Load(), envs)
	}
	unblock()
	returned(t, old)
	eventually(t, "the successor", func() bool {
		i, ok, err := readDaemonInfo(dir)
		return ok && err == nil && i.Proto == daemonProto && daemonRunning(dir)
	})
	if exists(filepath.Join(dir, daemonReplacedFile)) || stopAsked(dir) {
		t.Error("the successor left the request behind")
	}
	select {
	case <-successor:
		t.Error("the successor returned")
	default:
	}
}

func TestDaemonLegacyReplaced(t *testing.T) {
	replacedWith(t, func(root string) error {
		res, err := Heartbeat(root, SessionInfo{ID: "new"}, time.Now(), true)
		if err == nil && !res.DaemonStarted {
			return errors.New("not reported as started")
		}
		return err
	})
}

func TestDaemonLegacyClaim(t *testing.T) {
	replacedWith(t, func(root string) error {
		return Claim(root, SessionInfo{ID: "new"}, "c/1", false, time.Now(), true)
	})
}

func TestDaemonLegacyOnlyOnce(t *testing.T) {
	f := newProgramFake(t)
	root, dir := programRepo(t)
	holdOldDaemon(t, dir, oldInfoA)
	ask(t, root, "1")
	rec := replacedRecord(t, dir)
	if rec.PID != 11 || rec.Exe != f.path || rec.Size == 0 || f.starts.Load() != 1 || !stopAsked(dir) {
		t.Fatalf("record %+v, starts %d", rec, f.starts.Load())
	}
	_ = os.Remove(filepath.Join(dir, daemonStopFile))
	ask(t, root, "2")
	// S11: an old binary has started another old daemon meanwhile.
	writeFile(t, dir, daemonInfoFile, oldInfoB)
	ask(t, root, "3")
	if f.starts.Load() != 1 || stopAsked(dir) {
		t.Fatalf("asked again: starts %d", f.starts.Load())
	}
	f.write(t, "good and replaced")
	ask(t, root, "4")
	if f.starts.Load() != 2 || !stopAsked(dir) {
		t.Fatalf("a replaced program did not ask: starts %d", f.starts.Load())
	}
}

func TestDaemonLegacyAskedAgain(t *testing.T) {
	f := newProgramFake(t)
	root, dir := programRepo(t)
	holdOldDaemon(t, dir, oldInfoA)
	ask(t, root, "1")
	// Another program about the same daemon, inside two minutes.
	f.write(t, "good and replaced")
	ask(t, root, "2")
	if f.starts.Load() != 1 {
		t.Fatalf("the same daemon asked twice: %d", f.starts.Load())
	}
	// A replaced program about a different old daemon.
	writeFile(t, dir, daemonInfoFile, oldInfoB)
	ask(t, root, "3")
	if f.starts.Load() != 2 {
		t.Fatalf("starts %d", f.starts.Load())
	}
	// The same daemon once the record is over two minutes old.
	rec := replacedRecord(t, dir)
	rec.At = rec.At.Add(-3 * time.Minute)
	b, _ := json.Marshal(rec)
	writeFile(t, dir, daemonReplacedFile, string(b))
	ask(t, root, "4")
	if f.starts.Load() != 3 {
		t.Fatalf("starts %d", f.starts.Load())
	}
}

func TestDaemonLegacyUnknownInfo(t *testing.T) {
	f := newProgramFake(t)
	root, dir := programRepo(t)
	holdOldDaemon(t, dir, "{")
	ask(t, root, "1")
	_ = os.Remove(filepath.Join(dir, daemonInfoFile))
	ask(t, root, "2")
	if f.starts.Load() != 0 || stopAsked(dir) {
		t.Fatalf("stopped a daemon it knows nothing about: %d", f.starts.Load())
	}
}

func TestDaemonLegacyDisabled(t *testing.T) {
	f := newProgramFake(t)
	root, dir := programRepo(t)
	holdOldDaemon(t, dir, oldInfoA)
	t.Setenv("CI", "1")
	ask(t, root, "1")
	t.Setenv("CI", "")
	t.Setenv("QRTX_NO_DAEMON", "1")
	ask(t, root, "2")
	if f.starts.Load() != 0 || stopAsked(dir) || exists(filepath.Join(dir, daemonReplacedFile)) {
		t.Fatalf("starts %d", f.starts.Load())
	}
}

func TestDaemonLegacySpawnFails(t *testing.T) {
	f := newProgramFake(t)
	f.set(func() { f.startErr = errors.New("no such thing") })
	root, dir := programRepo(t)
	holdOldDaemon(t, dir, oldInfoA)
	res, err := Heartbeat(root, SessionInfo{ID: "1"}, time.Now(), true)
	if err != nil || res.DaemonStarted {
		t.Fatal(res.DaemonStarted, err)
	}
	if stopAsked(dir) || exists(filepath.Join(dir, daemonReplacedFile)) {
		t.Fatal("stopped or recorded without a successor")
	}
	state, err := os.ReadFile(filepath.Join(dir, syncStateFile))
	if err != nil || !strings.Contains(string(state), `"1"`) {
		t.Fatalf("the lease was dropped: %v %s", err, state)
	}
	log, err := os.ReadFile(filepath.Join(dir, syncLogFile))
	if err != nil || !strings.Contains(string(log), "no such thing") {
		t.Fatalf("the log does not say why: %v %s", err, log)
	}
}

func TestDaemonLegacyStopDuringWait(t *testing.T) {
	newProgramFake(t)
	noRootWork(t)
	root, dir := programRepo(t)
	release := holdOldDaemon(t, dir, oldInfoA)
	ask(t, root, "1")
	_, done := runSuccessor(t, root)
	// The stand-in cannot obey, so the stop times out.
	if _, err := StopDaemon(root, 100*time.Millisecond); err == nil {
		t.Fatal("stop succeeded")
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the successor still waits")
	}
	_ = os.Remove(filepath.Join(dir, daemonInfoFile))
	release()
	if daemonRunning(dir) {
		t.Fatal("the successor took the lock")
	}
}

func TestDaemonLegacyWaitTakesOver(t *testing.T) {
	newProgramFake(t)
	noRootWork(t)
	root, dir := programRepo(t)
	// The old lock file looks stale and nobody holds it, but daemon.json
	// still names the daemon: no takeover.
	ask(t, root, "1")
	writeFile(t, dir, daemonInfoFile, oldInfoA)
	rec := daemonReplaced{PID: 11, Started: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), At: time.Now()}
	b, _ := json.Marshal(rec)
	writeFile(t, dir, daemonReplacedFile, string(b))
	writeFile(t, dir, daemonLockName, "1")
	aged := time.Now().Add(-5 * time.Minute)
	if err := os.Chtimes(filepath.Join(dir, daemonLockName), aged, aged); err != nil {
		t.Fatal(err)
	}
	runSuccessor(t, root)
	holdsFor(t, 500*time.Millisecond, "took over while daemon.json names the old daemon", func() bool {
		info, _, _ := readDaemonInfo(dir)
		return info.PID == 11
	})
	_ = os.Remove(filepath.Join(dir, daemonLockName))
	_ = os.Remove(filepath.Join(dir, daemonInfoFile))
	eventually(t, "the takeover", func() bool {
		info, ok, err := readDaemonInfo(dir)
		return ok && err == nil && info.Proto == daemonProto && daemonRunning(dir)
	})
	if exists(filepath.Join(dir, daemonReplacedFile)) {
		t.Error("record left")
	}
}

func TestDaemonLegacyWaitGivesUp(t *testing.T) {
	newProgramFake(t)
	saved := daemonLegacyWait
	daemonLegacyWait = 300 * time.Millisecond
	t.Cleanup(func() { daemonLegacyWait = saved })
	root, dir := programRepo(t)
	holdOldDaemon(t, dir, oldInfoA)
	ask(t, root, "1")
	log, done := runSuccessor(t, root)
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("still waiting")
	}
	if !strings.Contains(log.String(), "the old daemon still runs") {
		t.Errorf("log:\n%s", log)
	}
	_ = os.Remove(filepath.Join(dir, daemonInfoFile))
}

func TestDaemonLegacyWaitLeavesForNewDaemon(t *testing.T) {
	newProgramFake(t)
	root, dir := programRepo(t)
	release := holdOldDaemon(t, dir, oldInfoA)
	ask(t, root, "1")
	writeFile(t, dir, daemonInfoFile, `{"pid":13,"proto":1,"version":"v9.0.0"}`)
	_, done := runSuccessor(t, root)
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("still waiting beside a new daemon")
	}
	release()
}

func TestDaemonLegacyTwoRepos(t *testing.T) {
	f := newProgramFake(t)
	a, dirA := programRepo(t)
	b, dirB := programRepo(t)
	holdOldDaemon(t, dirA, oldInfoA)
	holdOldDaemon(t, dirB, oldInfoB)
	ask(t, a, "1")
	if f.starts.Load() != 1 || !stopAsked(dirA) || stopAsked(dirB) || exists(filepath.Join(dirB, daemonReplacedFile)) {
		t.Fatalf("starts %d, stop a %v b %v", f.starts.Load(), stopAsked(dirA), stopAsked(dirB))
	}
	ask(t, b, "1")
	if f.starts.Load() != 2 || !stopAsked(dirB) {
		t.Fatalf("starts %d", f.starts.Load())
	}
}
