package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// S14: --oidc-helper writes oidc.yaml and leaves credentials.yaml alone.
func TestSetupOIDC(t *testing.T) {
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds := tempCreds(t)
	oidc := filepath.Join(filepath.Dir(creds), "oidc.yaml")
	t.Setenv("QRTX_OIDC", oidc)
	// Use the kaneo plugin built from this tree, not whatever release is on PATH.
	bin := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "qrtx-tracker-kaneo"), "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build kaneo plugin: %v\n%s", err, out)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, err := kit.BindHost(creds, "other.example.com", kit.Binding{TokenEnv: "OTHER_KEY", Scopes: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(creds)

	args := []string{"tracker", "setup", "kaneo", "--url", "https://kaneo.example.com", "--project", "p1", "--oidc-helper", "gcloud-id-token", "--audience", "A", "--yes"}
	out, _, err := run(t, args...)
	// The final read-only check may fail when a released kaneo plugin is on
	// PATH (it predates auth_schemes); the binding is written either way.
	if err != nil && !strings.Contains(err.Error(), "check(s) failed") {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	// An unreachable host may still fail the check, but the plugin built from
	// this tree declares bearer, so it never refuses the binding for lack of it.
	if strings.Contains(out, "does not declare") || (err != nil && strings.Contains(err.Error(), "does not declare")) {
		t.Fatalf("the kaneo plugin must declare bearer:\n%v\n%s", err, out)
	}
	raw, _ := os.ReadFile(oidc)
	for _, want := range []string{"kaneo.example.com:", "gcloud", "print-identity-token", "--audiences=A", "audience: A", "token: id", "p1"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("oidc.yaml lacks %q:\n%s", want, raw)
		}
	}
	for _, want := range []string{"will bind host kaneo.example.com", "audience: A", "token: id", "scopes: [p1]"} {
		if !strings.Contains(out, want) {
			t.Errorf("description lacks %q:\n%s", want, out)
		}
	}
	if after, _ := os.ReadFile(creds); string(after) != string(before) {
		t.Errorf("credentials.yaml changed:\n%s", after)
	}
	if f, err := kit.LoadOIDC(oidc); err != nil || len(f.Hosts["kaneo.example.com"].Helper) == 0 {
		t.Fatalf("written binding does not load: %v", err)
	}
	// A rerun is unchanged.
	if out, _, err := run(t, args...); (err != nil && !strings.Contains(err.Error(), "check(s) failed")) || !strings.Contains(out, "unchanged") {
		t.Fatalf("rerun: %v\n%s", err, out)
	}

	t.Run("literal token flag refused and not echoed", func(t *testing.T) {
		bad := append(append([]string{}, args...), "--oidc-token", "eyJfake.literal.value")
		_, _, err := run(t, bad...)
		if err == nil || strings.Contains(err.Error(), "eyJfake") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("literal token key refused in both files", func(t *testing.T) {
		dir := t.TempDir()
		o := filepath.Join(dir, "oidc.yaml")
		_ = os.WriteFile(o, []byte("hosts:\n  h:\n    helper: [x]\n    audience: A\n    token: eyJfake.literal\n    scopes: ['*']\n"), 0o600)
		if _, err := kit.LoadOIDC(o); err == nil || strings.Contains(err.Error(), "eyJfake") {
			t.Errorf("oidc.yaml: %v", err)
		}
		c := filepath.Join(dir, "credentials.yaml")
		_ = os.WriteFile(c, []byte("hosts:\n  h:\n    token: eyJfake.literal\n    scopes: ['*']\n"), 0o600)
		if _, err := kit.LoadBindings(c); err == nil {
			t.Error("credentials.yaml accepted a literal token")
		}
	})
	t.Run("conflicting and unknown options", func(t *testing.T) {
		if _, _, err := run(t, append(append([]string{}, args...), "--token-env", "K")...); err == nil {
			t.Error("--oidc-helper with --token-env accepted")
		}
		unknown := append([]string{}, args...)
		unknown[8] = "no-such-preset"
		if _, _, err := run(t, unknown...); err == nil || !strings.Contains(err.Error(), "gcloud-id-token") {
			t.Errorf("unknown preset: %v", err)
		}
	})
}
