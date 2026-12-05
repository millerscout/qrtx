package qrtx

import (
	"strings"
	"testing"
)

func TestCriticPacketOmitsAuthorReasoning(t *testing.T) {
	root, slug := diffCheckRepo(t)
	writeT(t, root, "sdd/changes/"+slug+"/change.sdd.md", "```change\nname: "+slug+"\nstatus: planning\npackages: []\n```\n\n"+
		"## Acceptance\n\n- Users see a winner banner\n\n"+
		"## Requirements\n\n- Q1 The game SHALL show a banner when a row is full\n\n"+
		"## Scenarios\n\n- S1 (Q1) WHEN a row fills THEN the banner shows\n\n"+
		"## Decisions\n\n- D1 chose polling because SECRETREASON\n\n"+
		"## Assumptions\n\n- SECRETASSUMPTION the board is 3x3\n\n"+
		"## Risks\n\n- SECRETRISK a flaky timer\n\n## Tasks\n\n- [x] 1.1 Edit `b.go`\n\n## Validate\n\n- [x] V1.1 `go test ./b -run TestBanner` covers S1\n")
	writeT(t, root, "b.go", "package b\n\nfunc Banner() {}\n")

	p, err := BuildCriticPacket(root, slug)
	if err != nil {
		t.Fatal(err)
	}
	out := FormatCriticPacket(p)
	for _, want := range []string{"Q1", "S1", "Users see a winner banner", "b.go", "func Banner"} {
		if !strings.Contains(out, want) {
			t.Fatalf("packet lacks %q\n%s", want, out)
		}
	}
	for _, leak := range []string{"SECRETREASON", "SECRETASSUMPTION", "SECRETRISK", "chose polling"} {
		if strings.Contains(out, leak) {
			t.Fatalf("critic packet leaks author reasoning %q\n%s", leak, out)
		}
	}
	for _, want := range []string{"go test ./b -run TestBanner", "You have a shell", "do not run `qrtx` commands that write"} {
		if !strings.Contains(out, want) {
			t.Fatalf("critic packet lacks %q\n%s", want, out)
		}
	}
	if !strings.Contains(out, "do not open anything under `sdd/`") {
		t.Fatalf("critic must be told to stay out of sdd/\n%s", out)
	}
	for _, f := range p.Files {
		if strings.HasPrefix(f, "sdd/") {
			t.Fatalf("plan files must not be in the diff: %v", p.Files)
		}
	}
}

func TestCriticPacketNeedsGit(t *testing.T) {
	root, slug := specManifest(t, goodScenarios, goodDecisions, goodRisks, "- [x] V1.1 `go test ./x` covers S1,S2")
	if _, err := BuildCriticPacket(root, slug); err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("want a git error, got %v", err)
	}
}
