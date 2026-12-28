package qrtx

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// waitFixture is a git repository with a pushed origin, a blocker card whose
// change is "blocker" and a change "blocked" linking a card the blocker blocks.
type waitFixture struct {
	root, blocker, blocked string
	tr                     *Tracker
}

func newWaitFixture(t *testing.T) waitFixture {
	t.Helper()
	root := newGitRepoT(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitT(t, root, "init", "-q", "--bare", origin)
	gitT(t, root, "remote", "add", "origin", origin)
	gitT(t, root, "push", "-q", "-u", "origin", "main")
	tr := openT(t, root)
	a, err := tr.CreateIssue(CreateIssueInput{Title: "Blocker", Refs: []SDDRef{{Repo: RepoName(root), Change: "blocker"}}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := tr.CreateIssue(CreateIssueInput{Title: "Blocked"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SetLink(tr, "file:"+a.ID, "blocks", "file:"+b.ID, false); err != nil {
		t.Fatal(err)
	}
	overlapping(t, root, "blocked", "file:"+b.ID)
	return waitFixture{root: root, blocker: "file:" + a.ID, blocked: "file:" + b.ID, tr: tr}
}

// dropOrigin deletes the remote, so the next fetch fails. The remote's URL
// stays, because the repo name a card carries comes from it.
func (f waitFixture) dropOrigin(t *testing.T) {
	t.Helper()
	url, err := gitOut(f.root, "remote", "get-url", "origin")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(strings.TrimSpace(url)); err != nil {
		t.Fatal(err)
	}
}

// close moves the card ref to Done.
func (f waitFixture) close(t *testing.T, ref string) {
	t.Helper()
	r, err := f.tr.ResolveRef(ref)
	if err != nil {
		t.Fatal(err)
	}
	impl, err := f.tr.For(r.Backend, r.Scope)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := impl.TransitionIssue(r.ID, CategoryCompleted, f.tr.Native(CategoryCompleted)); err != nil {
		t.Fatal(err)
	}
}

// archive commits an archived "blocker" listing issues, and pushes it when asked.
func (f waitFixture) archive(t *testing.T, push bool, issues ...string) {
	t.Helper()
	var list []string
	for _, i := range issues {
		list = append(list, `"`+i+`"`)
	}
	text := "```change\nname: blocker\nstatus: complete\npackages: []\nissues: [" + strings.Join(list, ", ") + "]\n```\n"
	writeT(t, f.root, "sdd/changes/archive/2026-12-01-blocker/change.sdd.md", text)
	gitT(t, f.root, "add", "sdd/changes/archive")
	gitT(t, f.root, "commit", "-q", "-m", "archive blocker")
	if push {
		gitT(t, f.root, "push", "-q", "origin", "main")
	}
}

func (f waitFixture) wait(t *testing.T) (WaitResult, error) {
	t.Helper()
	return WaitForBlockers(f.root, "blocked", WaitOptions{}, &bytes.Buffer{})
}

func wantOpen(t *testing.T, res WaitResult, err error, slug string) {
	t.Helper()
	var open *WaitOpenError
	if !errors.As(err, &open) || open.ExitCode() != 1 || len(res.Open) != 1 || res.Open[0].Slug != slug {
		t.Fatalf("want one open blocker %q, got %+v err %v", slug, res, err)
	}
}

func TestChangeWaitLanded(t *testing.T) {
	t.Run("S1 an open card with an active change blocks", func(t *testing.T) {
		f := newWaitFixture(t)
		res, err := f.wait(t)
		wantOpen(t, res, err, "blocker")
		if res.Open[0].Ref != f.blocker || res.Open[0].Title != "Blocker" {
			t.Fatalf("blocker not named: %+v", res.Open[0])
		}
	})
	t.Run("S2 a closed card has landed", func(t *testing.T) {
		f := newWaitFixture(t)
		f.close(t, f.blocker)
		if res, err := f.wait(t); err != nil || len(res.Open) != 0 {
			t.Fatalf("closed card: %+v %v", res, err)
		}
	})
	t.Run("S2 an archive on origin has landed", func(t *testing.T) {
		f := newWaitFixture(t)
		f.archive(t, true, f.blocker)
		if res, err := f.wait(t); err != nil || len(res.Open) != 0 {
			t.Fatalf("archived on origin: %+v %v", res, err)
		}
	})
	t.Run("S3 an archive that origin lacks has not landed", func(t *testing.T) {
		f := newWaitFixture(t)
		f.archive(t, false, f.blocker)
		res, err := f.wait(t)
		wantOpen(t, res, err, "blocker")
	})
	t.Run("S4 a reused slug has not landed", func(t *testing.T) {
		f := newWaitFixture(t)
		f.archive(t, true, "file:other")
		res, err := f.wait(t)
		wantOpen(t, res, err, "blocker")
	})
	t.Run("S5 a fetch that fails cannot tell", func(t *testing.T) {
		f := newWaitFixture(t)
		f.archive(t, true, f.blocker)
		f.dropOrigin(t)
		_, err := f.wait(t)
		var unknown *WaitUnknownError
		if !errors.As(err, &unknown) || unknown.ExitCode() != 2 || !strings.Contains(err.Error(), "cannot tell") {
			t.Fatalf("want cannot tell, got %v", err)
		}
	})
	t.Run("S5 a card with no change needs no fetch and stays open", func(t *testing.T) {
		f := newWaitFixture(t)
		c, _ := f.tr.CreateIssue(CreateIssueInput{Title: "Plain"})
		if _, err := SetLink(f.tr, "file:"+c.ID, "blocks", f.blocked, false); err != nil {
			t.Fatal(err)
		}
		f.close(t, f.blocker)
		f.dropOrigin(t)
		res, err := f.wait(t)
		var open *WaitOpenError
		if !errors.As(err, &open) || len(res.Open) != 1 || res.Open[0].Ref != "file:"+c.ID {
			t.Fatalf("want the plain card open, got %+v %v", res, err)
		}
	})
	t.Run("S9 a change that links no issue has nothing to wait for", func(t *testing.T) {
		f := newWaitFixture(t)
		if err := NewChange(f.root, "free"); err != nil {
			t.Fatal(err)
		}
		res, err := WaitForBlockers(f.root, "free", WaitOptions{}, &bytes.Buffer{})
		if err != nil || len(res.Open) != 0 || res.Note == "" {
			t.Fatalf("no issue: %+v %v", res, err)
		}
	})
	t.Run("S9 an issue nobody blocks has nothing to wait for", func(t *testing.T) {
		f := newWaitFixture(t)
		c, _ := f.tr.CreateIssue(CreateIssueInput{Title: "Free"})
		overlapping(t, f.root, "free", "file:"+c.ID)
		if res, err := WaitForBlockers(f.root, "free", WaitOptions{}, &bytes.Buffer{}); err != nil || len(res.Open) != 0 {
			t.Fatalf("no blocker: %+v %v", res, err)
		}
	})
}

// fakeClock replaces the chain's clock and sleep; each sleep moves the clock.
func fakeClock(t *testing.T) (sleeps *[]time.Duration) {
	t.Helper()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	oldNow, oldSleep, oldPoll := chainNow, chainSleep, waitPoll
	var slept []time.Duration
	chainNow = func() time.Time { return now }
	chainSleep = func(d time.Duration) { slept = append(slept, d); now = now.Add(d) }
	waitPoll = 3 * time.Minute
	t.Cleanup(func() { chainNow, chainSleep, waitPoll = oldNow, oldSleep, oldPoll })
	return &slept
}

func stubWaitCheck(t *testing.T, f func(string, string) (WaitResult, error)) {
	t.Helper()
	old := waitCheck
	waitCheck = f
	t.Cleanup(func() { waitCheck = old })
}

func TestChangeWaitPolling(t *testing.T) {
	open := WaitResult{Open: []WaitBlocker{{Ref: "file:1", Slug: "x"}}}
	t.Run("S6 returns at the poll the blocker lands", func(t *testing.T) {
		sleeps := fakeClock(t)
		calls := 0
		stubWaitCheck(t, func(string, string) (WaitResult, error) {
			calls++
			if calls < 3 {
				return open, nil
			}
			return WaitResult{}, nil
		})
		if _, err := WaitForBlockers("r", "s", WaitOptions{Timeout: 30 * time.Minute}, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		if calls != 3 || len(*sleeps) != 2 || (*sleeps)[0] != 3*time.Minute {
			t.Fatalf("calls %d sleeps %v", calls, *sleeps)
		}
	})
	t.Run("S7 times out and names what is still open", func(t *testing.T) {
		fakeClock(t)
		stubWaitCheck(t, func(string, string) (WaitResult, error) { return open, nil })
		res, err := WaitForBlockers("r", "s", WaitOptions{Timeout: time.Minute}, &bytes.Buffer{})
		var oe *WaitOpenError
		if !errors.As(err, &oe) || !oe.TimedOut || !strings.Contains(err.Error(), "timed out") || !strings.Contains(err.Error(), "file:1 (x)") || len(res.Open) != 1 {
			t.Fatalf("got %+v %v", res, err)
		}
	})
	t.Run("S8 without a timeout checks once and does not sleep", func(t *testing.T) {
		sleeps := fakeClock(t)
		calls := 0
		stubWaitCheck(t, func(string, string) (WaitResult, error) { calls++; return open, nil })
		_, err := WaitForBlockers("r", "s", WaitOptions{}, &bytes.Buffer{})
		var oe *WaitOpenError
		if !errors.As(err, &oe) || oe.TimedOut || calls != 1 || len(*sleeps) != 0 {
			t.Fatalf("calls %d sleeps %v err %v", calls, *sleeps, err)
		}
	})
	t.Run("a check that fails is cannot tell even with a timeout", func(t *testing.T) {
		fakeClock(t)
		stubWaitCheck(t, func(string, string) (WaitResult, error) { return WaitResult{}, os.ErrDeadlineExceeded })
		_, err := WaitForBlockers("r", "s", WaitOptions{Timeout: time.Hour}, &bytes.Buffer{})
		var ue *WaitUnknownError
		if !errors.As(err, &ue) {
			t.Fatalf("got %v", err)
		}
	})
}
