package qrtx

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	cleanupIgnore   = ".sdd/\n.qrtx/\n*.log\n"
	cleanupArchived = "sdd/changes/archive/2026-01-02-demo/change.sdd.md"
	cleanupActive   = "sdd/changes/demo/change.sdd.md"
)

// cleanupEnv is a landEnv whose change demo was built on a branch in its own
// worktree: one commit of work and one that archives it.
type cleanupEnv struct {
	*landEnv
	// wt is the project root inside the worktree, wtTop its top.
	wt, wtTop string
	branch    string
}

func newCleanupEnv(t *testing.T, rel, branch string) *cleanupEnv {
	t.Helper()
	return newCleanupEnvPlanned(t, rel, branch, false)
}

// newCleanupEnvPlanned is newCleanupEnv, with planned the manifest already on
// main before the branch is cut.
func newCleanupEnvPlanned(t *testing.T, rel, branch string, planned bool) *cleanupEnv {
	t.Helper()
	e := &cleanupEnv{landEnv: newLandEnv(t, rel, landYAML), branch: branch}
	writeT(t, e.top, ".gitignore", cleanupIgnore)
	if planned {
		writeT(t, e.root, cleanupActive, manifest("demo", "fake:F-1"))
	}
	gitT(t, e.top, "add", ".")
	gitT(t, e.top, "commit", "-q", "-m", "ignore")
	gitT(t, e.top, "push", "-q")
	e.wtTop = filepath.Join(canonicalRoot(t.TempDir()), "wt")
	gitT(t, e.top, "worktree", "add", "-q", "-b", branch, e.wtTop, "main")
	e.wt = filepath.Join(e.wtTop, rel)
	writeT(t, e.wt, "work.txt", "work\n")
	writeT(t, e.wt, cleanupActive, manifest("demo", "fake:F-1"))
	e.commit("work")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(e.wt, cleanupArchived)), 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, e.wtTop, "mv", filepath.Join(rel, cleanupActive), filepath.Join(rel, cleanupArchived))
	e.commit("archive")
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	return e
}

func (e *cleanupEnv) commit(msg string) {
	e.t.Helper()
	gitT(e.t, e.wtTop, "add", "-A")
	gitT(e.t, e.wtTop, "commit", "-q", "-m", msg)
}

// mainCommit puts an unrelated commit on origin's main.
func (e *cleanupEnv) mainCommit(name string) {
	e.t.Helper()
	gitT(e.t, e.other, "pull", "-q")
	writeT(e.t, e.other, name, name+"\n")
	gitT(e.t, e.other, "add", ".")
	gitT(e.t, e.other, "commit", "-q", "-m", name)
	gitT(e.t, e.other, "push", "-q")
}

// mergePR merges the branch into origin's main the way how names.
func (e *cleanupEnv) mergePR(how string) {
	e.t.Helper()
	gitT(e.t, e.wtTop, "push", "-q", "origin", e.branch)
	e.mainCommit("moved-on")
	gitT(e.t, e.other, "fetch", "-q")
	from := "origin/" + e.branch
	switch how {
	case "squash":
		gitT(e.t, e.other, "merge", "-q", "--squash", from)
		gitT(e.t, e.other, "commit", "-q", "-m", "squash")
	case "merge":
		gitT(e.t, e.other, "merge", "-q", "--no-ff", "-m", "merge", from)
	case "rebase":
		gitT(e.t, e.other, "cherry-pick", "main.."+from)
	}
	gitT(e.t, e.other, "push", "-q")
	e.mainCommit("released")
}

func (e *cleanupEnv) plan(branch string) *CleanupPlan {
	e.t.Helper()
	p, err := PlanCleanup(e.root, "demo", branch, SessionInfo{ID: "me"})
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *cleanupEnv) sha(ref string) string {
	e.t.Helper()
	out, err := gitOut(e.top, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (e *cleanupEnv) session(id, root string, seen time.Time) {
	e.t.Helper()
	if _, err := Heartbeat(root, SessionInfo{ID: id, Worktree: gitToplevel(root)}, seen, false); err != nil {
		e.t.Fatal(err)
	}
	_ = os.Chtimes(markerPath(StateDir(root), id), seen, seen)
}

func (e *cleanupEnv) claim(id, root, key string) {
	e.t.Helper()
	if err := Claim(root, SessionInfo{ID: id, Worktree: gitToplevel(root)}, key, false, time.Now(), false); err != nil {
		e.t.Fatal(err)
	}
}

func (e *cleanupEnv) claimed() []string {
	var out []string
	for _, c := range readSyncStateRO(StateDir(e.root)).Claims {
		out = append(out, c.Key)
	}
	return out
}

func TestChangeCleanupPlanMerged(t *testing.T) {
	for _, tc := range []struct{ name, how, rel string }{
		{"squash with a later commit on main", "squash", ""},
		{"merge commit", "merge", ""},
		{"rebase with a commit after the archive", "rebase", ""},
		{"subproject", "squash", "svc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCleanupEnv(t, tc.rel, "demo")
			if tc.how == "rebase" {
				writeT(t, e.wt, "fix.txt", "fix\n")
				e.commit("fix after the archive")
			}
			e.mergePR(tc.how)
			p := e.plan("")
			if p.Refused() {
				t.Fatalf("refused: %v", p.Refusals)
			}
			if p.worktree != e.wtTop || p.sha != e.sha("demo") || p.main != canonicalRoot(e.root) {
				t.Fatalf("plan: %+v", p)
			}
			all := strings.Join(append(p.Checks, p.Steps...), "\n")
			for _, want := range []string{"is merged by", "remote branch origin/demo is left", "remove the worktree", "delete the branch demo"} {
				if !strings.Contains(all, want) {
					t.Errorf("missing %q in\n%s", want, all)
				}
			}
			if !exists(e.wtTop) || e.sha("demo") == "" || fakeIssue(t, "F-1").Status.Category != CategoryStarted {
				t.Error("the plan changed something")
			}
		})
	}
}

func TestChangeCleanupPlanRefuses(t *testing.T) {
	merged := func(change func(t *testing.T, e *cleanupEnv)) func(*testing.T, *cleanupEnv) {
		return func(t *testing.T, e *cleanupEnv) {
			e.mergePR("squash")
			change(t, e)
		}
	}
	for _, tc := range []struct {
		name, branch, want string
		setup              func(t *testing.T, e *cleanupEnv)
	}{
		{"uncommitted", "", "work.txt", merged(func(t *testing.T, e *cleanupEnv) {
			writeT(t, e.wt, "work.txt", "more\n")
		})},
		{"untracked hidden by a setting", "", "new.txt", merged(func(t *testing.T, e *cleanupEnv) {
			gitT(t, e.top, "config", "status.showUntrackedFiles", "no")
			writeT(t, e.wt, "new.txt", "new\n")
		})},
		{"ignored", "", "debug.log (ignored)", merged(func(t *testing.T, e *cleanupEnv) {
			writeT(t, e.wt, ".qrtx/state", "ours\n")
			writeT(t, e.wt, "debug.log", "kept by nobody\n")
		})},
		{"changed and hidden from status", "", "hidden from git status", merged(func(t *testing.T, e *cleanupEnv) {
			gitT(t, e.wtTop, "update-index", "--skip-worktree", "work.txt")
			writeT(t, e.wt, "work.txt", "secret edit\n")
		})},
		{"locked", "", "is locked", merged(func(t *testing.T, e *cleanupEnv) {
			gitT(t, e.top, "worktree", "lock", e.wtTop)
		})},
		{"later commit", "", "does not hold", merged(func(t *testing.T, e *cleanupEnv) {
			writeT(t, e.wt, "later.txt", "later\n")
			e.commit("later")
		})},
		{"reverting commit", "", "does not hold", merged(func(t *testing.T, e *cleanupEnv) {
			if err := os.Remove(filepath.Join(e.wt, "work.txt")); err != nil {
				t.Fatal(err)
			}
			e.commit("revert the work")
		})},
		{"unrelated branch", "unrelated", "does not hold the archive", merged(func(t *testing.T, e *cleanupEnv) {
			gitT(t, e.top, "branch", "unrelated", "main")
		})},
		{"not merged", "", "holds no archive", func(*testing.T, *cleanupEnv) {}},
		{"fetch failed", "", "cannot be proven", merged(func(t *testing.T, e *cleanupEnv) {
			gitT(t, e.top, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
		})},
		{"git too old", "", "git 2.38", merged(func(t *testing.T, e *cleanupEnv) {
			saved := cleanupMergeTree
			t.Cleanup(func() { cleanupMergeTree = saved })
			cleanupMergeTree = func(string, string, string) (string, bool, error) { return "", false, errors.New("usage") }
		})},
		{"another session in the worktree", "", "session other was active", merged(func(t *testing.T, e *cleanupEnv) {
			e.session("other", e.wt, time.Now().Add(-10*time.Minute))
		})},
		{"another session claimed from the worktree", "", "session other was active", merged(func(t *testing.T, e *cleanupEnv) {
			e.session("other", e.root, time.Now())
			e.claim("other", e.wt, "demo/1.1")
			// Its latest heartbeat came from the main checkout.
			e.session("other", e.root, time.Now().Add(2*time.Minute))
		})},
		{"runs inside", "", "runs inside", merged(func(t *testing.T, e *cleanupEnv) {
			t.Chdir(e.wtTop)
		})},
		{"rebasing", "", "rebasing or bisecting", merged(func(t *testing.T, e *cleanupEnv) {
			out, err := gitOut(e.wtTop, "rev-parse", "--absolute-git-dir")
			if err != nil {
				t.Fatal(err)
			}
			writeT(t, strings.TrimSpace(out), "rebase-merge/head-name", "refs/heads/demo\n")
		})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCleanupEnv(t, "", "demo")
			e.session("me", e.root, time.Now())
			e.claim("me", e.root, "demo/9.9")
			tc.setup(t, e)
			sha, claims := e.sha("demo"), len(e.claimed())
			p := e.plan(tc.branch)
			if got := strings.Join(p.Refusals, "\n"); !strings.Contains(got, tc.want) {
				t.Fatalf("refusals %q, want %q (checks %v)", got, tc.want, p.Checks)
			}
			var out strings.Builder
			if err := RunCleanup(p, &out); err == nil || out.Len() != 0 {
				t.Errorf("a refused plan ran: %v\n%s", err, out.String())
			}
			if !exists(e.wtTop) || e.sha("demo") != sha || len(e.claimed()) != claims || fakeIssue(t, "F-1").Status.Category != CategoryStarted {
				t.Errorf("something changed: %v", e.claimed())
			}
		})
	}

	// S9: without a branch named like the slug.
	for _, tc := range []struct{ name, want string }{
		{"another branch holds the archive", "pass --branch feature"},
		{"a detached worktree holds the archive", "detached worktree"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCleanupEnv(t, "", "feature")
			e.mergePR("squash")
			if strings.HasPrefix(tc.name, "a detached") {
				gitT(t, e.wtTop, "checkout", "-q", "--detach")
				gitT(t, e.top, "branch", "-q", "-D", "feature")
			}
			p := e.plan("")
			if got := strings.Join(p.Refusals, "\n"); !strings.Contains(got, tc.want) {
				t.Fatalf("refusals %q, want %q", got, tc.want)
			}
			if tc.name == "another branch holds the archive" {
				if p = e.plan("feature"); p.Refused() || p.worktree != e.wtTop {
					t.Fatalf("with --branch: %+v", p)
				}
			}
		})
	}

	t.Run("a branch cut after the merge does not block", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		gitT(t, e.top, "worktree", "remove", e.wtTop)
		gitT(t, e.top, "branch", "-q", "-D", "demo")
		gitT(t, e.top, "pull", "-q")
		gitT(t, e.top, "checkout", "-q", "-b", "next")
		writeT(t, e.top, "next.txt", "next\n")
		gitT(t, e.top, "add", ".")
		gitT(t, e.top, "commit", "-q", "-m", "next")
		gitT(t, e.top, "checkout", "-q", "main")
		if p := e.plan(""); p.Refused() {
			t.Fatalf("refused: %v", p.Refusals)
		}
	})
	t.Run("main checkout stays", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		gitT(t, e.top, "worktree", "remove", e.wtTop)
		gitT(t, e.top, "checkout", "-q", "demo")
		p := e.plan("")
		if p.Refused() || p.worktree != "" || !strings.Contains(p.keep, "main checkout") {
			t.Fatalf("plan: %+v", p)
		}
		var out strings.Builder
		if err := RunCleanup(p, &out); err != nil || e.sha("demo") == "" || gitBranch(e.top) != "demo" {
			t.Fatalf("%v\n%s", err, out.String())
		}
	})
	t.Run("default branch stays", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		p := e.plan("main")
		if p.Refused() || p.worktree != "" || !strings.Contains(p.keep, "default branch") {
			t.Fatalf("plan: %+v", p)
		}
		var out strings.Builder
		if err := RunCleanup(p, &out); err != nil || e.sha("main") == "" || !exists(e.top) {
			t.Fatalf("%v\n%s", err, out.String())
		}
	})
}

func TestChangeCleanupPlanRebaseRevert(t *testing.T) {
	e := newCleanupEnvPlanned(t, "", "demo", true)
	e.mergePR("rebase")
	if err := os.Remove(filepath.Join(e.wt, "work.txt")); err != nil {
		t.Fatal(err)
	}
	e.commit("revert the work")
	if p := e.plan(""); !p.Refused() {
		t.Fatalf("a reverted branch passed: %v", p.Checks)
	}
}

// patch ids ignore whitespace, so only the tree shows a re-indent that the
// rebase merge never saw.
func TestChangeCleanupPlanRebaseReindent(t *testing.T) {
	e := newCleanupEnv(t, "", "demo")
	e.mergePR("rebase")
	archive := e.sha("demo")
	gitT(t, e.wtTop, "reset", "-q", "--hard", "demo~2")
	writeT(t, e.wt, "work.txt", "    work\n")
	writeT(t, e.wt, cleanupActive, manifest("demo", "fake:F-1"))
	e.commit("work")
	gitT(t, e.wtTop, "cherry-pick", archive)
	gitT(t, e.top, "fetch", "-q")
	if out, err := gitOut(e.top, "cherry", "origin/main", "demo"); err != nil || strings.Contains(out, "+") {
		t.Fatalf("the fixture must look merged by patch id: %v %s", err, out)
	}
	if p := e.plan(""); !p.Refused() {
		t.Fatalf("a re-indented branch passed: %v", p.Checks)
	}
}

// A resolved conflict changes the patch id, so only author, date and subject
// show that origin holds the branch's commit: without them a later revert
// would pass as a squash.
func TestChangeCleanupPlanRebaseResolved(t *testing.T) {
	for _, revert := range []bool{false, true} {
		e := newCleanupEnvPlanned(t, "", "demo", true)
		gitT(t, e.wtTop, "push", "-q", "origin", "demo")
		e.mainCommit("work.txt")
		gitT(t, e.other, "fetch", "-q")
		if out, err := gitRun(e.other, "cherry-pick", "origin/demo~1"); err == nil {
			t.Fatalf("no conflict: %s", out)
		}
		writeT(t, e.other, "work.txt", "work.txt\nwork\n")
		gitT(t, e.other, "add", "work.txt")
		gitT(t, e.other, "-c", "core.editor=true", "cherry-pick", "--continue")
		gitT(t, e.other, "cherry-pick", "origin/demo")
		gitT(t, e.other, "push", "-q")
		if revert {
			if err := os.Remove(filepath.Join(e.wt, "work.txt")); err != nil {
				t.Fatal(err)
			}
			e.commit("revert the work")
		}
		if p := e.plan(""); !p.Refused() {
			t.Fatalf("revert %v: passed: %v", revert, p.Checks)
		}
	}
}

func TestChangeCleanupPlanRebaseHistories(t *testing.T) {
	for _, tc := range []struct {
		name, how     string
		before, after func(e *cleanupEnv)
		refused       bool
	}{
		{"rebase with one file edited twice", "rebase", func(e *cleanupEnv) {
			writeT(t, e.wt, "work.txt", "work, again\n")
			e.commit("edit again")
		}, nil, false},
		{"rebase then a later commit", "rebase", nil, func(e *cleanupEnv) {
			writeT(t, e.wt, "later.txt", "later\n")
			e.commit("later")
		}, true},
		{"rebase then a late empty commit", "rebase", nil, func(e *cleanupEnv) {
			gitT(t, e.wtTop, "commit", "-q", "--allow-empty", "-m", "empty")
		}, true},
		{"base synced by a merge, then squashed", "squash", func(e *cleanupEnv) {
			e.mainCommit("synced")
			gitT(t, e.wtTop, "fetch", "-q")
			gitT(t, e.wtTop, "merge", "-q", "--no-ff", "-m", "sync", "origin/main")
		}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCleanupEnv(t, "", "demo")
			if tc.before != nil {
				tc.before(e)
			}
			e.mergePR(tc.how)
			if tc.after != nil {
				tc.after(e)
			}
			if p := e.plan(""); p.Refused() != tc.refused {
				t.Fatalf("refused %v: %v %v", p.Refused(), p.Refusals, p.Checks)
			}
		})
	}
}

func (e *cleanupEnv) cleanup() (string, error) {
	e.t.Helper()
	p := e.plan("")
	if p.Refused() {
		e.t.Fatalf("refused: %v", p.Refusals)
	}
	var out strings.Builder
	err := RunCleanup(p, &out)
	return out.String(), err
}

func (e *cleanupEnv) wantGone(out string) {
	e.t.Helper()
	list, err := listWorktrees(e.top)
	if err != nil {
		e.t.Fatal(err)
	}
	if exists(e.wtTop) || e.sha("demo") != "" || len(list) != 1 {
		e.t.Errorf("worktree or branch left: %v\n%s", list, out)
	}
}

// wantUntouched checks that the card is open and the claim on demo/1.1 held.
func (e *cleanupEnv) wantUntouched(out string) {
	e.t.Helper()
	if c := fakeIssue(e.t, "F-1").Status.Category; c == CategoryCompleted {
		e.t.Errorf("card landed\n%s", out)
	}
	if got := e.claimed(); !slices.Contains(got, "demo/1.1") {
		e.t.Errorf("claim released: %v\n%s", got, out)
	}
}

func wantLines(t *testing.T, out string, lines ...string) {
	t.Helper()
	for _, want := range lines {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestChangeCleanupRun(t *testing.T) {
	t.Run("merged", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		writeT(t, e.wt, ".qrtx/state", "ours\n")
		e.session("me", e.wt, time.Now())
		e.session("gone", e.root, time.Now().Add(-48*time.Hour))
		e.session("live", e.root, time.Now().Add(-20*time.Minute))
		e.claim("me", e.wt, "demo/1.1")
		e.claim("me", e.wt, "fake:F-1")
		e.claim("live", e.root, "demo/1.2")
		e.claim("me", e.root, "other/1.1")
		// Claim renews the lease; the sighting stays old enough.
		e.session("live", e.root, time.Now().Add(-20*time.Minute))
		sha := e.sha("demo")
		out, err := e.cleanup()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		wantLines(t, out, "card: fake:F-1 landed", "claims: released 2", "left to another live session: demo/1.2", "worktree: removed "+e.wtTop, "branch: deleted demo, which was at "+sha)
		e.wantGone(out)
		if c := fakeIssue(t, "F-1").Status.Category; c != CategoryCompleted {
			t.Errorf("card %s", c)
		}
		if got := e.claimed(); len(got) != 2 {
			t.Errorf("claims left: %v", got)
		}
		if e.sha("refs/remotes/origin/demo") == "" {
			t.Error("the remote branch was removed")
		}
	})
	t.Run("a commit after the check keeps the branch", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		e.session("me", e.wt, time.Now())
		e.claim("me", e.wt, "demo/1.1")
		p := e.plan("")
		writeT(t, e.wt, "later.txt", "later\n")
		e.commit("later")
		var out strings.Builder
		if err := RunCleanup(p, &out); err == nil || !exists(e.wtTop) || e.sha("demo") == "" {
			t.Fatalf("%v\n%s", err, out.String())
		}
		e.wantUntouched(out.String())
	})
	t.Run("an ignored file after the check keeps the worktree", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		e.session("me", e.wt, time.Now())
		e.claim("me", e.wt, "demo/1.1")
		p := e.plan("")
		writeT(t, e.wt, "debug.log", "late\n")
		var out strings.Builder
		if err := RunCleanup(p, &out); err == nil || !exists(filepath.Join(e.wt, "debug.log")) || e.sha("demo") == "" {
			t.Fatalf("%v\n%s", err, out.String())
		}
		wantLines(t, out.String(), "worktree: failed", "branch: kept")
		e.wantUntouched(out.String())
	})
	t.Run("a branch that moved without a worktree stays", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		gitT(t, e.top, "worktree", "remove", e.wtTop)
		e.session("me", e.root, time.Now())
		e.claim("me", e.root, "demo/1.1")
		p := e.plan("")
		gitT(t, e.top, "branch", "-f", "demo", "main")
		var out strings.Builder
		if err := RunCleanup(p, &out); err == nil || e.sha("demo") != e.sha("main") {
			t.Fatalf("%v\n%s", err, out.String())
		}
		e.wantUntouched(out.String())
	})
	t.Run("state folder", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "wt")
		writeT(t, dir, ".qrtx/a", "x")
		writeT(t, dir, "mine.txt", "x")
		if err := removeStateFolder(dir); err == nil || !exists(filepath.Join(dir, ".qrtx", "a")) {
			t.Fatalf("removed user files: %v", err)
		}
		if err := os.Remove(filepath.Join(dir, "mine.txt")); err != nil {
			t.Fatal(err)
		}
		if err := removeStateFolder(dir); err != nil || exists(dir) {
			t.Fatalf("state folder left: %v", err)
		}
	})
}

func TestChangeCleanupRunLeftover(t *testing.T) {
	// The main checkout is behind and still holds the change as active.
	e := newCleanupEnv(t, "", "demo")
	writeT(t, e.root, cleanupActive, manifest("demo", "fake:F-1"))
	e.mergePR("squash")
	out, err := e.cleanup()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if c := fakeIssue(t, "F-1").Status.Category; c != CategoryCompleted {
		t.Errorf("card %s\n%s", c, out)
	}
	e.wantGone(out)

	// A card another active change links stays, and the step fails.
	e = newCleanupEnv(t, "", "demo")
	writeT(t, e.root, "sdd/changes/other/change.sdd.md", manifest("other", "fake:F-1"))
	e.mergePR("squash")
	out, err = e.cleanup()
	if err == nil || fakeIssue(t, "F-1").Status.Category != CategoryStarted {
		t.Fatalf("%v\n%s", err, out)
	}
	wantLines(t, out, "another active change links it", "card: failed: no card was landed")
	e.wantGone(out)
}

func TestChangeCleanupRunOffline(t *testing.T) {
	e := newCleanupEnv(t, "", "demo")
	e.mergePR("squash")
	e.session("me", e.root, time.Now())
	e.claim("me", e.root, "fake:F-1")
	setFakeMode(t, e.fake, "down")
	out, err := e.cleanup()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantLines(t, out, "queued under "+canonicalRoot(e.root), "claims: released 1")
	e.wantGone(out)
	if list, err := ListOutbox(e.root); err != nil || len(list) != 1 {
		t.Fatalf("outbox: %v %v", list, err)
	}
	setFakeMode(t, e.fake, "")
	if rep := drain(t, e.root); rep.Sent != 1 || fakeIssue(t, "F-1").Status.Category != CategoryCompleted {
		t.Fatalf("not sent later: %+v", rep)
	}
}

func TestChangeCleanupRunAgain(t *testing.T) {
	e := newCleanupEnv(t, "", "demo")
	e.mergePR("squash")
	// The worktree went, the branch did not.
	gitT(t, e.top, "worktree", "remove", e.wtTop)
	out, err := e.cleanup()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantLines(t, out, "branch: deleted demo")
	e.wantGone(out)

	// Nothing is left.
	out, err = e.cleanup()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantLines(t, out, "card: fake:F-1 already done", "claims: already done", "worktree: already done", "branch: already done")

	// A folder removed by hand is refused until git no longer lists it.
	e = newCleanupEnv(t, "", "demo")
	e.mergePR("squash")
	if err := os.RemoveAll(e.wtTop); err != nil {
		t.Fatal(err)
	}
	if p := e.plan(""); !p.Refused() {
		t.Fatalf("passed: %v", p.Checks)
	}
	gitT(t, e.top, "worktree", "prune")
	if out, err = e.cleanup(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	e.wantGone(out)
}
