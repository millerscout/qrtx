package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx"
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
