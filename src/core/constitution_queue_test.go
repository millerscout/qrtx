package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func queueRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sdd"), 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "# Constitution\n\n## Rule 1: one\n\nx\n\n## Rule 2: two\n\ny\n"
	if err := os.WriteFile(filepath.Join(root, DefaultConstitutionFile), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestConstitutionQueue(t *testing.T) {
	root := queueRepo(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	// S7: evidence required, duplicates refused (rule, pending).
	if _, err := ProposeRule(root, "Alpha", "body", "", now); err == nil {
		t.Fatal("proposal without evidence accepted")
	}
	if _, err := ProposeRule(root, "one", "body", "ev", now); err == nil || !strings.Contains(err.Error(), "Rule 1") {
		t.Fatalf("existing rule not matched: %v", err)
	}
	p, err := ProposeRule(root, "Alpha", "body", "ev", now)
	if err != nil || p.ID != "P1" {
		t.Fatalf("propose: %v %v", p, err)
	}
	if _, err := ProposeRule(root, "alpha", "b", "e", now); err == nil || !strings.Contains(err.Error(), "P1") {
		t.Fatalf("duplicate not matched: %v", err)
	}
	// S6: listed with evidence.
	list, err := ListProposals(root, true)
	if err != nil || len(list) != 1 || list[0].Evidence != "ev" {
		t.Fatalf("list: %v %v", list, err)
	}

	// S8: cap of five.
	for i := 2; i <= 5; i++ {
		if _, err := ProposeRule(root, "T"+string(rune('a'+i)), "b", "e", now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ProposeRule(root, "Sixth", "b", "e", now); err == nil || !strings.Contains(err.Error(), "full") {
		t.Fatalf("cap: %v", err)
	}

	// S10: no answer, unknown id.
	before, _ := os.ReadFile(filepath.Join(root, DefaultConstitutionFile))
	if _, err := AcceptProposal(root, "P1", "", now); err == nil {
		t.Fatal("accept without answer")
	}
	if _, err := AcceptProposal(root, "P99", "yes", now); err == nil {
		t.Fatal("accept unknown id")
	}
	after, _ := os.ReadFile(filepath.Join(root, DefaultConstitutionFile))
	if string(before) != string(after) {
		t.Fatal("file changed by refused accept")
	}

	// S9 and S11.
	res, err := AcceptProposal(root, "P1", "yes, add it", now)
	if err != nil || res.Rule != 3 {
		t.Fatalf("accept: %v %v", res, err)
	}
	raw, _ := os.ReadFile(filepath.Join(root, DefaultConstitutionFile))
	if !strings.Contains(string(raw), "## Rule 3: Alpha\n\nbody") {
		t.Fatalf("rule not written:\n%s", raw)
	}
	res, err = AcceptProposal(root, "P1", "yes", now)
	if err != nil || !res.Already {
		t.Fatalf("second accept: %v %v", res, err)
	}
	raw2, _ := os.ReadFile(filepath.Join(root, DefaultConstitutionFile))
	if string(raw) != string(raw2) {
		t.Fatal("second accept rewrote the file")
	}

	// S12: concurrent accepts.
	var wg sync.WaitGroup
	for _, id := range []string{"P2", "P3"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			if _, err := AcceptProposal(root, id, "yes", now); err != nil {
				t.Error(err)
			}
		}(id)
	}
	wg.Wait()
	raw, _ = os.ReadFile(filepath.Join(root, DefaultConstitutionFile))
	if !strings.Contains(string(raw), "## Rule 4: ") || !strings.Contains(string(raw), "## Rule 5: ") {
		t.Fatalf("concurrent accepts lost a rule:\n%s", raw)
	}

	// S13: reject keeps a title from returning; --why required.
	if _, err := RejectProposal(root, "P4", "", now); err == nil {
		t.Fatal("reject without reason")
	}
	if _, err := RejectProposal(root, "P4", "too narrow", now); err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptProposal(root, "P4", "yes", now); err == nil {
		t.Fatal("accepted a rejected proposal")
	}
	if _, err := ProposeRule(root, p4Title(t, root), "b", "e", now); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("rejected title returned: %v", err)
	}

	// Offers: once an hour, at most three.
	var out strings.Builder
	OfferProposals(root, now, &out)
	if out.Len() != 0 {
		// P5 is the only pending one; it is offered now.
		if !strings.Contains(out.String(), "Constitution proposals waiting:") || !strings.Contains(out.String(), "P5") {
			t.Fatalf("offer: %q", out.String())
		}
	} else {
		t.Fatal("pending proposal not offered")
	}
	out.Reset()
	OfferProposals(root, now.Add(30*time.Minute), &out)
	if out.Len() != 0 {
		t.Fatalf("offered twice in an hour: %q", out.String())
	}
	OfferProposals(root, now.Add(61*time.Minute), &out)
	if out.Len() == 0 {
		t.Fatal("not offered again after an hour")
	}
}

func p4Title(t *testing.T, root string) string {
	t.Helper()
	all, err := ListProposals(root, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		if p.ID == "P4" {
			return p.Title
		}
	}
	t.Fatal("P4 missing")
	return ""
}

func TestConstitutionQueueMalformedAndNoConstitution(t *testing.T) {
	root := queueRepo(t)
	now := time.Now()
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ConstitutionQueueFile)
	if err := os.WriteFile(path, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ListProposals(root, true); err == nil || !strings.Contains(err.Error(), ConstitutionQueueFile) {
		t.Fatalf("list: %v", err)
	}
	if _, err := ProposeRule(root, "A", "b", "e", now); err == nil {
		t.Fatal("propose on malformed file")
	}
	var out strings.Builder
	OfferProposals(root, now, &out)
	if out.Len() != 0 {
		t.Fatalf("hook printed on malformed file: %q", out.String())
	}
	if got, _ := os.ReadFile(path); string(got) != "{nope" {
		t.Fatal("malformed file rewritten")
	}

	// S21: no constitution file.
	bare := t.TempDir()
	if _, err := ProposeRule(bare, "A", "b", "e", now); err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptProposal(bare, "P1", "yes", now); err == nil || !strings.Contains(err.Error(), "constitution init") {
		t.Fatalf("accept without constitution: %v", err)
	}
	if l, _ := ListProposals(bare, true); len(l) != 1 {
		t.Fatal("proposal not left pending")
	}
}

func TestConstitutionQueueBusyLock(t *testing.T) {
	root := queueRepo(t)
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := lockWithin(filepath.Join(dir, "constitution-proposals.lock"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	_, err = ProposeRule(root, "A", "b", "e", time.Now())
	if err == nil || err.Error() != "constitution queue is busy" {
		t.Fatalf("busy: %v", err)
	}
}

func TestConstitutionQueueOfferRotationAndTitle(t *testing.T) {
	root := queueRepo(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	for _, title := range []string{"A1", "B2", "C3", "D4"} {
		if _, err := ProposeRule(root, title, "b", "e", now); err != nil {
			t.Fatal(err)
		}
	}
	var out strings.Builder
	OfferProposals(root, now, &out)
	if strings.Contains(out.String(), "P4") || !strings.Contains(out.String(), "P3") {
		t.Fatalf("first offer: %q", out.String())
	}
	out.Reset()
	OfferProposals(root, now.Add(2*time.Hour), &out)
	if !strings.Contains(out.String(), "P4") {
		t.Fatalf("fourth proposal starved: %q", out.String())
	}
	p, err := ProposeRule(root, "Foo\n## Rule 9: Bar", "b", "e", now)
	if err == nil && strings.Contains(p.Title, "\n") {
		t.Fatalf("newline kept in title: %q", p.Title)
	}
}

func TestProposalSummary(t *testing.T) {
	long := strings.Repeat("x", 200)
	for body, want := range map[string]string{
		"Alpha":                    "",
		"\n\n first  line\nsecond": "first line",
		long:                       strings.Repeat("x", 117) + "...",
	} {
		if got := ProposalSummary(ConstitutionProposal{Title: "Alpha", Body: body}); got != want {
			t.Errorf("summary(%q) = %q, want %q", body, got, want)
		}
	}
	l := ProposalLabel(ConstitutionProposal{ID: "P2", Title: "T", Body: "do it"})
	if l != "P2 T — do it" {
		t.Fatalf("label %q", l)
	}
}

func TestProposalEdit(t *testing.T) {
	root := queueRepo(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	ProposeRule(root, "Alpha", "old", "ev", now)
	ProposeRule(root, "Beta", "b", "ev", now)
	s := func(v string) *string { return &v }

	if _, err := EditProposal(root, "P1", nil, nil, nil); err == nil {
		t.Fatal("edit without a field")
	}
	if _, err := EditProposal(root, "P9", s("x"), nil, nil); err == nil {
		t.Fatal("edit unknown id")
	}
	if _, err := EditProposal(root, "P1", s("beta"), nil, nil); err == nil || !strings.Contains(err.Error(), "P2") {
		t.Fatalf("title of another proposal: %v", err)
	}
	if _, err := EditProposal(root, "P1", s("one"), nil, nil); err == nil || !strings.Contains(err.Error(), "Rule 1") {
		t.Fatalf("title of a rule: %v", err)
	}
	p, err := EditProposal(root, "P1", s("Gamma"), s("new body"), nil)
	if err != nil || p.ID != "P1" || p.Title != "Gamma" || p.Body != "new body" || p.Evidence != "ev" {
		t.Fatalf("edit pending: %+v %v", p, err)
	}
	list, _ := ListProposals(root, false)
	if len(list) != 2 {
		t.Fatalf("edit made a proposal: %v", list)
	}

	// A rejected proposal is reopened, and propose of its title points to edit.
	RejectProposal(root, "P1", "reword it", now)
	if _, err := ProposeRule(root, "Gamma", "x", "e", now); err == nil || !strings.Contains(err.Error(), "matches P1 (rejected)") || !strings.Contains(err.Error(), "constitution edit P1") {
		t.Fatalf("hint: %v", err)
	}
	p, err = EditProposal(root, "P1", nil, s("reworded"), nil)
	if err != nil || p.Status != "pending" || p.Why != "" || !p.OfferedAt.IsZero() {
		t.Fatalf("reopen: %+v %v", p, err)
	}

	// An accepted one is refused.
	AcceptProposal(root, "P2", "yes", now)
	if _, err := EditProposal(root, "P2", s("Delta"), nil, nil); err == nil {
		t.Fatal("edit of an accepted proposal")
	}
}
