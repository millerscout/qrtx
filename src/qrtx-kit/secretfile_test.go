package kit_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// S20: the credential writers leave 0600 files in 0700 directories, whatever
// stale or wider-mode files were there, and no temporary file remains.
func TestSecretFileModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "new", "qrtx")
	for name, write := range map[string]func(p string) error{
		"credentials": func(p string) error {
			_, err := kit.BindHost(p, "h.example.test", kit.Binding{TokenEnv: "FAKE_KEY", Scopes: []string{"p"}})
			return err
		},
		"oidc": func(p string) error {
			_, err := kit.BindOIDC(p, "h.example.test", kit.OIDCBinding{Mint: kit.Mint{Helper: []string{"fake-helper"}, Audience: "fake-aud", Token: "id"}, Scopes: []string{"p"}})
			return err
		},
		"login": func(p string) error {
			_, err := kit.BindLogin(p, "h.example.test", kit.LoginBinding{Issuer: "https://idp.example.test", ClientID: "fake-client", Scopes: []string{"p"}})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(dir, name+".yaml")
			if err := write(p); err != nil {
				t.Fatal(err)
			}
			if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
				t.Fatalf("dir %v %v", fi, err)
			}
			// A stale wide temp file and a wide target must not decide the mode.
			if err := os.WriteFile(p+".tmp", []byte("stale"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(p, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := kit.WriteSecretFile(p, []byte("hosts: {}\n")); err != nil {
				t.Fatal(err)
			}
			if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
				t.Fatalf("mode %v", fi.Mode())
			}
			ents, _ := os.ReadDir(dir)
			for _, e := range ents {
				if strings.HasPrefix(e.Name(), "."+name+".yaml-") {
					t.Fatalf("leftover %s", e.Name())
				}
			}
		})
	}
}
