package jira_test

import (
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-tracker-jira/provider/fakeapi"
)

// TestFlow sends the calls qrtx core sends for a change: created, started,
// moved to the review status, then completed (S8).
func TestFlow(t *testing.T) {
	_, p, _ := setup(t)
	is, err := p.CreateIssue(tracker.CreateIssueInput{Title: "Dark mode", Category: tracker.CategoryUnstarted, ClientRef: "flow-1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ category, native, name, wantCategory string }{
		{tracker.CategoryStarted, "", "In Progress", tracker.CategoryStarted},
		{tracker.CategoryStarted, "In Review", "In Review", tracker.CategoryStarted},
		{tracker.CategoryCompleted, "", "Done", tracker.CategoryCompleted},
	} {
		got, err := p.TransitionIssue(is.ID, step.category, step.native)
		// A resolved issue reads back as "Done (Done)": the status, then its resolution.
		if err != nil || !strings.HasPrefix(got.Status.Name, step.name) || got.Status.Category != step.wantCategory {
			t.Fatalf("%s/%q: %+v %v, want %s", step.category, step.native, got.Status, err, step.name)
		}
	}
}

// A workflow with no In Review transition is refused as invalid_transition
// naming the statuses it does have, and the issue does not move (S9).
func TestFlowMissingReviewTransition(t *testing.T) {
	fake, p, _ := setup(t)
	is, err := p.CreateIssue(tracker.CreateIssueInput{Title: "No review", Category: tracker.CategoryUnstarted, ClientRef: "flow-2"})
	if err != nil {
		t.Fatal(err)
	}
	fake.Mu.Lock()
	fake.Transitions = []fakeapi.Transition{
		{ID: "21", Name: "Start", To: "In Progress", Category: "indeterminate"},
		{ID: "41", Name: "Done", To: "Done", Category: "done"},
	}
	fake.Mu.Unlock()
	before := fake.Get(is.ID).Status
	_, err = p.TransitionIssue(is.ID, tracker.CategoryStarted, "In Review")
	var ae *tracker.AdapterError
	if !asAdapter(err, &ae) || ae.Code != tracker.ErrCodeInvalidTransition || strings.Join(ae.Allowed, ",") != "In Progress,Done" {
		t.Fatalf("want invalid_transition listing In Progress,Done, got %v %+v", err, ae)
	}
	if fake.Get(is.ID).Status != before {
		t.Fatal("a refused move changed the issue")
	}
}
