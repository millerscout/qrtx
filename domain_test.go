package qrtx

import (
	"bytes"
	"strings"
	"testing"
)

func domainChange(t *testing.T, root, slug, manifestExtra, request string) {
	t.Helper()
	writeFile(t, root, "sdd/changes/"+slug+"/change.sdd.md",
		"```change\nname: "+slug+"\nstatus: planning\npackages: []\n"+manifestExtra+"```\n\n## User request\n\n"+request+"\n\n## Acceptance\n\n- ok\n\n## Observed\n\nnothing\n")
}

func TestDomainFileErrors(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"repeat":       {"domains:\n  - id: a\n    title: A\n  - id: a\n    title: B\n", "sdd/domains.yaml:4"},
		"slug":         {"domains:\n  - id: Bad_Id\n    title: A\n", "sdd/domains.yaml:2"},
		"key":          {"domains:\n  - id: a\n    title: A\n    color: red\n", "sdd/domains.yaml:4"},
		"top":          {"other: 1\n", "sdd/domains.yaml:1"},
		"id-not-first": {"domains:\n  - title: A\n    paths: [a]\n    id: Bad_Id\n", "sdd/domains.yaml:4"},
		"title":        {"domains:\n  - id: a\n    paths: [a]\n    title: \"\"\n", "sdd/domains.yaml:4"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, DomainsFile, c.body)
			_, err := LoadDomains(root)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want %q, got %v", c.want, err)
			}
			domainChange(t, root, "x", "", "do it")
			if _, err := ProposeContext(root, "x", ProposeContextOpts{}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("propose-context: want %q, got %v", c.want, err)
			}
		})
	}
}

func TestDomainContextID(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, DomainsFile, "domains:\n  - id: core\n    title: Core\n    paths: [core/]\n  - id: web\n    title: Web\n    paths: [web]\n")
	domainChange(t, root, "one", "", "Fix `core/a/x.go` handling")
	domainChange(t, root, "two", "", "Fix `core/a/x.go` and `web/y.go`")
	domainChange(t, root, "field", "domain: web\n", "Fix `core/a/x.go`")
	domainChange(t, root, "none", "", "Fix prose only")
	for slug, want := range map[string]string{"one": "core", "two": "", "field": "web", "none": ""} {
		rep, err := ProposeContext(root, slug, ProposeContextOpts{})
		if err != nil {
			t.Fatal(err)
		}
		if rep.DomainID != want {
			t.Fatalf("%s: domain_id %q want %q", slug, rep.DomainID, want)
		}
		var buf bytes.Buffer
		_ = WriteProposeContextHuman(&buf, rep)
		if has := strings.Contains(buf.String(), "domain_id:"); has != (want != "") {
			t.Fatalf("%s: human output %q", slug, buf.String())
		}
	}
	rep, _ := ProposeContext(root, "one", ProposeContextOpts{})
	if rep.Domain != "core/a" {
		t.Fatalf("domain directory changed: %q", rep.Domain)
	}
}

func TestDomainNoFileIsUnchanged(t *testing.T) {
	root := t.TempDir()
	domainChange(t, root, "one", "", "Fix `core/a/x.go`")
	rep, err := ProposeContext(root, "one", ProposeContextOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DomainID != "" {
		t.Fatalf("domain_id %q", rep.DomainID)
	}
	var buf bytes.Buffer
	_ = WriteProposeContextHuman(&buf, rep)
	if strings.Contains(buf.String(), "domain_id") {
		t.Fatal(buf.String())
	}
	domainChange(t, root, "old", "domain: ghost\n", "x")
	if rep, err := ProposeContext(root, "old", ProposeContextOpts{}); err != nil || rep.DomainID != "" {
		t.Fatalf("domain field without a file: %q %v", rep.DomainID, err)
	}
	if w := DomainWarning(root, "old"); w != "" {
		t.Fatalf("no domains file must not warn: %q", w)
	}
}

func TestDomainUnknownID(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, DomainsFile, "domains:\n  - id: core\n    title: Core\n")
	domainChange(t, root, "bad", "domain: ghost\n", "x")
	domainChange(t, root, "ok", "domain: core\n", "x")
	if w := DomainWarning(root, "bad"); !strings.Contains(w, `"ghost"`) {
		t.Fatalf("warning %q", w)
	}
	if w := DomainWarning(root, "ok"); w != "" {
		t.Fatalf("warning %q", w)
	}
	err := FinishPropose(root, "bad", &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Fatalf("finish-propose: %v", err)
	}
	if !strings.HasPrefix(err.Error(), "finish-propose: ") {
		t.Fatalf("finish-propose error carries another command's label: %v", err)
	}
	var stderr bytes.Buffer
	err = FinishApply(root, "bad", &bytes.Buffer{}, &stderr)
	if !strings.Contains(stderr.String(), "warning: bad: domain \"ghost\"") {
		t.Fatalf("finish-apply stderr %q", stderr.String())
	}
	if err != nil && strings.Contains(err.Error(), "ghost") {
		t.Fatalf("finish-apply failed on the domain: %v", err)
	}
}
