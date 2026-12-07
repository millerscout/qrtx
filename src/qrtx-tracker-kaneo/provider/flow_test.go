package kaneo_test

import (
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
)

// TestFlow sends the calls qrtx core sends for a change: a card created in
// To Do, started, moved to the review status, then completed (S6, S9).
func TestFlow(t *testing.T) {
	fake, p := setup(t)
	is := must(t)(p.CreateIssue(tracker.CreateIssueInput{Title: "Dark mode", Category: tracker.CategoryUnstarted}))
	for _, step := range []struct{ category, native, column, name string }{
		{tracker.CategoryUnstarted, "", "to-do", "To Do"},
		{tracker.CategoryStarted, "", "in-progress", "In Progress"},
		{tracker.CategoryStarted, "In Review", "in-review", "In Review"},
		{tracker.CategoryCompleted, "", "done", "Done"},
	} {
		if step.column != "to-do" {
			must(t)(p.TransitionIssue(is.ID, step.category, step.native))
		}
		if got := fake.Task(is.ID).Status; got != step.column {
			t.Fatalf("after %s/%q: column %s, want %s", step.category, step.native, got, step.column)
		}
		if got := must(t)(p.GetIssue(is.ID)).Status; got.Name != step.name {
			t.Fatalf("after %s/%q: reads back %q, want %q", step.category, step.native, got.Name, step.name)
		}
	}
	// The slug form of the review status lands on the same column.
	again := must(t)(p.CreateIssue(tracker.CreateIssueInput{Title: "Slug form", Category: tracker.CategoryUnstarted}))
	must(t)(p.TransitionIssue(again.ID, tracker.CategoryStarted, "in-review"))
	if got := fake.Task(again.ID).Status; got != "in-review" {
		t.Fatalf("slug form: %s", got)
	}
}

// A review status the board lacks is refused as invalid_transition (S9).
func TestFlowMissingReviewColumn(t *testing.T) {
	fake, p := setup(t)
	is := must(t)(p.CreateIssue(tracker.CreateIssueInput{Title: "No such column", Category: tracker.CategoryUnstarted}))
	_, err := p.TransitionIssue(is.ID, tracker.CategoryStarted, "Code Review")
	if got := code(err); got != tracker.ErrCodeInvalidTransition {
		t.Fatalf("code %q (%v), want %s", got, err, tracker.ErrCodeInvalidTransition)
	}
	if got := fake.Task(is.ID).Status; got != "to-do" {
		t.Fatalf("a refused move changed the card: %s", got)
	}
}
