package planka_test

import (
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

// flowBoard is the board a team runs the To Do, In Progress, In Review, Done
// flow on: the default started list "Doing" is replaced by "In Progress".
func flowBoard(t *testing.T) (*fakeapi.Server, string) {
	t.Helper()
	fake := fakeapi.New("key-1")
	t.Cleanup(fake.Close)
	fake.AddList("active", "To do")
	fake.AddList("active", "In Progress")
	fake.AddList("active", "In Review")
	fake.AddList("closed", "Done")
	return fake, `,"lists":{"started":"In Progress"}`
}

// TestFlow sends the calls qrtx core sends for a change (S7).
func TestFlow(t *testing.T) {
	fake, extra := flowBoard(t)
	p := bind(t, fake, "key-1", extra)
	is, err := p.CreateIssue(tracker.CreateIssueInput{Title: "Dark mode", Category: tracker.CategoryUnstarted})
	if err != nil {
		t.Fatal(err)
	}
	if is.Status.Name != "To do" {
		t.Fatalf("created in %q, want To do", is.Status.Name)
	}
	for _, step := range []struct{ category, native, list string }{
		{tracker.CategoryStarted, "", "In Progress"},
		{tracker.CategoryStarted, "In Review", "In Review"},
		{tracker.CategoryCompleted, "", "Done"},
	} {
		got, err := p.TransitionIssue(is.ID, step.category, step.native)
		if err != nil || got.Status.Name != step.list {
			t.Fatalf("%s/%q: %+v %v, want list %s", step.category, step.native, got.Status, err, step.list)
		}
	}
	if got := fake.Card(is.ID); got == nil || got.ListID != fake.ListOfType("closed").ID {
		t.Fatalf("card not in the closed list: %+v", got)
	}
}

// A review list the board lacks is refused as invalid_transition naming the
// lists there are, and the card stays where it was (S9).
func TestFlowMissingReviewList(t *testing.T) {
	fake, extra := flowBoard(t)
	p := bind(t, fake, "key-1", extra)
	is, err := p.CreateIssue(tracker.CreateIssueInput{Title: "No such list", Category: tracker.CategoryUnstarted})
	if err != nil {
		t.Fatal(err)
	}
	before := fake.Card(is.ID).ListID
	_, err = p.TransitionIssue(is.ID, tracker.CategoryStarted, "Code Review")
	var ae *tracker.AdapterError
	if !asAdapter(err, &ae) || ae.Code != tracker.ErrCodeInvalidTransition || len(ae.Allowed) == 0 {
		t.Fatalf("want invalid_transition with the allowed lists, got %v", err)
	}
	if fake.Card(is.ID).ListID != before {
		t.Fatal("a refused move changed the card")
	}
}
