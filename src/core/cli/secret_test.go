package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// S26: secret set takes the value on stdin only, prints the name and not the
// value, secret clear removes it, and no flag carries a value.
func TestSecretSetClear(t *testing.T) {
	noTerminal(t)
	kc := &memKeychain{m: map[string]string{}}
	t.Cleanup(qrtx.SetLoginHooks(kc, nil))
	promptIn = strings.NewReader("fake-secret-value\n")
	out, _, err := run(t, "tracker", "secret", "set", "fake-item")
	if err != nil {
		t.Fatal(err)
	}
	if kc.m["qrtx-credential/fake-item"] != "fake-secret-value" {
		t.Fatalf("keychain: %v", kc.m)
	}
	if strings.Contains(out, "fake-secret-value") || !strings.Contains(out, "fake-item") {
		t.Fatalf("output: %q", out)
	}
	for _, args := range [][]string{
		{"tracker", "secret", "set", "fake-item", "--value", "fake-x"},
		{"tracker", "secret", "set", "--token", "fake-x"},
		{"tracker", "secret", "set", "--value=fake-x", "fake-item"},
		{"tracker", "secret", "set", "bad name"},
	} {
		if _, _, err := run(t, args...); err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
	promptIn = strings.NewReader("\n")
	promptReader = nil
	if _, _, err := run(t, "tracker", "secret", "set", "fake-empty"); err == nil {
		t.Error("an empty value was accepted")
	}
	if out, _, err = run(t, "tracker", "secret", "clear", "fake-item"); err != nil || strings.Contains(out, "not set") {
		t.Fatalf("clear: %q %v", out, err)
	}
	if _, ok := kc.m["qrtx-credential/fake-item"]; ok {
		t.Fatal("the item is still there")
	}
	if out, _, err = run(t, "tracker", "secret", "clear", "fake-item"); err != nil || !strings.Contains(out, "was not set") {
		t.Fatalf("second clear: %q %v", out, err)
	}
}

// S26: setup --token-keychain writes the binding without reading the keychain,
// refuses other sources, and a re-run reports no change.
func TestSetupTokenKeychain(t *testing.T) {
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds := tempCreds(t)
	t.Setenv("QRTX_OIDC", filepath.Join(filepath.Dir(creds), "oidc.yaml"))
	kc := &memKeychain{m: map[string]string{}}
	t.Cleanup(qrtx.SetLoginHooks(kc, nil))
	pluginPath(t, "qrtx-tracker-kaneo")

	base := []string{"tracker", "setup", "kaneo", "--url", "https://kaneo.example.test", "--project", "p1", "--yes"}
	with := func(extra ...string) []string { return append(append([]string{}, base...), extra...) }
	for name, extra := range map[string][]string{
		"token-env":   {"--token-keychain", "fake-item", "--token-env", "FAKE"},
		"keyless":     {"--token-keychain", "fake-item", "--keyless"},
		"bad name":    {"--token-keychain", "bad name"},
		"oidc helper": {"--token-keychain", "fake-item", "--oidc-helper", "gcloud-id-token", "--audience", "A"},
	} {
		if _, _, err := run(t, with(extra...)...); err == nil || !strings.Contains(err.Error(), "--token-keychain") {
			t.Errorf("%s: want a --token-keychain refusal, got %v", name, err)
		}
		if b, _ := kit.LoadBindings(creds); len(b) != 0 {
			t.Errorf("%s: wrote %v", name, b)
		}
	}
	out, _, err := run(t, with("--token-keychain", "fake-item")...)
	if err != nil && !strings.Contains(err.Error(), "check(s) failed") {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	raw, _ := os.ReadFile(creds)
	if !strings.Contains(string(raw), "token_keychain: fake-item") || strings.Contains(string(raw), "token_env") {
		t.Fatalf("credentials.yaml:\n%s", raw)
	}
	// Setup never asks for or stores the value; only its closing read-only
	// check may read the item, through core.
	if len(kc.m) != 0 {
		t.Fatalf("setup stored something: %v", kc.m)
	}
	out, _, _ = run(t, with("--token-keychain", "fake-item")...)
	if !strings.Contains(out, "unchanged") {
		t.Errorf("a second run did not report no change:\n%s", out)
	}
}
