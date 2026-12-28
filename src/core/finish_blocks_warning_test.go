package qrtx

import (
	"bytes"
	"strings"
	"testing"
)

const noBlocksLink = "no blocks link joins their issues"

// finishWarnings runs finish-propose on slug and returns its stdout, stderr
// and error. The plans are unfinished, so it ends in faults: the warnings come
// before them.
func finishWarnings(t *testing.T, root, slug string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err = FinishPropose(root, slug, &out, &errOut)
	return out.String(), errOut.String(), err
}

// wait-for-blockers S14, S15.
func TestFinishProposeBlocksWarning(t *testing.T) {
	t.Run("S14 an overlap with no blocks link warns on stderr", func(t *testing.T) {
		root := t.TempDir()
		tr := openT(t, root)
		a, _ := tr.CreateIssue(CreateIssueInput{Title: "First"})
		b, _ := tr.CreateIssue(CreateIssueInput{Title: "Second"})
		overlapping(t, root, "first", "file:"+a.ID)
		overlapping(t, root, "second", "file:"+b.ID)
		stdout, stderr, err := finishWarnings(t, root, "second")
		if !strings.Contains(stderr, noBlocksLink) || !strings.Contains(stderr, `"first"`) || !strings.Contains(stderr, "tracker link") {
			t.Fatalf("no warning naming the change and the command:\n%s", stderr)
		}
		if strings.Contains(stdout, noBlocksLink) || (err != nil && strings.Contains(err.Error(), noBlocksLink)) {
			t.Fatalf("the warning leaked into stdout or the error: %q %v", stdout, err)
		}
	})
	t.Run("S15 a blocks link silences it", func(t *testing.T) {
		root := t.TempDir()
		tr := openT(t, root)
		a, _ := tr.CreateIssue(CreateIssueInput{Title: "First"})
		b, _ := tr.CreateIssue(CreateIssueInput{Title: "Second"})
		if _, err := SetLink(tr, "file:"+a.ID, "blocks", "file:"+b.ID, false); err != nil {
			t.Fatal(err)
		}
		overlapping(t, root, "first", "file:"+a.ID)
		overlapping(t, root, "second", "file:"+b.ID)
		for _, slug := range []string{"first", "second"} {
			if _, stderr, _ := finishWarnings(t, root, slug); strings.Contains(stderr, noBlocksLink) {
				t.Fatalf("%s: warned despite the link:\n%s", slug, stderr)
			}
		}
	})
	t.Run("S15 a change with no issue is not warned about", func(t *testing.T) {
		root := t.TempDir()
		tr := openT(t, root)
		a, _ := tr.CreateIssue(CreateIssueInput{Title: "First"})
		overlapping(t, root, "first", "file:"+a.ID)
		overlapping(t, root, "second")
		if _, stderr, _ := finishWarnings(t, root, "second"); strings.Contains(stderr, noBlocksLink) {
			t.Fatalf("warned with no issue on the plan:\n%s", stderr)
		}
	})
	t.Run("S15 a tracker that is down says it did not check", func(t *testing.T) {
		root, dir := fakeRepo(t, "")
		seedFake(t, dir,
			Issue{ID: "F-1", Title: "First", Status: IssueStatus{Category: CategoryStarted}},
			Issue{ID: "F-2", Title: "Second", Status: IssueStatus{Category: CategoryStarted}})
		overlapping(t, root, "first", "fake:F-1")
		overlapping(t, root, "second", "fake:F-2")
		setFakeMode(t, dir, "down")
		_, stderr, _ := finishWarnings(t, root, "second")
		if strings.Contains(stderr, noBlocksLink) || !strings.Contains(stderr, "not checked") {
			t.Fatalf("a down tracker must warn that it did not check, not that a link is missing:\n%s", stderr)
		}
	})
}
