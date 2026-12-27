package qrtx

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// mainWrite puts content in rel on origin's main.
func (e *cleanupEnv) mainWrite(rel, content string) {
	e.t.Helper()
	gitT(e.t, e.other, "pull", "-q")
	writeT(e.t, e.other, rel, content)
	gitT(e.t, e.other, "add", ".")
	gitT(e.t, e.other, "commit", "-q", "-m", "main: "+rel)
	gitT(e.t, e.other, "push", "-q")
}

// branchWrite commits content in rel on the branch.
func (e *cleanupEnv) branchWrite(rel, content string) {
	e.t.Helper()
	writeT(e.t, e.wt, rel, content)
	e.commit("branch: " + rel + " " + content)
}

// restart drops the branch's commits, so that a test can build its own history.
func (e *cleanupEnv) restart() {
	e.t.Helper()
	gitT(e.t, e.wtTop, "reset", "-q", "--hard", "main")
}

// archive commits the work and then the archive, the usual end of a branch.
func (e *cleanupEnv) archive() {
	e.t.Helper()
	writeT(e.t, e.wt, "work.txt", "work\n")
	writeT(e.t, e.wt, cleanupActive, manifest("demo", "fake:F-1"))
	e.commit("work")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(e.wt, cleanupArchived)), 0o755); err != nil {
		e.t.Fatal(err)
	}
	gitT(e.t, e.wtTop, "mv", cleanupActive, cleanupArchived)
	e.commit("archive")
}

func (e *cleanupEnv) remove(rel string) {
	e.t.Helper()
	if err := os.Remove(filepath.Join(e.wt, rel)); err != nil {
		e.t.Fatal(err)
	}
}

func TestChangeCleanupStacked(t *testing.T) {
	// The parent PR's two commits to lib.txt, then this change on top.
	stacked := func(e *cleanupEnv) {
		e.restart()
		e.branchWrite("lib.txt", "one\n")
		e.branchWrite("lib.txt", "one\ntwo\n")
		e.archive()
		e.mainWrite("lib.txt", "one\ntwo\n")
		e.mergePR("squash")
	}
	// This change edits lib.txt, which a hotfix brought to main first.
	hotfix := func(e *cleanupEnv) {
		e.restart()
		// With a second file, so that its patch id is not the hotfix's.
		writeT(e.t, e.wt, "more.txt", "more\n")
		e.branchWrite("lib.txt", "fixed\n")
		e.archive()
		e.mainWrite("lib.txt", "fixed\n")
		e.mergePR("squash")
	}
	for _, tc := range []struct {
		name    string
		setup   func(e *cleanupEnv)
		refused bool
	}{
		{"stacked, then taken out", func(e *cleanupEnv) {
			stacked(e)
			e.remove("lib.txt")
			e.commit("take lib out")
		}, true},
		{"hotfix first, then taken out", func(e *cleanupEnv) {
			hotfix(e)
			e.remove("lib.txt")
			e.commit("take lib out")
		}, true},
		{"taken out over two commits", func(e *cleanupEnv) {
			stacked(e)
			e.remove("lib.txt")
			e.branchWrite("x.txt", "x\n")
			e.remove("x.txt")
			e.commit("drop x")
		}, true},
		{"stacked squash", stacked, false},
		{"one commit", func(e *cleanupEnv) {
			gitT(e.t, e.wtTop, "reset", "-q", "--soft", "main")
			e.commit("all in one")
			e.mergePR("squash")
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCleanupEnv(t, "", "demo")
			tc.setup(e)
			if p := e.plan(""); p.Refused() != tc.refused {
				t.Fatalf("refused %v: %v %v", p.Refused(), p.Refusals, p.Checks)
			}
		})
	}
}

func TestChangeCleanupMissingFolder(t *testing.T) {
	move := func(e *cleanupEnv) {
		if err := os.Rename(e.wtTop, e.wtTop+"-moved"); err != nil {
			e.t.Fatal(err)
		}
	}
	listed := func(e *cleanupEnv) {
		list, err := listWorktrees(e.top)
		if err != nil || len(list) != 2 || e.sha("demo") == "" {
			e.t.Errorf("registration or branch gone: %v %v", list, err)
		}
	}
	t.Run("at the plan", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		move(e)
		p := e.plan("")
		got := strings.Join(p.Refusals, "\n")
		if !strings.Contains(got, "git worktree repair") || !strings.Contains(got, "git worktree prune") {
			t.Fatalf("refusals %q, checks %v", got, p.Checks)
		}
		listed(e)
	})
	t.Run("after the plan", func(t *testing.T) {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		p := e.plan("")
		move(e)
		var out strings.Builder
		if err := RunCleanup(p, &out); err == nil || fakeIssue(t, "F-1").Status.Category == CategoryCompleted {
			t.Fatalf("%v\n%s", err, out.String())
		}
		listed(e)
	})
}

func TestChangeCleanupLinkedElsewhere(t *testing.T) {
	for _, tc := range []struct{ name, manifest, want string }{
		{"another worktree links the card", manifest("b", "fake:F-1"), "change b in "},
		{"another worktree's manifest cannot be read", "```change\nname: [\n```\n", "cannot be read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCleanupEnv(t, "", "demo")
			e.mergePR("squash")
			side := filepath.Join(canonicalRoot(t.TempDir()), "side")
			gitT(t, e.top, "worktree", "add", "-q", "-b", "side", side, "main")
			writeT(t, side, "sdd/changes/b/change.sdd.md", tc.manifest)
			out, err := e.cleanup()
			if err == nil || fakeIssue(t, "F-1").Status.Category == CategoryCompleted {
				t.Fatalf("landed: %v\n%s", err, out)
			}
			wantLines(t, out, tc.want, side)
		})
	}
}

func TestChangeCleanupPartialRemoval(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder whose files cannot be removed")
	}
	e := newCleanupEnv(t, "", "demo")
	e.branchWrite("ro/f.txt", "f\n")
	e.mergePR("squash")
	ro := filepath.Join(e.wtTop, "ro")
	if err := os.Chmod(ro, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ro, 0o755) })
	out, err := e.cleanup()
	if err == nil {
		t.Fatalf("no error\n%s", out)
	}
	wantLines(t, out, "the folder "+e.wtTop+" is left: it holds ")
}

func TestChangeCleanupSymbolicBranch(t *testing.T) {
	link := func(e *cleanupEnv) {
		gitT(e.t, e.top, "branch", "keep", "demo")
		gitT(e.t, e.top, "symbolic-ref", "refs/heads/demo", "refs/heads/keep")
	}
	start := func(t *testing.T) *cleanupEnv {
		e := newCleanupEnv(t, "", "demo")
		e.mergePR("squash")
		gitT(t, e.top, "worktree", "remove", e.wtTop)
		return e
	}
	t.Run("at the plan", func(t *testing.T) {
		e := start(t)
		link(e)
		p := e.plan("")
		if got := strings.Join(p.Refusals, "\n"); !strings.Contains(got, "symbolic") {
			t.Fatalf("refusals %q, steps %v", got, p.Steps)
		}
	})
	t.Run("after the plan", func(t *testing.T) {
		e := start(t)
		p := e.plan("")
		link(e)
		var out strings.Builder
		if err := RunCleanup(p, &out); err == nil || e.sha("keep") == "" {
			t.Fatalf("%v\n%s", err, out.String())
		}
		if fakeIssue(t, "F-1").Status.Category == CategoryCompleted {
			t.Errorf("card landed\n%s", out.String())
		}
	})
}

func TestChangeCleanupBranchConfig(t *testing.T) {
	e := newCleanupEnv(t, "", "demo")
	e.mergePR("squash")
	gitT(t, e.top, "config", "branch.demo.remote", "origin")
	gitT(t, e.top, "config", "branch.demo.merge", "refs/heads/demo")
	out, err := e.cleanup()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if left, err := gitOut(e.top, "config", "--get-regexp", `^branch\.demo\.`); err == nil {
		t.Errorf("config left: %s", left)
	}
}
