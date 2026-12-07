package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRepoConfig(t *testing.T, root, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run EnsureCardAfter the way `change new` does: the change is scaffolded first.
func newChangeWithCard(t *testing.T, root, slug string) (stdout, stderr string) {
	t.Helper()
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	EnsureCardAfter(root, slug, &out, &errb)
	return out.String(), errb.String()
}

// S1: a hosted tracker gets one started card, linked, sent now.
func TestAutoCardOnChangeNew(t *testing.T) {
	root, _ := fakeRepo(t, "")
	out, errs := newChangeWithCard(t, root, "dark-mode")
	if !strings.Contains(out, "started for dark-mode") || errs != "" {
		t.Fatalf("stdout %q stderr %q", out, errs)
	}
	man, err := ParseChangeFile(root, "dark-mode")
	if err != nil || len(man.Issues) != 1 {
		t.Fatalf("change not linked: %+v %v", man, err)
	}
	issues := loadFake().Issues
	if len(issues) != 1 || issues[0].Status.Category != CategoryStarted {
		t.Fatalf("want one started card, got %+v", issues)
	}
}

// S2: off, linked, and the file backend make no card and no noise.
func TestAutoCardSkips(t *testing.T) {
	root, _ := fakeRepo(t, "  auto_card: false\n")
	out, errs := newChangeWithCard(t, root, "quiet")
	if out != "" || errs != "" || len(loadFake().Issues) != 0 {
		t.Fatalf("auto_card off: %q %q %+v", out, errs, loadFake().Issues)
	}

	fileRoot := t.TempDir()
	if err := NewChange(fileRoot, "local"); err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	EnsureCardAfter(fileRoot, "local", &o, &e)
	if o.Len() != 0 || e.Len() != 0 {
		t.Fatalf("file backend: %q %q", o.String(), e.String())
	}

	linked, _ := fakeRepo(t, "")
	out, _ = newChangeWithCard(t, linked, "first")
	if !strings.Contains(out, "started") {
		t.Fatalf("setup: %q", out)
	}
	var o2, e2 bytes.Buffer
	EnsureCardAfter(linked, "first", &o2, &e2)
	if o2.Len() != 0 || len(loadFake().Issues) != 1 {
		t.Fatalf("linked change made another card: %q %+v", o2.String(), loadFake().Issues)
	}
}

// S3: an unreachable tracker warns, never fails, and the next call makes the one card.
func TestAutoCardTrackerDownThenRetry(t *testing.T) {
	root, dir := fakeRepo(t, "")
	setFakeMode(t, dir, "down")
	out, errs := newChangeWithCard(t, root, "offline")
	if !strings.Contains(errs, "no card for offline") || !strings.Contains(errs, "tracker card offline") || out != "" {
		t.Fatalf("down: stdout %q stderr %q", out, errs)
	}
	if _, err := ParseChangeFile(root, "offline"); err != nil {
		t.Fatalf("the change must survive a down tracker: %v", err)
	}
	setFakeMode(t, dir, "")
	var o, e bytes.Buffer
	EnsureCardAfter(root, "offline", &o, &e)
	if !strings.Contains(o.String(), "started for offline") || len(loadFake().Issues) != 1 {
		t.Fatalf("retry: %q %q %+v", o.String(), e.String(), loadFake().Issues)
	}
}

// S12: a card that exists without the change link (a start that failed after
// the create) is found by its change tag, linked and started, not duplicated.
func TestAutoCardReusesOpenCard(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-1", Title: "Half made", Status: IssueStatus{Category: CategoryUnstarted},
		Refs: []SDDRef{{Repo: RepoName(root), Change: "half"}}})
	out, _ := newChangeWithCard(t, root, "half")
	if !strings.Contains(out, "started for half") {
		t.Fatalf("stdout %q", out)
	}
	issues := loadFake().Issues
	if len(issues) != 1 || issues[0].Status.Category != CategoryStarted {
		t.Fatalf("want the one card started, got %+v", issues)
	}
	man, _ := ParseChangeFile(root, "half")
	if len(man.Issues) != 1 {
		t.Fatalf("not linked: %+v", man)
	}
}

// S4: a finished card of a reused slug is named, not reopened.
func TestAutoCardFinishedSlug(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-1", Title: "Old", Status: IssueStatus{Category: CategoryCompleted},
		Refs: []SDDRef{{Repo: RepoName(root), Change: "reused"}}})
	out, _ := newChangeWithCard(t, root, "reused")
	if !strings.Contains(out, "finished card") || !strings.Contains(out, "tracker start") {
		t.Fatalf("stdout %q", out)
	}
	if issues := loadFake().Issues; len(issues) != 1 || issues[0].Status.Category != CategoryCompleted {
		t.Fatalf("old card was touched: %+v", issues)
	}
}

// S5: finish-propose's backstop makes the card once.
func TestAutoCardBackstopOnce(t *testing.T) {
	root, _ := fakeRepo(t, "")
	if err := NewChange(root, "late"); err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	EnsureCardAfter(root, "late", &o, &e)
	EnsureCardAfter(root, "late", &o, &e)
	if n := len(loadFake().Issues); n != 1 {
		t.Fatalf("want one card, got %d", n)
	}
}

// S10: GitHub has no review status; the config is refused with a reason.
func TestReviewStatusGitHub(t *testing.T) {
	root := t.TempDir()
	cfg := "tracker:\n  backend: github\n  review_status: In Review\n"
	writeRepoConfig(t, root, cfg)
	if _, err := OpenTracker(root); err == nil || !strings.Contains(err.Error(), "GitHub issues have no review status") {
		t.Fatalf("want a refusal naming GitHub, got %v", err)
	}
	writeRepoConfig(t, root, "tracker:\n  backend: github\n")
	if _, err := OpenTracker(root); err != nil && strings.Contains(err.Error(), "review status") {
		t.Fatalf("github without review_status must open: %v", err)
	}
}
