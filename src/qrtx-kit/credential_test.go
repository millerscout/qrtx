package kit_test

import (
	"encoding/json"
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
)

// web is a provider whose list_issues makes one API request through the kit client.
type web struct {
	*mem
	base   string
	client *kit.Client
}

func (w *web) Init(json.RawMessage) error {
	c, err := kit.NewClient(w.base, "proj", "qrtx-test", kit.BearerAuth)
	if err != nil {
		return err
	}
	w.client = c
	return nil
}

func (w *web) ListIssuesPage(tracker.IssueFilter) ([]tracker.Issue, string, error) {
	var out []tracker.Issue
	_, err := w.client.Do(kit.Request{Method: http.MethodGet, Path: "/issues"}, &out)
	return out, "", err
}

// seen records the headers of the requests a test server received.
type seen struct {
	mu   sync.Mutex
	hdrs []http.Header
}

func (s *seen) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.hdrs = append(s.hdrs, r.Header.Clone())
		s.mu.Unlock()
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func credsFile(t *testing.T, body string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "credentials.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", p)
}

func list(t *testing.T, w *web, extra string) tracker.AdapterResponse {
	t.Helper()
	_, resp := serve(t, kit.Tracker(w), `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"list_issues","args":{"filter":{}}`+extra+`}`)
	return resp
}

// S2, S3: the envelope credential is used, and with none the binding is.
func TestCredentialEnvelope(t *testing.T) {
	var s seen
	srv := s.server(t)
	u, _ := url.Parse(srv.URL)
	w := &web{mem: &mem{}, base: srv.URL}

	t.Run("envelope token, no binding", func(t *testing.T) {
		credsFile(t, "hosts: {}\n")
		resp := list(t, w, `,"credential":{"token":"fake-envelope-token"},"future_field":{"x":1}`)
		if resp.Error != nil {
			t.Fatalf("%+v", resp.Error)
		}
		if got := s.hdrs[len(s.hdrs)-1].Get("Authorization"); got != "Bearer fake-envelope-token" {
			t.Fatalf("Authorization %q", got)
		}
	})
	t.Run("envelope wins over a binding", func(t *testing.T) {
		t.Setenv("FAKE_BOUND", "fake-bound-token")
		credsFile(t, "hosts:\n  "+u.Host+":\n    token_env: FAKE_BOUND\n    scopes: ['*']\n")
		list(t, w, `,"credential":{"token":"fake-envelope-token"}`)
		if got := s.hdrs[len(s.hdrs)-1].Get("Authorization"); got != "Bearer fake-envelope-token" {
			t.Fatalf("Authorization %q", got)
		}
	})
	t.Run("no credential falls back to token_env", func(t *testing.T) {
		t.Setenv("FAKE_BOUND", "fake-bound-token")
		credsFile(t, "hosts:\n  "+u.Host+":\n    token_env: FAKE_BOUND\n    scopes: ['*']\n")
		if resp := list(t, w, ``); resp.Error != nil {
			t.Fatalf("%+v", resp.Error)
		}
		if got := s.hdrs[len(s.hdrs)-1].Get("Authorization"); got != "Bearer fake-bound-token" {
			t.Fatalf("Authorization %q", got)
		}
	})
	t.Run("no credential and no binding is an auth error", func(t *testing.T) {
		credsFile(t, "hosts: {}\n")
		if resp := list(t, w, ``); resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth {
			t.Fatalf("%+v", resp.Error)
		}
	})
}

// S17: capabilities is answered, with host, cred_scope and auth_schemes, for a
// host that has no binding at all.
func TestCapabilitiesBeforeCredentials(t *testing.T) {
	var s seen
	srv := s.server(t)
	u, _ := url.Parse(srv.URL)
	credsFile(t, "hosts: {}\n")
	w := &web{mem: &mem{}, base: srv.URL}
	code, resp := serve(t, kit.Tracker(w), `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"capabilities"}`)
	if code != 0 || resp.Error != nil {
		t.Fatalf("%d %+v", code, resp.Error)
	}
	var caps tracker.TrackerCaps
	if err := json.Unmarshal(resp.Result, &caps); err != nil {
		t.Fatal(err)
	}
	if caps.Host != strings.ToLower(u.Host) || caps.CredScope != "proj" || len(caps.AuthSchemes) == 0 {
		t.Fatalf("caps %+v", caps)
	}
	if len(s.hdrs) != 0 {
		t.Fatal("capabilities made a request")
	}
	// A later operation in the same process is not left in deferred mode.
	if resp := list(t, w, ``); resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth {
		t.Fatalf("after capabilities: %+v", resp.Error)
	}
}

// S6: the gateway identity and the tracker key travel in separate headers.
func TestGatewayHeader(t *testing.T) {
	var s seen
	srv := s.server(t)
	u, _ := url.Parse(srv.URL)
	w := &web{mem: &mem{}, base: srv.URL}
	last := func() http.Header { return s.hdrs[len(s.hdrs)-1] }

	t.Run("both in the envelope", func(t *testing.T) {
		credsFile(t, "hosts: {}\n")
		if resp := list(t, w, `,"credential":{"token":"fake-key","gateway":"fake-gateway"}`); resp.Error != nil {
			t.Fatalf("%+v", resp.Error)
		}
		if last().Get("Proxy-Authorization") != "Bearer fake-gateway" || last().Get("Authorization") != "Bearer fake-key" {
			t.Fatalf("headers %v", last())
		}
	})
	t.Run("gateway only keeps the bound key", func(t *testing.T) {
		t.Setenv("FAKE_BOUND", "fake-bound-key")
		credsFile(t, "hosts:\n  "+u.Host+":\n    token_env: FAKE_BOUND\n    scopes: ['*']\n")
		if resp := list(t, w, `,"credential":{"gateway":"fake-gateway"}`); resp.Error != nil {
			t.Fatalf("%+v", resp.Error)
		}
		if last().Get("Proxy-Authorization") != "Bearer fake-gateway" || last().Get("Authorization") != "Bearer fake-bound-key" {
			t.Fatalf("headers %v", last())
		}
	})
	t.Run("no gateway, no header", func(t *testing.T) {
		credsFile(t, "hosts: {}\n")
		list(t, w, `,"credential":{"token":"fake-key"}`)
		if _, ok := last()["Proxy-Authorization"]; ok {
			t.Fatalf("headers %v", last())
		}
	})
}

// S15: a redirect to another host or port is refused and neither header is sent there.
func TestRedirect(t *testing.T) {
	var s seen
	target := s.server(t)
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/x", http.StatusFound)
	}))
	t.Cleanup(src.Close)
	credsFile(t, "hosts: {}\n")
	w := &web{mem: &mem{}, base: src.URL}
	resp := list(t, w, `,"credential":{"token":"fake-key","gateway":"fake-gateway"}`)
	if resp.Error == nil || !strings.Contains(resp.Error.Message, "refused redirect") {
		t.Fatalf("%+v", resp.Error)
	}
	if len(s.hdrs) != 0 {
		t.Fatalf("redirect target was reached with %v", s.hdrs)
	}
}

// S7 (plugin side): a 401 on an envelope credential asks core for a fresh one;
// a 401 on a plugin-resolved binding does not.
func TestCredentialEnvelopeRetryFlag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"expired"}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	w := &web{mem: &mem{}, base: srv.URL}
	credsFile(t, "hosts: {}\n")
	resp := list(t, w, `,"credential":{"token":"fake-key"}`)
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || !resp.Error.RetryCredential {
		t.Fatalf("%+v", resp.Error)
	}
	t.Setenv("FAKE_BOUND", "fake-bound-key")
	credsFile(t, "hosts:\n  "+u.Host+":\n    token_env: FAKE_BOUND\n    scopes: ['*']\n")
	resp = list(t, w, ``)
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || resp.Error.RetryCredential {
		t.Fatalf("%+v", resp.Error)
	}
}

// A host that is bound keeps failing capabilities when its scope or secret is
// wrong, so setup can still tell a place the credentials do not cover.
func TestCapabilitiesBoundHostStillChecked(t *testing.T) {
	var s seen
	srv := s.server(t)
	u, _ := url.Parse(srv.URL)
	w := &web{mem: &mem{}, base: srv.URL}
	caps := `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"capabilities"}`

	credsFile(t, "hosts:\n  "+u.Host+":\n    token_env: FAKE_UNSET_KEY\n    scopes: [other]\n")
	if _, resp := serve(t, kit.Tracker(w), caps); resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || !strings.Contains(resp.Error.Message, "not in the scopes") {
		t.Fatalf("scope outside the binding: %+v", resp.Error)
	}
	credsFile(t, "hosts:\n  "+u.Host+":\n    token_env: FAKE_UNSET_KEY\n    scopes: ['*']\n")
	if _, resp := serve(t, kit.Tracker(w), caps); resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || !strings.Contains(resp.Error.Message, "FAKE_UNSET_KEY") {
		t.Fatalf("empty secret: %+v", resp.Error)
	}
}

// A 401 with a gateway identity in the envelope asks core for a fresh
// credential, whichever party refused it (S5, S12); with no minted credential
// at all the failure is not marked (S6).
func TestRetryCredentialGateway(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"bad key"}`, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	t.Setenv("FAKE_BOUND", "fake-bound-key")
	credsFile(t, "hosts:\n  "+u.Host+":\n    token_env: FAKE_BOUND\n    scopes: ['*']\n")
	resp := list(t, &web{mem: &mem{}, base: srv.URL}, `,"credential":{"gateway":"fake-gateway"}`)
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || !resp.Error.RetryCredential {
		t.Fatalf("gateway only: %+v", resp.Error)
	}
	resp = list(t, &web{mem: &mem{}, base: srv.URL}, "")
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || resp.Error.RetryCredential {
		t.Fatalf("static key only: %+v", resp.Error)
	}
}

// S11: a gateway identity with no tracker key bound fails before any request,
// and the failure does not ask for a refresh.
func TestGatewayWithoutKeyNoRequest(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	credsFile(t, "hosts: {}\n")
	resp := list(t, &web{mem: &mem{}, base: srv.URL}, `,"credential":{"gateway":"fake-gateway"}`)
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || resp.Error.RetryCredential || hits != 0 {
		t.Fatalf("hits=%d %+v", hits, resp.Error)
	}
}
