package qrtx

import (
	"os"
	"strings"
	"testing"
)

// TestDocsCredentialHardening checks that the docs state the rules the
// tracker-credentials-hardening change promises (S7, S10).
func TestDocsCredentialHardening(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	prov := read("docs/providers.md")
	proto := read("docs/tracker-protocol.md")
	want := map[string][]string{
		"docs/providers.md": {
			"no first-party plugin declares",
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
