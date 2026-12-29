package qrtx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// textChange is a repository with one archived promise for internal/store and a
// new change whose request names no path.
func textChange(t *testing.T) (root, slug string) {
	t.Helper()
	root, done := livingChange(t)
	if _, err := promoteBehaviour(root, done, "2026-11-22"); err != nil {
		t.Fatal(err)
	}
	slug = "stale-claims"
	if err := NewChange(root, slug); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: stale-claims\nstatus: planning\npackages: []\n```\n\n## User request\n\nstale claims stay open\n"
	if err := os.WriteFile(changeFilePath(root, slug), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "internal", "store", "claims.go"), []byte("package store\n// stale claims\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, slug
}

func TestProposeContextTextHitsSetNothing(t *testing.T) {
	root, slug := textChange(t)

	useCodeIndex(t, TextIndex{Root: root})
	rep, err := ProposeContext(root, slug, ProposeContextOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.CodeHits) != 1 || rep.CodeHits[0] != (CodeHit{Path: "internal/store/claims.go", Line: 2, Source: "text"}) {
		t.Fatalf("hits %+v", rep.CodeHits)
	}
	if rep.Domain != "(none)" || len(rep.ExistingBehaviour) != 0 {
		t.Fatalf("domain %q behaviour %+v", rep.Domain, rep.ExistingBehaviour)
	}
	var human, js strings.Builder
	if err := WriteProposeContextHuman(&human, rep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(human.String(), "code_hits:\n  internal/store/claims.go:2 text\n") {
		t.Fatalf("human output\n%s", human.String())
	}
	if err := WriteProposeContextJSON(&js, rep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js.String(), "{\n      \"path\": \"internal/store/claims.go\",\n      \"line\": 2,\n      \"source\": \"text\"\n    }") {
		t.Fatalf("json output\n%s", js.String())
	}

	// The hit's directory would set both if it counted, so the check above holds.
	if got := proposeDomain("stale claims stay open", []string{"internal/store/claims.go"}, ""); got != "internal/store" {
		t.Fatalf("domain from a counted hit %q", got)
	}
	if got := existingBehaviour(root, behaviourPackages(root, []string{"internal/store"}, "")); len(got) != 1 {
		t.Fatalf("behaviour from a counted hit %+v", got)
	}
}

func TestGraphHitCountIgnoresTextHits(t *testing.T) {
	f := &rankedFake{ranked: []CodeHit{{Path: "a.go", Line: 1}}}
	useCodeIndex(t, f)
	if n := GraphHitCount("demo", "fix BoardState"); n != 0 {
		t.Fatalf("count %d", n)
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "ranked") {
			t.Fatalf("ranked search counted: %q", f.calls)
		}
	}
}

func backlogReport() ProposeContextReport {
	p1, p3 := 1, 3
	return ProposeContextReport{
		Slug: "x",
		Backlog: []Issue{
			{ID: "file:a", Title: "First", Status: IssueStatus{Category: CategoryBacklog}, Priority: &p1, Description: "why it matters\nsecond line"},
			{ID: "file:b", Title: "Second", Status: IssueStatus{Category: CategoryStarted}},
			{ID: "file:c", Title: "Third", Status: IssueStatus{Category: CategoryUnstarted}, Priority: &p3},
		},
	}
}

// S1, S5: the human report lists the backlog in order, with the description
// under its issue and no priority marker when there is none.
func TestProposeContextHumanBacklog(t *testing.T) {
	var human strings.Builder
	if err := WriteProposeContextHuman(&human, backlogReport()); err != nil {
		t.Fatal(err)
	}
	want := "\nbacklog:\n" +
		"  file:a [backlog] P1 First\n" +
		"    why it matters second line\n" +
		"  file:b [started] Second\n" +
		"  file:c [unstarted] P3 Third\n"
	if !strings.Contains(human.String(), want) {
		t.Fatalf("human output lacks the backlog section\n%s", human.String())
	}
	if strings.Contains(human.String(), "P0") || strings.Contains(human.String(), "[started] P") {
		t.Fatalf("a missing priority must not print a marker\n%s", human.String())
	}
}

// audit-token-trims S6: a card another change links is one line naming it.
func TestProposeContextBacklogLinked(t *testing.T) {
	rep := backlogReport()
	rep.BacklogLinked = map[string]string{"file:a": "y"}
	var human, js strings.Builder
	if err := WriteProposeContextHuman(&human, rep); err != nil {
		t.Fatal(err)
	}
	if want := "  file:a [backlog] P1 First (linked by y)\n  file:b [started] Second\n"; !strings.Contains(human.String(), want) {
		t.Fatalf("human output:\n%s", human.String())
	}
	if err := WriteProposeContextJSON(&js, rep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js.String(), `"backlog_linked"`) || !strings.Contains(js.String(), `"file:a": "y"`) {
		t.Fatalf("JSON output:\n%s", js.String())
	}
}

// S2, S3: an empty backlog prints no section, and a tracker warning stays in the
// report (the CLI sends it to stderr), not in the human text.
func TestProposeContextHumanBacklogEmpty(t *testing.T) {
	rep := backlogReport()
	rep.Backlog = nil
	rep.Warnings = []string{"tracker backlog unavailable: boom"}
	var human strings.Builder
	if err := WriteProposeContextHuman(&human, rep); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(human.String(), "backlog:") || strings.Contains(human.String(), "boom") {
		t.Fatalf("empty backlog must print nothing\n%s", human.String())
	}
	if len(rep.Warnings) != 1 {
		t.Fatalf("warnings changed: %v", rep.Warnings)
	}
}

// S4: the JSON report keeps its backlog key, order and fields.
func TestProposeContextJSONBacklogUnchanged(t *testing.T) {
	var js strings.Builder
	if err := WriteProposeContextJSON(&js, backlogReport()); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Backlog []struct {
			ID          string
			Title       string
			Description string
			Priority    *int
		}
	}
	if err := json.Unmarshal([]byte(js.String()), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Backlog) != 3 || got.Backlog[0].ID != "file:a" || got.Backlog[1].ID != "file:b" || got.Backlog[2].ID != "file:c" {
		t.Fatalf("json backlog order changed: %+v", got.Backlog)
	}
	if got.Backlog[0].Description != "why it matters\nsecond line" || got.Backlog[0].Priority == nil || *got.Backlog[0].Priority != 1 || got.Backlog[1].Priority != nil {
		t.Fatalf("json backlog fields changed: %+v", got.Backlog)
	}
}
