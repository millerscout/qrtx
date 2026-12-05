package github_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-tracker-github/provider"
)

// TestScope checks the place each config reports in capabilities.
func TestScope(t *testing.T) {
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(`hosts:
  "api.github.com": {token_env: QRTX_TEST_SCOPE_TOKEN, email_env: QRTX_TEST_SCOPE_TOKEN, scopes: ["*"]}
  "api.github.com:443": {token_env: QRTX_TEST_SCOPE_TOKEN, email_env: QRTX_TEST_SCOPE_TOKEN, scopes: ["*"]}
  "ghe.test": {token_env: QRTX_TEST_SCOPE_TOKEN, email_env: QRTX_TEST_SCOPE_TOKEN, scopes: ["*"]}
  "ghe.test:8443": {token_env: QRTX_TEST_SCOPE_TOKEN, email_env: QRTX_TEST_SCOPE_TOKEN, scopes: ["*"]}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TEST_SCOPE_TOKEN", "tok")
	for config, want := range map[string]string{
		`{"repo":"O/R"}`: "o/r",
		`{"repo":"o/r","api_url":"https://api.github.com"}`:       "o/r",
		`{"repo":"o/r","api_url":"https://api.github.com:443"}`:   "o/r",
		`{"repo":"o/r","api_url":"https://GHE.Test/api/v3"}`:      "ghe.test/o/r",
		`{"repo":"o/r","api_url":"https://ghe.test:8443/api/v3"}`: "ghe.test:8443/o/r",
	} {
		p := &github.Provider{}
		if err := p.Init(json.RawMessage(config)); err != nil {
			t.Fatalf("%s: %v", config, err)
		}
		caps, err := p.Capabilities()
		if err != nil || caps.Scope != want {
			t.Errorf("%s: scope %q %v, want %q", config, caps.Scope, err, want)
		}
	}
	if caps, err := (&github.Provider{}).Capabilities(); err != nil || caps.Scope != "" {
		t.Errorf("before Init: scope %q %v", caps.Scope, err)
	}
}
