//go:build e2e && !windows

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// flipTaskAtomic ticks task 1.1 by rename, so the daemon never scans a half
// written file.
func flipTaskAtomic(t *testing.T, dir string) {
	t.Helper()
	p := filepath.Join(dir, "sdd", "changes", "demo", "change.sdd.md")
	raw := mustRead(t, p)
	next := strings.Replace(raw, "- [ ] 1.1 First implementation task", "- [x] 1.1 First implementation task", 1)
	if next == raw {
		t.Fatal("task 1.1 not found to flip")
	}
	tmp := filepath.Join(t.TempDir(), "change.sdd.md")
	if err := os.WriteFile(tmp, []byte(next), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, p); err != nil {
		t.Fatal(err)
	}
}

// notices reads s's inbox once as the agent would. It waits for the sync
// lock, so an empty answer means no notices.
func notices(t *testing.T, s *session) []event {
	t.Helper()
	res := s.agent("qrtx sync inbox --json")
	if res.code != 0 || res.errOut != "" {
		t.Fatalf("%s inbox: %d %s", s.id, res.code, res.errOut)
	}
	var out []event
	if err := json.Unmarshal([]byte(res.out), &out); err != nil {
		t.Fatalf("%s inbox json: %v\n%s", s.id, err, res.out)
	}
	return out
}

// tickAndClaim ticks demo/1.1 in actor's worktree, claims key as actor, and
// waits until both are logged.
func tickAndClaim(t *testing.T, r *repo, actor *session, key string) {
	t.Helper()
	file := filepath.Join(actor.dir, "sdd", "changes", "demo", "change.sdd.md")
	waitFor(t, "watch snapshot of "+file, 10*time.Second, func() bool { return r.watching(file) })
	flipTaskAtomic(t, actor.dir)
	if res := actor.agent("qrtx sync claim " + key); res.code != 0 {
		t.Fatalf("claim: %d %s%s", res.code, res.out, res.errOut)
	}
	waitFor(t, "the tick and claim in the log", 10*time.Second, func() bool {
		return r.countEvents("task_progress", "") == 1 && r.countEvents("claim", key) == 1
	})
}

// wantTickAndClaim fails unless evs is exactly actor's tick and claim from
// actor's worktree.
func wantTickAndClaim(t *testing.T, who string, evs []event, actor *session, key string) {
	t.Helper()
	var tick, claim int
	for _, e := range evs {
		if canonical(e.Worktree) != canonical(actor.dir) {
			t.Errorf("%s got a notice from %q: %+v", who, e.Worktree, e)
		}
		switch {
		case e.Kind == "task_progress" && e.Change == "demo" && e.Task == "1.1":
			tick++
		case e.Kind == "claim" && e.Key == key && e.Session == actor.id:
			claim++
		}
	}
	if len(evs) != 2 || tick != 1 || claim != 1 {
		t.Errorf("%s got %+v, want one tick and one claim of %s", who, evs, key)
	}
}

// sync-notice-scope S2: a tick and a claim in one worktree reach sessions in
// the main worktree and in a subproject.
func TestScopeNoticesCrossWorktrees(t *testing.T) {
	r := newRepo(t, "1h", "")
	inMain, inSvc := r.session("main", r.main), r.session("svc", r.svc)
	actor := r.session("actor", r.wt)
	for _, s := range []*session{inMain, inSvc, actor} {
		s.begin()
	}
	r.waitDaemon(true)
	tickAndClaim(t, r, actor, "demo/1.1")
	wantTickAndClaim(t, "main", notices(t, inMain), actor, "demo/1.1")
	wantTickAndClaim(t, "svc", notices(t, inSvc), actor, "demo/1.1")
}

// sync-notice-scope S4: a second repository with its own daemon hears its own
// peer and nothing from the first.
func TestScopeOtherRepoSilent(t *testing.T) {
	source, other := newRepo(t, "1h", ""), newRepo(t, "1h", "")
	reader, actor := source.session("reader", source.main), source.session("actor", source.wt)
	outsider, peer := other.session("outsider", other.main), other.session("peer", other.wt)
	for _, s := range []*session{reader, actor, outsider, peer} {
		s.begin()
	}
	source.waitDaemon(true)
	other.waitDaemon(true)
	if a, b := source.daemonPID(), other.daemonPID(); a == 0 || a == b {
		t.Fatalf("want two daemons, got pids %d and %d", a, b)
	}
	tickAndClaim(t, source, actor, "demo/1.1")
	tickAndClaim(t, other, peer, "other/9.9")
	wantTickAndClaim(t, "outsider", notices(t, outsider), peer, "other/9.9")
	wantTickAndClaim(t, "reader", notices(t, reader), actor, "demo/1.1")
}
