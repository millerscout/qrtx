package qrtx

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// S11, S12: a helper's arguments expand ~, $HOME, ${HOME} and %USERPROFILE%
// when it runs and nothing else; an unknown home stops the helper before it
// runs; oidc.yaml keeps the unexpanded text.
func TestOIDCHelperPathExpansion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows: the helper is a shell script")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s|' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "args.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	argv := []string{"~/bin/args.sh", "$HOME/d", "${HOME}/e", "%USERPROFILE%/f", "$OTHER/g", "${OTHER}/h", "%OTHER%/i"}
	got, err := runOIDCHelper(argv, "h.example.com", "proj")
	if err != nil {
		t.Fatal(err)
	}
	want := home + "/d|" + home + "/e|" + home + "/f|$OTHER/g|${OTHER}/h|%OTHER%/i|"
	if got != want {
		t.Fatalf("helper saw %q, want %q", got, want)
	}

	t.Run("an unknown home does not run the helper", func(t *testing.T) {
		t.Setenv("HOME", "")
		_, err := runOIDCHelper([]string{"~/bin/args.sh"}, "h.example.com", "proj")
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "home directory") {
			t.Fatalf("%v", err)
		}
	})

	t.Run("oidc.yaml keeps the unexpanded text", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "oidc.yaml")
		b := kit.OIDCBinding{Mint: kit.Mint{Helper: []string{"python3", "~/x.py", "--oauth-client", "%USERPROFILE%/c.json", "$HOME/d"}, Audience: "A", Token: "id"}, Scopes: []string{"proj"}}
		if _, err := kit.BindOIDC(p, "h.example.com", b); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(p)
		for _, s := range []string{"~/x.py", "%USERPROFILE%/c.json", "$HOME/d"} {
			if !strings.Contains(string(raw), s) {
				t.Errorf("oidc.yaml lost %q:\n%s", s, raw)
			}
		}
		if strings.Contains(string(raw), home) {
			t.Errorf("oidc.yaml holds the expanded home:\n%s", raw)
		}
	})
}
