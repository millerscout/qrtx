package qrtx

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// livingChange builds a complete change citing internal/store/store.go, which has a contract.
func livingChange(t *testing.T) (string, string) {
	t.Helper()
	reqs := "- Q1 Save SHALL keep every write when two sessions save at once."
	scen := "- S1 (Q1) WHEN two sessions save the same project THEN both writes are in the file\n- S2 (Q1) WHEN a save crashes midway THEN the file is the previous version"
	root, slug := reqManifest(t, reqs, scen)
	dir := filepath.Join(root, "internal", "store")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "store.go"), []byte("package store\n\nfunc Save() error { return nil }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	real, err := os.ReadFile(filepath.Join("testdata", "contracts", "living-base.contract.sdd.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, contractFileName), real, 0o644); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, slug)
	raw, _ := os.ReadFile(path)
	text := replaceSection(string(raw), "Observed", "- `internal/store/store.go` holds Save.")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, slug
}

func TestPromoteBehaviourIdempotent(t *testing.T) {
	root, slug := livingChange(t)
	written, err := promoteBehaviour(root, slug, "2026-11-22")
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != 1 || written[0] != "internal/store/contract.sdd.md" {
		t.Fatalf("written %v", written)
	}
	again, err := promoteBehaviour(root, slug, "2026-11-23")
	if err != nil || len(again) != 0 {
		t.Fatalf("second promote wrote %v, err %v", again, err)
	}
	path := filepath.Join(root, "internal", "store", contractFileName)
	b, _ := os.ReadFile(path)
	text := string(b)
	if strings.Count(text, "## Behaviour") != 1 || strings.Count(text, "### 2026-11-22 "+slug) != 1 {
		t.Fatalf("contract\n%s", text)
	}
	for _, want := range []string{slug + "/Q1 Save SHALL", slug + "/S2 (Q1) WHEN a save crashes"} {
		if !strings.Contains(text, want) {
			t.Fatalf("contract lacks %q\n%s", want, text)
		}
	}
	if _, err := ParseContractFile(path); err != nil {
		t.Fatalf("contract no longer parses: %v", err)
	}
}

func TestProposeContextShowsExistingBehaviour(t *testing.T) {
	root, slug := livingChange(t)
	if _, err := promoteBehaviour(root, slug, "2026-11-22"); err != nil {
		t.Fatal(err)
	}
	rep, err := ProposeContext(root, slug, ProposeContextOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.ExistingBehaviour) != 1 || rep.ExistingBehaviour[0].Package != "internal/store" || !strings.Contains(rep.ExistingBehaviour[0].Text, slug+"/S1") {
		t.Fatalf("existing behaviour %+v", rep.ExistingBehaviour)
	}
	var buf bytes.Buffer
	if err := WriteProposeContextHuman(&buf, rep); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "existing_behaviour:\n  internal/store:") {
		t.Fatalf("human output\n%s", buf.String())
	}
}

func TestPromoteBehaviourSkipsLegacyManifest(t *testing.T) {
	root := t.TempDir()
	if err := NewChange(root, "legacy"); err != nil {
		t.Fatal(err)
	}
	path := changeFilePath(root, "legacy")
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(RemovePlaceholderSpecSections(string(raw))), 0o644); err != nil {
		t.Fatal(err)
	}
	written, err := promoteBehaviour(root, "legacy", "2026-11-22")
	if err != nil || len(written) != 0 {
		t.Fatalf("written %v err %v", written, err)
	}
}

func TestKeepNewestBlocksDropsOldest(t *testing.T) {
	old := "### 2026-01-01 old-change\n\n- old-change/Q1 old promise " + strings.Repeat("x", 60)
	mid := "### 2026-02-01 mid-change\n\n- mid-change/Q1 mid promise"
	newest := "### 2026-03-01 new-change\n\n- new-change/Q1 newest promise"
	section := "intro text\n\n" + old + "\n" + mid + "\n" + newest

	got := keepNewestBlocks(section, len([]rune(mid+"\n"+newest))+2)
	if !strings.Contains(got, "new-change") || !strings.Contains(got, "mid-change") {
		t.Fatalf("newest blocks must survive: %q", got)
	}
	if strings.Contains(got, "old-change") {
		t.Fatalf("oldest block must be dropped: %q", got)
	}
	if !strings.HasPrefix(got, "…") {
		t.Fatalf("a cut must be marked: %q", got)
	}
	if keepNewestBlocks(section, 10000) != section {
		t.Fatal("a section under the cap must be unchanged")
	}
	tiny := keepNewestBlocks(section, 20)
	if len([]rune(tiny)) > 21 || !strings.HasSuffix(tiny, "newest promise") {
		t.Fatalf("an oversize newest block keeps its tail: %q", tiny)
	}
}

func TestProposeBacklogCapsDescriptions(t *testing.T) {
	root, _ := livingChange(t)
	tr, err := OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("d", 400)
	if _, err := tr.CreateIssue(CreateIssueInput{Title: "big", Description: long}); err != nil {
		t.Fatal(err)
	}
	got, _, warn := proposeBacklog(root, "")
	if warn != "" || len(got) != 1 {
		t.Fatalf("backlog %v warn %q", got, warn)
	}
	if n := len([]rune(got[0].Description)); n > maxBacklogDescRunes+1 {
		t.Fatalf("description not capped: %d runes", n)
	}
	if got[0].ClientRef != "" || got[0].UpdatedAt != "" || len(got[0].Refs) != 0 || len(got[0].Extra) != 0 {
		t.Fatalf("bookkeeping fields must be stripped: %+v", got[0])
	}
	if got[0].ID == "" || got[0].Title != "big" || got[0].Status.Category == "" {
		t.Fatalf("id, title and status must survive: %+v", got[0])
	}
	// the full text is still in the tracker
	full, err := tr.GetIssue(got[0].ID)
	if err != nil || len(full.Description) != 400 {
		t.Fatalf("tracker lost the full description: %v %d", err, len(full.Description))
	}
}

func TestDropSupersededHidesModifiedPromises(t *testing.T) {
	section := "intro\n\n### 2026-11-01 kaneo\n\n- kaneo/Q1 old SHALL stay\n- kaneo/S4 (Q1) WHEN old THEN old\n- kaneo/S5 (Q1) WHEN kept THEN kept\n\n" +
		"### 2026-12-01 relations\n\n- relations/S1 (Q1) MODIFIES kaneo/S4 WHEN new THEN new\n- relations/S2 (Q2) MODIFIES relations/S2 WHEN self THEN self\n"
	got := dropSuperseded(section)
	if strings.Contains(got, "- kaneo/S4 (Q1) WHEN old") {
		t.Fatalf("the modified promise must be hidden: %q", got)
	}
	for _, want := range []string{"kaneo/Q1", "kaneo/S5", "relations/S1", "relations/S2", "1 superseded promise(s) hidden: kaneo/S4 (replaced by relations/S1)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("lost %q: %q", want, got)
		}
	}
	// a block whose bullets are all superseded loses its heading
	all := "### 2026-11-01 old\n\n- old/S1 WHEN a THEN b\n\n### 2026-12-01 new\n\n- new/S1 MODIFIES old/S1 WHEN a THEN c\n"
	if got := dropSuperseded(all); strings.Contains(got, "### 2026-11-01 old") || !strings.Contains(got, "new/S1") {
		t.Fatalf("empty block heading must go: %q", got)
	}
	if dropSuperseded("### x\n\n- x/S1 WHEN a THEN b\n") != "### x\n\n- x/S1 WHEN a THEN b\n" {
		t.Fatal("a section with no MODIFIES must be unchanged")
	}
}

func TestDropSupersededTargetLists(t *testing.T) {
	const old = "### 2026-11-01 a\n\n- a/Q2 q\n- a/S1 s\n- a/S3 s\n- a/S4 s\n- a/S5 s\n- a/S6 s\n\n### 2026-12-01 b\n\n"
	for _, c := range []struct {
		modifies string
		hidden   []string
	}{
		{"MODIFIES a/S4 and a/S6", []string{"a/S4", "a/S6"}},
		{"MODIFIES a/S1, a/S4, and a/S6", []string{"a/S1", "a/S4", "a/S6"}},
		{"MODIFIES a/S1, MODIFIES a/S3", []string{"a/S1", "a/S3"}},
		{"MODIFIES a/Q2 and S3", []string{"a/Q2", "a/S3"}},
		{"MODIFIES a/S4, S5 and S6", []string{"a/S4", "a/S5", "a/S6"}},
		{"MODIFIES a/S4 and S6 (never again)", []string{"a/S4", "a/S6"}},
		{"MODIFIES a/D2", nil},
		{"MODIFIES a/D2 and a/S4", []string{"a/S4"}},
		{"MODIFIES a/D2 and S4", []string{"a/S4"}},
		{"MODIFIES a/S4, which a/S5 needs", []string{"a/S4"}},
		{"MODIFIES a/S4 and S6 stays", []string{"a/S4"}},
		{"MODIFIES a/S4 WHEN a/S5 and a/S6", []string{"a/S4"}},
		{"MODIFIES b/S1 and a/S4", []string{"a/S4"}},
	} {
		section := old + "- b/S1 (Q1) " + c.modifies + " WHEN a THEN b\n"
		got := dropSuperseded(section)
		if len(c.hidden) == 0 {
			if got != section {
				t.Errorf("%q: the section must be unchanged: %q", c.modifies, got)
			}
			continue
		}
		if note := fmt.Sprintf("(%d superseded promise(s) hidden", len(c.hidden)); !strings.Contains(got, note) {
			t.Errorf("%q: want %q in %q", c.modifies, note, got)
		}
		for _, id := range []string{"a/Q2", "a/S1", "a/S3", "a/S4", "a/S5", "a/S6", "b/S1"} {
			hidden := slices.Contains(c.hidden, id)
			if strings.Contains(got, "\n- "+id+" ") == hidden {
				t.Errorf("%q: %s hidden must be %v: %q", c.modifies, id, hidden, got)
			}
			if strings.Contains(got, id+" (replaced by b/S1)") != hidden {
				t.Errorf("%q: the note is wrong about %s: %q", c.modifies, id, got)
			}
		}
	}
}

func TestDropSupersededNoteIsCapped(t *testing.T) {
	var b strings.Builder
	b.WriteString("### 2026-11-01 old\n\n")
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&b, "- old/S%d WHEN a THEN b\n", i)
	}
	b.WriteString("\n### 2026-12-01 new\n\n")
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&b, "- new/S%d MODIFIES old/S%d WHEN a THEN c\n", i, i)
	}
	got := dropSuperseded(b.String())
	if !strings.Contains(got, "8 superseded promise(s) hidden") || !strings.Contains(got, "and 3 more") {
		t.Fatalf("note must count all and list five: %q", got)
	}
	if strings.Count(got, "replaced by") != maxHiddenListed {
		t.Fatalf("note must name exactly %d: %q", maxHiddenListed, got)
	}
}
