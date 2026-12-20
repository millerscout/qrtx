package qrtx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// session-rotation S7: every value of session_rotate_at loads, and only a
// positive number or an off word changes the limit.
func TestRepoConfigSessionRotateAt(t *testing.T) {
	for body, want := range map[string]int{
		"":                                       DefaultSessionRotateAt,
		"pr_mode: change\n":                      DefaultSessionRotateAt,
		"session_rotate_at: 150000\n":            150000,
		"session_rotate_at: off\n":               0,
		"session_rotate_at: \"off\"\n":           0,
		"session_rotate_at: false\n":             0,
		"session_rotate_at: 0\n":                 0,
		"session_rotate_at: -5\n":                DefaultSessionRotateAt,
		"session_rotate_at: soon\n":              DefaultSessionRotateAt,
		"session_rotate_at: 1.5\n":               DefaultSessionRotateAt,
		"session_rotate_at:\n":                   DefaultSessionRotateAt,
		"session_rotate_at: [1, 2]\n":            DefaultSessionRotateAt,
		"session_rotate_at:\n  a: 1\n":           DefaultSessionRotateAt,
		"session_rotate_at: 5\npr_mode: phase\n": 5,
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil {
			t.Fatalf("%q does not load: %v", body, err)
		}
		if got := cfg.RotateLimit(); got != want {
			t.Errorf("%q: limit %d, want %d", body, got, want)
		}
	}
}

func TestDefaultVerifyPackages(t *testing.T) {
	root := t.TempDir()
	got, err := DefaultVerifyPackages(root)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty repo: %v %v", got, err)
	}
	for _, pkg := range []string{"a", "b"} {
		if err := os.MkdirAll(filepath.Join(root, pkg), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, pkg, contractFileName), []byte("# "+pkg+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err = DefaultVerifyPackages(root)
	if err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("contract packages: %v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("verify_packages: [b]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = DefaultVerifyPackages(root)
	if err != nil || !reflect.DeepEqual(got, []string{"b"}) {
		t.Fatalf("configured packages: %v %v", got, err)
	}
}

func TestStatusForRepoWithNothingToVerify(t *testing.T) {
	ClearStatusCache()
	st, err := StatusForRepo(t.TempDir(), true)
	if err != nil || st.Freshness != "unknown" {
		t.Fatalf("status %+v %v", st, err)
	}
}
