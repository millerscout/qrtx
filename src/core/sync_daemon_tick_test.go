package qrtx

import (
	"io"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func shortWake(t *testing.T) {
	t.Helper()
	saved := daemonWakeEvery
	daemonWakeEvery = 50 * time.Millisecond
	t.Cleanup(func() { daemonWakeEvery = saved })
}

// countPasses makes each pass over a root add one, and returns the count.
func countPasses(t *testing.T) *atomic.Int32 {
	t.Helper()
	n := &atomic.Int32{}
	saved := daemonRootWork
	daemonRootWork = []daemonWork{func(string, io.Writer) { n.Add(1) }}
	t.Cleanup(func() { daemonRootWork = saved })
	return n
}

func setTick(t *testing.T, root, tick string) {
	t.Helper()
	writeT(t, root, RepoConfigFile, "sync:\n  tick: "+tick+"\n  lease: 1h\n")
}

// tickWorktrees is a repository with a second worktree; both have a live
// session and share one state folder.
func tickWorktrees(t *testing.T) (a, b string) {
	t.Helper()
	a = strayRepo(t, "1h")
	b = filepath.Join(t.TempDir(), "B")
	gitT(t, a, "worktree", "add", "-q", "-b", "other", b, "main")
	return a, b
}

func join(t *testing.T, root, id string) {
	t.Helper()
	if _, err := Heartbeat(root, SessionInfo{ID: id}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
}

func TestDaemonTickRead(t *testing.T) {
	root := t.TempDir()
	check := func(want time.Duration, good bool) {
		t.Helper()
		got, ok := readSyncTick(root)
		if got != want || ok != good {
			t.Errorf("got %s %v, want %s %v", got, ok, want, good)
		}
	}
	check(defaultSyncTick, true) // no file
	writeT(t, root, RepoConfigFile, "sync:\n  lease: 1h\n")
	check(defaultSyncTick, true)
	setTick(t, root, "7s")
	check(7*time.Second, true)
	for _, bad := range []string{"soon", "0s", "-1s"} {
		setTick(t, root, bad)
		check(0, false)
	}
	writeT(t, root, RepoConfigFile, "sync: [")
	check(0, false)
	if got := loadSyncSettings(root).Tick; got != defaultSyncTick {
		t.Errorf("loadSyncSettings changed: %s", got)
	}
}

func TestDaemonTickSmallest(t *testing.T) {
	for name, c := range map[string]struct {
		fromB      bool
		tickA      string
		tickB      string
		smallerIsA bool
	}{
		"from A, A smaller": {false, "100ms", "10m", true},
		"from A, B smaller": {false, "10m", "100ms", false},
		"from B, A smaller": {true, "100ms", "10m", true},
		"from B, B smaller": {true, "10m", "100ms", false},
	} {
		t.Run(name, func(t *testing.T) {
			shortWake(t)
			passes := countPasses(t)
			a, b := tickWorktrees(t)
			setTick(t, a, c.tickA)
			setTick(t, b, c.tickB)
			join(t, a, "sa")
			join(t, b, "sb")
			start := a
			if c.fromB {
				start = b
			}
			d := startTestDaemon(t, start, a)
			eventually(t, "several passes", func() bool { return passes.Load() > 6 })

			// Down from ten minutes on the smaller root: the other one's 10m
			// stays, and the edit applies.
			smaller := a
			if !c.smallerIsA {
				smaller = b
			}
			setTick(t, smaller, "10m")
			eventually(t, "the long tick", func() bool { return strings.Contains(d.log.String(), "tick now 10m0s") })
			setTick(t, smaller, "200ms")
			eventually(t, "the short tick again", func() bool { return strings.Contains(d.log.String(), "tick now 200ms (was 10m0s)") })

			// S15: a file that cannot be read keeps the last good tick.
			writeT(t, smaller, RepoConfigFile, "sync: [")
			before := passes.Load()
			eventually(t, "passes on the kept tick", func() bool { return passes.Load() > before+6 })
			setTick(t, smaller, "soon")
			before = passes.Load()
			eventually(t, "passes on the kept tick", func() bool { return passes.Load() > before+6 })
			if n := strings.Count(d.log.String(), "started ("); n != 1 || !d.running() {
				t.Errorf("restarted:\n%s", d.log)
			}
		})
	}
}

func TestDaemonTickShortened(t *testing.T) {
	shortWake(t)
	passes := countPasses(t)
	a, b := tickWorktrees(t)
	setTick(t, a, "10m")
	join(t, a, "sa")
	d := startTestDaemon(t, a, a)
	eventually(t, "the first pass", func() bool { return passes.Load() == 1 })
	time.Sleep(300 * time.Millisecond)
	if n := passes.Load(); n != 1 {
		t.Fatalf("%d passes within a 10m tick", n)
	}

	// A root with a short tick joins during the long sleep.
	setTick(t, b, "100ms")
	join(t, b, "sb")
	eventually(t, "a pass for the joining root", func() bool { return passes.Load() > 3 })

	// And the starting root's own tick, shortened in place.
	if err := EndSession(b, SessionInfo{ID: "sb"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the long tick", func() bool { return strings.Contains(d.log.String(), "tick now 10m0s") })
	before := passes.Load()
	setTick(t, a, "100ms")
	eventually(t, "the next pass", func() bool { return passes.Load() > before })
	if n := strings.Count(d.log.String(), "started ("); n != 1 || !d.running() {
		t.Errorf("restarted:\n%s", d.log)
	}
}

func TestDaemonTickOtherSettings(t *testing.T) {
	config := func(t *testing.T, root, extra string) {
		t.Helper()
		writeT(t, root, RepoConfigFile, "sync:\n  tick: 100ms\n  lease: 1h\n"+extra)
	}
	t.Run("interval", func(t *testing.T) {
		shortWake(t)
		root := strayRepo(t, "1h")
		config(t, root, "  interval: 1h\n")
		join(t, root, "s")
		remote := &countingTracker{}
		saved := hostTracker
		SetIssueTracker(remote)
		t.Cleanup(func() { SetIssueTracker(saved) })
		d := startTestDaemon(t, root, root)
		eventually(t, "the first poll", func() bool { return remote.lists.Load() == 1 })
		time.Sleep(400 * time.Millisecond)
		if n := remote.lists.Load(); n != 1 {
			t.Fatalf("%d polls within 1h", n)
		}
		config(t, root, "  interval: 100ms\n")
		eventually(t, "polls on the new interval", func() bool { return remote.lists.Load() > 3 })
		if !d.running() {
			t.Errorf("daemon exited:\n%s", d.log)
		}
	})
	t.Run("tracker", func(t *testing.T) {
		shortWake(t)
		root := strayRepo(t, "1h")
		join(t, root, "s")
		d := startTestDaemon(t, root, root)
		for _, name := range []string{"nosuch-first", "nosuch-second"} {
			config(t, root, "tracker:\n  backend: "+name+"\n")
			eventually(t, "a pass with backend "+name, func() bool { return strings.Contains(d.log.String(), name) })
		}
		if n := strings.Count(d.log.String(), "started ("); n != 1 || !d.running() {
			t.Errorf("restarted:\n%s", d.log)
		}
	})
}

type countingTracker struct {
	IssueTracker
	lists atomic.Int32
}

func (c *countingTracker) ListIssues(IssueFilter) ([]Issue, error) {
	c.lists.Add(1)
	return nil, nil
}
