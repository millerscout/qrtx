package qrtx

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeOrcaSocket answers one request per connection with a keep-alive line
// and then answer, and records the requests.
func fakeOrcaSocket(t *testing.T, answer string) (path string, requests chan map[string]any) {
	t.Helper()
	// A unix socket path is limited to about 100 bytes, and t.TempDir is long.
	dir, err := os.MkdirTemp("", "os")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path = filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("no unix sockets here: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	requests = make(chan map[string]any, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadBytes('\n')
			var req map[string]any
			_ = json.Unmarshal(line, &req)
			requests <- req
			_, _ = c.Write([]byte("{\"_keepalive\":true}\n" + strings.ReplaceAll(answer, "ID", req["id"].(string)) + "\n"))
			_ = c.Close()
		}
	}()
	return path, requests
}

func closeSelfFixture(t *testing.T, socket, listed string) *time.Duration {
	t.Helper()
	data := t.TempDir()
	if socket != "" {
		b, _ := json.Marshal(map[string]any{"authToken": "secret-token", "transports": []map[string]string{{"kind": "unix", "endpoint": socket}}})
		writeAt(t, filepath.Join(data, orcaRuntimeFile), string(b))
	}
	t.Setenv(orcaUserDataEnv, data)
	t.Setenv(orcaSessionEnv, "root-chat")
	newFakeOrca(t, t.TempDir())
	s := &scriptOrca{lists: [][]map[string]string{{{"orcaSessionId": listed, "kind": "chat"}}}}
	var slept time.Duration
	pOrca, pSleep := chainOrca, closeSelfSleep
	chainOrca = s.run
	closeSelfSleep = func(d time.Duration) { slept += d }
	t.Cleanup(func() { chainOrca, closeSelfSleep = pOrca, pSleep })
	return &slept
}

// S17, S5.
func TestCloseSelf(t *testing.T) {
	const okAnswer = `{"id":"ID","ok":true,"result":{"ok":true}}`
	t.Run("S17 waits and then closes its own chat", func(t *testing.T) {
		socket, requests := fakeOrcaSocket(t, okAnswer)
		slept := closeSelfFixture(t, socket, "root-chat")
		var out strings.Builder
		CloseSelfHandedOff(&out)
		req := <-requests
		params, _ := req["params"].(map[string]any)
		if req["method"] != "agentSession.close" || req["authToken"] != "secret-token" || params["sessionId"] != "root-chat" {
			t.Fatalf("request %v", req)
		}
		if *slept != closeSelfDelay || !strings.Contains(out.String(), "closed;") || strings.Contains(out.String(), "secret-token") {
			t.Fatalf("slept %s, output %q", *slept, out.String())
		}
	})
	t.Run("S5 refuses an id that is not a listed chat", func(t *testing.T) {
		socket, requests := fakeOrcaSocket(t, okAnswer)
		closeSelfFixture(t, socket, "another-chat")
		var out strings.Builder
		CloseSelfHandedOff(&out)
		if len(requests) != 0 || !strings.Contains(out.String(), "stays open") {
			t.Fatalf("%d requests, output %q", len(requests), out.String())
		}
	})
}

// finish-before-close S1, S2.
func TestCloseSelfChange(t *testing.T) {
	const okAnswer = `{"id":"ID","ok":true,"result":{"ok":true}}`
	work := mergedRepo(t)
	writeAt(t, changeFilePath(work, "demo"), "demo\n")
	socket, requests := fakeOrcaSocket(t, okAnswer)
	closeSelfFixture(t, socket, "root-chat")
	var out strings.Builder
	CloseSelfChange(work, "demo", &out)
	if len(requests) != 0 || out.String() != "close-self: demo is not archived: run /sdd-archive demo; this chat stays open\n" {
		t.Fatalf("%d requests, output %q", len(requests), out.String())
	}

	if err := os.RemoveAll(changeDir(work, "demo")); err != nil {
		t.Fatal(err)
	}
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	mergedCommit(t, work, "archive")
	gitT(t, work, "push", "origin", "HEAD:main")
	writeAt(t, filepath.Join(work, "README.md"), "uncommitted\n")
	out.Reset()
	CloseSelfChange(work, "demo", &out)
	if len(requests) != 1 || !strings.Contains(out.String(), "closed;") {
		t.Fatalf("%d requests, output %q", len(requests), out.String())
	}
}

// The method is internal to Orca: where the app is installed, it must still
// name it.
func TestCloseSelfMethodInApp(t *testing.T) {
	b, err := os.ReadFile("/Applications/Orca.app/Contents/Resources/app.asar")
	if err != nil {
		t.Skip("no Orca app bundle here")
	}
	if !bytes.Contains(b, []byte(orcaCloseMethod)) {
		t.Errorf("the installed Orca no longer names %s", orcaCloseMethod)
	}
}

// S18: each missing piece or error is one line and the chat stays open.
func TestCloseSelfStaysOpen(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone.sock")
	refused, _ := fakeOrcaSocket(t, `{"id":"ID","ok":false,"error":{"message":"unknown method"}}`)
	for name, socket := range map[string]string{"no runtime file": "", "no socket": gone, "method refused": refused} {
		t.Run(name, func(t *testing.T) {
			closeSelfFixture(t, socket, "root-chat")
			var out strings.Builder
			CloseSelfHandedOff(&out)
			last := strings.Split(strings.TrimSpace(out.String()), "\n")
			if got := last[len(last)-1]; !strings.HasSuffix(got, "this chat stays open") {
				t.Fatalf("output %q", out.String())
			}
		})
	}
}

// waitFake is Orca as a wait sees it, and the seam that runs the wait in this
// process, one poll for each tick.
type waitFake struct {
	t        *testing.T
	work     string
	requests chan map[string]any

	// Read by the wait only while a tick or a start waits for it.
	listed  bool
	listErr error
	state   string
	now     time.Time

	log            lockedBuffer
	starts         int
	sleeping, wake chan struct{}
	done           []chan struct{}
}

// waitRepo is a checkout on branch demo whose archive of demo is committed and
// pushed there, under the project folder project ("" is the top).
func waitRepo(t *testing.T, project string) (work, root string) {
	t.Helper()
	work = mergedRepo(t)
	root = filepath.Join(work, project)
	writeAt(t, filepath.Join(root, mergedFolder, changeFileName), "demo\n")
	mergedCommit(t, work, "archive")
	gitT(t, work, "push", "origin", "demo")
	return work, root
}

// mergeAway merges branch demo into main from another clone, so that only a
// fetch brings the merge here.
func mergeAway(t *testing.T, work string) {
	t.Helper()
	other := filepath.Join(t.TempDir(), "other")
	gitT(t, work, "clone", filepath.Join(filepath.Dir(work), "origin.git"), other)
	gitT(t, other, "push", "origin", "origin/demo:main")
}

func newWaitFake(t *testing.T) *waitFake {
	t.Helper()
	socket, requests := fakeOrcaSocket(t, `{"id":"ID","ok":true}`)
	closeSelfFixture(t, socket, "root-chat")
	f := &waitFake{t: t, requests: requests, listed: true, state: "done", now: time.Now(),
		sleeping: make(chan struct{}), wake: make(chan struct{})}
	chainOrca = func(_ string, _ time.Duration, args ...string) (json.RawMessage, error) {
		agents := []map[string]string{}
		if f.listed {
			agents = append(agents, map[string]string{"orcaSessionId": "root-chat", "kind": "chat"})
		}
		if args[1] == "show" {
			return json.Marshal(map[string]any{"places": []map[string]string{{"orcaSessionId": "root-chat", "state": f.state}}})
		}
		return mustJSON(map[string]any{"agents": agents}), f.listErr
	}
	pStart, pSleep, pNow, pPoll := startCloseWait, closeWaitSleep, closeWaitNow, closeWaitPoll
	quit := make(chan struct{})
	pSettle := closeWaitSettle
	closeWaitSettle = 0
	t.Cleanup(func() { closeWaitSettle = pSettle })
	closeWaitPoll = closeWaitBeat
	closeWaitNow = func() time.Time { return f.now }
	closeWaitSleep = func(time.Duration) {
		select {
		case f.sleeping <- struct{}{}:
		case <-quit:
			runtime.Goexit()
		}
		select {
		case <-f.wake:
		case <-quit:
			runtime.Goexit()
		}
	}
	startCloseWait = func(_, record, token string) error {
		f.starts++
		done := make(chan struct{})
		f.done = append(f.done, done)
		go func() {
			defer close(done)
			RunCloseWait(record, token, &f.log)
		}()
		return nil
	}
	t.Cleanup(func() {
		close(quit)
		for _, d := range f.done {
			<-d
		}
		startCloseWait, closeWaitSleep, closeWaitNow, closeWaitPoll = pStart, pSleep, pNow, pPoll
	})
	return f
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// run is `close-self --change demo --wait`; a wait it starts has made its
// first poll when run returns.
func (f *waitFake) run(root string) string {
	f.t.Helper()
	before := f.starts
	var out strings.Builder
	CloseSelfWait(root, "demo", &out)
	if f.starts > before {
		f.settle(f.starts - 1)
	}
	return out.String()
}

// settle returns when wait i sleeps (true) or has ended (false).
func (f *waitFake) settle(i int) bool {
	f.t.Helper()
	select {
	case <-f.sleeping:
		return true
	case <-f.done[i]:
		return false
	case <-time.After(30 * time.Second):
		f.t.Fatalf("the wait neither sleeps nor ends; log:\n%s", f.log.String())
		return false
	}
}

// tick lets the only sleeping wait poll again; false means it ended.
func (f *waitFake) tick() bool {
	f.t.Helper()
	f.wake <- struct{}{}
	return f.settle(len(f.done) - 1)
}

func waitFiles(t *testing.T, work string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(StateDir(work), "close-wait-*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// chain-chat-closes S1, S3.
func TestCloseSelfWaitNeedsOnlyTheMerge(t *testing.T) {
	const again = "`qrtx orca close-self --change demo --wait` again"
	work := mergedRepo(t)
	f := newWaitFake(t)
	stays := func(want string) {
		t.Helper()
		out := f.run(work)
		if !strings.Contains(out, want) || !strings.Contains(out, again) || strings.Count(out, "\n") != 1 || f.starts != 0 || len(f.requests) != 0 {
			t.Fatalf("%d waits, %d requests, output %q, want %q", f.starts, len(f.requests), out, want)
		}
	}
	writeAt(t, changeFilePath(work, "demo"), "demo\n")
	stays("demo is not archived")
	if err := os.RemoveAll(changeDir(work, "demo")); err != nil {
		t.Fatal(err)
	}
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	stays("commit the archive and push it")
	mergedCommit(t, work, "archive")
	stays("push the branch")

	gitT(t, work, "push", "origin", "HEAD:main")
	if out := f.run(work); !strings.Contains(out, "closed;") || f.starts != 0 || len(f.requests) != 1 {
		t.Fatalf("merged: %d waits, output %q", f.starts, out)
	}
}

// chain-chat-closes S2, S4, S5.
func TestCloseSelfWaitCloses(t *testing.T) {
	work, root := waitRepo(t, "")
	f := newWaitFake(t)
	out := f.run(root)
	if !strings.Contains(out, "waiting in the background") || !strings.Contains(out, "open the PR if there is none") || strings.Count(out, "\n") != 1 || f.starts != 1 || len(f.requests) != 0 {
		t.Fatalf("%d waits, %d requests, output %q", f.starts, len(f.requests), out)
	}
	mergeAway(t, work)
	for _, state := range []string{"working", "waiting", "blocked", ""} {
		f.state = state
		if !f.tick() || len(f.requests) != 0 {
			t.Fatalf("closed a chat in state %q", state)
		}
	}
	f.state = "done"
	if f.tick() || len(f.requests) != 1 {
		t.Fatalf("not closed, %d requests, log:\n%s", len(f.requests), f.log.String())
	}
	req := <-f.requests
	params, _ := req["params"].(map[string]any)
	if req["method"] != orcaCloseMethod || params["sessionId"] != "root-chat" {
		t.Fatalf("request %v", req)
	}
	log := f.log.String()
	if !strings.Contains(log, "demo is merged: closing chat root-chat") || !strings.Contains(log, "closed chat root-chat") || strings.Contains(log, "secret-token") {
		t.Fatalf("log:\n%s", log)
	}
	if left := waitFiles(t, work); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

// chain-chat-closes S4: the archive merged with a manifest edited after the
// wait began closes nothing, and the log says so once.
func TestCloseSelfWaitMergedOtherManifest(t *testing.T) {
	work, root := waitRepo(t, "")
	f := newWaitFake(t)
	f.run(root)
	writeAt(t, filepath.Join(root, mergedFolder, changeFileName), "edited\n")
	mergedCommit(t, work, "edit archive")
	gitT(t, work, "push", "origin", "demo")
	mergeAway(t, work)
	if !f.tick() || !f.tick() || len(f.requests) != 0 || strings.Count(f.log.String(), "merged with another manifest") != 1 {
		t.Fatalf("%d requests, log:\n%s", len(f.requests), f.log.String())
	}
}

// chain-chat-closes S4, D8: closing the chat can kill the wait, so what is on
// disk and in the log when the call is made is all that will be. A refused call
// puts the wait back.
func TestCloseSelfWaitCleansUpBeforeTheClose(t *testing.T) {
	work, root := waitRepo(t, "")
	f := newWaitFake(t)
	var files [][]string
	var logs []string
	refuse := true
	previous := closeWaitCall
	closeWaitCall = func(string, string, string, any) error {
		files, logs = append(files, waitFiles(t, work)), append(logs, f.log.String())
		if refuse {
			return errors.New("Orca refused " + orcaCloseMethod)
		}
		return nil
	}
	t.Cleanup(func() { closeWaitCall = previous })
	f.run(root)
	mergeAway(t, work)
	if !f.tick() || len(files) != 1 || len(files[0]) != 0 || !strings.Contains(logs[0], "closing chat root-chat") {
		t.Fatalf("at the call: files %v, log %q", files, logs)
	}
	// Refused: the record and a held lock are back.
	if left := waitFiles(t, work); len(left) != 2 {
		t.Fatalf("want the record and the lock back, got %v", left)
	}
	record := closeWaitRecord(StateDir(work), "root-chat")
	w, ok := readCloseWait(record)
	if !ok {
		t.Fatal("no record")
	}
	if unlock, free, err := tryLockFile(closeWaitLock(record, w.Token)); err != nil || free {
		if free {
			unlock()
		}
		t.Fatalf("the restored lock is not held: %v", err)
	}
	refuse = false
	if f.tick() || len(files) != 2 || len(files[1]) != 0 {
		t.Fatalf("at the call: files %v, log:\n%s", files, f.log.String())
	}
	if left := waitFiles(t, work); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

// chain-chat-closes S4, D8: an error after a signal from the close puts
// nothing back, because a harder kill may follow.
func TestCloseSelfWaitSignalledClose(t *testing.T) {
	skipOnWindows(t, "a signal to its own process")
	work, root := waitRepo(t, "")
	f := newWaitFake(t)
	previous := closeWaitCall
	closeWaitCall = func(string, string, string, any) error {
		self, err := os.FindProcess(os.Getpid())
		if err != nil {
			return err
		}
		if err := self.Signal(syscall.SIGTERM); err != nil {
			return err
		}
		time.Sleep(200 * time.Millisecond)
		return errors.New("no answer to " + orcaCloseMethod)
	}
	t.Cleanup(func() { closeWaitCall = previous })
	f.run(root)
	mergeAway(t, work)
	if f.tick() || !strings.Contains(f.log.String(), `after signal "terminated"; not waiting on`) {
		t.Fatalf("log:\n%s", f.log.String())
	}
	if left := waitFiles(t, work); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

// chain-chat-closes S2: the first fetch fails.
func TestCloseSelfWaitFailedFetch(t *testing.T) {
	work, root := waitRepo(t, "")
	gitT(t, work, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	f := newWaitFake(t)
	if out := f.run(root); !strings.Contains(out, "waiting in the background") || f.starts != 1 {
		t.Fatalf("%d waits, output %q", f.starts, out)
	}
	if !f.tick() || !strings.Contains(f.log.String(), "git fetch") || len(f.requests) != 0 {
		t.Fatalf("log:\n%s", f.log.String())
	}
	gitT(t, work, "remote", "set-url", "origin", filepath.Join(filepath.Dir(work), "origin.git"))
	mergeAway(t, work)
	if f.tick() || len(f.requests) != 1 {
		t.Fatalf("not closed, log:\n%s", f.log.String())
	}
}

// chain-chat-closes S6.
func TestCloseSelfWaitOnce(t *testing.T) {
	work, root := waitRepo(t, "")
	f := newWaitFake(t)
	f.run(root)
	if out := f.run(root); !strings.Contains(out, "already runs") || strings.Count(out, "\n") != 1 || f.starts != 1 {
		t.Fatalf("%d waits, output %q", f.starts, out)
	}
	writeAt(t, filepath.Join(root, mergedFolder, changeFileName), "again\n")
	mergedCommit(t, work, "other archive")
	gitT(t, work, "push", "origin", "demo")
	// The new wait sleeps beside the old one, which sees the new token.
	if out := f.run(root); !strings.Contains(out, "waiting in the background") || f.starts != 2 {
		t.Fatalf("changed archive: %d waits, output %q", f.starts, out)
	}
	f.wake <- struct{}{}
	f.wake <- struct{}{}
	select {
	case <-f.done[0]:
	case <-time.After(30 * time.Second):
		t.Fatalf("the replaced wait goes on, log:\n%s", f.log.String())
	}
	if !f.settle(1) || !strings.Contains(f.log.String(), "another wait took") {
		t.Fatalf("log:\n%s", f.log.String())
	}
	if left := waitFiles(t, work); len(left) != 2 {
		t.Fatalf("want one record and one lock, got %v", left)
	}

	// A dead wait left its record and no lock holder.
	record := closeWaitRecord(StateDir(work), "root-chat")
	w, ok := readCloseWait(record)
	if !ok {
		t.Fatal("no record")
	}
	dead := w
	dead.Token = "dead"
	if err := writeCloseWait(record, dead); err != nil {
		t.Fatal(err)
	}
	if f.tick() {
		t.Fatal("the wait did not end")
	}
	if out := f.run(root); !strings.Contains(out, "waiting in the background") || f.starts != 3 {
		t.Fatalf("dead wait: %d waits, output %q", f.starts, out)
	}
}

// chain-chat-closes S7.
func TestCloseSelfWaitEnds(t *testing.T) {
	for name, end := range map[string]struct {
		break_ func(f *waitFake)
		log    string
	}{
		"chat gone": {func(f *waitFake) { f.listed = false }, "is gone from `orca agent list`"},
		"14 days":   {func(f *waitFake) { f.now = f.now.Add(closeWaitLimit) }, "giving up"},
	} {
		t.Run(name, func(t *testing.T) {
			work, root := waitRepo(t, "")
			f := newWaitFake(t)
			f.run(root)
			f.listErr = errors.New("orca agent list: no answer")
			if !f.tick() || !strings.Contains(f.log.String(), "no answer; trying again") {
				t.Fatalf("log:\n%s", f.log.String())
			}
			f.listErr = nil
			end.break_(f)
			if f.tick() || !strings.Contains(f.log.String(), end.log) || len(f.requests) != 0 {
				t.Fatalf("log:\n%s", f.log.String())
			}
			if left := waitFiles(t, work); len(left) != 0 {
				t.Fatalf("left %v", left)
			}
		})
	}
}

// chain-chat-closes S8.
func TestCloseSelfWaitNeedsOrca(t *testing.T) {
	_, root := waitRepo(t, "")
	for name, break_ := range map[string]func(t *testing.T, f *waitFake){
		"no session id": func(t *testing.T, _ *waitFake) { t.Setenv(orcaSessionEnv, "") },
		"no socket":     func(t *testing.T, _ *waitFake) { t.Setenv(orcaUserDataEnv, t.TempDir()) },
		"not a chat":    func(_ *testing.T, f *waitFake) { f.listed = false },
	} {
		t.Run(name, func(t *testing.T) {
			f := newWaitFake(t)
			break_(t, f)
			if out := f.run(root); !strings.HasSuffix(out, "this chat stays open\n") || f.starts != 0 {
				t.Fatalf("%d waits, output %q", f.starts, out)
			}
		})
	}
}

// chain-chat-closes S9.
func TestCloseSelfWaitOutlivesTheCheckout(t *testing.T) {
	work, _ := waitRepo(t, "app")
	gitT(t, work, "checkout", "main")
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, work, "worktree", "add", wt, "demo")
	f := newWaitFake(t)
	if out := f.run(filepath.Join(wt, "app")); !strings.Contains(out, "waiting in the background") {
		t.Fatalf("output %q", out)
	}
	mergeAway(t, work)
	gitT(t, work, "worktree", "remove", "--force", wt)
	gitT(t, work, "branch", "-D", "demo")
	gitT(t, work, "checkout", "-b", "elsewhere")
	if f.tick() || len(f.requests) != 1 {
		t.Fatalf("not closed, log:\n%s", f.log.String())
	}
}
