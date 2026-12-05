package qrtx

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// A stop requested during a pass lets the running step finish, starts no
// further step, and still drains before the daemon exits.
func TestDaemonStopSkipsRestOfPass(t *testing.T) {
	const patience = 30 * time.Second
	root := t.TempDir()
	if _, err := Heartbeat(root, SessionInfo{ID: "A"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	running, release := make(chan struct{}), make(chan struct{})
	var once, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	var later int32
	saved := daemonRootWork
	daemonRootWork = []daemonWork{
		func(string, io.Writer) { once.Do(func() { close(running); <-release }) },
		func(string, io.Writer) { atomic.AddInt32(&later, 1) },
	}
	log := &lockedBuffer{}
	exited := make(chan error, 1)
	go func() { exited <- RunDaemon(root, log) }()
	defer func() { daemonRootWork = saved }()
	defer unblock()
	select {
	case <-running:
	case <-time.After(patience):
		t.Fatalf("the first step never ran:\n%s", log)
	}

	// Queued after this pass's drain, so only the final drain can send it.
	entry, err := queueEntry(root, "k", OpCreateIssue, fileBackendName, "", "", CreateIssueInput{Title: "queued"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(root, []OutboxEntry{entry}); err != nil {
		t.Fatal(err)
	}
	stopped := make(chan error, 1)
	go func() {
		_, err := StopDaemon(root, patience)
		stopped <- err
	}()
	const waiting = "stop requested: waiting for the running step"
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(log.String(), waiting); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Errorf("log lacks %q while the step runs:\n%s", waiting, log)
			break
		}
	}
	unblock()
	if err := <-stopped; err != nil {
		t.Fatalf("stop: %v\n%s", err, log)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(patience):
		t.Fatalf("daemon did not return:\n%s", log)
	}
	if n := atomic.LoadInt32(&later); n != 0 {
		t.Errorf("%d steps started after the stop request", n)
	}
	if !strings.Contains(log.String(), "exiting: stop requested") {
		t.Errorf("log:\n%s", log)
	}
	if list, err := ListOutbox(root); err != nil || len(list) != 0 {
		t.Errorf("final drain left %v (%v):\n%s", list, err, log)
	}
}
