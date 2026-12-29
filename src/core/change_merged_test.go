package qrtx

import (
	"path/filepath"
	"strings"
	"testing"
)

const mergedFolder = "sdd/changes/archive/2026-01-02-demo"

// mergedRepo is a checkout on branch demo of a bare origin whose main holds
// one commit.
func mergedRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	origin, work := filepath.Join(dir, "origin.git"), filepath.Join(dir, "work")
	gitT(t, dir, "init", "--bare", "-b", "main", origin)
	gitT(t, dir, "clone", origin, work)
	writeAt(t, filepath.Join(work, "README.md"), "x\n")
	mergedCommit(t, work, "init")
	gitT(t, work, "push", "origin", "HEAD:main")
	gitT(t, work, "checkout", "-b", "demo")
	return work
}

func mergedCommit(t *testing.T, work, message string) {
	t.Helper()
	gitT(t, work, "add", "-A")
	gitT(t, work, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-m", message)
}

func wantPending(t *testing.T, root, want string) {
	t.Helper()
	err := ChangeMerged(root, "demo")
	if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "\n") {
		t.Fatalf("got %v, want one line with %q", err, want)
	}
}

// S1, S3.
func TestChangeMergedSteps(t *testing.T) {
	work := mergedRepo(t)
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	wantPending(t, work, "commit the archive, push, open the PR")
	mergedCommit(t, work, "archive")
	wantPending(t, work, "push the branch, open the PR")
	gitT(t, work, "push", "origin", "demo")
	wantPending(t, work, "open the PR if there is none, or merge it, after the merge run `qrtx orca close-self --change demo` again, then `qrtx change cleanup demo` from the main checkout")

	// A squash merge: origin's main gets the tree in one new commit.
	gitT(t, work, "checkout", "-b", "squash", "origin/main")
	gitT(t, work, "checkout", "demo", "--", ".")
	mergedCommit(t, work, "squash")
	gitT(t, work, "push", "origin", "HEAD:main")
	gitT(t, work, "checkout", "demo")
	gitT(t, work, "update-ref", "refs/remotes/origin/main", "HEAD~1")
	gitT(t, work, "push", "origin", "--delete", "demo")
	writeAt(t, filepath.Join(work, "README.md"), "uncommitted\n")
	if err := ChangeMerged(work, "demo"); err != nil {
		t.Fatalf("merged change: %v", err)
	}
}

// S2, S5.
func TestChangeMergedNeedsALocalArchive(t *testing.T) {
	work := mergedRepo(t)
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	mergedCommit(t, work, "archive")
	gitT(t, work, "push", "origin", "HEAD:main")
	writeAt(t, changeFilePath(work, "demo"), "again\n")
	wantPending(t, work, "demo is not archived: run /sdd-archive demo")

	other := mergedRepo(t)
	wantPending(t, other, "holds no change demo")
	// Another slug that ends the same way is not demo.
	writeAt(t, filepath.Join(other, "sdd/changes/archive/2026-01-02-other-demo", changeFileName), "demo\n")
	wantPending(t, other, "holds no change demo")
}

// S4: an older archive of a reused slug, or other text in the same folder.
func TestChangeMergedOtherArchive(t *testing.T) {
	work := mergedRepo(t)
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	mergedCommit(t, work, "archive")
	gitT(t, work, "push", "origin", "HEAD:main")
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "other\n")
	wantPending(t, work, "not merged into origin/main")
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	writeAt(t, filepath.Join(work, "sdd/changes/archive/2026-02-02-demo", changeFileName), "demo\n")
	wantPending(t, work, "not merged into origin/main")
}

// chain-chat-closes S2, S9: only a pushed, unmerged archive is pinned.
func TestChangeMergedPin(t *testing.T) {
	work := mergedRepo(t)
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	mergedCommit(t, work, "archive")
	if pin, err := checkMerged(work, "demo", true); pin != nil || err == nil {
		t.Fatalf("unpushed: pin %v, %v", pin, err)
	}
	gitT(t, work, "push", "origin", "demo")
	pin, err := checkMerged(work, "demo", true)
	if pin == nil || err == nil || pin.Folder != "2026-01-02-demo" || pin.Project != "." || pin.Main != canonicalRoot(work) || pin.held() == pin.Blob {
		t.Fatalf("pushed: pin %+v, %v", pin, err)
	}
	gitT(t, work, "push", "origin", "HEAD:main")
	if pin.held() != pin.Blob {
		t.Fatal("merged archive not seen")
	}
	if pin, err := checkMerged(work, "demo", true); pin != nil || err != nil {
		t.Fatalf("merged: pin %v, %v", pin, err)
	}
}

// chain-chat-closes S2, S3: a failed fetch is said as such, with a default
// branch known too, and still pins what is pushed.
func TestChangeMergedPinFailedFetch(t *testing.T) {
	work := mergedRepo(t)
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	mergedCommit(t, work, "archive")
	gitT(t, work, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	check := func(pinned bool, step string) {
		t.Helper()
		pin, err := checkMerged(work, "demo", true)
		if (pin != nil) != pinned || err == nil || !strings.Contains(err.Error(), "the merge could not be checked: git fetch") ||
			!strings.Contains(err.Error(), step) || strings.Contains(err.Error(), "not merged") {
			t.Fatalf("pin %v, %v", pin, err)
		}
	}
	check(false, "push the branch")
	// As a push leaves it, without an origin to reach.
	gitT(t, work, "update-ref", "refs/remotes/origin/demo", "HEAD")
	check(true, "open the PR")
}

// S6.
func TestChangeMergedCannotCheck(t *testing.T) {
	work := mergedRepo(t)
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	gitT(t, work, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	wantPending(t, work, "the merge could not be checked: git fetch")
	gitT(t, work, "remote", "remove", "origin")
	wantPending(t, work, "the merge could not be checked")
}
