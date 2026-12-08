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

// S6: --keyless writes a keyless binding with no token field, a second run
// reports no change, and the flag is refused with a token source, an oidc or
// login binding, or another backend, before anything is written.
func TestSetupKeyless(t *testing.T) {
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds := tempCreds(t)
	t.Setenv("QRTX_OIDC", filepath.Join(filepath.Dir(creds), "oidc.yaml"))
	bin := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "qrtx-tracker-kaneo"), "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build kaneo plugin: %v\n%s", err, out)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	base := []string{"tracker", "setup", "kaneo", "--url", "https://kaneo.example.test", "--project", "p1", "--yes"}
	with := func(extra ...string) []string { return append(append([]string{}, base...), extra...) }

	// Refusals write nothing.
	for name, args := range map[string][]string{
		"token-env":     with("--keyless", "--token-env", "FAKE_KEY"),
		"token-command": with("--keyless", "--token-command", "echo fake"),
		"email-env":     with("--keyless", "--email-env", "FAKE_EMAIL"),
		"oidc-helper":   with("--keyless", "--oidc-helper", "gcloud-id-token", "--audience", "A"),
		"login-issuer":  with("--keyless", "--login-issuer", "https://idp.example.test", "--login-client-id", "c"),
		"other backend": {"tracker", "setup", "jira", "--keyless", "--url", "https://x.example.test", "--project", "P", "--email-env", "E", "--yes"},
	} {
		_, _, err := run(t, args...)
		if err == nil || !strings.Contains(err.Error(), "--keyless") {
			t.Errorf("%s: want a --keyless refusal, got %v", name, err)
		}
		if _, statErr := os.Stat(creds); statErr == nil {
			if b, _ := kit.LoadBindings(creds); len(b) != 0 {
				t.Errorf("%s: wrote %v", name, b)
			}
		}
	}

	out, _, err := run(t, with("--keyless")...)
	// The closing read-only check cannot reach the fake host; the binding is
	// written before it.
	if err != nil && !strings.Contains(err.Error(), "check(s) failed") {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	if !strings.Contains(out, "keyless: true") {
		t.Errorf("description lacks keyless:\n%s", out)
	}
	raw, _ := os.ReadFile(creds)
	if !strings.Contains(string(raw), "kaneo.example.test:") || !strings.Contains(string(raw), "keyless: true") {
		t.Fatalf("credentials.yaml:\n%s", raw)
	}
	for _, bad := range []string{"token_env", "token_command", "email_env"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("credentials.yaml has %q:\n%s", bad, raw)
		}
	}

	out, _, _ = run(t, with("--keyless")...)
	if !strings.Contains(out, "unchanged") {
		t.Errorf("a second run did not report no change:\n%s", out)
	}
}
