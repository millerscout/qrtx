package qrtx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/providers/kit"
)

func sourceBinding(source, aud string) kit.OIDCBinding {
	return kit.OIDCBinding{Mint: kit.Mint{Source: source, Audience: aud, Token: "id"}, Scopes: []string{"*"}}
}

// S11, S12: the built-in CI sources.
func TestOIDCSource(t *testing.T) {
	good := fakeJWT(map[string]any{"aud": "https://gw.example.com"})

	t.Run("github asks for the binding's audience", func(t *testing.T) {
		var gotAud, gotAuth string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAud, gotAuth = r.URL.Query().Get("audience"), r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(map[string]string{"value": good})
		}))
		defer srv.Close()
		t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", srv.URL+"/token?api-version=2")
		t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "fake-request-token")
		c, err := mintCredential(sourceBinding("github", "https://gw.example.com"), "h", "p")
		if err != nil || c.Token != good {
			t.Fatal(err)
		}
		if gotAud != "https://gw.example.com" || gotAuth != "Bearer fake-request-token" {
			t.Fatalf("audience %q auth %q", gotAud, gotAuth)
		}
	})
	t.Run("github without id-token permission", func(t *testing.T) {
		t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", "")
		t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "")
		_, err := mintCredential(sourceBinding("github", "A"), "h", "p")
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "id-token: write") {
			t.Fatal(err)
		}
	})
	t.Run("github refused request never echoes the request token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusForbidden) }))
		defer srv.Close()
		t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", srv.URL)
		t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "fake-request-token")
		_, err := mintCredential(sourceBinding("github", "A"), "h", "p")
		if err == nil || strings.Contains(err.Error(), "fake-request-token") || !strings.Contains(err.Error(), "403") {
			t.Fatal(err)
		}
	})
	t.Run("google metadata asks for the audience", func(t *testing.T) {
		var gotAud, gotFlavor string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAud, gotFlavor = r.URL.Query().Get("audience"), r.Header.Get("Metadata-Flavor")
			_, _ = w.Write([]byte(good + "\n"))
		}))
		defer srv.Close()
		old := googleMetadataURL
		googleMetadataURL = srv.URL + "/identity"
		defer func() { googleMetadataURL = old }()
		c, err := mintCredential(sourceBinding("google-metadata", "https://gw.example.com"), "h", "p")
		if err != nil || c.Token != good || gotAud != "https://gw.example.com" || gotFlavor != "Google" {
			t.Fatalf("%v aud=%q flavor=%q", err, gotAud, gotFlavor)
		}
	})
	t.Run("google metadata unreachable", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close()
		old := googleMetadataURL
		googleMetadataURL = url + "/identity"
		defer func() { googleMetadataURL = old }()
		_, err := mintCredential(sourceBinding("google-metadata", "A"), "h", "p")
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "unreachable") {
			t.Fatal(err)
		}
	})
	t.Run("audience of a source token is checked", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(fakeJWT(map[string]any{"aud": "other"})))
		}))
		defer srv.Close()
		old := googleMetadataURL
		googleMetadataURL = srv.URL
		defer func() { googleMetadataURL = old }()
		if _, err := mintCredential(sourceBinding("google-metadata", "A"), "h", "p"); err == nil || !strings.Contains(err.Error(), "audience mismatch") {
			t.Fatal(err)
		}
	})
}
