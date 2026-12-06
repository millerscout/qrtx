package kaneo_test

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

func link(typ, id string) tracker.IssueLink { return tracker.IssueLink{Type: typ, ID: id} }

func addLinks(l ...tracker.IssueLink) tracker.UpdateIssueInput {
	return tracker.UpdateIssueInput{AddLinks: l}
}

func removeLinks(l ...tracker.IssueLink) tracker.UpdateIssueInput {
	return tracker.UpdateIssueInput{RemoveLinks: l}
}

func linkList(links []tracker.IssueLink) string {
	var out []string
	for _, l := range links {
		out = append(out, l.Type+" "+l.ID)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func rels(fake *fakeapi.Server) string {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	var out []string
	for _, r := range fake.Relations {
		out = append(out, r.Source+" "+r.Type+" "+r.Target)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func fieldValueOf(fake *fakeapi.Server, task string) string {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	var out []string
	for _, v := range fake.Values {
		if v.TaskID == task {
			out = append(out, v.Value)
		}
	}
	return strings.Join(out, "")
}

// fieldLinks stores links in a task's qrtx field, as the previous plugin did.
func fieldLinks(fake *fakeapi.Server, task, links string) {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	var field *fakeapi.Field
	for _, f := range fake.Fields {
		field = f
	}
	if field == nil {
		field = &fakeapi.Field{ID: "fq", ProjectID: fake.ProjectID, Name: "qrtx", Type: "text", Position: 1}
		fake.Fields = append(fake.Fields, field)
	}
	fake.Values = append(fake.Values, &fakeapi.Value{ID: "v" + task, TaskID: task, FieldID: field.ID, Value: `{"v":1,"links":[` + links + `]}`})
}

func writes(log []string) int {
	return count(log, "POST ") + count(log, "PUT ") + count(log, "DELETE ")
}

func tasks(fake *fakeapi.Server, n int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, fake.AddTask("to-do", fmt.Sprint(i), "").ID)
	}
	return out
}

func TestLinksAreRelations(t *testing.T) {
	fake, p := setup(t)
	ids := tasks(fake, 4)
	a, b, c, d := ids[0], ids[1], ids[2], ids[3]
	got := must(t)(p.UpdateIssue(a, addLinks(link("blocks", b), link("relates", c), link("duplicates", d))))
	if want := linkList([]tracker.IssueLink{link("blocks", b), link("duplicates", d), link("relates", c)}); linkList(got.Links) != want {
		t.Fatalf("links %s want %s", linkList(got.Links), want)
	}
	if want := a + " blocks " + b + "," + a + " related " + c; rels(fake) != want {
		t.Fatalf("relations %s", rels(fake))
	}
	if v := fieldValueOf(fake, a); !strings.Contains(v, "duplicates") || strings.Contains(v, "blocks") || strings.Contains(v, "relates") {
		t.Fatalf("field %s", v)
	}
	if other := must(t)(p.GetIssue(c)); linkList(other.Links) != "relates "+a {
		t.Fatalf("related from the other end: %v", other.Links)
	}
}

func TestLinksRead(t *testing.T) {
	fake, p := setup(t)
	ids := tasks(fake, 5)
	a, b, c, d, e := ids[0], ids[1], ids[2], ids[3], ids[4]
	foreign := fake.AddForeignTask("theirs").ID
	fake.AddRelation(b, a, "blocks")
	fake.AddRelation(c, a, "related")
	fake.AddRelation(a, d, "subtask")
	fake.AddRelation(a, foreign, "blocks")
	fake.AddRelation(a, b, "related")
	fieldLinks(fake, a, `{"type":"blocks","id":"`+e+`"},{"type":"relates","id":"`+b+`"}`)
	want := linkList([]tracker.IssueLink{link("relates", c), link("relates", b), link("blocks", e)})
	if got := must(t)(p.GetIssue(a)); linkList(got.Links) != want {
		t.Fatalf("get %s want %s", linkList(got.Links), want)
	}
	all := list(t, p, tracker.IssueFilter{})
	for _, is := range all {
		if is.ID == a && linkList(is.Links) != want {
			t.Fatalf("list %s", linkList(is.Links))
		}
	}
	// A relation drawn in Kaneo blocks tracker start.
	tr := kit.AsTracker(p)
	open, err := tr.ListIssues(tracker.IssueFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if got := qrtx.BlockerIndex("kaneo", open)["kaneo:"+a]; len(got) != 1 || got[0] != "kaneo:"+b {
		t.Fatalf("blockers %v", got)
	}
}

func TestLinksAdd(t *testing.T) {
	fake, p := setup(t)
	ids := tasks(fake, 4)
	a, b, c, d := ids[0], ids[1], ids[2], ids[3]
	foreign := fake.AddForeignTask("theirs").ID
	fieldLinks(fake, a, `{"type":"blocks","id":"`+b+`"}`)
	must(t)(p.UpdateIssue(a, addLinks(link("blocks", b))))
	if rels(fake) != a+" blocks "+b || strings.Contains(fieldValueOf(fake, a), b) {
		t.Fatalf("moved: %s / %s", rels(fake), fieldValueOf(fake, a))
	}
	before := writes(fake.RequestLog())
	must(t)(p.UpdateIssue(a, addLinks(link("blocks", b))))
	if writes(fake.RequestLog()) != before {
		t.Fatal("a stored link was written again")
	}
	_, err := p.UpdateIssue(b, addLinks(link("blocks", a)))
	if code(err) != tracker.ErrCodeInvalid || !strings.Contains(err.Error(), a+" already blocks "+b) || rels(fake) != a+" blocks "+b {
		t.Fatalf("reverse: %v %s", err, rels(fake))
	}
	fieldLinks(fake, c, `{"type":"blocks","id":"`+foreign+`"}`)
	if _, err := p.UpdateIssue(c, addLinks(link("blocks", foreign))); code(err) != tracker.ErrCodeInvalid || !strings.Contains(fieldValueOf(fake, c), foreign) {
		t.Fatalf("foreign target: %v %s", err, fieldValueOf(fake, c))
	}
	fake.Mu.Lock()
	fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == "POST" && r.URL.Path == "/api/task-relation" {
			w.WriteHeader(409)
			return true
		}
		return false
	}
	fake.Mu.Unlock()
	if _, err := p.UpdateIssue(c, addLinks(link("blocks", d))); code(err) != tracker.ErrCodeInvalid {
		t.Fatalf("409 without the relation: %v", err)
	}
}

func TestLinksRemove(t *testing.T) {
	fake, p := setup(t)
	ids := tasks(fake, 3)
	a, b, c := ids[0], ids[1], ids[2]
	fake.AddRelation(c, a, "related")
	if got := must(t)(p.UpdateIssue(a, removeLinks(link("relates", c)))); len(got.Links) != 0 || rels(fake) != "" {
		t.Fatalf("drawn from the other end: %v %s", got.Links, rels(fake))
	}
	must(t)(p.UpdateIssue(a, removeLinks(link("blocks", b), link("relates", b))))
	fieldLinks(fake, b, `{"type":"relates","id":"`+a+`"}`)
	must(t)(p.UpdateIssue(a, removeLinks(link("relates", b))))
	if got := must(t)(p.GetIssue(b)); len(got.Links) != 0 {
		t.Fatalf("other field kept: %v", got.Links)
	}
}

func TestLinksUpdatedAt(t *testing.T) {
	fake, p := setup(t)
	ids := tasks(fake, 3)
	a, b, c := ids[0], ids[1], ids[2]
	read := func() map[string]string {
		before := count(fake.RequestLog(), "GET /api/task-relation/project/")
		page, _, err := p.ListIssuesPage(tracker.IssueFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if n := count(fake.RequestLog(), "GET /api/task-relation/project/") - before; n != 1 {
			t.Fatalf("%d relation requests in one page", n)
		}
		out := map[string]string{}
		for _, is := range page {
			out[is.ID] = is.UpdatedAt
		}
		return out
	}
	first := read()
	r := fake.AddRelation(a, b, "blocks")
	second := read()
	if second[a] == first[a] || second[b] != first[b] || second[c] != first[c] {
		t.Fatalf("added: %v -> %v", first, second)
	}
	fake.Mu.Lock()
	for i, have := range fake.Relations {
		if have == r {
			fake.Relations = append(fake.Relations[:i], fake.Relations[i+1:]...)
		}
	}
	fake.Mu.Unlock()
	// Without links the value is the one computed before this change.
	if third := read(); third[a] != first[a] {
		t.Fatalf("removed: %s want %s", third[a], first[a])
	}
}

// An issue without links keeps the updated_at the previous plugin gave it.
func TestUpdatedAtStableAcrossUpgrade(t *testing.T) {
	fake, p := setup(t)
	fake.Mu.Lock()
	fake.Tasks = append(fake.Tasks, &fakeapi.Task{ID: "fixed", ProjectID: fake.ProjectID, Number: 1, Title: "title", Description: "body", Status: "to-do", Priority: "no-priority", CreatedAt: "2026-11-01T00:00:01.000Z"})
	fake.Mu.Unlock()
	// Computed by the plugin at commit 6fa9ef7 for the same task.
	const previous = "2026-11-01T00:00:01.675993129Z"
	if got := must(t)(p.GetIssue("fixed")); got.UpdatedAt != previous {
		t.Fatalf("updated_at %s want %s", got.UpdatedAt, previous)
	}
}

func TestWorkspaceLabels(t *testing.T) {
	fake, p := setup(t)
	ids := tasks(fake, 2)
	fake.Mu.Lock()
	fake.Labels = append(fake.Labels, &fakeapi.Label{ID: "ws-bug", WorkspaceID: fake.WorkspaceID, Name: "Bug", Color: "#ff0000"})
	fake.Mu.Unlock()
	for _, id := range ids {
		must(t)(p.UpdateIssue(id, tracker.UpdateIssueInput{Labels: []string{"bug", "new"}}))
	}
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	workspace, onTasks := map[string]string{}, map[string]int{}
	for _, l := range fake.Labels {
		if l.TaskID == "" {
			if _, dup := workspace[l.Name]; dup {
				t.Fatalf("two workspace labels %s", l.Name)
			}
			workspace[l.Name] = l.Color
		} else {
			onTasks[l.Name]++
		}
	}
	if len(workspace) != 2 || workspace["Bug"] != "#ff0000" || onTasks["Bug"] != 2 || onTasks["new"] != 2 {
		t.Fatalf("workspace %v tasks %v", workspace, onTasks)
	}
}

func TestEditorTrailingSpaces(t *testing.T) {
	fake, p := setup(t)
	id := fake.AddTask("to-do", "a", "one\ntwo\nthree").ID
	before := must(t)(p.GetIssue(id))
	fake.Mu.Lock()
	for _, task := range fake.Tasks {
		task.Description = "one  \ntwo  \nthree  "
	}
	fake.Mu.Unlock()
	after := must(t)(p.GetIssue(id))
	if after.Description != before.Description || after.UpdatedAt != before.UpdatedAt {
		t.Fatalf("%q %s -> %q %s", before.Description, before.UpdatedAt, after.Description, after.UpdatedAt)
	}
}
