package qrtx

import (
	"os"
	"strings"
	"testing"
)

const reviewYAML = "  review_status: In Review\n"

func reviewRepo(t *testing.T, status IssueStatus) (root, dir string) {
	t.Helper()
	root, dir = fakeRepo(t, reviewYAML)
	seedFake(t, dir, Issue{ID: "F-1", Title: "X", Status: status})
	return root, dir
}

func drain(t *testing.T, root string) DrainReport {
	t.Helper()
	return DrainOutbox(root, openT(t, root))
}

func TestReviewStatusConfig(t *testing.T) {
	root, _ := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
	tr := openT(t, root)
	if tr.ReviewStatus() != "In Review" || !tr.AutoCard() {
		t.Fatalf("settings: review %q auto %v", tr.ReviewStatus(), tr.AutoCard())
	}
	root2, _ := fakeRepo(t, "  auto_card: false\n")
	if openT(t, root2).AutoCard() {
		t.Fatal("auto_card: false ignored")
	}
	if openT(t, t.TempDir()).AutoCard() {
		t.Fatal("the file backend gets cards without asking")
	}
}

func TestReviewFlowToDone(t *testing.T) {
	root, dir := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
	readyChange(t, root, "demo", []string{"fake:F-1"})

	n, err := QueueReview(root, "demo")
	if err != nil || n != 1 {
		t.Fatalf("queue review: %d %v", n, err)
	}
	if rep := drain(t, root); rep.Pending != 0 {
		t.Fatalf("drain: %+v", rep)
	}
	if is := fakeIssue(t, "F-1"); is.Status.Name != "In Review" || is.Status.Category != CategoryStarted {
		t.Fatalf("after review: %+v", is.Status)
	}

	// Archive keeps the card in review: the PR is not merged yet.
	if err := ArchiveChange(root, "demo"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if is := fakeIssue(t, "F-1"); is.Status.Name != "In Review" || is.Status.Category != CategoryStarted {
		t.Fatalf("after archive: %+v", is.Status)
	}

	// Landing completes it, once.
	res, err := QueueLand(root, "")
	if err != nil || len(res.Refs) != 1 {
		t.Fatalf("land: %+v %v", res, err)
	}
	drain(t, root)
	if c := fakeIssue(t, "F-1").Status.Category; c != CategoryCompleted {
		t.Fatalf("after land: %s", c)
	}
	if res, err := QueueLand(root, ""); err != nil || len(res.Refs) != 0 {
		t.Fatalf("second land should find nothing: %+v %v", res, err)
	}
	_ = dir
}

func TestLandBySlug(t *testing.T) {
	root, _ := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
	readyChange(t, root, "demo", []string{"fake:F-1"})
	if err := ArchiveChange(root, "demo"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if res, err := QueueLand(root, "demo"); err != nil || len(res.Refs) != 1 {
		t.Fatalf("land by slug: %+v %v", res, err)
	}
	drain(t, root)
	if c := fakeIssue(t, "F-1").Status.Category; c != CategoryCompleted {
		t.Fatalf("after land: %s", c)
	}
}

func TestReviewOffKeepsArchiveCompleting(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-1", Title: "X", Status: IssueStatus{Category: CategoryStarted}})
	readyChange(t, root, "demo", []string{"fake:F-1"})
	if n, err := QueueReview(root, "demo"); err != nil || n != 0 {
		t.Fatalf("review with no review_status queued %d %v", n, err)
	}
	if err := ArchiveChange(root, "demo"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if c := fakeIssue(t, "F-1").Status.Category; c != CategoryCompleted {
		t.Fatalf("archive without review_status: %s", c)
	}
	if res, err := QueueLand(root, ""); err != nil || len(res.Refs) != 0 {
		t.Fatalf("land with no review_status: %+v %v", res, err)
	}
}

func TestReviewNeverMovesBack(t *testing.T) {
	root, _ := reviewRepo(t, IssueStatus{Name: "Done", Category: CategoryCompleted})
	readyChange(t, root, "demo", []string{"fake:F-1"})
	if _, err := QueueReview(root, "demo"); err != nil {
		t.Fatal(err)
	}
	if rep := drain(t, root); rep.Pending != 0 {
		t.Fatalf("drain: %+v", rep)
	}
	if is := fakeIssue(t, "F-1"); is.Status.Category != CategoryCompleted || is.Status.Name != "Done" {
		t.Fatalf("a finished card was pulled back: %+v", is.Status)
	}
}

func TestStartLeavesCardInReview(t *testing.T) {
	root, _ := reviewRepo(t, IssueStatus{Name: "In Review", Category: CategoryStarted})
	if _, err := StartFromIssue(root, openT(t, root), "fake:F-1", "again"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if name := fakeIssue(t, "F-1").Status.Name; name != "In Review" {
		t.Fatalf("restart dragged the card to %q", name)
	}
}

func TestReviewSkipsSharedIssue(t *testing.T) {
	root, _ := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
	readyChange(t, root, "a", []string{"fake:F-1"})
	readyChange(t, root, "b", []string{"fake:F-1"})
	if n, err := QueueReview(root, "a"); err != nil || n != 0 {
		t.Fatalf("shared card queued %d %v", n, err)
	}
	if err := ArchiveChange(root, "a"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if name := fakeIssue(t, "F-1").Status.Name; name != "In Progress" {
		t.Fatalf("shared card moved to %q", name)
	}
	if res, err := QueueLand(root, "a"); err != nil || len(res.Refs) != 0 {
		t.Fatalf("shared card landed: %+v %v", res, err)
	}
}

func TestReviewMissingColumnDropsWithWarning(t *testing.T) {
	root, dir := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
	readyChange(t, root, "demo", []string{"fake:F-1"})
	setFakeMode(t, dir, "badstatus")
	if _, err := QueueReview(root, "demo"); err != nil {
		t.Fatal(err)
	}
	rep := drain(t, root)
	if rep.Pending != 0 {
		t.Fatalf("a refused review move stayed queued: %+v", rep)
	}
	if len(rep.Warnings) == 0 || !strings.Contains(strings.Join(rep.Warnings, "\n"), "review_status") {
		t.Fatalf("no warning naming review_status: %v", rep.Warnings)
	}
}

func TestReviewAfterApplyNeverFails(t *testing.T) {
	root, dir := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
	readyChange(t, root, "demo", []string{"fake:F-1"})
	setFakeMode(t, dir, "down")
	var out strings.Builder
	ReviewAfterApply(root, "demo", &out)
	if !strings.Contains(out.String(), "pending") {
		t.Fatalf("an unreachable tracker should report pending writes: %q", out.String())
	}
	setFakeMode(t, dir, "")
	drain(t, root)
	if name := fakeIssue(t, "F-1").Status.Name; name != "In Review" {
		t.Fatalf("queued move was lost: %q", name)
	}
}

func TestEnsureCard(t *testing.T) {
	root, _ := fakeRepo(t, reviewYAML)
	tr := openT(t, root)
	res, err := EnsureCard(root, tr, "dark-mode", "")
	if err != nil || res.Ref == "" {
		t.Fatalf("ensure card: %+v %v", res, err)
	}
	drain(t, root)
	man, err := ParseChangeFile(root, "dark-mode")
	if err != nil || len(man.Issues) != 1 {
		t.Fatalf("change not linked: %v %v", man, err)
	}
	issues := loadFake().Issues
	if len(issues) != 1 || issues[0].Title != "Dark mode" || issues[0].Status.Category != CategoryStarted {
		t.Fatalf("card: %+v", issues)
	}
	// A second run makes no second card.
	again, err := EnsureCard(root, tr, "dark-mode", "")
	if err != nil || again.Ref != "" || again.Skipped == "" {
		t.Fatalf("second run: %+v %v", again, err)
	}
	if n := len(loadFake().Issues); n != 1 {
		t.Fatalf("duplicate card: %d issues", n)
	}
}

func TestEnsureCardOffAndDown(t *testing.T) {
	root, _ := fakeRepo(t, "  auto_card: false\n")
	if res, err := EnsureCard(root, openT(t, root), "quiet", ""); err != nil || res.Ref != "" || res.Skipped == "" {
		t.Fatalf("auto_card off: %+v %v", res, err)
	}
	if n := len(loadFake().Issues); n != 0 {
		t.Fatalf("card made with auto_card off: %d", n)
	}
	root2, dir2 := fakeRepo(t, "")
	setFakeMode(t, dir2, "down")
	if _, err := EnsureCard(root2, openT(t, root2), "offline", ""); err == nil {
		t.Fatal("an unreachable tracker should return an error for the caller to report")
	}
	if _, err := os.Stat(changeDir(root2, "offline")); err == nil {
		t.Fatal("a failed card left a half-made change")
	}
}

func TestSameStatus(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"In Review", "in-review", true},
		{"In Review", "IN_REVIEW", true},
		{"In Review", "In Progress", false},
		{"", "", false},
		{"Done", "", false},
	} {
		if got := sameStatus(c.a, c.b); got != c.want {
			t.Errorf("sameStatus(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// A board reports the column's display name while config may hold its slug.
func TestReviewStatusAsSlug(t *testing.T) {
	root, dir := fakeRepo(t, "  review_status: in-review\n")
	seedFake(t, dir, Issue{ID: "F-1", Title: "X", Status: IssueStatus{Name: "In Review", Category: CategoryStarted}})
	if _, err := StartFromIssue(root, openT(t, root), "fake:F-1", "again"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if name := fakeIssue(t, "F-1").Status.Name; name != "In Review" {
		t.Fatalf("a slug-form review_status let restart move the card to %q", name)
	}
	// The restart left an active change on the card; finish with a fresh one.
	if err := os.RemoveAll(changeDir(root, "again")); err != nil {
		t.Fatal(err)
	}
	readyChange(t, root, "demo", []string{"fake:F-1"})
	if err := ArchiveChange(root, "demo"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if res, err := QueueLand(root, ""); err != nil || len(res.Refs) != 1 {
		t.Fatalf("land did not find the card in review: %+v %v", res, err)
	}
}

func TestLandNeverCompletesCanceledCard(t *testing.T) {
	root, _ := reviewRepo(t, IssueStatus{Name: "Archived", Category: CategoryCanceled})
	readyChange(t, root, "demo", []string{"fake:F-1"})
	if err := ArchiveChange(root, "demo"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if _, err := QueueLand(root, "demo"); err != nil {
		t.Fatal(err)
	}
	drain(t, root)
	if c := fakeIssue(t, "F-1").Status.Category; c != CategoryCanceled {
		t.Fatalf("a canceled card was completed: %s", c)
	}
}

func TestEnsureCardLeavesFinishedCardAlone(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-1", Title: "Old", Status: IssueStatus{Name: "Done", Category: CategoryCompleted},
		Refs: []SDDRef{{Repo: RepoName(root), Change: "reused"}}})
	res, err := EnsureCard(root, openT(t, root), "reused", "")
	if err != nil || res.Ref != "" || !strings.Contains(res.Skipped, "finished card") {
		t.Fatalf("reused slug: %+v %v", res, err)
	}
	if is := fakeIssue(t, "F-1"); is.Status.Category != CategoryCompleted || len(loadFake().Issues) != 1 {
		t.Fatalf("a finished card was reopened or duplicated: %+v", loadFake().Issues)
	}
}

func reviewCheck(t *testing.T, root string, writes bool) CheckResult {
	t.Helper()
	t.Setenv("QRTX_CHECK_RETRY_DELAY", "1ms")
	results, err := CheckTracker(root, "", writes)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.Op == "review_status" {
			return r
		}
	}
	t.Fatalf("no review_status result in %+v", results)
	return CheckResult{}
}

func TestCheckReviewStatus(t *testing.T) {
	t.Run("reachable", func(t *testing.T) {
		root, _ := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
		if r := reviewCheck(t, root, true); !r.OK || !strings.Contains(r.Detail, "reachable") {
			t.Fatalf("%+v", r)
		}
		// The throwaway issue is canceled, not left open.
		for _, is := range loadFake().Issues {
			if strings.Contains(is.Title, "review_status") && is.Status.Category != CategoryCanceled {
				t.Fatalf("check issue left open: %+v", is)
			}
		}
	})
	t.Run("board without the status", func(t *testing.T) {
		root, dir := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
		setFakeMode(t, dir, "badstatus")
		r := reviewCheck(t, root, true)
		if r.OK || !strings.Contains(r.Detail, "tracker.review_status") {
			t.Fatalf("a missing status passed: %+v", r)
		}
	})
	t.Run("read-only", func(t *testing.T) {
		root, _ := reviewRepo(t, IssueStatus{Name: "In Review", Category: CategoryStarted})
		if r := reviewCheck(t, root, false); !r.OK || !strings.Contains(r.Detail, "held by F-1") {
			t.Fatalf("seen status: %+v", r)
		}
		root2, _ := reviewRepo(t, IssueStatus{Name: "In Progress", Category: CategoryStarted})
		if r := reviewCheck(t, root2, false); !r.OK || !strings.Contains(r.Detail, "not verified") {
			t.Fatalf("unverified status: %+v", r)
		}
	})
	t.Run("unset adds nothing", func(t *testing.T) {
		root, _ := fakeRepo(t, "")
		t.Setenv("QRTX_CHECK_RETRY_DELAY", "1ms")
		results, err := CheckTracker(root, "", false)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range results {
			if r.Op == "review_status" {
				t.Fatalf("unexpected %+v", r)
			}
		}
	})
}
