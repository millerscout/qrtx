package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// S19: a sequence spec has no nodes or flows, so lint lists what it holds.
func TestDocsLintSequenceLists(t *testing.T) {
	spec := `{"id":"seq","title":"Seq","kind":"sequence","participants":[{"id":"u","label":"User","actor":true},{"id":"s","label":"Server"}],"messages":[{"from":"u","to":"s","label":"asks"},{"from":"s","to":"u","label":"answers","reply":true}]}`
	p := filepath.Join(t.TempDir(), "seq.json")
	if err := os.WriteFile(p, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if err := Run([]string{"docs", "lint", p}, &out, &errb); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, want := range []string{"OK (0 nodes, 0 flows)", "participants (2):", "u: User", "s: Server", "messages (2):", "1. u -> s: asks", "2. s --> u: answers"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

// S20: the help shows where terms goes, with a spec that can be copied.
func TestDocsLintHelpTerms(t *testing.T) {
	var out, errb bytes.Buffer
	if err := Run([]string{"docs", "lint", "--help"}, &out, &errb); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"terms goes at the top level of a hand-written spec", `"terms":{"OQ-15":`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("help lacks %q", want)
		}
	}
	// the example in the help is a spec that lints clean
	var example string
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), `{"id":"x"`) {
			example = strings.TrimSpace(l)
		}
	}
	p := filepath.Join(t.TempDir(), "terms.json")
	if err := os.WriteFile(p, []byte(example), 0o644); err != nil {
		t.Fatal(err)
	}
	var o2 bytes.Buffer
	if err := Run([]string{"docs", "lint", "--hand", p}, &o2, &errb); err != nil {
		t.Errorf("the help example does not lint: %v\n%s", err, o2.String())
	}
}
