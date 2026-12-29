package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// scriptOrca stands in for the Orca CLI of the chain: it records every call,
// answers `agent list` from a script by poll number and launches sessions
// sess-1, sess-2, and so on.
type scriptOrca struct {
	calls []string
	// lists[i] is what the i-th `agent list` shows (the last one repeats); a
	// nil entry in fail makes that poll fail.
	lists   [][]map[string]string
	failAt  map[int]bool
	polls   int
	launchN int
	// kind is the outcome kind a launch answers; "" is structured.
	kind string
	// failLaunch is the number of the launch that is refused; 0 is none.
	failLaunch int
}

func (s *scriptOrca) run(cli string, d time.Duration, args ...string) (json.RawMessage, error) {
	s.calls = append(s.calls, strings.Join(args, "|"))
	switch {
	case len(args) >= 2 && args[0] == "agent" && args[1] == "list":
		i := s.polls
		s.polls++
		if s.failAt[i] {
			return nil, errors.New("orca agent list: no answer")
		}
		list := []map[string]string{}
		if len(s.lists) > 0 {
			list = s.lists[min(i, len(s.lists)-1)]
		}
		b, _ := json.Marshal(map[string]any{"agents": list})
		return b, nil
	case len(args) >= 2 && args[0] == "agent" && args[1] == "launch":
		s.launchN++
		if s.launchN == s.failLaunch {
			return nil, errors.New("orca agent launch: refused")
		}
		kind := s.kind
		if kind == "" {
			kind = "structured"
		}
		return json.RawMessage(fmt.Sprintf(`{"outcome":{"kind":%q,"sessionId":"sess-%d"}}`, kind, s.launchN)), nil
	}
	return json.RawMessage(`{}`), nil
}

func (s *scriptOrca) called(prefix string) []string {
	var out []string
	for _, c := range s.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

func working(title string) map[string]string {
	return map[string]string{"orcaSessionId": "w-" + title, "state": "working", "title": title}
}

// chainFixture makes a project with the demo change, the key on, a fake Orca
// CLI that only answers ready, a scripted Orca for the chain and a virtual
// clock that moves by chainPoll on each sleep.
type chainFix struct {
	root   string
	orca   *scriptOrca
	now    time.Time
	done   int
	total  int
	onPoll func(poll int) // changes done/total as polls go by
}

func chainFixture(t *testing.T) *chainFix {
	t.Helper()
	root := pickRepo(t)
	writeAt(t, filepath.Join(root, ".sdd.yaml"), "sync:\n  lease: 1h\ntracker:\n  backend: kaneo\nhandoff_chain: on\n")
	orcaPlan(t, root, "planning")
	newFakeOrca(t, root)
	t.Setenv(orcaSessionEnv, "own-session")
	f := &chainFix{root: root, orca: &scriptOrca{}, now: time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC), done: 0, total: 2}
	pOrca, pNow, pSleep, pTasks := chainOrca, chainNow, chainSleep, chainTasks
	pPoll, pWait := chainPoll, waitCheck
	// The chain tests are not about blockers: none is open unless a test says so.
	waitCheck = func(string, string) (WaitResult, error) { return WaitResult{}, nil }
	chainOrca = f.orca.run
	chainNow = func() time.Time { return f.now }
	chainPoll = 10 * time.Second
	chainSleep = func(d time.Duration) {
		f.now = f.now.Add(d)
		if f.onPoll != nil {
			f.onPoll(f.orca.polls)
		}
	}
	chainTasks = func(string, string) (int, int, error) { return f.done, f.total, nil }
	// An archived change counts as merged, unless a test says otherwise.
	pMerged := chainMerged
	chainMerged = func(root, slug string) error {
		if !chainArchived(root, slug) {
			return errors.New(slug + " is not archived")
		}
		return nil
	}
	t.Cleanup(func() {
		chainOrca, chainNow, chainSleep, chainTasks, chainPoll, waitCheck = pOrca, pNow, pSleep, pTasks, pPoll, pWait
		chainMerged = pMerged
	})
	return f
}

func (f *chainFix) run(resume bool) (string, error) {
	var out strings.Builder
	err := RunChain(f.root, ChainOptions{Slug: "demo", Resume: resume}, &out)
	return out.String(), err
}

// S4: one launch with the handoff's flags, the chat named, the id recorded.
func TestChainStart(t *testing.T) {
	t.Run("S4 launches once, names the chat and records it", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 2 // finished already: the run goes on to validate
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		launches := f.orca.called("agent|launch|")
		if len(launches) != 2 {
			t.Fatalf("launches %q", launches)
		}
		first := launches[0]
		for _, want := range []string{"--agent|claude|", "--worktree|path:" + f.root + "|", "--surface|chat|", "--model|" + DefaultHandoffModel + "|", "--prompt|Continue change demo"} {
			if !strings.Contains(first, want) {
				t.Errorf("build launch %q lacks %q", first, want)
			}
		}
		if got := f.orca.called("chat|rename|--session|sess-1|--name|demo · build"); len(got) != 1 {
			t.Errorf("build rename %q", f.orca.calls)
		}
	})

	t.Run("S4 the record names the session while it waits", func(t *testing.T) {
		f := chainFixture(t)
		f.orca.lists = [][]map[string]string{{}, {working("build")}}
		f.onPoll = func(p int) {
			if p == 2 {
				rec, err := readChainRecord(f.root, "demo")
				if err != nil || rec == nil || rec.Build != "sess-1" || rec.Phase != chainBuilding {
					t.Errorf("record %+v err %v", rec, err)
				}
				f.done = 2
				f.orca.lists = [][]map[string]string{{}}
			}
		}
		if out, err := f.run(false); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})

	t.Run("S5 a terminal is not renamed", func(t *testing.T) {
		f := chainFixture(t)
		f.orca.kind = "terminal"
		f.done = 2
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if got := f.orca.called("chat|rename"); len(got) != 0 {
			t.Errorf("renamed a terminal: %q", got)
		}
		if !strings.Contains(out, "not renaming the build session") {
			t.Errorf("no line about the rename:\n%s", out)
		}
	})

	t.Run("S6 a session at work stops the first launch", func(t *testing.T) {
		for _, state := range []string{"working", "blocked", "waiting"} {
			f := chainFixture(t)
			f.orca.lists = [][]map[string]string{{{"orcaSessionId": "x", "state": state, "title": "other work"}}}
			_, err := f.run(false)
			wantErr(t, err, state, "other work", "second writer")
			if got := f.orca.called("agent|launch"); len(got) != 0 {
				t.Errorf("%s: launched %q", state, got)
			}
			if rec, _ := readChainRecord(f.root, "demo"); rec != nil {
				t.Errorf("%s: a record was written", state)
			}
		}
	})

	t.Run("S6 the caller's own session does not count", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 2
		f.orca.lists = [][]map[string]string{{{"orcaSessionId": "own-session", "state": "working", "title": "me"}}}
		if out, err := f.run(false); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})

	t.Run("S19 the key off refuses and launches nothing", func(t *testing.T) {
		for _, body := range []string{"", "handoff_chain: off\n", "handoff_chain: yes\n"} {
			f := chainFixture(t)
			writeAt(t, filepath.Join(f.root, ".sdd.yaml"), "sync:\n  lease: 1h\n"+body)
			_, err := f.run(false)
			wantErr(t, err, "handoff_chain", "config set handoff_chain on")
			if len(f.orca.calls) != 0 {
				t.Errorf("%q: calls %q", body, f.orca.calls)
			}
		}
	})

	t.Run("S19 no Orca CLI prints the prompt and the claude line", func(t *testing.T) {
		f := chainFixture(t)
		prev := OrcaBundleCLI
		OrcaBundleCLI = filepath.Join(t.TempDir(), "missing")
		t.Setenv("PATH", t.TempDir())
		defer func() { OrcaBundleCLI = prev }()
		_, err := f.run(false)
		wantErr(t, err, "no Orca CLI found", "nothing was started", "Continue change demo", "claude")
		if len(f.orca.calls) != 0 {
			t.Errorf("calls %q", f.orca.calls)
		}
	})
}

// S14, S15: the record decides what a second run may do.
func TestChainRecord(t *testing.T) {
	t.Run("S14 resume without a record refuses", func(t *testing.T) {
		f := chainFixture(t)
		_, err := f.run(true)
		wantErr(t, err, "nothing to resume")
		if len(f.orca.calls) != 0 {
			t.Errorf("calls %q", f.orca.calls)
		}
	})

	t.Run("S15 a live record refuses a second watcher", func(t *testing.T) {
		f := chainFixture(t)
		rec := &ChainRecord{Slug: "demo", Folder: f.root, Phase: chainBuilding, Build: "sess-1", Started: f.now}
		if err := writeChainRecord(f.root, rec); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(30 * time.Second)
		for _, resume := range []bool{false, true} {
			_, err := f.run(resume)
			wantErr(t, err, "is running", "30s")
		}
		if len(f.orca.calls) != 0 {
			t.Errorf("calls %q", f.orca.calls)
		}
	})

	t.Run("S17 a stale record is not a reason to launch again", func(t *testing.T) {
		f := chainFixture(t)
		rec := &ChainRecord{Slug: "demo", Folder: f.root, Phase: chainBuilding, Build: "sess-1", Started: f.now}
		if err := writeChainRecord(f.root, rec); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(10 * time.Minute)
		_, err := f.run(false)
		wantErr(t, err, "--resume", "delete it")
		if got := f.orca.called("agent|launch"); len(got) != 0 {
			t.Errorf("launched %q", got)
		}
	})

	t.Run("S17 a launch without a read answer is never repeated", func(t *testing.T) {
		for _, phase := range []string{chainBuildLaunching, chainValidateLaunching} {
			f := chainFixture(t)
			rec := &ChainRecord{Slug: "demo", Folder: f.root, Phase: phase, Started: f.now}
			if err := writeChainRecord(f.root, rec); err != nil {
				t.Fatal(err)
			}
			f.now = f.now.Add(10 * time.Minute)
			_, err := f.run(true)
			wantErr(t, err, "without a readable answer", "orca agent list")
			if got := f.orca.called("agent|launch"); len(got) != 0 {
				t.Errorf("%s: launched %q", phase, got)
			}
		}
	})

	t.Run("S14 resume works at once after a stop", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 1
		if _, err := f.run(false); err == nil {
			t.Fatal("the first run should stop with tasks open")
		}
		// No time passes: the stop's record must not look like a live watcher.
		f.done = 2
		out, err := f.run(true)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if got := f.orca.called("agent|launch|"); len(got) != 2 {
			t.Errorf("launches %q, want the build and the validate session", got)
		}
	})

	t.Run("S15 a resumed watcher is live at once", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 1
		if _, err := f.run(false); err == nil {
			t.Fatal("the first run should stop")
		}
		rec, _ := readChainRecord(f.root, "demo")
		if rec == nil || !rec.Stopped {
			t.Fatalf("record after a stop: %+v", rec)
		}
		f.onPoll = func(p int) {
			// While the resumed run polls, a second --resume is refused.
			if _, err := f.run(true); err == nil || !strings.Contains(err.Error(), "is running") {
				t.Errorf("a second watcher was not refused: %v", err)
			}
			f.onPoll = nil
			f.done = 2
		}
		if out, err := f.run(true); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	})

	t.Run("S15 two first runs cannot both start", func(t *testing.T) {
		f := chainFixture(t)
		rec := &ChainRecord{Slug: "demo", Folder: f.root, Phase: chainBuildLaunching, Started: f.now}
		if err := createChainRecord(f.root, rec); err != nil {
			t.Fatal(err)
		}
		err := createChainRecord(f.root, rec)
		wantErr(t, err, "just started by another run")
	})

	t.Run("S6 a refused first run leaves no record", func(t *testing.T) {
		f := chainFixture(t)
		f.orca.lists = [][]map[string]string{{{"orcaSessionId": "x", "state": "working", "title": "other work"}}}
		if _, err := f.run(false); err == nil {
			t.Fatal("expected a refusal")
		}
		if rec, _ := readChainRecord(f.root, "demo"); rec != nil {
			t.Errorf("record left after a refusal: %+v", rec)
		}
	})

	t.Run("S17 a validate launch without an answer names the way out", func(t *testing.T) {
		f := chainFixture(t)
		rec := &ChainRecord{Slug: "demo", Folder: f.root, Phase: chainValidateLaunching, Started: f.now, Stopped: true}
		if err := writeChainRecord(f.root, rec); err != nil {
			t.Fatal(err)
		}
		_, err := f.run(true)
		wantErr(t, err, "validate session", "orca agent list", "Validate and archive change demo", "would start a build session")
		if got := f.orca.called("agent|launch"); len(got) != 0 {
			t.Errorf("launched %q", got)
		}
	})

	t.Run("S17 a refused validate launch is not called a running watcher", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 2
		f.orca.failLaunch = 2 // the validate launch
		_, err := f.run(false)
		wantErr(t, err, "stopped", "refused", "the record")
		// At once, with no time passing: the refusal is about the launch, not a watcher.
		_, err = f.run(true)
		wantErr(t, err, "validate session", "without a readable answer", "Validate and archive change demo")
		if strings.Contains(err.Error(), "is running") {
			t.Errorf("a stopped chain was called running: %v", err)
		}
		if got := f.orca.called("agent|launch|"); len(got) != 2 {
			t.Errorf("launches %q: a launch was repeated", got)
		}
	})

	t.Run("S14 resume goes on without a second build session", func(t *testing.T) {
		f := chainFixture(t)
		rec := &ChainRecord{Slug: "demo", Folder: f.root, Phase: chainBuilding, Build: "sess-1", Started: f.now}
		if err := writeChainRecord(f.root, rec); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(10 * time.Minute)
		f.done = 2
		out, err := f.run(true)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		launches := f.orca.called("agent|launch|")
		if len(launches) != 1 || !strings.Contains(launches[0], "Validate and archive change demo") {
			t.Fatalf("launches %q, want the validate one only", launches)
		}
	})
}

// S16: archiving removes the record a stopped chain left; a refused archive
// keeps it.
func TestChainArchive(t *testing.T) {
	root := t.TempDir()
	if err := ensureChangesStore(root); err != nil {
		t.Fatal(err)
	}
	if err := NewChange(root, "pilot-smoke"); err != nil {
		t.Fatal(err)
	}
	rec := &ChainRecord{Slug: "pilot-smoke", Folder: root, Phase: chainBuilding, Build: "sess-1", Started: time.Now()}
	if err := writeChainRecord(root, rec); err != nil {
		t.Fatal(err)
	}
	if err := ArchiveChange(root, "pilot-smoke"); err == nil {
		t.Fatal("an unfinished change was archived")
	}
	if _, err := os.Stat(ChainRecordPath(root, "pilot-smoke")); err != nil {
		t.Fatalf("a refused archive dropped the record: %v", err)
	}
	raw, err := os.ReadFile(changeFilePath(root, "pilot-smoke"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	text = strings.Replace(text, "(TBD — what the user wanted to accomplish or experience, from the conversation arc.)", "Pilot smoke for archive.", 1)
	text = strings.Replace(text, "- (TBD — user-visible checks that satisfy the requester.)", "- Archive succeeds on a valid manifest.", 1)
	text = RemovePlaceholderSpecSections(text)
	text = strings.Replace(text, "- [ ] 1.1 First implementation task", "- [x] 1.1 Pilot implementation", 1)
	text = strings.Replace(text, "- [ ] V1.1 (TBD — e.g. go test ./… -run Test…)", "- [x] V1.1 go test ./internal/sdd/ -run TestChangeLifecycle", 1)
	text = strings.Replace(text, "- [ ] V1.2 (optional) golden row in scripts/fixtures/ if behavior is user-visible", "- [x] V1.2 manual: n/a", 1)
	text = strings.Replace(text, "status: planning", "status: complete", 1)
	if err := os.WriteFile(changeFilePath(root, "pilot-smoke"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ArchiveChange(root, "pilot-smoke"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ChainRecordPath(root, "pilot-smoke")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the record is still there after the archive: %v", err)
	}
}

func TestChainDecide(t *testing.T) {
	base := chainSnapshot{Done: 2, Total: 2, QuietFor: 4 * time.Minute, Quiet: 3 * time.Minute, Elapsed: time.Hour, Timeout: 6 * time.Hour}
	with := func(f func(*chainSnapshot)) chainSnapshot { s := base; f(&s); return s }
	for name, tc := range map[string]struct {
		in   chainSnapshot
		kind string
		why  string
	}{
		"S7 done and quiet starts validate": {base, "validate", ""},
		"S7 done but not quiet yet waits":   {with(func(s *chainSnapshot) { s.QuietFor = time.Minute }), "wait", ""},
		"S8 a successor at work keeps it waiting": {with(func(s *chainSnapshot) {
			s.Done, s.QuietFor = 1, 0
			s.Sessions = []chainSession{{State: "working"}}
		}), "wait", ""},
		"S9 a long build is not stopped": {with(func(s *chainSnapshot) {
			s.Done, s.QuietFor, s.Elapsed = 1, 0, 5*time.Hour
			s.Sessions = []chainSession{{State: "working"}}
		}), "wait", ""},
		"S10 blocked stops and names the session": {with(func(s *chainSnapshot) {
			s.Sessions = []chainSession{{State: "blocked", Title: "asks something"}}
		}), "stop", "asks something"},
		"S10 waiting stops": {with(func(s *chainSnapshot) {
			s.Sessions = []chainSession{{State: "waiting", Title: "w"}}
		}), "stop", "needs a person"},
		"S11 quiet with open tasks stops":     {with(func(s *chainSnapshot) { s.Done = 1 }), "stop", "1 of 2 tasks are open"},
		"S11 no tasks at all never validates": {with(func(s *chainSnapshot) { s.Done, s.Total = 0, 0 }), "stop", "has no tasks"},
		"S12 one failed poll waits":           {with(func(s *chainSnapshot) { s.Errs, s.LastErr = 1, errors.New("x") }), "wait", ""},
		"S12 three failed polls stop":         {with(func(s *chainSnapshot) { s.Errs, s.LastErr = 3, errors.New("no answer") }), "stop", "no answer"},
		"S13 the time limit stops":            {with(func(s *chainSnapshot) { s.Elapsed = 6 * time.Hour }), "stop", "time limit"},
	} {
		got := chainDecide(tc.in)
		if got.Kind != tc.kind || !strings.Contains(got.Reason, tc.why) {
			t.Errorf("%s: %+v, want %s with %q", name, got, tc.kind, tc.why)
		}
	}
}

// S7-S13, S17, S18 through the whole loop.
func TestChainRun(t *testing.T) {
	t.Run("S7 S17 builds, then validates once, and closes nothing", func(t *testing.T) {
		f := chainFixture(t)
		f.orca.lists = [][]map[string]string{{}, {working("build")}}
		f.onPoll = func(p int) {
			if p == 4 { // the build ticks its last task and its turn ends
				f.done = 2
				f.orca.lists = [][]map[string]string{{{"orcaSessionId": "sess-1", "state": "done", "title": "build"}}}
			}
		}
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		launches := f.orca.called("agent|launch|")
		if len(launches) != 2 || !strings.Contains(launches[1], "Validate and archive change demo") {
			t.Fatalf("launches %q", launches)
		}
		if got := f.orca.called("chat|rename|--session|sess-2|--name|demo · validate"); len(got) != 1 {
			t.Errorf("validate rename: %q", f.orca.calls)
		}
		// Only these verbs: nothing closes, archives or sleeps a session. This
		// Orca names no run, so no worker is started.
		for _, c := range f.orca.calls {
			words := strings.Split(c, "|")
			verb := words[0] + " " + words[1]
			if verb != "agent list" && verb != "agent launch" && verb != "chat rename" && verb != "orchestration run-create" {
				t.Errorf("unexpected Orca call %q", c)
			}
		}
		if rec, _ := readChainRecord(f.root, "demo"); rec != nil {
			t.Errorf("record left after validate started: %+v", rec)
		}
		// S18: one line per event, a last line naming the outcome, nothing per poll.
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if !strings.HasPrefix(lines[len(lines)-1], "chain: done: the validate session sess-2 started") {
			t.Errorf("last line %q", lines[len(lines)-1])
		}
		for _, l := range lines {
			if !strings.HasPrefix(l, "chain: ") {
				t.Errorf("line without the prefix: %q", l)
			}
		}
		if len(lines) != 7 { // two of them say the chat stays open
			t.Errorf("want 7 event lines, got %d:\n%s", len(lines), out)
		}
		// The validate handoff was written the way `change handoff --role validate` writes it.
		if _, err := os.Stat(filepath.Join(f.root, "sdd", "changes", "demo", HandoffFile)); err != nil {
			t.Errorf("no handoff.md: %v", err)
		}
	})

	t.Run("S8 a successor that starts within the quiet time is waited for", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 1
		f.orca.lists = [][]map[string]string{{}, {working("build")}}
		f.onPoll = func(p int) {
			switch {
			case p == 3: // the first session ends its turn
				f.orca.lists = [][]map[string]string{{{"orcaSessionId": "sess-1", "state": "done", "title": "build"}}}
			case p == 10: // 70 s later a successor is at work
				f.orca.lists = [][]map[string]string{{working("successor")}}
			case p == 20:
				f.done = 2
				f.orca.lists = [][]map[string]string{{}}
			}
		}
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if got := f.orca.called("agent|launch|"); len(got) != 2 {
			t.Errorf("launches %q", got)
		}
	})

	t.Run("S10 a session that needs a person stops the chain and keeps the record", func(t *testing.T) {
		f := chainFixture(t)
		f.orca.lists = [][]map[string]string{{}, {working("build")}, {{"orcaSessionId": "sess-1", "state": "waiting", "title": "build asks"}}}
		_, err := f.run(false)
		wantErr(t, err, "stopped", "build asks", "needs a person")
		if got := f.orca.called("agent|launch|"); len(got) != 1 {
			t.Errorf("launches %q", got)
		}
		if rec, _ := readChainRecord(f.root, "demo"); rec == nil || rec.Build != "sess-1" {
			t.Errorf("record %+v", rec)
		}
	})

	t.Run("S11 quiet with tasks open stops", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 1
		_, err := f.run(false)
		wantErr(t, err, "1 of 2 tasks are open", "--resume")
		if got := f.orca.called("agent|launch|"); len(got) != 1 {
			t.Errorf("launches %q", got)
		}
		if rec, _ := readChainRecord(f.root, "demo"); rec == nil {
			t.Error("record dropped")
		}
	})

	t.Run("S12 one failed poll does not stop it, three do", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 2
		f.orca.failAt = map[int]bool{1: true}
		if out, err := f.run(false); err != nil {
			t.Fatalf("one failure: %v\n%s", err, out)
		}
		f = chainFixture(t)
		f.orca.failAt = map[int]bool{1: true, 2: true, 3: true}
		_, err := f.run(false)
		wantErr(t, err, "3 polls in a row", "no answer")
		if rec, _ := readChainRecord(f.root, "demo"); rec == nil {
			t.Error("record dropped")
		}
	})

	t.Run("S20 a change the build session archived is not a failed poll", func(t *testing.T) {
		f := chainFixture(t)
		f.orca.lists = [][]map[string]string{{}, {working("build")}}
		chainTasks = func(root, slug string) (int, int, error) {
			if f.orca.polls >= 3 { // the build session archives the change
				return 0, 0, errors.New("open change.sdd.md: no such file or directory")
			}
			return 1, 2, nil
		}
		f.onPoll = func(p int) {
			if p == 3 {
				archive := filepath.Join(f.root, "sdd", "changes", "archive")
				if err := os.MkdirAll(archive, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(filepath.Join(f.root, "sdd", "changes", "demo"), filepath.Join(archive, "2026-12-27-demo")); err != nil {
					t.Fatal(err)
				}
			}
		}
		_, err := f.run(false)
		wantErr(t, err, "stopped", "is archived", "no validate session to start")
		if strings.Contains(err.Error(), "did not answer") {
			t.Errorf("an archived change was reported as a failed poll: %v", err)
		}
		if got := f.orca.called("agent|launch|"); len(got) != 1 {
			t.Errorf("launches %q", got)
		}
		if rec, _ := readChainRecord(f.root, "demo"); rec != nil {
			t.Errorf("record kept for an archived change: %+v", rec)
		}
	})

	t.Run("S12 a change that is simply gone is a failed poll, not an archive", func(t *testing.T) {
		f := chainFixture(t)
		chainTasks = func(string, string) (int, int, error) { return 0, 0, errors.New("no such change") }
		_, err := f.run(false)
		wantErr(t, err, "3 polls in a row", "no such change")
	})

	t.Run("S13 the time limit stops it", func(t *testing.T) {
		f := chainFixture(t)
		f.orca.lists = [][]map[string]string{{}, {working("build")}}
		var out strings.Builder
		err := RunChain(f.root, ChainOptions{Slug: "demo", Timeout: time.Minute}, &out)
		wantErr(t, err, "time limit", "kept")
		if rec, _ := readChainRecord(f.root, "demo"); rec == nil {
			t.Error("record dropped")
		}
	})
}

// keep-root-chat S9: a session the chain starts, as a worker or by agent launch,
// is told in its own prompt when to close itself, and nothing with --keep.
func TestChainClosePrompt(t *testing.T) {
	for _, refused := range []bool{false, true} {
		f, w := workerFixture(t)
		writeAt(t, filepath.Join(f.root, ".sdd.yaml"), "sync:\n  lease: 1h\nhandoff_chain: on\nhandoff_close: "+HandoffCloseAlways+"\n")
		f.done = 2
		w.failStart = refused
		w.outcomes["disp-1"], w.outcomes["disp-2"] = "succeeded", "succeeded"
		var out strings.Builder
		if err := RunChain(f.root, ChainOptions{Slug: "demo", Keep: true}, &out); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
		prefix := "orchestration|worker-start|"
		if refused {
			prefix = "agent|launch|"
		}
		calls := f.orca.called(prefix)
		if len(calls) != 2 {
			t.Fatalf("keep refused=%v: starts %q", refused, calls)
		}
		for _, call := range calls {
			if strings.Contains(call, "close-self") {
				t.Errorf("keep refused=%v: a kept chat is told to close in %q", refused, call)
			}
		}
	}

	// chain-chat-closes S10, S11.
	const fromChain = "add --from-chain to the change handoff --role validate command"
	sentence := "close this chat: run qrtx orca close-self --change demo --wait as a background command, as your last tool call. When it says something is pending, " + handoffPendingClose + "."
	for _, mode := range []string{HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever} {
		for _, refused := range []bool{false, true} {
			f, w := workerFixture(t)
			writeAt(t, filepath.Join(f.root, ".sdd.yaml"), "sync:\n  lease: 1h\nhandoff_chain: on\nhandoff_close: "+mode+"\n")
			f.done = 2
			w.failStart = refused
			w.outcomes["disp-1"], w.outcomes["disp-2"] = "succeeded", "succeeded"
			if out, err := f.run(false); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			prefix := "orchestration|worker-start|"
			if refused {
				prefix = "agent|launch|"
			}
			// The build session first, then the validate session.
			calls := f.orca.called(prefix)
			if len(calls) != 2 {
				t.Fatalf("%s refused=%v: starts %q", mode, refused, calls)
			}
			for i, call := range calls {
				if got := strings.Contains(call, fromChain); got != (i == 1 && mode != HandoffCloseNever) {
					t.Errorf("%s refused=%v: --from-chain instruction is %v in %q", mode, refused, got, call)
				}
				if got := strings.Contains(call, sentence); got != (mode != HandoffCloseNever) {
					t.Errorf("%s refused=%v: closing sentence is %v in %q", mode, refused, got, call)
				}
				if got := strings.Contains(call, "go-ahead of the user named archiving"); got != (mode == HandoffCloseAsk) {
					t.Errorf("%s refused=%v: go-ahead condition is %v in %q", mode, refused, got, call)
				}
				if got := strings.Contains(call, "Once you have archived the change"); got != (mode != HandoffCloseNever) {
					t.Errorf("%s refused=%v: archive condition is %v in %q", mode, refused, got, call)
				}
			}
		}
	}
}
