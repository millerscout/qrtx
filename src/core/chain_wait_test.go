package qrtx

import (
	"errors"
	"os"
	"testing"
	"time"
)

// wait-for-blockers S11, S12, S13: the chain waits for the blockers of its
// change before it creates a record or launches a session.
func TestChainWaits(t *testing.T) {
	open := WaitResult{Open: []WaitBlocker{{Ref: "file:1", Slug: "first"}}}
	stub := func(t *testing.T, f func() (WaitResult, error)) {
		t.Helper()
		old := waitCheck
		waitCheck = func(string, string) (WaitResult, error) { return f() }
		t.Cleanup(func() { waitCheck = old })
	}

	t.Run("S11 waits with no record and no launch, then builds", func(t *testing.T) {
		f := chainFixture(t)
		f.done = 2
		checks := 0
		waiting := false
		stub(t, func() (WaitResult, error) {
			checks++
			waiting = checks < 3
			if waiting {
				return open, nil
			}
			return WaitResult{}, nil
		})
		f.onPoll = func(int) {
			if !waiting {
				return // the chain's own polling, after the blockers landed
			}
			if _, err := os.Stat(ChainRecordPath(f.root, "demo")); err == nil {
				t.Error("a chain record exists while the chain waits")
			}
			if got := f.orca.called("agent|launch"); len(got) != 0 {
				t.Errorf("launched while waiting: %q", got)
			}
		}
		out, err := f.run(false)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if checks != 3 || len(f.orca.called("agent|launch|")) == 0 {
			t.Fatalf("checks %d launches %q", checks, f.orca.calls)
		}
	})

	t.Run("S12 --resume does not wait", func(t *testing.T) {
		f := chainFixture(t)
		stub(t, func() (WaitResult, error) { t.Error("the wait ran on --resume"); return open, nil })
		_, err := f.run(true)
		if err == nil {
			t.Fatal("resume without a record must still refuse")
		}
	})

	t.Run("S12 an earlier record is refused before any wait", func(t *testing.T) {
		f := chainFixture(t)
		if err := createChainRecord(f.root, &ChainRecord{Slug: "demo", Folder: f.root, Phase: chainBuilding, Started: f.now}); err != nil {
			t.Fatal(err)
		}
		stub(t, func() (WaitResult, error) { t.Error("the wait ran with a record present"); return open, nil })
		if _, err := f.run(false); err == nil {
			t.Fatal("a record must refuse a second chain")
		}
	})

	t.Run("S13 a timeout stops the chain before a record", func(t *testing.T) {
		f := chainFixture(t)
		stub(t, func() (WaitResult, error) { return open, nil })
		var out string
		var err error
		done := make(chan struct{})
		go func() { out, err = f.run(false); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("the chain waits forever")
		}
		var oe *WaitOpenError
		if !errors.As(err, &oe) || !oe.TimedOut {
			t.Fatalf("want a timeout, got %v\n%s", err, out)
		}
		if _, statErr := os.Stat(ChainRecordPath(f.root, "demo")); statErr == nil {
			t.Error("a record was left")
		}
		if got := f.orca.called("agent|launch"); len(got) != 0 {
			t.Errorf("launched after a timeout: %q", got)
		}
	})

	t.Run("S13 cannot tell stops the chain before a record", func(t *testing.T) {
		f := chainFixture(t)
		stub(t, func() (WaitResult, error) { return WaitResult{}, errors.New("tracker down") })
		_, err := f.run(false)
		var ue *WaitUnknownError
		if !errors.As(err, &ue) {
			t.Fatalf("got %v", err)
		}
		if _, statErr := os.Stat(ChainRecordPath(f.root, "demo")); statErr == nil {
			t.Error("a record was left")
		}
	})
}
