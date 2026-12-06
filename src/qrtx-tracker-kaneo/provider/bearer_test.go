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

// front puts a recording proxy before the fake and returns it with its host.
func front(t *testing.T, fake *fakeapi.Server) (*httptest.Server, string, func() []http.Header) {
	t.Helper()
	var mu sync.Mutex
	var seen []http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Clone())
		mu.Unlock()
		fake.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return srv, u.Host, func() []http.Header {
		mu.Lock()
		defer mu.Unlock()
		return append([]http.Header(nil), seen...)
	}
}

// serve runs one list_issues call through the real plugin with the given
// credential block and returns the response.
func serve(t *testing.T, base, project, credential string) tracker.AdapterResponse {
	t.Helper()
	req := fmt.Sprintf(`{"protocol":"sdd.adapter/v1","kind":"tracker","op":"list_issues","config":{"url":%q,"project":%q},"args":{"filter":{}},"credential":%s}`, base, project, credential)
	var out bytes.Buffer
	code := kit.Serve(kit.Tracker(&kaneo.Provider{}), strings.NewReader(req), &out)
	var resp tracker.AdapterResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("serve exit %d, response %s: %v", code, out.String(), err)
	}
	// a plugin exits non-zero with an error response; anything else is a failure
	if (code != 0) != (resp.Error != nil) {
		t.Fatalf("serve exit %d with response %s", code, out.String())
	}
	return resp
}

// S1: the plugin declares the key, bearer and gateway schemes and nothing else.
func TestKaneoCapabilitiesSchemes(t *testing.T) {
	p := &kaneo.Provider{}
	caps, err := p.Capabilities()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(caps.AuthSchemes, ","); got != "api_key,bearer,gateway" {
		t.Fatalf("auth_schemes = %q", got)
	}
}

// S2, S3, S4: the key path is unchanged, a minted token needs no credentials.yaml
// entry, and a token and a gateway identity travel in their own headers.
func TestKaneoMintedToken(t *testing.T) {
	t.Run("key from credentials.yaml, no binding", func(t *testing.T) {
		fake := fakeapi.New("key-1")
		t.Cleanup(fake.Close)
		fake.AddTask("to-do", "one", "")
		srv, host, seen := front(t, fake)
		creds := filepath.Join(t.TempDir(), "credentials.yaml")
		if err := os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: QRTX_TEST_KANEO, scopes: [%q]}\n", host, fake.ProjectID)), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("QRTX_CREDENTIALS", creds)
		t.Setenv("QRTX_TEST_KANEO", "key-1")
		if resp := serve(t, srv.URL, fake.ProjectID, `{}`); resp.Error != nil || !strings.Contains(string(resp.Result), `"one"`) {
			t.Fatalf("%+v", resp)
		}
		for _, h := range seen() {
			if h.Get("Authorization") != "Bearer key-1" || h.Get("Proxy-Authorization") != "" {
				t.Fatalf("headers %v", h)
			}
		}
	})
	t.Run("minted token, no credentials.yaml entry", func(t *testing.T) {
		fake := fakeapi.New("oidc-token")
		t.Cleanup(fake.Close)
		fake.AddTask("to-do", "one", "")
		srv, _, seen := front(t, fake)
		t.Setenv("QRTX_CREDENTIALS", filepath.Join(t.TempDir(), "none.yaml"))
		resp := serve(t, srv.URL, fake.ProjectID, `{"token":"oidc-token"}`)
		if resp.Error != nil || !strings.Contains(string(resp.Result), `"one"`) {
			t.Fatalf("%+v", resp)
		}
		if len(seen()) == 0 {
			t.Fatal("no request reached the server")
		}
		for _, h := range seen() {
			if h.Get("Authorization") != "Bearer oidc-token" {
				t.Fatalf("headers %v", h)
			}
		}
	})
	t.Run("minted token and gateway identity", func(t *testing.T) {
		fake := fakeapi.New("oidc-token")
		t.Cleanup(fake.Close)
		fake.AddTask("to-do", "one", "")
		srv, _, seen := front(t, fake)
		t.Setenv("QRTX_CREDENTIALS", filepath.Join(t.TempDir(), "none.yaml"))
		resp := serve(t, srv.URL, fake.ProjectID, `{"token":"oidc-token","gateway":"fake-gateway"}`)
		if resp.Error != nil {
			t.Fatalf("%+v", resp)
		}
		if len(seen()) == 0 {
			t.Fatal("no request reached the server")
		}
		for _, h := range seen() {
			if h.Get("Authorization") != "Bearer oidc-token" || h.Get("Proxy-Authorization") != "Bearer fake-gateway" {
				t.Fatalf("headers %v", h)
			}
		}
	})
}

// S5: a Kaneo that rejects the minted token fails with an auth error, never
// holds the token in its message, and is never sent the key from credentials.yaml.
func TestKaneoRejectedToken(t *testing.T) {
	fake := fakeapi.New("the-real-key")
	t.Cleanup(fake.Close)
	fake.AddTask("to-do", "one", "")
	srv, host, seen := front(t, fake)
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: QRTX_TEST_KANEO, scopes: [%q]}\n", host, fake.ProjectID)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_TEST_KANEO", "the-real-key")
	resp := serve(t, srv.URL, fake.ProjectID, `{"token":"stranger-oidc-token"}`)
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth {
		t.Fatalf("want an auth error, got %+v", resp)
	}
	// core replays a refused minted token once, and names the binding, only
	// when the plugin's error says the service answered 401 to a minted token
	if !resp.Error.RetryCredential {
		t.Fatalf("the plugin dropped retry_credential: %+v", resp.Error)
	}
	if strings.Contains(resp.Error.Message, "stranger-oidc-token") {
		t.Fatalf("message holds the token: %s", resp.Error.Message)
	}
	if len(seen()) == 0 {
		t.Fatal("no request reached the server")
	}
	for _, h := range seen() {
		if h.Get("Authorization") != "Bearer stranger-oidc-token" {
			t.Fatalf("a request carried %q, only the minted token may be sent", h.Get("Authorization"))
		}
	}
}
