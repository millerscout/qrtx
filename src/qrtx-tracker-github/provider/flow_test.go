package github_test

import (
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
)

// TestFlow sends the calls qrtx core sends for a change without a review
// status: created open, started (label), completed (closed) (S11).
func TestFlow(t *testing.T) {
	_, p, _ := setup(t)
	is, err := p.CreateIssue(tracker.CreateIssueInput{Title: "Dark mode", Category: tracker.CategoryUnstarted, ClientRef: "flow-1"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.TransitionIssue(is.ID, tracker.CategoryStarted, "")
	if err != nil || got.Status.Category != tracker.CategoryStarted {
		t.Fatalf("started: %+v %v", got.Status, err)
	}
	got, err = p.TransitionIssue(is.ID, tracker.CategoryCompleted, "")
	if err != nil || got.Status.Category != tracker.CategoryCompleted {
		t.Fatalf("completed: %+v %v", got.Status, err)
	}
	for _, l := range got.Labels {
		if l == "in progress" {
			t.Fatalf("started label kept after completion: %v", got.Labels)
		}
	}
}

// GitHub ignores a native status, so a review status would silently be
// "started": the reason core refuses tracker.review_status on this backend.
func TestFlowIgnoresNativeReviewStatus(t *testing.T) {
	_, p, _ := setup(t)
	is, err := p.CreateIssue(tracker.CreateIssueInput{Title: "Review", Category: tracker.CategoryUnstarted, ClientRef: "flow-2"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.TransitionIssue(is.ID, tracker.CategoryStarted, "In Review")
	if err != nil || got.Status.Category != tracker.CategoryStarted || got.Status.Name == "In Review" {
		t.Fatalf("native should be ignored: %+v %v", got.Status, err)
	}
}
