package qrtx

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// pickRepo is a git project on branch main with no change yet and sync on.
func pickRepo(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "init", "-q", "-b", "main")
	writeAt(t, filepath.Join(root, ".sdd.yaml"), "sync:\n  lease: 1h\ntracker:\n  backend: kaneo\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "init")
	if _, err := Heartbeat(root, who("A"), time.Now(), false); err != nil {
		t.Fatal(err)
	}
	return root
}

// pickWorktree adds a worktree of root on a new branch.
func pickWorktree(t *testing.T, root, branch string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(dir, "wt")
	gitIn(t, root, "worktree", "add", "-q", "-b", branch, wt)
	return wt
}

func writeAt(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pickChangeAt writes the manifest of a change in folder, below sdd/changes.
func pickChangeAt(t *testing.T, root, folder string, issues ...string) {
	t.Helper()
	body := "# c\n\n```change\nname: " + filepath.Base(folder) + "\nstatus: planning\npackages: []\nissues: ["
	for i, r := range issues {
		if i > 0 {
			body += ", "
		}
		body += `"` + r + `"`
	}
	writeAt(t, filepath.Join(root, "sdd", "changes", filepath.FromSlash(folder), changeFileName), body+"]\n```\n")
}

func claimAs(t *testing.T, root, session, key string, release bool, at time.Time) {
	t.Helper()
	if err := Claim(root, who(session), key, release, at, false); err != nil {
		t.Fatal(err)
	}
}

func wantPick(t *testing.T, root, session, wantRoot, wantSlug string) {
	t.Helper()
	gotRoot, gotSlug, ok := SessionChange(root, who(session))
	if gotRoot != wantRoot || gotSlug != wantSlug || ok != (wantSlug != "") {
		t.Fatalf("SessionChange = %q %q %v, want %q %q", gotRoot, gotSlug, ok, wantRoot, wantSlug)
	}
}

// claimIn claims key with root as the session's worktree, which is what places
// a claim once that root is removed.
func claimIn(t *testing.T, root, session, key string) {
	t.Helper()
	w := who(session)
	w.Worktree = root
	if err := Claim(root, w, key, false, time.Now(), false); err != nil {
		t.Fatal(err)
	}
}

// handoff-refresh S3: a refresh keeps the Notes byte for byte.
func TestHandoffKeepsNotes(t *testing.T) {
	root := pickRepo(t)
	pickChangeAt(t, root, "a")
	path := filepath.Join(changeDir(root, "a"), HandoffFile)
	notes := "\nfirst\r\n## Notes\n## Uncommitted files\n  trailing  "
	writeAt(t, path, "# Handoff: a\n\n## Uncommitted files\n\n(none)\n\n## Notes\n"+notes)
	if _, err := WriteHandoff(root, "a", "A", time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(got), "\n## Notes\n"+notes) {
		t.Errorf("notes changed:\n%q", got)
	}
}

// handoff-refresh S5: a file that cannot be read is not replaced.
func TestHandoffUnreadable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("permissions do not stop a read here")
	}
	root := pickRepo(t)
	pickChangeAt(t, root, "a")
	path := filepath.Join(changeDir(root, "a"), HandoffFile)
	writeAt(t, path, "## Notes\nkeep\n")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if _, err := WriteHandoff(root, "a", "A", time.Now()); err == nil {
		t.Error("no error")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "## Notes\nkeep\n" {
		t.Errorf("file: %q %v", got, err)
	}
}

// S5: the session's claim wins over the only active change of the checkout,
// with the root the claim was made in.
func TestSessionChange(t *testing.T) {
	root := pickRepo(t)
	wt := pickWorktree(t, root, "side")
	pickChangeAt(t, wt, "a")
	pickChangeAt(t, root, "b")

	// never claimed: the only active change, as today
	wantPick(t, root, "A", root, "b")
	claimAs(t, wt, "A", "a/1.1", false, time.Now())
	wantPick(t, root, "A", wt, "a")
	wantPick(t, wt, "A", wt, "a")

	// the branch names a change only for a session without a claim
	gitIn(t, root, "checkout", "-q", "-b", "b")
	wantPick(t, root, "A", wt, "a")
	wantPick(t, root, "N", root, "b")

	// a removed worktree leaves a claimed change that is not active
	gitIn(t, root, "checkout", "-q", "main")
	claimIn(t, wt, "R", "a/1.2")
	gitIn(t, root, "worktree", "remove", "--force", wt)
	wantPick(t, root, "R", "", "")
}

// S5: a released claim still names the change, and an archived one names none.
func TestSessionChangeReleased(t *testing.T) {
	root := pickRepo(t)
	wt := pickWorktree(t, root, "side")
	pickChangeAt(t, wt, "a")
	pickChangeAt(t, root, "b")
	now := time.Now()
	claimAs(t, wt, "A", "b/9.9", false, now)
	claimAs(t, wt, "A", "a/1.1", false, now.Add(time.Second))
	claimAs(t, wt, "A", "a/1.1", true, now.Add(2*time.Second))
	claimAs(t, wt, "A", "b/9.9", true, now.Add(2*time.Second))
	wantPick(t, root, "A", wt, "a")

	if err := os.RemoveAll(filepath.Join(wt, "sdd", "changes", "a")); err != nil {
		t.Fatal(err)
	}
	pickChangeAt(t, wt, "archive/2026-12-01-a")
	wantPick(t, root, "A", "", "")
	// only the branch may name another
	gitIn(t, root, "checkout", "-q", "-b", "b")
	wantPick(t, root, "A", root, "b")
}

// handoff-closes-old-chat S9, S10: claims that resolve to two active changes
// name none; several task keys of one change, or an older claim of an archived
// change, still name the one; a newest archived claim names none as before.
func TestSessionChangeTwoChanges(t *testing.T) {
	root := pickRepo(t)
	pickChangeAt(t, root, "a")
	pickChangeAt(t, root, "b")
	now := time.Now()
	claimAs(t, root, "A", "a/1.1", false, now)
	claimAs(t, root, "A", "a/1.2", false, now.Add(time.Second))
	wantPick(t, root, "A", root, "a")

	claimAs(t, root, "A", "b/1.1", false, now.Add(2*time.Second))
	wantPick(t, root, "A", "", "")
	// released claims count too, and the branch does not break the tie
	claimAs(t, root, "A", "b/1.1", true, now.Add(3*time.Second))
	claimAs(t, root, "A", "a/1.1", true, now.Add(3*time.Second))
	claimAs(t, root, "A", "a/1.2", true, now.Add(3*time.Second))
	wantPick(t, root, "A", "", "")
	gitIn(t, root, "checkout", "-q", "-b", "a")
	wantPick(t, root, "A", "", "")
	// another session with one change is not affected
	claimAs(t, root, "B", "b/2.1", false, now)
	wantPick(t, root, "B", root, "b")

	// one active and one archived change name the active one, in either order
	pickChangeAt(t, root, "archive/2026-12-01-c")
	claimAs(t, root, "C", "c/1.1", false, now)
	claimAs(t, root, "C", "a/1.1", false, now.Add(time.Second))
	wantPick(t, root, "C", root, "a")
	// the newest claim archived and the branch naming no active change: none
	claimAs(t, root, "D", "a/1.9", false, now)
	claimAs(t, root, "D", "c/1.9", false, now.Add(time.Second))
	gitIn(t, root, "checkout", "-q", "main")
	wantPick(t, root, "D", "", "")
}

// S5: an issue ref stands for the change that links it.
func TestSessionChangeIssueRef(t *testing.T) {
	root := pickRepo(t)
	wt := pickWorktree(t, root, "side")
	pickChangeAt(t, wt, "a", "kaneo:card1")
	pickChangeAt(t, root, "b", "kaneo:card2")
	now := time.Now()
	claimAs(t, wt, "A", "kaneo:card1", false, now)
	wantPick(t, root, "A", wt, "a")
	// a card that no change links leaves the older claim
	claimAs(t, wt, "A", "kaneo:other", false, now.Add(time.Second))
	wantPick(t, root, "A", wt, "a")
	// alone, it names only the branch's change, not the only active one
	claimAs(t, root, "C", "kaneo:loose", false, now)
	wantPick(t, root, "C", "", "")
	gitIn(t, root, "checkout", "-q", "-b", "b")
	wantPick(t, root, "C", root, "b")
	gitIn(t, root, "checkout", "-q", "main")
	// nor when the card was claimed in a worktree that is gone
	gone := pickWorktree(t, root, "gone")
	claimIn(t, gone, "G", "kaneo:card9")
	gitIn(t, root, "worktree", "remove", "--force", gone)
	wantPick(t, root, "G", "", "")

	// archived: the card still means a, so b is not named
	if err := os.RemoveAll(filepath.Join(wt, "sdd", "changes", "a")); err != nil {
		t.Fatal(err)
	}
	pickChangeAt(t, wt, "archive/2026-12-01-a", "kaneo:card1")
	wantPick(t, root, "A", "", "")
}

// handoff-closes-old-chat S9: a card that two active changes link does not
// confirm the change an older claim names unless that change is one of them.
func TestSessionChangeSharedCard(t *testing.T) {
	root := pickRepo(t)
	pickChangeAt(t, root, "a", "kaneo:shared")
	pickChangeAt(t, root, "b", "kaneo:shared")
	pickChangeAt(t, root, "c")
	now := time.Now()
	claimAs(t, root, "A", "a/1.1", false, now)
	claimAs(t, root, "A", "kaneo:shared", false, now.Add(time.Second))
	wantPick(t, root, "A", root, "a")
	claimAs(t, root, "A", "kaneo:shared", true, now.Add(2*time.Second))
	claimAs(t, root, "B", "c/1.1", false, now)
	claimAs(t, root, "B", "kaneo:shared", false, now.Add(time.Second))
	wantPick(t, root, "B", "", "")
}

// S6: an archived twin of the only active change says it is left over.
func TestSessionChangeArchivedTwin(t *testing.T) {
	root := pickRepo(t)
	pickChangeAt(t, root, "b")
	// another slug that ends the same is no twin
	pickChangeAt(t, root, "archive/2026-12-01-a-b")
	wantPick(t, root, "A", root, "b")
	pickChangeAt(t, root, "archive/2026-12-02-b")
	wantPick(t, root, "A", "", "")
	gitIn(t, root, "checkout", "-q", "-b", "b")
	wantPick(t, root, "A", root, "b")
	gitIn(t, root, "checkout", "-q", "main")
	claimAs(t, root, "A", "b/1.1", false, time.Now())
	wantPick(t, root, "A", root, "b")
}

// S6: the only active change is not named when another live session claims it.
func TestSessionChangeForeignClaim(t *testing.T) {
	for _, key := range []string{"b/1.1", "kaneo:card2"} {
		root := pickRepo(t)
		pickChangeAt(t, root, "b", "kaneo:card2")
		claimAs(t, root, "B", key, false, time.Now())
		wantPick(t, root, "A", "", "")
		wantPick(t, root, "B", root, "b")
		claimAs(t, root, "A", "b/2.1", false, time.Now())
		wantPick(t, root, "A", root, "b")
	}
	root := pickRepo(t)
	pickChangeAt(t, root, "b")
	// a claim whose session's lease ended does not count
	claimAs(t, root, "B", "b/1.1", false, time.Now().Add(-2*time.Hour))
	wantPick(t, root, "A", root, "b")
}
