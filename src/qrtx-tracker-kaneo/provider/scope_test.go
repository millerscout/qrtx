package kaneo_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider"
)

// TestScope checks the place each config reports in capabilities.
func TestScope(t *testing.T) {
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(`hosts:
  "kaneo.test:443": {token_env: QRTX_TEST_SCOPE_TOKEN, email_env: QRTX_TEST_SCOPE_TOKEN, scopes: ["*"]}
  "kaneo.test": {token_env: QRTX_TEST_SCOPE_TOKEN, email_env: QRTX_TEST_SCOPE_TOKEN, scopes: ["*"]}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TEST_SCOPE_TOKEN", "tok")
	for config, want := range map[string]string{
		`{"url":"https://Kaneo.Test:443","project":"p1"}`: "kaneo.test/p1",
	} {
		p := &kaneo.Provider{}
		if err := p.Init(json.RawMessage(config)); err != nil {
			t.Fatalf("%s: %v", config, err)
		}
		caps, err := p.Capabilities()
		if err != nil || caps.Scope != want {
			t.Errorf("%s: scope %q %v, want %q", config, caps.Scope, err, want)
		}
	}
	if caps, err := (&kaneo.Provider{}).Capabilities(); err != nil || caps.Scope != "" {
		t.Errorf("before Init: scope %q %v", caps.Scope, err)
	}
}
