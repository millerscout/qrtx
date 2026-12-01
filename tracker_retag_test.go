package qrtx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetagParse(t *testing.T) {
	for _, c := range []struct{ in, tags, title string }{
		{"AB-1 [X][Y] text", "X,Y", "AB-1 text"},
		{"[X] text", "X", "text"},
		{"AB-2 [X] [X] text", "X", "AB-2 text"},
		{"AB-4 [X][x] text", "X", "AB-4 text"},
		{"AB-5[X] text", "X", "AB-5 text"},
		{"[ X ] text", "X", "text"},
		{"AB-6 [X]", "X", "AB-6"},
		{"[X]", "X", ""},
		{"[X][ ] text", "X", "[ ] text"},
		{"[X][y](http://e.test) text", "X", "[y](http://e.test) text"},
		{"AB-3 text [Z]", "", "AB-3 text [Z]"},
		{"[x](http://e.test) text", "", "[x](http://e.test) text"},
		{"[ ] text", "", "[ ] text"},
		{"AB-7 text", "", "AB-7 text"},
		{"see AB-8 [Z] text", "", "see AB-8 [Z] text"},
	} {
		tags, title := TitleTags(c.in)
		if strings.Join(tags, ",") != c.tags || title != c.title {
			t.Errorf("%q: tags %q title %q, want %q %q", c.in, tags, title, c.tags, c.title)
		}
	}
}

// retagBackend wraps the file tracker to inject failures and count writes.
type retagBackend struct {
	IssueTracker
	writes   []string
	onUpdate func(id string, in UpdateIssueInput) (handled bool, is Issue, err error)
	after    func(id string, in UpdateIssueInput)
	cut      bool
}

func (b *retagBackend) UpdateIssue(id string, in UpdateIssueInput) (Issue, error) {
	what := "labels"
	if in.Title != nil {
		what = "title"
	}
	if b.onUpdate != nil {
		if handled, is, err := b.onUpdate(id, in); handled {
			return is, err
		}
	}
	b.writes = append(b.writes, what+" "+id)
	is, err := b.IssueTracker.UpdateIssue(id, in)
	if b.after != nil {
		b.after(id, in)
	}
	return is, err
}

func (b *retagBackend) listComplete(f IssueFilter) ([]Issue, bool, error) {
	list, err := b.IssueTracker.ListIssues(f)
	return list, !b.cut, err
}

func retagRepo(t *testing.T, titles ...string) (*Tracker, *retagBackend, []string) {
	t.Helper()
	tr, err := OpenTracker(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i, title := range titles {
		var labels []string
		if i == 0 {
			labels = []string{"keep"}
		}
		is, err := tr.CreateIssue(CreateIssueInput{Title: title, Labels: labels})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, is.ID)
	}
	b := &retagBackend{IssueTracker: tr.IssueTracker}
	tr.IssueTracker = b
	return tr, b, ids
}

func show(t *testing.T, tr *Tracker, id string) string {
	t.Helper()
	is, err := tr.GetIssue(id)
	if err != nil {
		t.Fatal(err)
	}
	return is.Title + " {" + strings.Join(is.Labels, ",") + "}"
}

func retag(t *testing.T, tr *Tracker, write bool) RetagResult {
	t.Helper()
	res, err := Retag(tr, RetagOptions{Write: write})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func records(t *testing.T, path string) []retagRecord {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []retagRecord
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var r retagRecord
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// S3, S6 and S7.
func TestRetagConvertsRecordsAndRepeats(t *testing.T) {
	tr, b, ids := retagRepo(t, "AB-1 [X][x] text", "plain")
	res := retag(t, tr, true)
	if res.Issues != 1 || len(res.Skipped)+len(res.Failed) != 0 || res.Truncated {
		t.Fatalf("%+v", res)
	}
	if got := show(t, tr, ids[0]); got != "AB-1 text {keep,X}" {
		t.Fatal(got)
	}
	if got := strings.Join(b.writes, ";"); got != "labels "+ids[0]+";title "+ids[0] {
		t.Fatal(got)
	}
	r := records(t, res.Record)
	if len(r) != 1 || r[0].Old != "AB-1 [X][x] text" || r[0].New != "AB-1 text" {
		t.Fatalf("%+v", r)
	}
	if _, err := SetTitle(tr, r[0].Ref, r[0].Old); err != nil {
		t.Fatal(err)
	}
	if got := show(t, tr, ids[0]); got != "AB-1 [X][x] text {keep,X}" {
		t.Fatal(got)
	}
	retag(t, tr, true)
	b.writes = nil
	again := retag(t, tr, true)
	if again.Issues != 0 || len(b.writes) != 0 || again.Record != "" {
		t.Fatalf("%+v %v", again, b.writes)
	}
}

// S4.
func TestRetagFailureKeepsTags(t *testing.T) {
	tr, b, ids := retagRepo(t, "[X] a")
	down := &AdapterError{Code: ErrCodeUnavailable, Message: "down"}
	b.onUpdate = func(_ string, in UpdateIssueInput) (bool, Issue, error) { return in.Title != nil, Issue{}, down }
	if res := retag(t, tr, true); len(res.Failed) != 1 || res.Issues != 0 {
		t.Fatalf("%+v", res)
	}
	if got := show(t, tr, ids[0]); got != "[X] a {keep,X}" {
		t.Fatal(got)
	}
	b.onUpdate, b.writes = nil, nil
	retag(t, tr, true)
	if got := strings.Join(b.writes, ";"); got != "title "+ids[0] {
		t.Fatal(got)
	}

	tr, b, ids = retagRepo(t, "[X] a")
	titles := 0
	b.onUpdate = func(_ string, in UpdateIssueInput) (bool, Issue, error) {
		if in.Title != nil {
			titles++
		}
		return true, Issue{}, down
	}
	if res := retag(t, tr, true); len(res.Failed) != 1 || titles != 0 || show(t, tr, ids[0]) != "[X] a {keep}" {
		t.Fatalf("%+v titles %d", res, titles)
	}
}

// S5.
func TestRetagNamesWhatItKeeps(t *testing.T) {
	tr, b, ids := retagRepo(t, "[only]", "[drop] b", "[slow] c", "[ok] d")
	limited := false
	b.onUpdate = func(id string, in UpdateIssueInput) (bool, Issue, error) {
		switch {
		case id == ids[1] && in.Labels != nil:
			is, err := b.IssueTracker.GetIssue(id)
			return true, is, err
		case id == ids[2] && in.Title != nil && !limited:
			limited = true
			return true, Issue{}, &AdapterError{Code: ErrCodeRateLimited, Message: "slow down", RetryAfter: 1}
		}
		return false, Issue{}, nil
	}
	res := retag(t, tr, true)
	if res.Issues != 2 || len(res.Skipped) != 1 || len(res.Failed) != 1 || !limited {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Skipped[0], ids[0]) || !strings.Contains(res.Failed[0], ids[1]) {
		t.Fatalf("%+v", res)
	}
	for id, want := range map[string]string{ids[0]: "[only] {keep}", ids[1]: "[drop] b {}", ids[2]: "c {slow}", ids[3]: "d {ok}"} {
		if got := show(t, tr, id); got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
	if r := records(t, res.Record); len(r) != 2 {
		t.Fatalf("a retry repeated its record: %+v", r)
	}
}

// S7: no record, no title change.
func TestRetagNeedsRecord(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	tr, b, ids := retagRepo(t, "[X] a")
	dir, _ := trackerStateDir(tr.Root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	// The file tracker keeps its lock in the state directory, so make the
	// record path unusable only once the labels are stored.
	_ = os.Chmod(dir, 0o755)
	b.after = func(_ string, in UpdateIssueInput) {
		if in.Labels != nil {
			_ = os.Chmod(dir, 0o500)
		}
	}
	res := retag(t, tr, true)
	_ = os.Chmod(dir, 0o755)
	if len(res.Failed) != 1 || !strings.Contains(res.Failed[0], "cannot record") {
		t.Fatalf("%+v", res)
	}
	if got := show(t, tr, ids[0]); got != "[X] a {keep,X}" {
		t.Fatal(got)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "retag-*")); len(m) != 0 {
		t.Fatal(m)
	}
}

// S10.
func TestRetagTagAddedMidway(t *testing.T) {
	tr, b, ids := retagRepo(t, "[X] a")
	b.after = func(id string, in UpdateIssueInput) {
		if in.Labels != nil {
			b.after = nil
			title := "[X][Y] a"
			if _, err := b.IssueTracker.UpdateIssue(id, UpdateIssueInput{Title: &title}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if res := retag(t, tr, true); len(res.Failed) != 1 || !strings.Contains(res.Failed[0], `"Y"`) {
		t.Fatalf("%+v", res)
	}
	if got := show(t, tr, ids[0]); got != "[X][Y] a {keep,X}" {
		t.Fatal(got)
	}
	retag(t, tr, true)
	if got := show(t, tr, ids[0]); got != "a {keep,X,Y}" {
		t.Fatal(got)
	}
}

// S11.
func TestRetagTruncatedListing(t *testing.T) {
	tr, b, ids := retagRepo(t, "[X] a")
	b.cut = true
	res := retag(t, tr, true)
	if !res.Truncated || res.Issues != 1 || show(t, tr, ids[0]) != "a {keep,X}" {
		t.Fatalf("%+v", res)
	}
}

// S12: a recorded ref keeps naming the place it came from after a move.
func TestRetagRecordNamesItsPlace(t *testing.T) {
	root, _ := placeRepo(t, "o/r")
	seedPlace(t, "o/r", openIssue("15", "[X] a"))
	res := retag(t, openT(t, root), true)
	if res.Issues != 1 || res.Record == "" {
		t.Fatalf("%+v", res)
	}
	r := records(t, res.Record)[0]
	if r.Ref != "fake@o/r:15" {
		t.Fatalf("recorded ref %q", r.Ref)
	}
	// Before a move the scoped ref reaches the current place.
	if is, err := fakeGet(t, root, r.Ref); err != nil || is.Title != "a" {
		t.Fatalf("%+v %v", is, err)
	}
	move(t, root, placeCfg("o/other"), MigrateKeep)
	seedPlace(t, "o/other", openIssue("15", "unrelated"))
	if _, err := SetTitle(openT(t, root), r.Ref, r.Old); err != nil {
		t.Fatal(err)
	}
	if got := placeIssues(t, "o/other")[0].Title; got != "unrelated" {
		t.Fatalf("restore renamed the new place's issue: %q", got)
	}
	if got := placeIssues(t, "o/r")[0].Title; got != "[X] a" {
		t.Fatalf("old issue not restored: %q", got)
	}
}
