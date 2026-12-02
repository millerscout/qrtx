package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func domainFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "alpha/a.go", "package alpha\n")
	writeFile(t, root, "beta/b.go", "package beta\n")
	writeFile(t, root, "docs/readme.md", "x\n")
	tr, err := OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	for i, in := range []CreateIssueInput{
		{Title: "[A] first", Category: CategoryBacklog},
		{Title: "[A] second", Category: CategoryBacklog},
		{Title: "third", Category: CategoryBacklog, Labels: []string{"B"}},
	} {
		in.ClientRef = "ref" + string(rune('a'+i))
		if _, err := tr.CreateIssue(in); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDomainPropose(t *testing.T) {
	root := domainFixture(t)
	cands, warn, err := ProposeDomains(root)
	if err != nil || warn != "" {
		t.Fatalf("%v %q", err, warn)
	}
	var buf bytes.Buffer
	WriteDomainCandidates(&buf, cands)
	out := buf.String()
	for _, want := range []string{"a (2 open issues)", "title tag a", "b (1 open issues)", "label b", "alpha (0 open issues)", "code directory alpha/", "beta (0"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "docs") {
		t.Fatalf("docs is no code directory:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, DomainsFile)); err == nil {
		t.Fatal("propose wrote the file")
	}

	if err := WriteDomainsFile(root, cands); err != nil {
		t.Fatal(err)
	}
	domains, err := LoadDomains(root)
	if err != nil || len(domains) != len(cands) {
		t.Fatalf("written file does not load: %v %v", domains, err)
	}
	before, _ := os.ReadFile(filepath.Join(root, DomainsFile))
	if err := WriteDomainsFile(root, cands); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("want refusal, got %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(root, DomainsFile))
	if !bytes.Equal(before, after) {
		t.Fatal("file overwritten")
	}
}

func TestDomainProposeContractEvidence(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "svc/inner/contract.sdd.md", "# contract\n")
	writeFile(t, root, "top/contract.sdd.md", "# contract\n")
	cands, _, err := ProposeDomains(root)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	WriteDomainCandidates(&buf, cands)
	for _, want := range []string{"svc (0", "contract svc/inner", "top (0", "contract top"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("missing %q in\n%s", want, buf.String())
		}
	}
}
