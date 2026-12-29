package qrtx

import (
	"encoding/json"
	"strings"
	"testing"
)

// audit-token-trims S6: the change's own cards are gone, another change's card
// stays with no description and is mapped to that change.
func TestProposeBacklogLinked(t *testing.T) {
	check := func(t *testing.T, root, mine, theirs, free string) {
		t.Helper()
		back, linked, warn := proposeBacklog(root, "x")
		if warn != "" {
			t.Fatal(warn)
		}
		got := map[string]Issue{}
		for _, is := range back {
			got[is.ID] = is
		}
		if _, ok := got[mine]; ok || len(back) != 2 {
			t.Fatalf("backlog %+v", back)
		}
		if got[theirs].ID == "" || got[theirs].Description != "" || len(linked) != 1 || linked[theirs] != "y" {
			t.Fatalf("linked %+v, card %+v", linked, got[theirs])
		}
		if got[free].Description == "" {
			t.Fatalf("free card lost its description: %+v", got[free])
		}
	}
	t.Run("file", func(t *testing.T) {
		root := t.TempDir()
		var ids []string
		for _, title := range []string{"mine", "theirs", "free"} {
			is, err := newFileTracker(root).CreateIssue(CreateIssueInput{Title: title, Description: "why", Category: CategoryBacklog, ClientRef: NewClientRef("", "", title, NewNonce())})
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, is.ID)
		}
		writePlan(t, root, "x", "file:"+ids[0])
		writePlan(t, root, "y", "file:"+ids[1])
		check(t, root, ids[0], ids[1], ids[2])
	})
	card := func(id string) Issue {
		return Issue{ID: id, Title: id, Description: "why", Status: IssueStatus{Category: CategoryBacklog}}
	}
	t.Run("bare ids", func(t *testing.T) {
		root, dir := fakeRepo(t, "")
		seedFake(t, dir, card("mine"), card("theirs"), card("free"))
		writePlan(t, root, "x", "fake:mine")
		writePlan(t, root, "y", "theirs")
		check(t, root, "mine", "theirs", "free")
	})
	t.Run("scoped ref", func(t *testing.T) {
		root, dir := fakeRepo(t, "  config: {project: here}\n")
		t.Cleanup(func() { fakePlace = "" })
		scope := openT(t, root).Scope()
		if scope == "" {
			t.Fatal("the fake reports no scope")
		}
		fakePlace = "here"
		seedFake(t, dir, card("mine"), card("theirs"), card("free"))
		writePlan(t, root, "x", "fake@"+scope+":mine")
		writePlan(t, root, "y", "fake@"+scope+":theirs")
		check(t, root, "mine", "theirs", "free")
	})
}

// audit-token-trims S7: no backlog entry carries a url.
func TestProposeBacklogNoURL(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "a", Title: "a", URL: "https://example.test/a", Status: IssueStatus{Category: CategoryBacklog}})
	back, _, warn := proposeBacklog(root, "")
	if warn != "" || len(back) != 1 {
		t.Fatalf("%+v %q", back, warn)
	}
	raw, err := json.Marshal(back)
	if err != nil || strings.Contains(string(raw), `"url"`) {
		t.Fatalf("%s %v", raw, err)
	}
}
