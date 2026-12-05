package planka_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider"
)

// TestScope checks the place each config reports in capabilities.
func TestScope(t *testing.T) {
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(`hosts:
  "localhost:3000": {token_env: QRTX_TEST_SCOPE_TOKEN, email_env: QRTX_TEST_SCOPE_TOKEN, scopes: ["*"]}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TEST_SCOPE_TOKEN", "tok")
	for config, want := range map[string]string{
		`{"url":"http://LocalHost:3000","board":"12"}`: "localhost:3000/12",
		`{"url":"http://localhost:3000","board":12}`:   "localhost:3000/12",
	} {
		p := &planka.Provider{}
		if err := p.Init(json.RawMessage(config)); err != nil {
			t.Fatalf("%s: %v", config, err)
		}
		caps, err := p.Capabilities()
		if err != nil || caps.Scope != want {
			t.Errorf("%s: scope %q %v, want %q", config, caps.Scope, err, want)
		}
	}
	if caps, err := (&planka.Provider{}).Capabilities(); err != nil || caps.Scope != "" {
		t.Errorf("before Init: scope %q %v", caps.Scope, err)
	}
}
