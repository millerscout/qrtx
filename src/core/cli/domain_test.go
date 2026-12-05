package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func TestDomainPropose(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	writeFile(t, filepath.Join(root, "alpha", "a.go"), "package alpha\n")
	writeFile(t, filepath.Join(root, "beta", "b.go"), "package beta\n")

	out, _, err := run(t, "domain", "propose")
	if err != nil || !strings.Contains(out, "alpha (0 open issues)") || !strings.Contains(out, "beta") {
		t.Fatalf("propose: %q %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(root, "sdd", "domains.yaml")); err == nil {
		t.Fatal("propose wrote the file")
	}
	if out, _, err := run(t, "domain", "propose", "--write"); err != nil || !strings.Contains(out, "wrote sdd/domains.yaml") {
		t.Fatalf("write: %q %v", out, err)
	}
	if _, _, err := run(t, "domain", "propose", "--write"); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("second write: %v", err)
	}
	if out, _, err := run(t, "domain", "--help"); err != nil || !strings.Contains(out, "domain propose") {
		t.Fatalf("help: %q %v", out, err)
	}
}

func TestDomainMalformedFileFailsCommands(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	if _, _, err := run(t, "change", "new", "x"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "sdd", "domains.yaml"), "domains:\n  - title: A\n    id: Bad_Id\n")
	for _, args := range [][]string{
		{"change", "verify", "--change", "x"},
		{"change", "finish-apply", "--change", "x"},
		{"change", "archive", "x"},
	} {
		_, _, err := run(t, args...)
		if err == nil || !strings.Contains(err.Error(), "sdd/domains.yaml:3") {
			t.Fatalf("%v: want line 3 error, got %v", args, err)
		}
	}
	if err := os.Remove(filepath.Join(root, "sdd", "domains.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(t, "change", "verify", "--change", "x"); err == nil || strings.Contains(err.Error(), "domains") {
		t.Fatalf("no file must behave as before: %v", err)
	}
}

func TestDomainTrackerCommandsAndApply(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	writeFile(t, filepath.Join(root, "sdd", "domains.yaml"), "domains:\n  - id: a\n    title: Area A\n    match: [alpha]\n")
	one := strings.TrimSpace(strings.TrimPrefix(mustOut(t, "tracker", "add", "[Alpha] one"), "added "))
	two := strings.TrimSpace(strings.TrimPrefix(mustOut(t, "tracker", "add", "[Alpha] two"), "added "))
	other := strings.TrimSpace(strings.TrimPrefix(mustOut(t, "tracker", "add", "elsewhere"), "added "))

	out := mustOut(t, "tracker", "domain", one, "a")
	if !strings.Contains(out, "created") {
		t.Fatalf("domain: %q", out)
	}
	if out := mustOut(t, "tracker", "domain", one, "a"); !strings.Contains(out, "already under") {
		t.Fatalf("repeat: %q", out)
	}
	list := mustOut(t, "tracker", "list")
	if strings.Contains(list, "Area A") || !strings.Contains(list, "[Alpha] one") {
		t.Fatalf("list shows the domain parent: %q", list)
	}
	if all := mustOut(t, "tracker", "list", "--all"); !strings.Contains(all, "Area A") {
		t.Fatalf("--all hides the domain parent: %q", all)
	}
	parent := getJSON(t, one).Parent
	if _, _, err := run(t, "tracker", "start", "file:"+parent, "nope"); err == nil || !strings.Contains(err.Error(), "is a domain") {
		t.Fatalf("start: %v", err)
	}

	preview := mustOut(t, "domain", "apply")
	if !strings.Contains(preview, two) || !strings.Contains(preview, "no domain matches (1)") || !strings.Contains(preview, "nothing written") {
		t.Fatalf("preview: %q", preview)
	}
	if getJSON(t, two).Parent != "" {
		t.Fatal("preview wrote")
	}
	if out := mustOut(t, "domain", "apply", "--yes"); !strings.Contains(out, "assigned 1 issues") {
		t.Fatalf("yes: %q", out)
	}
	if getJSON(t, two).Parent != parent || getJSON(t, other).Parent != "" {
		t.Fatal("assignment wrong")
	}
	if out := mustOut(t, "domain", "apply", "--yes"); !strings.Contains(out, "nothing to assign") {
		t.Fatalf("repeat: %q", out)
	}
}
