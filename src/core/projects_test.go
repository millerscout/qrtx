package qrtx

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func useProjectsFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cfg", "projects.json")
	t.Setenv("QRTX_PROJECTS_FILE", p)
	return p
}

func TestProjectsRememberOnceAndForget(t *testing.T) {
	file := useProjectsFile(t)
	if got, err := Projects(); err != nil || len(got) != 0 {
		t.Fatalf("missing file: %v %v", got, err)
	}
	a, b := CanonicalPath(t.TempDir()), CanonicalPath(t.TempDir())
	for _, r := range []string{a, b, a} {
		if err := RememberProject(r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Projects()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{a, b}
	if a > b {
		want = []string{b, a}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("list = %v, want %v", got, want)
	}
	if err := ForgetProjects(a); err != nil {
		t.Fatal(err)
	}
	if got, _ := Projects(); !reflect.DeepEqual(got, []string{b}) {
		t.Fatalf("after forget = %v", got)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}

func TestProjectsInvalidFileLeftAlone(t *testing.T) {
	file := useProjectsFile(t)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Projects(); !errors.Is(err, ErrProjectsInvalid) {
		t.Fatalf("err = %v, want ErrProjectsInvalid", err)
	}
	if err := RememberProject(t.TempDir()); !errors.Is(err, ErrProjectsInvalid) {
		t.Fatalf("remember err = %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != "{not json" {
		t.Fatalf("invalid file was changed: %q", b)
	}
}

func TestProjectsLinkedWorktreeRemembered(t *testing.T) {
	useProjectsFile(t)
	root := CanonicalPath(t.TempDir())
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := RememberProject(root); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := Projects(); !reflect.DeepEqual(got, []string{root}) {
		t.Fatalf("list = %v, want [%s]", got, root)
	}
}
