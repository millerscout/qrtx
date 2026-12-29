package qrtx

import (
	"reflect"
	"strings"
	"testing"
)

const twoDomains = "domains:\n  - id: a\n    title: Area A\n    match: [alpha]\n  - id: b\n    title: Area B\n    match: [beta, shared]\n"

func domainParents(t *testing.T, tr *Tracker) []Issue {
	t.Helper()
	list, err := tr.ListIssues(IssueFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var out []Issue
	for _, is := range list {
		if is.IsDomain() {
			out = append(out, is)
		}
	}
	return out
}

// S4: two issues under a new domain make one parent with both as subtasks, a
// repeat changes nothing, and a parent found by role is not made twice.
func TestDomainAssign(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, DomainsFile, twoDomains)
	tr := openT(t, root)
	x, y := fileIssue(t, root, "x", CategoryBacklog), fileIssue(t, root, "y", CategoryBacklog)
	if _, err := AssignDomain(tr, x.ID, "ghost"); err == nil || !strings.Contains(err.Error(), "not in sdd/domains.yaml") {
		t.Fatalf("unknown id: %v", err)
	}
	r1, err := AssignDomain(tr, x.ID, "a")
	if err != nil || !r1.ParentCreated {
		t.Fatalf("%+v %v", r1, err)
	}
	r2, err := AssignDomain(tr, y.ID, "a")
	if err != nil || r2.ParentCreated || r2.Parent != r1.Parent {
		t.Fatalf("%+v %v", r2, err)
	}
	ps := domainParents(t, tr)
	if len(ps) != 1 || ps[0].Title != "Area A" || ps[0].Status.Category != CategoryBacklog || ps[0].Refs[0].Domain != "a" || ps[0].Refs[0].Role != RoleDomain {
		t.Fatalf("parents %+v", ps)
	}
	for _, id := range []string{x.ID, y.ID} {
		if got, _ := tr.GetIssue(id); got.Parent != ps[0].ID {
			t.Fatalf("%s parent %q", id, got.Parent)
		}
	}
	if r, err := AssignDomain(tr, x.ID, "a"); err != nil || !r.Already {
		t.Fatalf("repeat: %+v %v", r, err)
	}
	// An issue under another parent is not moved; a domain parent is no issue to assign.
	z := fileIssue(t, root, "z", CategoryBacklog)
	if _, err := SetParent(tr, z.ID, x.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := AssignDomain(tr, z.ID, "b"); err == nil || !strings.Contains(err.Error(), "already has parent") {
		t.Fatalf("under a parent: %v", err)
	}
	if _, err := AssignDomain(tr, ps[0].ID, "b"); err == nil || !strings.Contains(err.Error(), "domain parent") {
		t.Fatalf("domain parent: %v", err)
	}
	// A parent that came through a tracker copy has another client ref.
	cp := openT(t, root)
	if got := len(domainParents(t, cp)); got != 1 {
		t.Fatalf("parents %d", got)
	}
	w := fileIssue(t, root, "w", CategoryBacklog)
	if _, err := cp.UpdateIssue(ps[0].ID, UpdateIssueInput{}); err != nil {
		t.Fatal(err)
	}
	if r, err := AssignDomain(cp, w.ID, "a"); err != nil || r.ParentCreated {
		t.Fatalf("found by role: %+v %v", r, err)
	}
}

// S4: a backend without parent support fails with unsupported and creates nothing.
func TestDomainAssignUnsupported(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-1", Title: "one", Status: IssueStatus{Category: CategoryBacklog}})
	tr := openT(t, root)
	_, err := AssignDomain(tr, "F-1", "a")
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("want unsupported, got %v", err)
	}
	if n := len(loadFake().Issues); n != 1 {
		t.Fatalf("issues %d", n)
	}
}

// S6: domain parents stay out of the backlog and cannot be started, with or
// without the domains file.
func TestDomainParentsFilteredAndNotStartable(t *testing.T) {
	for _, withFile := range []bool{true, false} {
		root := t.TempDir()
		if withFile {
			writeFile(t, root, DomainsFile, twoDomains)
		}
		tr := openT(t, root)
		x := fileIssue(t, root, "x", CategoryBacklog)
		if _, err := AssignDomain(tr, x.ID, "a"); err != nil {
			t.Fatal(err)
		}
		parent := domainParents(t, tr)[0]
		list, err := listWithoutPhases(tr.IssueTracker, IssueFilter{Limit: 5})
		if err != nil || len(list) != 1 || list[0].ID != x.ID {
			t.Fatalf("file=%v listing %+v %v", withFile, list, err)
		}
		back, _, warn := proposeBacklog(root, "")
		if warn != "" || len(back) != 1 || back[0].ID != x.ID {
			t.Fatalf("file=%v backlog %+v %q", withFile, back, warn)
		}
		if got := WithoutDomains(append(list, parent)); len(got) != 1 {
			t.Fatalf("WithoutDomains %+v", got)
		}
		if _, err := StartFromIssue(root, tr, parent.ID, "nope"); err == nil || !strings.Contains(err.Error(), "is a domain") {
			t.Fatalf("file=%v start: %v", withFile, err)
		}
		if _, err := ParseChangeFile(root, "nope"); err == nil {
			t.Fatal("the refused start made a change")
		}
	}
}

// S7: a change started from an issue under a domain gets its id; a field it has stays.
func TestDomainStartInherits(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, DomainsFile, twoDomains)
	tr := openT(t, root)
	x, y := fileIssue(t, root, "x", CategoryBacklog), fileIssue(t, root, "y", CategoryBacklog)
	for _, is := range []Issue{x, y} {
		if _, err := AssignDomain(tr, is.ID, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := StartFromIssue(root, tr, x.ID, "fresh"); err != nil {
		t.Fatal(err)
	}
	if man, err := ParseChangeFile(root, "fresh"); err != nil || man.Domain != "a" {
		t.Fatalf("%+v %v", man, err)
	}
	readyChange(t, root, "kept", nil)
	text := mustRead(t, changeFilePath(root, "kept"))
	text, err := setManifestDomain(text, "b")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "sdd/changes/kept/change.sdd.md", text)
	if _, err := StartFromIssue(root, tr, y.ID, "kept"); err != nil {
		t.Fatal(err)
	}
	if man, _ := ParseChangeFile(root, "kept"); man.Domain != "b" || len(man.Issues) != 1 {
		t.Fatalf("%+v", man)
	}
	// An issue with no parent adds no domain.
	z := fileIssue(t, root, "z", CategoryBacklog)
	if _, err := StartFromIssue(root, tr, z.ID, "plain"); err != nil {
		t.Fatal(err)
	}
	if man, _ := ParseChangeFile(root, "plain"); man.Domain != "" {
		t.Fatalf("%+v", man)
	}
}

func TestDomainManifestWriter(t *testing.T) {
	base := "```change\nname: x\nstatus: planning\npackages: []\nissues: [\"file:a\"]\n```\n\n## Why\n"
	got, err := setManifestDomain(base, "core")
	if err != nil || !strings.Contains(got, "\ndomain: core\n") || !strings.Contains(got, `issues: ["file:a"]`) {
		t.Fatalf("%q %v", got, err)
	}
	if man, err := ParseChangeMarkdown(got, "x"); err != nil || man.Domain != "core" {
		t.Fatalf("%+v %v", man, err)
	}
	if again, err := setManifestDomain(got, "web"); err != nil || strings.Count(again, "domain:") != 1 || !strings.Contains(again, "domain: web") {
		t.Fatalf("%q %v", again, err)
	}
	if gone, err := setManifestDomain(got, ""); err != nil || strings.Contains(gone, "domain:") {
		t.Fatalf("%q %v", gone, err)
	}
	if _, err := setManifestDomain(base, "Bad Id"); err == nil {
		t.Fatal("bad id accepted")
	}
	// A block that would not parse after the edit is refused, with no text.
	broken := "```change\nstatus: planning\n```\n"
	if out, err := setManifestDomain(broken, "core"); err == nil || out != "" {
		t.Fatalf("%q %v", out, err)
	}
}

// S5: apply previews, assigns only with --yes, skips parents, reads labels,
// leaves domain parents alone, and a second run writes nothing.
func TestDomainApply(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, DomainsFile, twoDomains)
	tr := openT(t, root)
	mk := func(title string, labels ...string) Issue {
		return fileIssue(t, root, title, CategoryBacklog, labels...)
	}
	byTitle := mk("[Alpha] first")
	byLabel := mk("plain title", "Beta")
	none := mk("nothing here")
	both := mk("alpha and beta together")
	hasParent := mk("alpha but parented")
	holder := mk("holder")
	if _, err := SetParent(tr, hasParent.ID, holder.ID); err != nil {
		t.Fatal(err)
	}
	// A domain parent whose title holds its own match word is left out, as is its phase subtask.
	if _, err := AssignDomain(tr, mk("seed alpha").ID, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.CreateIssue(CreateIssueInput{Title: "alpha phase", ClientRef: "ph", Refs: []SDDRef{{Repo: "r", Change: "c", Role: "phase", Phase: "p"}}}); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, root+"/sdd")
	plan, err := PlanDomainApply(tr)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(l []DomainMatch) string {
		var s []string
		for _, m := range l {
			s = append(s, m.Issue.ID+"="+strings.Join(m.Domains, "+"))
		}
		return strings.Join(s, ",")
	}
	want := func(l []DomainMatch, issues ...Issue) {
		t.Helper()
		got := ids(l)
		for _, is := range issues {
			if !strings.Contains(got, is.ID) {
				t.Fatalf("missing %s in %s", is.ID, got)
			}
		}
		if len(l) != len(issues) {
			t.Fatalf("got %s", got)
		}
	}
	want(plan.Assign, byTitle, byLabel)
	want(plan.Unmatched, none, holder)
	want(plan.Ambiguous, both)
	if strings.Count(ids(plan.Assign), "=b") != 1 || strings.Count(ids(plan.Assign), "=a") != 1 {
		t.Fatalf("assign %s", ids(plan.Assign))
	}
	if after := snapshot(t, root+"/sdd"); !reflect.DeepEqual(after, before) {
		t.Fatal("planning wrote")
	}
	done, failed, err := ApplyDomainPlan(tr, plan)
	if err != nil || done != 2 || len(failed) != 0 {
		t.Fatalf("%d %v %v", done, failed, err)
	}
	if got, _ := tr.GetIssue(hasParent.ID); got.Parent != holder.ID {
		t.Fatalf("moved %q", got.Parent)
	}
	again, err := PlanDomainApply(tr)
	if err != nil || len(again.Assign) != 0 {
		t.Fatalf("second plan %+v %v", again, err)
	}
	if done, _, _ := ApplyDomainPlan(tr, again); done != 0 {
		t.Fatalf("second run wrote %d", done)
	}
	if n := len(domainParents(t, tr)); n != 2 {
		t.Fatalf("parents %d", n)
	}
}

func TestDomainApplyNeedsDomains(t *testing.T) {
	tr := openT(t, t.TempDir())
	if _, err := PlanDomainApply(tr); err == nil || !strings.Contains(err.Error(), "lists no domain") {
		t.Fatalf("%v", err)
	}
}

// domainBackend wraps the tracker's backend to rate limit set_parent writes
// after limitAfter of them, or to answer listings with nothing and no word on
// completeness (plain true leaves listComplete out of reach).
type domainBackend struct {
	IssueTracker
	updates, limitAfter int
	limited             bool
}

func (b *domainBackend) UpdateIssue(id string, in UpdateIssueInput) (Issue, error) {
	if in.SetParent != nil && b.limited {
		if b.updates >= b.limitAfter {
			return Issue{}, &AdapterError{Code: ErrCodeRateLimited, Message: "slow down", RetryAfter: 1}
		}
		b.updates++
	}
	return b.IssueTracker.UpdateIssue(id, in)
}

func (b *domainBackend) listComplete(f IssueFilter) ([]Issue, bool, error) {
	list, err := b.IssueTracker.ListIssues(f)
	return list, true, err
}

// A rate limit stops the pass with a count and a resume hint, not one failure per issue.
func TestDomainApplyRateLimited(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, DomainsFile, "domains:\n  - id: a\n    title: Area A\n    match: [alpha]\n")
	tr := openT(t, root)
	for _, title := range []string{"alpha 1", "alpha 2", "alpha 3", "alpha 4"} {
		fileIssue(t, root, title, CategoryBacklog)
	}
	b := &domainBackend{IssueTracker: tr.IssueTracker, limited: true, limitAfter: 2}
	tr.IssueTracker = b
	plan, err := PlanDomainApply(tr)
	if err != nil || len(plan.Assign) != 4 {
		t.Fatalf("%+v %v", plan, err)
	}
	done, failed, err := ApplyDomainPlan(tr, plan)
	if err == nil || !strings.Contains(err.Error(), "run again to resume") || !strings.Contains(err.Error(), "after assigning 2 issues") || done != 2 || len(failed) != 0 {
		t.Fatalf("%d %v %v", done, failed, err)
	}
	b.limited = false
	again, err := PlanDomainApply(tr)
	if err != nil || len(again.Assign) != 2 {
		t.Fatalf("resume plan %+v %v", again, err)
	}
	if done, failed, err := ApplyDomainPlan(tr, again); err != nil || done != 2 || len(failed) != 0 {
		t.Fatalf("resume %d %v %v", done, failed, err)
	}
	if n := len(domainParents(t, tr)); n != 1 {
		t.Fatalf("parents %d", n)
	}
}

type cutBackend struct{ IssueTracker }

func (cutBackend) ListIssues(IssueFilter) ([]Issue, error) { return nil, nil }

// A listing that does not say it is complete never makes a second parent.
func TestDomainAssignTruncatedListing(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, DomainsFile, twoDomains)
	tr := openT(t, root)
	x, y := fileIssue(t, root, "x", CategoryBacklog), fileIssue(t, root, "y", CategoryBacklog)
	if _, err := AssignDomain(tr, x.ID, "a"); err != nil {
		t.Fatal(err)
	}
	real := tr.IssueTracker
	tr.IssueTracker = cutBackend{real}
	if _, err := AssignDomain(tr, y.ID, "a"); err == nil || !strings.Contains(err.Error(), "complete") {
		t.Fatalf("want a refusal, got %v", err)
	}
	tr.IssueTracker = real
	if n := len(domainParents(t, tr)); n != 1 {
		t.Fatalf("parents %d", n)
	}
	if got, _ := tr.GetIssue(y.ID); got.Parent != "" {
		t.Fatalf("y got parent %q", got.Parent)
	}
}

// S5: a domain parent whose title holds its own match word is not assigned.
func TestDomainApplyLeavesDomainParents(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, DomainsFile, "domains:\n  - id: a\n    title: Alpha area\n    match: [alpha]\n")
	tr := openT(t, root)
	seed := fileIssue(t, root, "seed alpha", CategoryBacklog)
	if _, err := AssignDomain(tr, seed.ID, "a"); err != nil {
		t.Fatal(err)
	}
	parent := domainParents(t, tr)[0]
	if !strings.Contains(strings.ToLower(parent.Title), "alpha") {
		t.Fatalf("fixture: %q", parent.Title)
	}
	plan, err := PlanDomainApply(tr)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range [][]DomainMatch{plan.Assign, plan.Unmatched, plan.Ambiguous} {
		for _, m := range l {
			if m.Issue.ID == parent.ID {
				t.Fatalf("domain parent in the plan: %+v", plan)
			}
		}
	}
	if _, _, err := ApplyDomainPlan(tr, plan); err != nil {
		t.Fatal(err)
	}
	if got, _ := tr.GetIssue(parent.ID); got.Parent != "" {
		t.Fatalf("domain parent got parent %q", got.Parent)
	}
}

// Q6: domain parents at the front of the listing never use up the backlog limit.
func TestDomainParentsFilteredBeforeLimit(t *testing.T) {
	var seeded []Issue
	for i := 0; i < 3; i++ {
		seeded = append(seeded, Issue{ID: "P" + string(rune('a'+i)), Title: "parent", Status: IssueStatus{Category: CategoryBacklog}, Refs: []SDDRef{{Repo: "r", Role: RoleDomain, Domain: "a"}}})
	}
	for i := 0; i < maxBacklog+2; i++ {
		seeded = append(seeded, Issue{ID: "I" + string(rune('a'+i)), Title: "issue", Status: IssueStatus{Category: CategoryBacklog}})
	}
	t.Run("host", func(t *testing.T) {
		list, err := listWithoutPhases(limitedHost{issues: seeded}, IssueFilter{Limit: 5})
		if err != nil || len(list) != 5 || list[0].ID != "Ia" {
			t.Fatalf("%d %+v %v", len(list), list, err)
		}
	})
	t.Run("backlog", func(t *testing.T) {
		root, dir := fakeRepo(t, "")
		seedFake(t, dir, seeded...)
		back, _, warn := proposeBacklog(root, "")
		if warn != "" || len(back) != maxBacklog {
			t.Fatalf("%d %q", len(back), warn)
		}
		for _, is := range back {
			if is.IsDomain() {
				t.Fatalf("domain parent in backlog: %+v", is)
			}
		}
	})
}
