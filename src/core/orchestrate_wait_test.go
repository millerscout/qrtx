package qrtx

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// waitFix is a project with the key on, a daemon that is only counted and a
// clock that each poll of the wait moves by step.
type waitFix struct {
	root           string
	orca           fakeOrca
	now            time.Time
	step           time.Duration
	polls, daemons int
	onPoll         func(poll int)
}

func waitFixture(t *testing.T) *waitFix {
	t.Helper()
	root := orchestrateRepo(t, "on")
	f := &waitFix{root: root, orca: newFakeOrca(t, root), now: time.Now(), step: time.Minute}
	t.Setenv("QRTX_NO_DAEMON", "")
	t.Setenv("CI", "")
	t.Setenv(orcaSessionEnv, "orchestrator")
	t.Setenv("QRTX_SESSION", "orchestrator")
	pStart, pNow, pSleep := startDaemonProcess, orchestrateNow, orchestrateSleep
	startDaemonProcess = func(string, string, string, []string, ...string) error {
		f.daemons++
		return nil
	}
	orchestrateNow = func() time.Time { return f.now }
	orchestrateSleep = func(time.Duration) {
		f.polls++
		f.now = f.now.Add(f.step)
		if f.onPoll != nil {
			f.onPoll(f.polls)
		}
	}
	t.Cleanup(func() { startDaemonProcess, orchestrateNow, orchestrateSleep = pStart, pNow, pSleep })
	return f
}

// tick logs what the daemon logs when a task of slug is checked.
func (f *waitFix) tick(t *testing.T, slug, task string) {
	t.Helper()
	done := true
	err := withSync(f.root, f.now, 0, true, func(tx *syncTx) error {
		tx.emit(SyncEvent{Kind: EventClaim, Root: f.root, Key: slug + "/" + task})
		tx.emit(SyncEvent{Kind: EventTaskProgress, Root: f.root, Change: slug, Task: task, Done: &done, Worktree: f.root})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *waitFix) wait(t *testing.T, change string, timeout time.Duration) (string, error) {
	t.Helper()
	var out strings.Builder
	err := OrchestrateWait(f.root, WaitOptions{Change: change, Timeout: timeout}, &out)
	return strings.TrimSpace(out.String()), err
}

func wantEvent(t *testing.T, line, slug, task string) {
	t.Helper()
	var e SyncEvent
	if err := json.Unmarshal([]byte(line), &e); err != nil || e.Change != slug || e.Task != task {
		t.Fatalf("event line %q: %v", line, err)
	}
}

// S8: a tick comes back as one line, and Orca is not asked anything.
func TestOrchestrateWaitEvent(t *testing.T) {
	f := waitFixture(t)
	f.tick(t, "old", "0.1") // before the run: not news
	f.onPoll = func(p int) {
		if p == 1 {
			f.tick(t, "x", "1.1")
			f.tick(t, "y", "1.1")
			f.tick(t, "x", "1.2")
		}
	}
	line, err := f.wait(t, "", time.Hour/2)
	if err != nil || strings.Contains(line, "\n") {
		t.Fatalf("%q %v", line, err)
	}
	wantEvent(t, line, "x", "1.1")
	// The next call goes on from there, without waiting.
	f.onPoll = nil
	for _, want := range [][2]string{{"y", "1.1"}, {"x", "1.2"}} {
		line, _ = f.wait(t, "", time.Minute)
		wantEvent(t, line, want[0], want[1])
	}
	f.tick(t, "y", "1.3")
	f.tick(t, "x", "1.3")
	if line, _ = f.wait(t, "x", time.Minute); line == "timeout" {
		t.Fatal("no event of x")
	}
	wantEvent(t, line, "x", "1.3")
	line, _ = f.wait(t, "", time.Minute)
	wantEvent(t, line, "y", "1.3")
	if got := f.orca.calls(); len(got) != 0 {
		t.Fatalf("Orca was called: %q", got)
	}
}

func TestOrchestrateWaitTimeout(t *testing.T) {
	f := waitFixture(t)
	start := f.now
	line, err := f.wait(t, "", 5*time.Minute)
	if err != nil || line != "timeout" {
		t.Fatalf("%q %v", line, err)
	}
	if waited := f.now.Sub(start); waited < 5*time.Minute || waited > 6*time.Minute {
		t.Errorf("waited %s", waited)
	}
	// S9: no daemon ran, so one was started.
	if f.daemons == 0 {
		t.Error("the daemon was not started")
	}
}

// S9: with the daemon off there is nothing to wait for.
func TestOrchestrateWaitNoDaemon(t *testing.T) {
	f := waitFixture(t)
	t.Setenv("QRTX_NO_DAEMON", "1")
	_, err := f.wait(t, "", time.Minute)
	wantErr(t, err, "cannot wait", "QRTX_NO_DAEMON")
	if f.polls != 0 || f.daemons != 0 {
		t.Errorf("polls %d daemons %d", f.polls, f.daemons)
	}
}

// S15: the lease outlives a long wait, and the wait has a limit.
func TestOrchestrateWaitLease(t *testing.T) {
	f := waitFixture(t)
	writeAt(t, f.root+"/.sdd.yaml", "sync:\n  lease: 10m\ntracker:\n  backend: kaneo\norchestrator: on\n")
	if line, err := f.wait(t, "", MaxWaitTimeout); err != nil || line != "timeout" {
		t.Fatalf("%q %v", line, err)
	}
	dir, _ := trackerStateDir(f.root)
	s := readSyncStateRO(dir).Sessions["orchestrator"]
	if s == nil || !s.LeaseUntil.After(f.now) {
		t.Fatalf("the lease was not renewed: %+v at %s", s, f.now)
	}
	_, err := f.wait(t, "", MaxWaitTimeout+time.Second)
	wantErr(t, err, "30m")
}
