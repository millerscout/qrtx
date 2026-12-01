package qrtx

import (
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
