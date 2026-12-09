package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// TestDocsCredentialHardening checks that the docs state the rules the
// tracker-credentials-hardening change promises (S7, S10).
func TestDocsCredentialHardening(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(testroot.Dir(t), p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	prov := read("docs/providers.md")
	proto := read("docs/tracker-protocol.md")
	want := map[string][]string{
		"docs/providers.md": {
			"The Kaneo plugin declares `api_key`, `bearer` and `gateway`",
			"because those services accept no OIDC token",
			"env_allow",
			"with only that key",
			"AWS_*",
			"must never print a credential",
		},
		"docs/tracker-protocol.md": {
			"env_allow",
			"AWS_*",
			"MUST NOT print a credential",
		},
	}
	for name, doc := range map[string]string{"docs/providers.md": prov, "docs/tracker-protocol.md": proto} {
		for _, s := range want[name] {
			if !strings.Contains(doc, s) {
				t.Errorf("%s must contain %q", name, s)
			}
		}
	}
}

// TestDocsCredentialFollowups checks the docs describe the expiry check, token
// reuse, stderr scrubbing and the narrowed capabilities call (S14).
func TestDocsCredentialFollowups(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(testroot.Dir(t), p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	want := map[string][]string{
		"docs/providers.md": {
			"refuses a minted JWT whose `exp` has passed",
			"reused in memory for the same host and scope",
			"in its stderr (a line over 1 MiB is withheld)",
			"`capabilities` runs no command",
		},
		"docs/tracker-protocol.md": {
			"refuses a minted JWT whose `exp` has passed",
			"reuses a token with an `exp` more than a minute ahead",
			"line by line, in its stderr",
			"a line over 1 MiB is withheld",
			"`capabilities` runs no command and reads no keychain",
		},
	}
	for name, phrases := range want {
		doc := read(name)
		for _, s := range phrases {
			if !strings.Contains(doc, s) {
				t.Errorf("%s must contain %q", name, s)
			}
		}
	}
}
