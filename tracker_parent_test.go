package qrtx

import (
	"strings"
	"testing"
)

// S1: the file backend sets, reads and clears a parent, and a replayed create
// sets a missing one.
func TestParentFileBackend(t *testing.T) {
	root := t.TempDir()
	tr := openT(t, root)
	a, b := fileIssue(t, root, "a", CategoryBacklog), fileIssue(t, root, "b", CategoryBacklog)
	is, err := SetParent(tr, "file:"+b.ID, a.ID)
	if err != nil || is.Parent != a.ID {
		t.Fatalf("set: %+v %v", is, err)
	}
	got, err := tr.GetIssue(b.ID)
	list, lerr := tr.ListIssues(IssueFilter{})
	if err != nil || lerr != nil || got.Parent != a.ID {
		t.Fatalf("get: %q %v %v", got.Parent, err, lerr)
	}
	for _, l := range list {
		if l.ID == b.ID && l.Parent != a.ID {
			t.Fatalf("list: %q", l.Parent)
		}
	}
	if is, err = SetParent(tr, b.ID, ""); err != nil || is.Parent != "" {
		t.Fatalf("clear: %+v %v", is, err)
	}
	in := CreateIssueInput{Title: "c", ClientRef: "ref-c"}
	c, err := tr.CreateIssue(in)
	if err != nil {
		t.Fatal(err)
	}
	in.Parent = a.ID
	if again, err := tr.CreateIssue(in); err != nil || again.ID != c.ID || again.Parent != a.ID {
		t.Fatalf("replay: %+v %v", again, err)
	}
	if kept, err := tr.GetIssue(c.ID); err != nil || kept.Parent != a.ID {
		t.Fatalf("replay not stored: %+v %v", kept, err)
	}
}

// S2: a cycle or a parent on another backend fails and changes nothing.
func TestParentRefusals(t *testing.T) {
	root := t.TempDir()
	tr := openT(t, root)
	a, b, c := fileIssue(t, root, "a", CategoryBacklog), fileIssue(t, root, "b", CategoryBacklog), fileIssue(t, root, "c", CategoryBacklog)
	for _, pair := range [][2]string{{b.ID, a.ID}, {c.ID, b.ID}} {
		if _, err := SetParent(tr, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, root+"/sdd")
	for _, tc := range []struct{ child, parent, want string }{
		{a.ID, a.ID, "own ancestor"},
		{a.ID, c.ID, "own ancestor"},
		{a.ID, "kaneo:abc", "different backends"},
		{a.ID, "sdd-missing", "does not exist"},
	} {
		if _, err := SetParent(tr, tc.child, tc.parent); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s under %s: %v", tc.child, tc.parent, err)
		}
	}
	if _, err := ParentForCreate(tr, "kaneo:abc", ""); err == nil {
		t.Fatal("create under another backend accepted")
	}
	// A retried create may not put the issue it made under its own subtask.
	made, err := tr.GetIssue(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParentForCreate(tr, c.ID, made.ClientRef); err == nil || !strings.Contains(err.Error(), "own ancestor") {
		t.Fatalf("retried create: %v", err)
	}
	if !sameSnapshot(before, snapshot(t, root+"/sdd")) {
		t.Fatal("a refusal changed the issues")
	}
}

// S1: a plugin that does not declare parent support receives no parent write.
func TestParentUnsupportedPlugin(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-1", Title: "a", Status: IssueStatus{Category: CategoryBacklog}}, Issue{ID: "F-2", Title: "b", Status: IssueStatus{Category: CategoryBacklog}})
	tr := openT(t, root)
	parent := "F-1"
	_, setErr := SetParent(tr, "F-2", parent)
	_, createErr := tr.CreateIssue(CreateIssueInput{Title: "c", Parent: parent, ClientRef: "x"})
	_, updateErr := tr.UpdateIssue("F-2", UpdateIssueInput{SetParent: &parent})
	_, forErr := ParentForCreate(tr, parent, "")
	for _, err := range []error{setErr, createErr, updateErr, forErr} {
		if adapterCode(err) != ErrCodeUnsupported {
			t.Fatalf("want unsupported: %v", err)
		}
	}
	for _, op := range fakeLog(dir) {
		if op != OpCapabilities {
			t.Fatalf("the plugin saw %s", op)
		}
	}
}
