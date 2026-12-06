package kaneo_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

// S6: through the real Kaneo plugin, a gateway identity from the envelope goes
// in Proxy-Authorization and the plugin's own bound key in Authorization, on
// the same request.
func TestKaneoGatewayHeaders(t *testing.T) {
	fake := fakeapi.New("key-1")
	t.Cleanup(fake.Close)
	fake.AddTask("to-do", "one", "")
	var mu sync.Mutex
	var seen []http.Header
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Clone())
		mu.Unlock()
		fake.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	u, _ := url.Parse(front.URL)
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: QRTX_TEST_KANEO, scopes: [%q]}\n", u.Host, fake.ProjectID)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TEST_KANEO", "key-1")

	req := fmt.Sprintf(`{"protocol":"sdd.adapter/v1","kind":"tracker","op":"list_issues","config":{"url":%q,"project":%q},"args":{"filter":{}},"credential":{"gateway":"fake-gateway"}}`, front.URL, fake.ProjectID)
	var out bytes.Buffer
	if code := kit.Serve(kit.Tracker(&kaneo.Provider{}), strings.NewReader(req), &out); code != 0 {
		t.Fatalf("serve exit %d: %s", code, out.String())
	}
	var resp tracker.AdapterResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil || resp.Error != nil || !strings.Contains(string(resp.Result), `"one"`) {
		t.Fatalf("response %s (%v)", out.String(), err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("no request reached the server")
	}
	for _, h := range seen {
		if h.Get("Proxy-Authorization") != "Bearer fake-gateway" || h.Get("Authorization") != "Bearer key-1" {
			t.Fatalf("headers %v", h)
		}
	}
}
