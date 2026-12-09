package kit_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// hostOf is the host:port of a test server, as credentials.yaml names it.
func hostOf(t *testing.T, base string) string {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	return u.Host
}

// S1, S2: a keyless host sends the gateway identity alone, refuses to go out
// without one or with a minted token, and still answers capabilities.
func TestKeylessRequest(t *testing.T) {
	var s seen
	srv := s.server(t)
	host := hostOf(t, srv.URL)
	w := &web{mem: &mem{}, base: srv.URL}
	credsFile(t, "hosts:\n  "+host+":\n    keyless: true\n    scopes: ['*']\n")

	t.Run("gateway identity alone", func(t *testing.T) {
		if resp := list(t, w, `,"credential":{"gateway":"fake-gateway"}`); resp.Error != nil {
			t.Fatalf("%+v", resp.Error)
		}
		h := s.hdrs[len(s.hdrs)-1]
		if h.Get("Proxy-Authorization") != "Bearer fake-gateway" {
			t.Fatalf("headers %v", h)
		}
		if _, ok := h["Authorization"]; ok {
			t.Fatalf("a keyless request carried Authorization: %v", h)
		}
	})
	t.Run("no identity", func(t *testing.T) {
		n := len(s.hdrs)
		resp := list(t, w, ``)
		if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || !strings.Contains(resp.Error.Message, host) || !strings.Contains(resp.Error.Message, "gateway identity") {
			t.Fatalf("%+v", resp.Error)
		}
		if len(s.hdrs) != n {
			t.Fatal("a request went out")
		}
	})
	t.Run("a minted token instead", func(t *testing.T) {
		n := len(s.hdrs)
		resp := list(t, w, `,"credential":{"token":"fake-minted"}`)
		if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || !strings.Contains(resp.Error.Message, "keyless") {
			t.Fatalf("%+v", resp.Error)
		}
		if len(s.hdrs) != n {
			t.Fatal("a request went out")
		}
	})
	t.Run("capabilities answers with no identity", func(t *testing.T) {
		n := len(s.hdrs)
		code, resp := serve(t, kit.Tracker(w), `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"capabilities"}`)
		if code != 0 || resp.Error != nil {
			t.Fatalf("code=%d %+v", code, resp.Error)
		}
		if len(s.hdrs) != n {
			t.Fatal("capabilities made a request")
		}
	})
}

// S4: keyless takes a YAML boolean only and no key source.
func TestKeyless(t *testing.T) {
	load := func(t *testing.T, body string) (map[string]kit.Binding, error) {
		t.Helper()
		p := filepath.Join(t.TempDir(), "credentials.yaml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return kit.LoadBindings(p)
	}
	t.Run("true loads", func(t *testing.T) {
		b, err := load(t, "hosts:\n  kaneo.example.test:\n    keyless: true\n    scopes: ['*']\n")
		if err != nil || !b["kaneo.example.test"].Keyless {
			t.Fatalf("%v %+v", err, b)
		}
	})
	for name, body := range map[string]string{
		"quoted yes":     "hosts:\n  kaneo.example.test:\n    keyless: \"yes\"\n    scopes: ['*']\n",
		"bare yes":       "hosts:\n  kaneo.example.test:\n    keyless: yes\n    scopes: ['*']\n",
		"number":         "hosts:\n  kaneo.example.test:\n    keyless: 1\n    scopes: ['*']\n",
		"list":           "hosts:\n  kaneo.example.test:\n    keyless: [true]\n    scopes: ['*']\n",
		"with token_env": "hosts:\n  kaneo.example.test:\n    keyless: true\n    token_env: FAKE\n    scopes: ['*']\n",
		"with command":   "hosts:\n  kaneo.example.test:\n    keyless: true\n    token_command: echo fake\n    scopes: ['*']\n",
		"with email_env": "hosts:\n  kaneo.example.test:\n    keyless: true\n    email_env: FAKE\n    scopes: ['*']\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, body)
			if err == nil || !strings.Contains(err.Error(), "kaneo.example.test") {
				t.Fatalf("want an error naming the host, got %v", err)
			}
		})
	}
}

// S3, S7: a host with no entry still reports "not bound", and a key binding is
// written and resolved exactly as before.
func TestGatewayOnlyUnbound(t *testing.T) {
	var s seen
	srv := s.server(t)
	w := &web{mem: &mem{}, base: srv.URL}
	credsFile(t, "hosts: {}\n")
	resp := list(t, w, `,"credential":{"gateway":"fake-gateway"}`)
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth || !strings.Contains(resp.Error.Message, "is not bound") {
		t.Fatalf("%+v", resp.Error)
	}
	code, caps := serve(t, kit.Tracker(w), `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"capabilities"}`)
	if code != 0 || caps.Error != nil {
		t.Fatalf("capabilities: code=%d %+v", code, caps.Error)
	}
}

func TestBindHostUnchanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "credentials.yaml")
	for _, b := range []kit.Binding{
		{TokenEnv: "FAKE_KEY", Scopes: []string{"proj"}},
		{TokenCommand: "echo fake", Scopes: []string{"proj2"}},
	} {
		if _, err := kit.BindHost(p, "kaneo.example.test", b); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "keyless") {
		t.Fatalf("a key binding gained a keyless key:\n%s", raw)
	}
	// A keyless binding is written, and the same one again changes nothing.
	kp := filepath.Join(t.TempDir(), "credentials.yaml")
	changed, err := kit.BindHost(kp, "kaneo.example.test", kit.Binding{Keyless: true, Scopes: []string{"proj"}})
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	changed, err = kit.BindHost(kp, "kaneo.example.test", kit.Binding{Keyless: true, Scopes: []string{"proj"}})
	if err != nil || changed {
		t.Fatalf("second run changed=%v err=%v", changed, err)
	}
	if _, err := kit.BindHost(kp, "kaneo.example.test", kit.Binding{Keyless: true, TokenEnv: "FAKE", Scopes: []string{"proj"}}); err == nil {
		t.Fatal("keyless with a token source was accepted")
	}
}

// S5: an empty token sets no Authorization header; a token sets it as before.
func TestBearerEmpty(t *testing.T) {
	for _, tc := range []struct {
		token, want string
		has         bool
	}{{"", "", false}, {"fake-key", "Bearer fake-key", true}} {
		r := httptest.NewRequest(http.MethodGet, "http://x.example.test/", nil)
		kit.BearerAuth(r, kit.Creds{Token: tc.token})
		got, ok := r.Header["Authorization"]
		if ok != tc.has || (ok && got[0] != tc.want) {
			t.Fatalf("token %q: %v", tc.token, r.Header)
		}
	}
}
