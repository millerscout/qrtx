package qrtx

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// tree lists every path under roots, so a test can show nothing was written.
func tree(t *testing.T, roots ...string) []string {
	t.Helper()
	var out []string
	for _, r := range roots {
		_ = filepath.WalkDir(r, func(p string, d fs.DirEntry, err error) error {
			if err == nil {
				out = append(out, p)
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}

// S13: when no keychain answers, each OS gets its own hint, every hint names
// a helper or source binding in oidc.yaml and says no file is written, and
// RunLogin refuses before it opens a browser or a listener.
func TestLoginStoreHeadless(t *testing.T) {
	for goos, want := range map[string][]string{
		"linux":   {"Secret Service", "gnome-keyring", "KeePassXC", "headless"},
		"darwin":  {"login keychain", "unlock"},
		"windows": {"Credential Manager"},
		"plan9":   {},
	} {
		h := keychainHint(goos)
		for _, w := range append(want, "no fallback file", "`helper` or `source`", "oidc.yaml") {
			if !strings.Contains(h, w) {
				t.Errorf("%s hint lacks %q: %s", goos, w, h)
			}
		}
	}

	_, store := loginEnv(t) // the browser stub fails the test when it is called
	store.err = errors.New("dbus: no secret service")
	iss := newFakeIssuer(t)
	err := RunLogin(testHost, iss.binding(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "no secret service") || !strings.Contains(err.Error(), keychainHint(runtime.GOOS)) {
		t.Fatalf("%v", err)
	}
	if iss.refreshCount() != 0 || len(iss.codeForms) != 0 {
		t.Fatal("login reached the issuer without a keychain")
	}
}

// S13: a login that fails for want of a keychain creates no file under the
// config directory, the home directory or the working directory.
func TestLoginStoreNoFile(t *testing.T) {
	dir, store := loginEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	cwd := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })

	store.err = errors.New("no usable keychain")
	before := tree(t, dir, home, cwd)
	iss := newFakeIssuer(t)
	b := iss.binding()
	if err := RunLogin(testHost, b, &strings.Builder{}); err == nil {
		t.Fatal("login succeeded without a keychain")
	}
	if _, _, err := mintLogin(testHost, b, false); err == nil {
		t.Fatal("mint succeeded without a keychain")
	}
	after := tree(t, dir, home, cwd)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("files appeared:\nbefore %v\nafter  %v", before, after)
	}
}
