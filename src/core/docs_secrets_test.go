package qrtx

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// TestDocsSecrets checks Rule 8 and its page: the constitution rule, the
// guide that says where credentials live, its links, and the two files the
// change cleaned up (S30, S31).
func TestDocsSecrets(t *testing.T) {
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(testroot.Dir(t), p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	need := func(name, doc string, phrases ...string) {
		t.Helper()
		for _, s := range phrases {
			if !strings.Contains(doc, s) {
				t.Errorf("%s must contain %q", name, s)
			}
		}
	}
	guide := read("docs/secrets.md")
	need("docs/secrets.md", guide,
		"a file holds a reference to a secret, never the secret",
		"qrtx tracker secret set <name>", "token_keychain", "token_command",
		"op read", "gcloud secrets versions access", "vault kv get -field", "pass show",
		"mount it as a **file**", "`owner`, `expires` and `rotated`", "When something leaks")
	need("README.md", read("README.md"), "docs/secrets.md")
	need("docs/providers.md", read("docs/providers.md"), "secrets.md")
	need("sdd/constitution.md", read("sdd/constitution.md"), "## Rule 8: Credentials are saved by reference, never by value")

	// No literal credential in the guide: a known key prefix or a long hex run.
	for _, re := range []string{`ghp_[A-Za-z0-9]{20,}`, `AKIA[0-9A-Z]{12,}`, `xox[bap]-[A-Za-z0-9-]{10,}`, `[0-9a-f]{40,}`, `-----BEGIN [A-Z ]*PRIVATE KEY`} {
		if m := regexp.MustCompile(re).FindString(guide); m != "" {
			t.Errorf("docs/secrets.md holds what looks like a credential: %q", m)
		}
	}

	// The Planka example no longer trusts every connection.
	compose := read("examples/planka/docker-compose.yml")
	if strings.Contains(compose, "trust") {
		t.Error("examples/planka/docker-compose.yml still uses trust authentication")
	}
	need("examples/planka/docker-compose.yml", compose, "POSTGRES_PASSWORD")

	// The nightly secret names an owner and a rotation period beside it.
	nightly := read(".github/workflows/nightly.yml")
	i := strings.Index(nightly, "TRACKER_SCRATCH_TOKEN: ${{")
	if i < 0 {
		t.Fatal("nightly.yml lost TRACKER_SCRATCH_TOKEN")
	}
	near := nightly[max(0, i-600):i]
	need("nightly.yml (before the secret)", near, "owner:", "rotate:")
}
