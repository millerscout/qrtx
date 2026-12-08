package cli

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

// S27: check warns about a binding that has expired or expires within 14 days,
// names the host and date, and still succeeds.
func TestCheckExpiryWarn(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	soon := time.Now().Add(5 * 24 * time.Hour).Format("2006-01-02")
	creds := tempCreds(t)
	if err := os.MkdirAll(strings.TrimSuffix(creds, "credentials.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	body := "hosts:\n" +
		"  past.example.test:\n    token_env: FAKE_A\n    expires: 2020-01-01\n    owner: team-a\n    scopes: ['*']\n" +
		"  soon.example.test:\n    token_env: FAKE_B\n    expires: " + soon + "\n    scopes: ['*']\n" +
		"  far.example.test:\n    token_env: FAKE_C\n    expires: 2099-01-01\n    scopes: ['*']\n" +
		"  none.example.test:\n    token_env: FAKE_D\n    scopes: ['*']\n"
	if err := os.WriteFile(creds, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "tracker", "check")
	if err != nil {
		t.Fatalf("check failed because of a warning: %v\n%s", err, out)
	}
	for _, want := range []string{"WARN  the key bound to past.example.test expired on 2020-01-01 (owner team-a)", "WARN  the key bound to soon.example.test expires on " + soon} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, not := range []string{"far.example.test", "none.example.test"} {
		if strings.Contains(out, not) {
			t.Errorf("%s was warned about:\n%s", not, out)
		}
	}
	js, jerr, err := run(t, "tracker", "check", "--json")
	if err != nil || strings.Contains(js, "WARN") || !strings.Contains(jerr, "WARN  the key bound to past.example.test") {
		t.Fatalf("json output must keep its shape and warn on stderr: %q %q %v", js, jerr, err)
	}
}
