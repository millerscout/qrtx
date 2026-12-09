package kit_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// basicWeb is web with Basic auth.
type basicWeb struct{ *web }

func (w *basicWeb) Init(json.RawMessage) error {
	c, err := kit.NewClient(w.base, "proj", "qrtx-test", kit.BasicAuth)
	if err != nil {
		return err
	}
	w.client = c
	return nil
}

func keychainOf(m map[string]string) func(string) (string, error) {
	return func(name string) (string, error) {
		if v, ok := m[name]; ok {
			return v, nil
		}
		return "", errors.New("no such item")
	}
}

// S25: core resolves token_keychain with the keychain it passes; a plugin
// (no keychain) refuses it; a missing item names the command that stores it.
func TestResolveCredentials(t *testing.T) {
	credsFile(t, "hosts:\n  h.example.test:\n    token_keychain: fake-item\n    scopes: ['proj']\n")
	c, err := kit.ResolveCredentials("h.example.test", "proj", kit.ResolveOptions{Keychain: keychainOf(map[string]string{"fake-item": "fake-key\n"})})
	if err != nil || c.Token != "fake-key" {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := kit.Credentials("h.example.test", "proj"); err == nil || !strings.Contains(err.Error(), "only qrtx core") {
		t.Fatalf("plugin path: %v", err)
	}
	_, err = kit.ResolveCredentials("h.example.test", "proj", kit.ResolveOptions{Keychain: keychainOf(nil)})
	if err == nil || !strings.Contains(err.Error(), "qrtx tracker secret set fake-item") {
		t.Fatalf("missing item: %v", err)
	}
	if _, err := kit.ResolveCredentials("h.example.test", "other", kit.ResolveOptions{Keychain: keychainOf(map[string]string{"fake-item": "fake-key"})}); err == nil || !strings.Contains(err.Error(), "scopes") {
		t.Fatalf("scope: %v", err)
	}
}

// S32: capabilities runs no token_command and reads no keychain, and a new
// plugin with no envelope token still runs the command on a real call.
func TestCapabilitiesRunsNoCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	var s seen
	srv := s.server(t)
	host := hostOf(t, srv.URL)
	marker := filepath.Join(t.TempDir(), "ran")
	w := &web{mem: &mem{}, base: srv.URL}
	credsFile(t, "hosts:\n  "+host+":\n    token_command: 'touch "+marker+"; echo fake-cmd-key'\n    scopes: ['*']\n")
	code, resp := serve(t, kit.Tracker(w), `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"capabilities"}`)
	if code != 0 || resp.Error != nil {
		t.Fatalf("code=%d %+v", code, resp.Error)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("capabilities ran the token_command")
	}
	if r := list(t, w, ``); r.Error != nil {
		t.Fatalf("%+v", r.Error)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("a real call did not run the token_command")
	}
	if got := s.hdrs[len(s.hdrs)-1].Get("Authorization"); got != "Bearer fake-cmd-key" {
		t.Fatalf("Authorization %q", got)
	}

	credsFile(t, "hosts:\n  "+host+":\n    token_keychain: fake-item\n    scopes: ['*']\n")
	code, resp = serve(t, kit.Tracker(w), `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"capabilities"}`)
	if code != 0 || resp.Error != nil {
		t.Fatalf("keychain host: code=%d %+v", code, resp.Error)
	}
}

// S25: a token from the envelope still gets the email its binding names.
func TestMintedTokenKeepsEmail(t *testing.T) {
	var s seen
	srv := s.server(t)
	host := hostOf(t, srv.URL)
	t.Setenv("FAKE_MAIL", "person@example.test")
	w := &basicWeb{&web{mem: &mem{}, base: srv.URL}}
	credsFile(t, "hosts:\n  "+host+":\n    token_command: 'echo unused'\n    email_env: FAKE_MAIL\n    scopes: ['*']\n")
	_, resp := serve(t, kit.Tracker(w), `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"list_issues","args":{"filter":{}},"credential":{"token":"fake-minted"}}`)
	if resp.Error != nil {
		t.Fatalf("%+v", resp.Error)
	}
	r := &http.Request{Header: s.hdrs[len(s.hdrs)-1]}
	user, pass, ok := r.BasicAuth()
	if !ok || user != "person@example.test" || pass != "fake-minted" {
		t.Fatalf("basic auth %q %q %v (%v)", user, pass, ok, r.Header)
	}
}

// S25: token_keychain loads, excludes the other sources and keyless, and a
// plugin with no envelope token refuses it while one with a token works.
func TestTokenKeychainBinding(t *testing.T) {
	load := func(body string) (map[string]kit.Binding, error) {
		p := filepath.Join(t.TempDir(), "credentials.yaml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return kit.LoadBindings(p)
	}
	b, err := load("hosts:\n  h.example.test:\n    token_keychain: fake-item\n    scopes: ['*']\n")
	if err != nil || b["h.example.test"].TokenKeychain != "fake-item" {
		t.Fatalf("%v %+v", err, b)
	}
	for name, body := range map[string]string{
		"with token_env":     "hosts:\n  h.example.test:\n    token_keychain: x\n    token_env: FAKE\n    scopes: ['*']\n",
		"with token_command": "hosts:\n  h.example.test:\n    token_keychain: x\n    token_command: echo fake\n    scopes: ['*']\n",
		"with keyless":       "hosts:\n  h.example.test:\n    token_keychain: x\n    keyless: true\n    scopes: ['*']\n",
	} {
		if _, err := load(body); err == nil || !strings.Contains(err.Error(), "h.example.test") {
			t.Errorf("%s: want an error naming the host, got %v", name, err)
		}
	}

	var s seen
	srv := s.server(t)
	host := hostOf(t, srv.URL)
	w := &web{mem: &mem{}, base: srv.URL}
	credsFile(t, "hosts:\n  "+host+":\n    token_keychain: fake-item\n    scopes: ['*']\n")
	n := len(s.hdrs)
	if r := list(t, w, ``); r.Error == nil || r.Error.Code != tracker.ErrCodeAuth || !strings.Contains(r.Error.Message, "only qrtx core") || len(s.hdrs) != n {
		t.Fatalf("plugin with no envelope token: %+v", r.Error)
	}
	if r := list(t, w, `,"credential":{"token":"fake-from-core"}`); r.Error != nil {
		t.Fatalf("%+v", r.Error)
	}
	if got := s.hdrs[len(s.hdrs)-1].Get("Authorization"); got != "Bearer fake-from-core" {
		t.Fatalf("Authorization %q", got)
	}
}

// S27: owner, expires and rotated load (also unquoted dates), a bad format is
// refused naming the host, and BindHost keeps them and reports no change.
func TestBindingMetadata(t *testing.T) {
	p := filepath.Join(t.TempDir(), "credentials.yaml")
	write := func(body string) {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("hosts:\n  h.example.test:\n    token_env: FAKE_KEY\n    owner: team-a\n    expires: 2099-01-01\n    rotated: '2026-12-01'\n    scopes: ['*']\n")
	b, err := kit.LoadBindings(p)
	got := b["h.example.test"]
	if err != nil || got.Owner != "team-a" || got.Expires != "2099-01-01" || got.Rotated != "2026-12-01" {
		t.Fatalf("%v %+v", err, got)
	}
	changed, err := kit.BindHost(p, "h.example.test", kit.Binding{TokenEnv: "FAKE_KEY", Scopes: []string{"*"}})
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if _, err := kit.BindHost(p, "h.example.test", kit.Binding{TokenEnv: "FAKE_OTHER", Scopes: []string{"*"}}); err != nil {
		t.Fatal(err)
	}
	b, _ = kit.LoadBindings(p)
	if b["h.example.test"].Expires != "2099-01-01" || b["h.example.test"].Owner != "team-a" {
		t.Fatalf("metadata lost: %+v", b["h.example.test"])
	}
	for name, body := range map[string]string{
		"slashes":     "hosts:\n  h.example.test:\n    token_env: K\n    expires: '01/02/2026'\n    scopes: ['*']\n",
		"number":      "hosts:\n  h.example.test:\n    token_env: K\n    expires: 5\n    scopes: ['*']\n",
		"owner list":  "hosts:\n  h.example.test:\n    token_env: K\n    owner: [a]\n    scopes: ['*']\n",
		"rotated bad": "hosts:\n  h.example.test:\n    token_env: K\n    rotated: yesterday\n    scopes: ['*']\n",
	} {
		write(body)
		if _, err := kit.LoadBindings(p); err == nil || !strings.Contains(err.Error(), "h.example.test") {
			t.Errorf("%s: want an error naming the host, got %v", name, err)
		}
	}
}

// S28: Basic auth with an empty token sets no header.
func TestBasicAuthEmpty(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://x.example.test/", nil)
	kit.BasicAuth(r, kit.Creds{Email: "a@example.test"})
	if _, ok := r.Header["Authorization"]; ok {
		t.Fatalf("header set: %v", r.Header)
	}
	kit.BasicAuth(r, kit.Creds{Email: "a@example.test", Token: "fake-key"})
	if r.Header.Get("Authorization") == "" {
		t.Fatal("no header with a token")
	}
}
