package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// TestDocsIAPLogin checks that docs/providers.md has the Kaneo-behind-Google-IAP
// section (a new PC on each OS, sharing and rotating the OAuth client secret),
// the flags and keys this change adds, and no longer says an IAP audience or a
// Google login cannot work (change kaneo-iap-builtin-login).
func TestDocsIAPLogin(t *testing.T) {
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(testroot.Dir(t), p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	providers := read("docs/providers.md")
	need := func(doc, name string, phrases ...string) {
		t.Helper()
		for _, s := range phrases {
			if !strings.Contains(doc, s) {
				t.Errorf("%s must contain %q", name, s)
			}
		}
	}
	need(providers, "docs/providers.md",
		"### Kaneo behind Google IAP (a new PC)",
		"--login-google-iap", "--oauth-client", "client_secret_file", "--read-only",
		"*macOS.*", "*Linux.*", "*Windows.*",
		"Secret Service", "Credential Manager", "login keychain", "%USERPROFILE%",
		"Sharing and rotating the OAuth client secret", "To rotate",
		"logged in to kaneo.example.com as", "fake issuer only",
		"keychain` job")
	for _, gone := range []string{"an IAP-style audience is not supported here", "a Google login is unverified, with no promise"} {
		if strings.Contains(providers, gone) {
			t.Errorf("docs/providers.md still says %q", gone)
		}
	}
	need(read("docs/secrets.md"), "docs/secrets.md", "client_secret_file", "providers.md#kaneo-behind-google-iap-a-new-pc")
	need(read("changelog.d/kaneo-iap-builtin-login.md"), "the changelog fragment", "### Added", "`kaneo-iap-builtin-login`")
}
