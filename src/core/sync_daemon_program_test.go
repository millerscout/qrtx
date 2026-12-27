package qrtx

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// programFake stands in for the program file, its trial and the start of a
// successor; tests here never start the real DaemonCommand.
type programFake struct {
	path string

	trials atomic.Int32
	starts atomic.Int32

	mu       sync.Mutex
	trialErr func(body string) error
	startErr error
	started  []string // "root|extra env"
}

const goodProgram = "good"

func (f *programFake) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// write replaces the program; a longer body is a different size.
func (f *programFake) write(t *testing.T, body string) {
	t.Helper()
	if err := writeFileRename(f.path, []byte(body)); err != nil {
		t.Fatal(err)
	}
}

func newProgramFake(t *testing.T) *programFake {
	t.Helper()
	t.Setenv("CI", "")
	t.Setenv("QRTX_NO_DAEMON", "")
	shortWake(t)
	f := &programFake{path: filepath.Join(t.TempDir(), "qrtx")}
	f.write(t, goodProgram)
	f.trialErr = func(body string) error {
		if strings.HasPrefix(body, goodProgram) {
			return nil
		}
		return errors.New("exit status 1")
	}
	savedCmd, savedExe, savedTrial, savedStart := DaemonCommand, runningExecutable, daemonTrial, startDaemonProcess
	savedVersion, savedRead, savedRetry := currentVersion, readBinVersion, programRetry
	DaemonCommand = func() (string, []string, error) { return f.path, []string{"sync", "serve"}, nil }
	runningExecutable = func() (string, error) { return f.path, nil }
	currentVersion = func() string { return "v1.0.0" }
	readBinVersion = func(string) (string, error) { return "v1.0.0", nil }
	daemonTrial = func(_ context.Context, path, _ string) error {
		f.trials.Add(1)
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.trialErr(string(b))
	}
	startDaemonProcess = func(root, _, _ string, _ []string, env ...string) error {
		f.starts.Add(1)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.started = append(f.started, root+"|"+strings.Join(env, ","))
		return f.startErr
	}
	// Restored after the daemon has stopped: cleanups run last in, first out.
	t.Cleanup(func() {
		DaemonCommand, runningExecutable, daemonTrial, startDaemonProcess = savedCmd, savedExe, savedTrial, savedStart
		currentVersion, readBinVersion, programRetry = savedVersion, savedRead, savedRetry
	})
	return f
}

// programRepo is a repository with one live session and a fast tick.
func programRepo(t *testing.T) (root, dir string) {
	t.Helper()
	root = strayRepo(t, "1h")
	join(t, root, "s")
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, dir
}

func returned(t *testing.T, d *testDaemon) {
	t.Helper()
	select {
	case <-d.done:
	case <-time.After(30 * time.Second):
		t.Fatalf("daemon did not return:\n%s", d.log)
	}
}

func holdsFor(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if !ok() {
			t.Fatalf("%s", what)
		}
	}
}

func TestDaemonProgramWatch(t *testing.T) {
	f := newProgramFake(t)
	now := time.Now()
	serve := []string{"sync", "serve"}
	w := newProgramWatch(f.path, serve)
	check := func(want programState) {
		t.Helper()
		if got := w.check(now); got != want {
			t.Errorf("state %d, want %d", got, want)
		}
	}
	for range 3 {
		check(programUnchanged)
	}

	// Gone, as between the two renames of an update on Windows.
	if err := os.Rename(f.path, f.path+".old"); err != nil {
		t.Fatal(err)
	}
	check(programMissing)
	f.write(t, "good and new")
	check(programChanging)
	check(programReady)
	check(programReady)
	f.write(t, "good and newer still")
	check(programChanging)
	check(programReady)

	// Same size, another time.
	w.recorded, _ = stampFile(f.path)
	check(programUnchanged)
	later := w.recorded.mod.Add(time.Hour)
	if err := os.Chtimes(f.path, later, later); err != nil {
		t.Fatal(err)
	}
	check(programChanging)
	check(programReady)

	stamp, _ := stampFile(f.path)
	if !w.refuse(stamp, now) {
		t.Error("first refusal not reported")
	}
	check(programUnchanged)
	now = now.Add(programRetry + time.Second)
	check(programReady)
	if w.refuse(stamp, now) {
		t.Error("the same file reported twice")
	}
	f.write(t, "good but different")
	check(programChanging)
	check(programReady)

	// S2: the file already holds another version when the watch starts.
	readBinVersion = func(string) (string, error) { return "v1.0.1", nil }
	w = newProgramWatch(f.path, serve)
	check(programChanging)
	check(programReady)
	currentVersion = func() string { return "(devel)" }
	w = newProgramWatch(f.path, serve)
	check(programUnchanged)

	// S19: the watch is off.
	off := func(name string) {
		t.Helper()
		if !w.off {
			t.Errorf("%s: watch is on", name)
		}
	}
	w = newProgramWatch(f.path, []string{"sync", "serve", "--x"})
	off("other arguments")
	w = newProgramWatch(f.path+"-host", serve)
	off("another program")
	t.Setenv("CI", "1")
	w = newProgramWatch(f.path, serve)
	off("CI")
	t.Setenv("CI", "")
	t.Setenv("QRTX_NO_DAEMON", "1")
	w = newProgramWatch(f.path, serve)
	off("QRTX_NO_DAEMON")
	f.write(t, "good and replaced again")
	check(programUnchanged)
	check(programUnchanged)
}

func TestDaemonProgramTrial(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts")
	}
	dir := t.TempDir()
	script := func(body string) string {
		path := filepath.Join(dir, "p")
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if err := runDaemonTrial(context.Background(), script("exit 0"), dir); err != nil {
		t.Errorf("good: %v", err)
	}
	if err := runDaemonTrial(context.Background(), script("exit 1"), dir); err == nil {
		t.Error("a failing program passed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := runDaemonTrial(ctx, script("exec sleep 60"), dir); err == nil {
		t.Error("a hanging program passed")
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("the context did not end the trial: %s", d)
	}
}

func TestDaemonProgramSuccessorKeepsStop(t *testing.T) {
	noRootWork(t)
	root, dir := liveRoot(t)
	writeFile(t, dir, daemonStopFile, "")
	t.Setenv(envSuccessor, "1")
	log := &lockedBuffer{}
	done := make(chan error, 1)
	go func() { done <- RunDaemon(root, log) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("successor ignored the stop file:\n%s", log)
	}
	if !strings.Contains(log.String(), "exiting: stop requested") {
		t.Errorf("log:\n%s", log)
	}
	if v := os.Getenv(envSuccessor); v != "" {
		t.Errorf("%s still set: %q", envSuccessor, v)
	}
}

func TestDaemonProgramReplaced(t *testing.T) {
	noRootWork(t)
	f := newProgramFake(t)
	root, dir := programRepo(t)
	if err := Claim(root, SessionInfo{ID: "s"}, "c/1", false, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	d := startTestDaemon(t, root, root)

	// S3: many checks of an unchanged file start no trial.
	holdsFor(t, 500*time.Millisecond, "a trial for an unchanged file", func() bool { return f.trials.Load() == 0 && d.running() })

	readBinVersion = func(string) (string, error) { return "v1.0.1", nil }
	f.write(t, "good and new")
	returned(t, d)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.started) != 1 || !strings.HasSuffix(f.started[0], "|"+envSuccessor+"=1") {
		t.Fatalf("started %v", f.started)
	}
	if daemonRunning(dir) || exists(filepath.Join(dir, daemonInfoFile)) {
		t.Error("the old daemon left its lock or daemon.json")
	}
	if s := d.log.String(); !strings.Contains(s, "was replaced (running v1.0.0, file v1.0.1)") {
		t.Errorf("log:\n%s", s)
	}
	st, err := ReadSyncStatus(root, time.Now())
	if err != nil || len(st.Sessions) != 1 || !st.Sessions[0].Live || len(st.Claims) != 1 {
		t.Errorf("sessions and claims: %+v %v", st, err)
	}
}

func TestDaemonProgramPartial(t *testing.T) {
	passes := countPasses(t)
	f := newProgramFake(t)
	root, _ := programRepo(t)
	d := startTestDaemon(t, root, root)
	eventually(t, "a pass", func() bool { return passes.Load() > 0 })

	f.write(t, "half")
	eventually(t, "the trial", func() bool { return f.trials.Load() == 1 })
	before := passes.Load()
	eventually(t, "passes after the refusal", func() bool { return passes.Load() > before+5 })
	if n := f.trials.Load(); n != 1 || f.starts.Load() != 0 || !d.running() {
		t.Fatalf("trials %d, starts %d:\n%s", n, f.starts.Load(), d.log)
	}
	if n := strings.Count(d.log.String(), "does not run"); n != 1 {
		t.Errorf("%d refusal lines:\n%s", n, d.log)
	}

	f.write(t, "good and complete")
	returned(t, d)
	if f.starts.Load() != 1 {
		t.Errorf("starts %d", f.starts.Load())
	}
}

func TestDaemonProgramMissing(t *testing.T) {
	passes := countPasses(t)
	f := newProgramFake(t)
	root, _ := programRepo(t)
	d := startTestDaemon(t, root, root)
	if err := os.Rename(f.path, f.path+".old"); err != nil {
		t.Fatal(err)
	}
	before := passes.Load()
	eventually(t, "passes without a program", func() bool { return passes.Load() > before+5 })
	if f.trials.Load() != 0 || !d.running() {
		t.Fatalf("trials %d:\n%s", f.trials.Load(), d.log)
	}
	f.write(t, "good and new")
	returned(t, d)
}

func TestDaemonProgramBusyPass(t *testing.T) {
	f := newProgramFake(t)
	root, dir := programRepo(t)
	var first, second atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	saved := daemonRootWork
	daemonRootWork = []daemonWork{
		func(string, io.Writer) { first.Add(1); <-release },
		func(string, io.Writer) { second.Add(1) },
	}
	t.Cleanup(func() { daemonRootWork = saved })
	d := startTestDaemon(t, root, root)
	t.Cleanup(unblock)
	eventually(t, "the running step", func() bool { return first.Load() == 1 })

	f.write(t, "good and new")
	// A lease that expires while the step runs.
	if _, err := Heartbeat(root, SessionInfo{ID: "short"}, time.Now().Add(-time.Hour+time.Second), false); err != nil {
		t.Fatal(err)
	}
	if err := Claim(root, SessionInfo{ID: "short"}, "c/2", false, time.Now().Add(-time.Hour+time.Second), false); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the expired claim's release", func() bool {
		return len(readSyncStateRO(dir).Claims) == 0
	})
	if f.trials.Load() != 0 || !d.running() {
		t.Fatalf("replaced during a step: trials %d\n%s", f.trials.Load(), d.log)
	}
	unblock()
	returned(t, d)
	if first.Load() != 1 || second.Load() != 0 || f.starts.Load() != 1 {
		t.Errorf("first %d, second %d, starts %d", first.Load(), second.Load(), f.starts.Load())
	}
}

func TestDaemonProgramSlowPass(t *testing.T) {
	noRootWork(t)
	f := newProgramFake(t)
	root, _ := programRepo(t)
	var first, second, fast atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	// noRootWork puts both lists back.
	daemonRootWork = []daemonWork{func(string, io.Writer) { fast.Add(1) }}
	daemonSlowWork = []daemonWork{
		func(string, io.Writer) { first.Add(1); <-release },
		func(string, io.Writer) { second.Add(1) },
	}
	d := startTestDaemon(t, root, root)
	t.Cleanup(unblock)
	eventually(t, "the running slow step", func() bool { return first.Load() == 1 })

	f.write(t, "good and new")
	// Several ticks, in which the change is noticed.
	time.Sleep(3 * time.Second)
	if f.trials.Load() != 0 || !d.running() {
		t.Fatalf("replaced during a slow step: trials %d\n%s", f.trials.Load(), d.log)
	}
	ticked := fast.Load()
	eventually(t, "a fast pass while the replacement waits", func() bool { return fast.Load() > ticked })
	unblock()
	returned(t, d)
	if first.Load() != 1 || second.Load() != 0 || f.starts.Load() != 1 {
		t.Errorf("first %d, second %d, starts %d", first.Load(), second.Load(), f.starts.Load())
	}
}

func TestDaemonProgramStopWins(t *testing.T) {
	noRootWork(t)
	f := newProgramFake(t)
	root, _ := programRepo(t)
	running := make(chan struct{})
	daemonTrial = func(ctx context.Context, _, _ string) error {
		close(running)
		<-ctx.Done()
		return ctx.Err()
	}
	d := startTestDaemon(t, root, root)
	f.write(t, "good and new")
	select {
	case <-running:
	case <-time.After(30 * time.Second):
		t.Fatalf("no trial:\n%s", d.log)
	}
	if ran, err := StopDaemon(root, 5*time.Second); !ran || err != nil {
		t.Fatalf("stop: %v %v\n%s", ran, err, d.log)
	}
	returned(t, d)
	if f.starts.Load() != 0 || strings.Contains(d.log.String(), "does not run") {
		t.Errorf("starts %d:\n%s", f.starts.Load(), d.log)
	}
}

func TestDaemonProgramSpawnFails(t *testing.T) {
	passes := countPasses(t)
	f := newProgramFake(t)
	f.set(func() { f.startErr = errors.New("no such thing") })
	root, dir := programRepo(t)
	d := startTestDaemon(t, root, root)
	f.write(t, "good and new")
	eventually(t, "the failed start", func() bool { return strings.Contains(d.log.String(), "cannot start the new daemon") })
	eventually(t, "daemon.json again", func() bool {
		info, exists, err := readDaemonInfo(dir)
		return exists && err == nil && info.PID == os.Getpid() && daemonRunning(dir)
	})
	before := passes.Load()
	eventually(t, "a later pass", func() bool { return passes.Load() > before+5 })
	if f.starts.Load() != 1 || f.trials.Load() != 1 || !d.running() {
		t.Errorf("starts %d, trials %d:\n%s", f.starts.Load(), f.trials.Load(), d.log)
	}
}

func TestDaemonProgramNoRoot(t *testing.T) {
	noRootWork(t)
	f := newProgramFake(t)
	a, b := tickWorktrees(t)
	setTick(t, b, "100ms")
	join(t, b, "sb")
	dir, err := ensureTrackerStateDir(a)
	if err != nil {
		t.Fatal(err)
	}
	d := startTestDaemon(t, b, a)
	gitT(t, a, "worktree", "remove", "--force", b)
	f.write(t, "good and new")
	holdsFor(t, 500*time.Millisecond, "a replacement with no live root on disk", func() bool {
		return d.running() && f.trials.Load() == 0 && f.starts.Load() == 0
	})
	if err := EndSession(a, SessionInfo{ID: "sb"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	returned(t, d)
	if !strings.Contains(d.log.String(), "exiting: no live sessions") || daemonRunning(dir) {
		t.Errorf("log:\n%s", d.log)
	}
}

// downTracker fails every create until up is set.
type downTracker struct {
	IssueTracker
	calls atomic.Int32
	up    atomic.Bool
}

func (f *downTracker) CreateIssue(CreateIssueInput) (Issue, error) {
	f.calls.Add(1)
	if !f.up.Load() {
		return Issue{}, errors.New("tracker is down")
	}
	return Issue{ID: "1"}, nil
}

func TestDaemonProgramOutbox(t *testing.T) {
	saved := daemonRootWork
	daemonRootWork = nil
	t.Cleanup(func() { daemonRootWork = saved })
	f := newProgramFake(t)
	root, _ := programRepo(t)
	down := &downTracker{}
	savedHost := hostTracker
	SetIssueTracker(down)
	t.Cleanup(func() { SetIssueTracker(savedHost) })
	// One pass only, so every further call would be the handover's.
	setTick(t, root, "10m")
	entry, err := queueEntry(root, "k", OpCreateIssue, fileBackendName, "", "", CreateIssueInput{Title: "queued"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(root, []OutboxEntry{entry}); err != nil {
		t.Fatal(err)
	}
	d := startTestDaemon(t, root, root)
	eventually(t, "the first pass", func() bool { return down.calls.Load() == 1 })
	f.write(t, "good and new")
	returned(t, d)
	if n := down.calls.Load(); n != 1 {
		t.Errorf("the handover called the tracker: %d calls", n)
	}
	if list, err := ListOutbox(root); err != nil || len(list) != 1 {
		t.Fatalf("outbox %v %v", list, err)
	}
	down.up.Store(true)
	setTick(t, root, "100ms")
	next := startTestDaemon(t, root, root)
	eventually(t, "the successor's send", func() bool {
		list, err := ListOutbox(root)
		return err == nil && len(list) == 0
	})
	if !next.running() {
		t.Errorf("log:\n%s", next.log)
	}
}
