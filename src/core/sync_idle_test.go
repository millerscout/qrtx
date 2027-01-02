package qrtx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// countParses counts the times state.json is decoded, and so the sync
// transactions too. Call it before a daemon starts.
func countParses(t *testing.T) *atomic.Int32 {
	t.Helper()
	n := &atomic.Int32{}
	saved := parseSyncState
	parseSyncState = func(raw []byte, st *syncState) error {
		n.Add(1)
		return saved(raw, st)
	}
	t.Cleanup(func() { parseSyncState = saved })
	return n
}

func stateDirT(t *testing.T, root string) string {
	t.Helper()
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLastEventSeq(t *testing.T) {
	ev := func(seq int) string { return fmt.Sprintf(`{"seq":%d,"kind":"claim"}`, seq) }
	long := func(seq, size int) string {
		return fmt.Sprintf(`{"seq":%d,"kind":"claim","detail":"%s"}`, seq, strings.Repeat("x", size))
	}
	many := ""
	for i := 1; i <= 2000; i++ {
		many += ev(i) + "\n"
	}
	for name, c := range map[string]struct {
		log  string
		want int64
	}{
		"empty":                        {"", 0},
		"only blank lines":             {"\n\n \n", 0},
		"only invalid lines":           {"nope\n{\n", 0},
		"one event":                    {ev(7) + "\n", 7},
		"no final newline":             {ev(7) + "\n" + ev(8), 8},
		"blank end":                    {ev(7) + "\n\n  \n", 7},
		"torn end":                     {ev(7) + "\n" + `{"seq":8,"ki`, 7},
		"invalid end":                  {ev(7) + "\nnope\n", 7},
		"many":                         {many, 2000},
		"many, then a long torn line":  {many + `{"seq":9999,"detail":"` + strings.Repeat("x", 3*eventTailBlock), 2000},
		"a line longer than one block": {many + long(2001, 5*eventTailBlock) + "\n", 2001},
		"a line that ends at a block":  {ev(1) + "\n" + long(2, eventTailBlock-len(long(2, 0))-1) + "\n", 2},
		"a line that fills a block":    {ev(1) + "\n" + long(2, eventTailBlock-len(long(2, 0))) + "\n", 2},
		"a long line of invalid bytes": {ev(3) + "\n" + strings.Repeat("y", 4*eventTailBlock) + "\n", 3},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeT(t, dir, syncEventsFile, c.log)
			got, err := lastEventSeq(dir)
			if err != nil || got != c.want {
				t.Fatalf("got %d, %v, want %d", got, err, c.want)
			}
			evs, err := readEvents(dir)
			if err != nil {
				t.Fatal(err)
			}
			full := int64(0)
			if len(evs) > 0 {
				full = evs[len(evs)-1].Seq
			}
			if got != full {
				t.Fatalf("got %d, a full read gives %d", got, full)
			}
		})
	}
	if got, err := lastEventSeq(t.TempDir()); got != 0 || err != nil {
		t.Fatalf("missing log: %d, %v", got, err)
	}

	// A line over the limit fails, as it does in a full read.
	dir := t.TempDir()
	writeT(t, dir, syncEventsFile, ev(1)+"\n"+strings.Repeat("y", maxEventLine+1)+"\n")
	_, full := readEvents(dir)
	if _, err := lastEventSeq(dir); err == nil || full == nil {
		t.Fatalf("oversized line: tail %v, full %v", err, full)
	}
}

func TestDaemonState(t *testing.T) {
	root := t.TempDir()
	parses := countParses(t)
	join(t, root, "A")
	dir := stateDirT(t, root)

	parses.Store(0)
	first, file := rememberedSyncState(dir)
	again, _ := rememberedSyncState(dir)
	if file == nil || first != again || parses.Load() != 1 || first.Sessions["A"] == nil {
		t.Fatalf("file %v, same %v, parses %d, sessions %v", file, first == again, parses.Load(), first.Sessions)
	}

	// Another process writes: the next read has it, the old state is untouched.
	join(t, root, "B")
	next, newFile := rememberedSyncState(dir)
	if next.Sessions["B"] == nil || first.Sessions["B"] != nil || sameFileState(file, newFile) {
		t.Fatalf("next %v, first %v", next.Sessions, first.Sessions)
	}

	path := filepath.Join(dir, syncStateFile)
	if err := writeFileRename(path, []byte("{broken")); err != nil {
		t.Fatal(err)
	}
	if st, file := rememberedSyncState(dir); file != nil || len(st.Sessions) != 0 {
		t.Fatalf("unreadable state: %v %v", file, st.Sessions)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if st, file := rememberedSyncState(dir); file != nil || len(st.Sessions) != 0 {
		t.Fatalf("missing state: %v %v", file, st.Sessions)
	}
}

func TestWatchIdle(t *testing.T) {
	root := t.TempDir()
	writeT(t, root, "sdd/changes/one/change.sdd.md", "- [ ] 1.1 do it\n")
	writeT(t, root, "sdd/changes/two/change.sdd.md", "- [ ] 1.1 do it\n")
	parses := countParses(t)
	dir := stateDirT(t, root)
	watchRoot(root, io.Discard)
	watchRoot(root, io.Discard) // reads what the first one wrote

	parses.Store(0)
	before := stateBytes(t, root)
	watchRoot(root, io.Discard)
	if n := parses.Load(); n != 0 {
		t.Fatalf("an idle pass parsed the state %d times", n)
	}
	if string(stateBytes(t, root)) != string(before) {
		t.Fatal("an idle pass wrote the state")
	}

	// A dropped entry is a difference too.
	if err := os.RemoveAll(filepath.Join(root, "sdd", "changes", "two")); err != nil {
		t.Fatal(err)
	}
	watchRoot(root, io.Discard)
	if w := readSyncStateRO(dir).Watch; len(w) != 1 {
		t.Fatalf("watch entries: %v", w)
	}
}

func TestWatchRemovedWorktree(t *testing.T) {
	a, b := tickWorktrees(t)
	writeT(t, a, "sdd/changes/one/change.sdd.md", "- [ ] 1.1 do it\n")
	writeT(t, b, "sdd/changes/one/change.sdd.md", "- [ ] 1.1 do it\n")
	dir := stateDirT(t, a)
	watchRoot(a, io.Discard)
	if w := readSyncStateRO(dir).Watch; len(w) != 2 {
		t.Fatalf("watch entries: %v", w)
	}
	gitT(t, a, "worktree", "remove", "--force", b)
	watchRoot(a, io.Discard)
	if w := readSyncStateRO(dir).Watch; len(w) != 1 {
		t.Fatalf("watch entries after the worktree went: %v", w)
	}
}

func TestDaemonIdle(t *testing.T) {
	shortWake(t)
	parses := countParses(t)
	passes := countPasses(t)
	a, b := tickWorktrees(t)
	svc := filepath.Join(a, "svc")
	writeT(t, svc, RepoConfigFile, "sync:\n  tick: 100ms\n  lease: 1h\n")
	task := filepath.Join(b, "sdd", "changes", "one", "change.sdd.md")
	writeT(t, b, "sdd/changes/one/change.sdd.md", "- [ ] 1.1 do it\n")
	var project, sub atomic.Int32
	saved := daemonScopeWork
	daemonScopeWork = append([]daemonWork{func(root string, _ io.Writer) {
		if syncScope(root) == "repo:svc" {
			sub.Add(1)
		} else {
			project.Add(1)
		}
	}}, saved...)
	t.Cleanup(func() { daemonScopeWork = saved })
	for root, id := range map[string]string{a: "sa", b: "sb", svc: "sc"} {
		join(t, root, id)
	}
	d := startTestDaemon(t, a, a)
	eventually(t, "the first scan", func() bool { return len(readSyncStateRO(stateDirT(t, a)).Watch) == 1 })

	// quiet waits for a stretch of passes in which nothing was parsed.
	quiet := func(what string) {
		t.Helper()
		eventually(t, what, func() bool {
			p, n := parses.Load(), passes.Load()
			for passes.Load() < n+12 {
				time.Sleep(10 * time.Millisecond)
			}
			return parses.Load() == p
		})
	}
	quiet("idle passes that parse nothing")

	// Three live roots, two scopes: a pass scans each scope once.
	n, p, s := passes.Load(), project.Load(), sub.Load()
	eventually(t, "more passes", func() bool { return passes.Load() >= n+15 })
	roots, scans, subs := passes.Load()-n, project.Load()-p, sub.Load()-s
	if scans < 3 || scans > roots/3+2 || subs < 3 || subs > roots/3+2 {
		t.Fatalf("%d root passes ran %d scans of the project and %d of the subproject", roots, scans, subs)
	}

	// A ticked checkbox is one event, though two roots of the project are live.
	writeT(t, b, "sdd/changes/one/change.sdd.md", "- [x] 1.1 do it\n")
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(task, later, later); err != nil {
		t.Fatal(err)
	}
	progress := func() (found []SyncEvent) {
		evs, _ := EventsAfter(a, 0)
		for _, e := range evs {
			if e.Kind == EventTaskProgress {
				found = append(found, e)
			}
		}
		return found
	}
	eventually(t, "the progress event", func() bool { return len(progress()) > 0 })
	quiet("idle passes after the event")
	if evs := progress(); len(evs) != 1 || canonicalRoot(evs[0].Worktree) != canonicalRoot(b) {
		t.Fatalf("events %+v", evs)
	}
	if !d.running() {
		t.Fatalf("the daemon left:\n%s", d.log)
	}
}

func TestDaemonIdleLease(t *testing.T) {
	shortWake(t)
	passes := countPasses(t)
	root := strayRepo(t, "1h")
	join(t, root, "stays")
	d := startTestDaemon(t, root, root)
	// Its lease ends three seconds from now.
	then := time.Now().Add(-time.Hour + 3*time.Second)
	if _, err := Heartbeat(root, who("ends"), then, false); err != nil {
		t.Fatal(err)
	}
	if err := Claim(root, who("ends"), "demo/1.1", false, then, false); err != nil {
		t.Fatal(err)
	}
	dir := stateDirT(t, root)
	if readSyncStateRO(dir).Sessions["ends"] == nil {
		t.Fatal("the session is not live")
	}
	start := passes.Load()
	eventually(t, "the lease to end", func() bool { return readSyncStateRO(dir).Sessions["ends"] == nil })
	if passes.Load() == start {
		t.Fatal("no pass ran while the lease was live")
	}
	evs, err := EventsAfter(root, 0)
	if err != nil {
		t.Fatal(err)
	}
	expired := 0
	for _, e := range evs {
		if e.Kind == EventClaimExpired && e.Key == "demo/1.1" {
			expired++
		}
	}
	if expired != 1 || !d.running() {
		t.Fatalf("%d claim_expired events, running %v", expired, d.running())
	}
}

func TestDaemonIdleBrokenState(t *testing.T) {
	shortWake(t)
	passes := countPasses(t)
	root := strayRepo(t, "1h")
	join(t, root, "A")
	d := startTestDaemon(t, root, root)
	eventually(t, "a pass", func() bool { return passes.Load() > 0 })
	path := filepath.Join(stateDirT(t, root), syncStateFile)
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFileRename(path, []byte("{broken")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "two reports", func() bool { return strings.Count(d.log.String(), ": tick: ") >= 2 })
	if err := writeFileRename(path, good); err != nil {
		t.Fatal(err)
	}
	n := passes.Load()
	eventually(t, "passes again", func() bool { return passes.Load() > n+1 })
	if !d.running() {
		t.Fatalf("the daemon left:\n%s", d.log)
	}
}

func TestPollFailureWaits(t *testing.T) {
	root, fake := fakeRepo(t, "")
	seedFake(t, fake, Issue{ID: "F-1", Title: "one", Status: IssueStatus{Category: CategoryUnstarted}, UpdatedAt: "1"})
	join(t, root, "A")
	config := func(backend, interval string) {
		writeT(t, root, RepoConfigFile, "tracker:\n  backend: "+backend+"\n  timeout: 2\nsync:\n  interval: "+interval+"\n")
	}
	var log strings.Builder
	failures := func() int { return strings.Count(log.String(), "poll "+root+": ") }

	config("no-such-backend", "1h")
	pollRoot(root, &log)
	pollRoot(root, &log)
	if n := failures(); n != 1 {
		t.Fatalf("asked %d times within the interval:\n%s", n, log.String())
	}
	// The interval passes.
	failKey := failedPollKey(root, stateDirT(t, root), syncScope(root))
	if _, ok := failedPolls.Load(failKey); !ok {
		t.Fatal("the failure was not remembered")
	}
	failedPolls.Store(failKey, time.Now().Add(-2*time.Hour))
	pollRoot(root, &log)
	pollRoot(root, &log)
	if n := failures(); n != 2 {
		t.Fatalf("asked %d times after the interval:\n%s", n, log.String())
	}
	// Edited settings are tried at once.
	config("another-missing-backend", "1h")
	pollRoot(root, &log)
	pollRoot(root, &log)
	if n := failures(); n != 3 {
		t.Fatalf("asked %d times after an edit:\n%s", n, log.String())
	}
	if st, _ := ReadSyncStatus(root, time.Now()); len(st.LastPoll) != 0 {
		t.Fatalf("a failed poll was recorded: %v", st.LastPoll)
	}

	// The first poll that works announces nothing.
	config("fake", "1ms")
	time.Sleep(5 * time.Millisecond)
	pollRoot(root, &log)
	if st, _ := ReadSyncStatus(root, time.Now()); len(st.LastPoll) != 1 {
		t.Fatalf("last_poll %v\n%s", st.LastPoll, log.String())
	}
	evs, _ := EventsAfter(root, 0)
	for _, e := range evs {
		if e.Kind == EventRemoteChange {
			t.Fatalf("the first poll announced %+v", e)
		}
	}
}

// Worktrees with the same settings ask an unreachable tracker once together.
func TestPollFailureShared(t *testing.T) {
	a, b := tickWorktrees(t)
	for _, root := range []string{a, b} {
		writeT(t, root, RepoConfigFile, "tracker:\n  backend: no-such-backend\n")
		join(t, root, filepath.Base(root))
	}
	var log strings.Builder
	for range 3 {
		pollRoot(a, &log)
		pollRoot(b, &log)
	}
	if n := strings.Count(log.String(), "poll "); n != 1 {
		t.Fatalf("asked %d times:\n%s", n, log.String())
	}
}

// A worktree that lost its .git keeps its session and looks like the project's
// root; the project is scanned all the same.
func TestDaemonIdleLostGit(t *testing.T) {
	shortWake(t)
	a, b := tickWorktrees(t)
	var project, lost, passes atomic.Int32
	savedScope, savedRoot := daemonScopeWork, daemonRootWork
	daemonScopeWork = []daemonWork{func(root string, _ io.Writer) {
		if canonicalRoot(root) == canonicalRoot(a) {
			project.Add(1)
		} else {
			lost.Add(1)
		}
	}}
	daemonRootWork = []daemonWork{func(string, io.Writer) { passes.Add(1) }}
	t.Cleanup(func() { daemonScopeWork, daemonRootWork = savedScope, savedRoot })
	join(t, a, "sa")
	join(t, b, "sb")
	if err := os.Remove(filepath.Join(b, ".git")); err != nil {
		t.Fatal(err)
	}
	startTestDaemon(t, a, a)
	eventually(t, "several passes", func() bool { return passes.Load() > 20 })
	if p, l := project.Load(), lost.Load(); p < 10 || l < 9 {
		t.Fatalf("the project was scanned %d times and the lost worktree %d times", p, l)
	}
}

func TestPollFailureOtherWorktree(t *testing.T) {
	_, fake := fakeRepo(t, "")
	seedFake(t, fake, Issue{ID: "F-1", Title: "one", Status: IssueStatus{Category: CategoryUnstarted}, UpdatedAt: "1"})
	a, b := tickWorktrees(t)
	writeT(t, a, RepoConfigFile, "tracker:\n  backend: no-such-backend\n")
	writeT(t, b, RepoConfigFile, "tracker:\n  backend: fake\n  timeout: 2\n")
	join(t, a, "A")
	join(t, b, "B")
	var log strings.Builder
	pollRoot(a, &log)
	pollRoot(b, &log)
	if st, _ := ReadSyncStatus(b, time.Now()); len(st.LastPoll) != 1 || !strings.Contains(log.String(), "poll "+a) {
		t.Fatalf("last_poll %v\n%s", st.LastPoll, log.String())
	}
}
