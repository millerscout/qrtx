package qrtx

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

const googleClientJSON = `{"installed":{"client_id":"client-1","client_secret":"GOCSPX-fake-desktop-secret","auth_uri":"https://accounts.google.com/o/oauth2/v2/auth","token_uri":"https://oauth2.googleapis.com/token"}}`
const googleSecret = "GOCSPX-fake-desktop-secret"

// googleFake points googleIssuer at a fake issuer for the test.
func googleFake(t *testing.T, iss *fakeIssuer) {
	t.Helper()
	old := googleIssuer
	googleIssuer = iss.srv.URL
	t.Cleanup(func() { googleIssuer = old })
	iss.needSecret = googleSecret
	iss.refreshNoRT = true
}

func writeClientFile(t *testing.T, body string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

// S1, S2, S3, S19: client_secret_file reads the OAuth client JSON or a
// one-line file, expands ~, names the path and never the contents on a
// failure, warns once on a file looser than 0600, and scrubs the value.
func TestClientSecretFile(t *testing.T) {
	t.Run("client JSON, web JSON, top-level and one line", func(t *testing.T) {
		for name, tc := range map[string]struct{ body, want string }{
			"installed": {googleClientJSON, googleSecret},
			"web":       {`{"web":{"client_secret":"web-secret"}}`, "web-secret"},
			"top":       {`{"client_secret":"top-secret"}`, "top-secret"},
			"line":      {"  one-line-secret \n", "one-line-secret"},
		} {
			got, err := clientSecret("", kit.LoginBinding{ClientSecretFile: writeClientFile(t, tc.body, 0o600)})
			if err != nil || got != tc.want {
				t.Errorf("%s: %q, %v", name, got, err)
			}
		}
	})
	t.Run("a leading ~ is expanded", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		if err := os.WriteFile(filepath.Join(home, "c.json"), []byte(googleClientJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := clientSecret("", kit.LoginBinding{ClientSecretFile: "~/c.json"})
		if err != nil || got != googleSecret {
			t.Fatalf("%q, %v", got, err)
		}
	})
	t.Run("a failure names the path and never the contents", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "nope.json")
		for name, tc := range map[string]struct{ path, want string }{
			"missing":   {missing, "nope.json"},
			"empty":     {writeClientFile(t, "  \n", 0o600), "is empty"},
			"no secret": {writeClientFile(t, `{"installed":{"client_id":"LEAKME"}}`, 0o600), "has no client_secret"},
			"bad json":  {writeClientFile(t, `{LEAKME`, 0o600), "not valid JSON"},
			"many":      {writeClientFile(t, "LEAKME two words", 0o600), "one line"},
		} {
			_, err := clientSecret("", kit.LoginBinding{ClientSecretFile: tc.path})
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "client_secret_file") || strings.Contains(err.Error(), "LEAKME") {
				t.Errorf("%s: %v", name, err)
			}
		}
		if _, err := clientSecret("", kit.LoginBinding{ClientSecretFile: t.TempDir()}); err == nil {
			t.Error("a directory was accepted")
		}
	})
	t.Run("a looser mode warns once and works", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("windows: no Unix modes")
		}
		var buf bytes.Buffer
		old := secretFileWarnOut
		secretFileWarnOut = &buf
		t.Cleanup(func() { secretFileWarnOut = old })
		p := writeClientFile(t, googleClientJSON, 0o644)
		if err := os.Chmod(p, 0o644); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			if got, err := clientSecret("", kit.LoginBinding{ClientSecretFile: p}); err != nil || got != googleSecret {
				t.Fatalf("%q, %v", got, err)
			}
		}
		if n := strings.Count(buf.String(), "warning: client_secret_file"); n != 1 || strings.Contains(buf.String(), googleSecret) {
			t.Fatalf("warnings %d: %q", n, buf.String())
		}
		buf.Reset()
		strict := writeClientFile(t, googleClientJSON, 0o600)
		if _, err := clientSecret("", kit.LoginBinding{ClientSecretFile: strict}); err != nil || buf.Len() != 0 {
			t.Fatalf("0600 warned: %q, %v", buf.String(), err)
		}
	})
	t.Run("a refresh with an unreadable file keeps the login", func(t *testing.T) {
		root, _, iss, store := loginRepo(t, "api_key gateway")
		googleFake(t, iss)
		missing := filepath.Join(t.TempDir(), "gone.json")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway"; b.ClientSecretFile = missing })
		seedLogin(t, iss, "rt-0", -time.Minute)
		err := listOnce(t, root)
		if err == nil || !strings.Contains(err.Error(), "client_secret_file") || !strings.Contains(err.Error(), "gone.json") || !strings.Contains(err.Error(), hint()) {
			t.Fatalf("%v", err)
		}
		if e, gerr := vaultGet(testHost); gerr != nil || e.RefreshToken != "rt-0" {
			t.Fatalf("login lost: %+v, %v", e, gerr)
		}
		_ = store
	})
	t.Run("an issuer that echoes the secret is redacted", func(t *testing.T) {
		_, store := loginEnv(t)
		iss := newFakeIssuer(t)
		googleFake(t, iss)
		iss.needSecret = "a-different-secret" // our secret is refused and echoed
		openBrowser = browserVisit(t, nil)
		b := iss.binding()
		b.ClientSecretFile = writeClientFile(t, googleClientJSON, 0o600)
		err := RunLogin(testHost, b, &bytes.Buffer{})
		if err == nil || strings.Contains(err.Error(), googleSecret) || !strings.Contains(err.Error(), "[redacted]") {
			t.Fatalf("%v", err)
		}
		if raw := store.raw(testHost); strings.Contains(raw, googleSecret) {
			t.Fatal("the keychain holds the secret")
		}
	})
}

// S20: the authorization URL of Google carries access_type=offline and
// prompt=consent and never the offline_access scope; another issuer's URL is
// unchanged; the no-refresh-token error for Google asks to sign in again.
func TestGoogleAuthURL(t *testing.T) {
	d := oidcDiscovery{AuthorizationEndpoint: "https://idp.example.com/authorize"}
	b := kit.LoginBinding{Issuer: "https://idp.example.com", ClientID: "c", LoginScopes: []string{"email"}}
	plain, err := buildAuthURL(d, b, "http://127.0.0.1:1/callback", "s", "n", "ch")
	if err != nil {
		t.Fatal(err)
	}
	pq := mustQuery(t, plain)
	if pq.Get("access_type") != "" || pq.Get("prompt") != "" {
		t.Fatalf("a non-Google URL changed: %s", plain)
	}
	b.Issuer = "https://accounts.google.com"
	b.LoginScopes = []string{"email", "offline_access"} // a binding copied from the generic example
	g, err := buildAuthURL(d, b, "http://127.0.0.1:1/callback", "s", "n", "ch")
	if err != nil {
		t.Fatal(err)
	}
	gq := mustQuery(t, g)
	if gq.Get("access_type") != "offline" || gq.Get("prompt") != "consent" || gq.Get("scope") != "openid email" || strings.Contains(gq.Get("scope"), "offline_access") {
		t.Fatalf("google URL: %s", g)
	}

	_, _ = loginEnv(t)
	iss := newFakeIssuer(t)
	googleFake(t, iss)
	iss.noRefresh = true
	openBrowser = browserVisit(t, nil)
	bb := iss.binding()
	bb.ClientSecretFile = writeClientFile(t, googleClientJSON, 0o600)
	err = RunLogin(testHost, bb, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "consent") || strings.Contains(err.Error(), "add offline_access") {
		t.Fatalf("%v", err)
	}
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

// S21: both spellings of Google's iss pass for the Google issuer; any other
// value, and the bare form for another issuer, are refused.
func TestGoogleIssForms(t *testing.T) {
	tok := func(iss string) string {
		return testJWT(map[string]any{"iss": iss, "aud": "c", "exp": time.Now().Add(time.Hour).Unix()})
	}
	now := time.Now()
	const g = "https://accounts.google.com"
	for _, iss := range []string{g, "accounts.google.com"} {
		if err := checkIDToken(tok(iss), g, "c", "", now); err != nil {
			t.Errorf("iss %q: %v", iss, err)
		}
	}
	if err := checkIDToken(tok("https://evil.example.com"), g, "c", "", now); err == nil {
		t.Error("a third iss passed for Google")
	}
	if err := checkIDToken(tok("accounts.google.com"), "https://idp.example.com", "c", "", now); err == nil {
		t.Error("the bare Google form passed for another issuer")
	}
}

// S4, S5: a Google-shaped fake that insists on the client secret and gives
// no refresh_token on refresh: login with client_secret_file stores the
// login, a mint on an `as: gateway` host puts the ID token in the gateway slot
// and leaves Token empty, and an audience the token lacks fails and caches
// nothing.
func TestGoogleIAPLogin(t *testing.T) {
	readCred := func(t *testing.T, dir string) AdapterCredential {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, "cred-list_issues"))
		var c AdapterCredential
		if err != nil || json.Unmarshal(raw, &c) != nil {
			t.Fatalf("envelope credential %q: %v", raw, err)
		}
		return c
	}
	t.Run("login, then mint into the gateway slot", func(t *testing.T) {
		root, dir, iss, store := loginRepo(t, "api_key gateway")
		googleFake(t, iss)
		iss.idLife = time.Minute // inside the refresh margin, so the mint refreshes
		cf := writeClientFile(t, googleClientJSON, 0o600)
		rebindLogin(t, iss, func(b *kit.LoginBinding) {
			b.As, b.ClientSecretFile, b.LoginScopes = "gateway", cf, []string{"email"}
		})
		var authURL string
		openBrowser = browserVisit(t, &authURL)
		b, _, _, err := loginBindingForTest(t)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := RunLogin(testHost, b, &out); err != nil {
			t.Fatal(err)
		}
		if mustQuery(t, authURL).Get("access_type") != "offline" {
			t.Fatalf("auth URL: %s", authURL)
		}
		if len(iss.codeForms) != 1 || iss.codeForms[0].Get("client_secret") != googleSecret {
			t.Fatalf("code form: %v", iss.codeForms)
		}
		iss.idLife = time.Hour
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		c := readCred(t, dir)
		if c.Gateway == "" || c.Token != "" {
			t.Fatalf("credential %+v", c)
		}
		if iss.refreshCount() == 0 {
			t.Fatal("no refresh ran, so the file secret was not exercised")
		}
		for _, f := range iss.refreshForm {
			if f.Get("client_secret") != googleSecret {
				t.Fatalf("refresh form: %v", f)
			}
		}
		if e, err := vaultGet(testHost); err != nil || e.RefreshToken != "rt-0" {
			t.Fatalf("entry %+v, %v", e, err)
		}
		if strings.Contains(store.raw(testHost), googleSecret) || strings.Contains(out.String(), googleSecret) {
			t.Fatal("the secret leaked")
		}
	})
	t.Run("a token without the audience fails and caches nothing", func(t *testing.T) {
		root, _, iss, _ := loginRepo(t, "api_key gateway")
		googleFake(t, iss)
		cf := writeClientFile(t, googleClientJSON, 0o600)
		rebindLogin(t, iss, func(b *kit.LoginBinding) {
			b.As, b.ClientSecretFile, b.Audience = "gateway", cf, "someone-else.apps.googleusercontent.com"
		})
		seed := seedLogin(t, iss, "rt-0", -time.Minute)
		err := listOnce(t, root)
		if err == nil || !strings.Contains(err.Error(), "audience mismatch") {
			t.Fatalf("%v", err)
		}
		if e, gerr := vaultGet(testHost); gerr != nil || e.Token != seed.Token {
			t.Fatalf("a mismatched token was cached: %+v, %v", e, gerr)
		}
	})
}

// S22: Google does not rotate; a refresh answer with no refresh_token keeps
// the stored one, and the next refresh still works.
func TestGoogleRefreshNoRotation(t *testing.T) {
	root, _, iss, _ := loginRepo(t, "api_key gateway")
	googleFake(t, iss)
	cf := writeClientFile(t, googleClientJSON, 0o600)
	rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As, b.ClientSecretFile = "gateway", cf })
	seedLogin(t, iss, "rt-0", -time.Minute)
	for i := 0; i < 2; i++ {
		if err := listOnce(t, root); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if e, err := vaultGet(testHost); err != nil || e.RefreshToken != "rt-0" {
			t.Fatalf("run %d: entry %+v, %v", i, e, err)
		}
		resetTokenCache(t)
		// expire the cached token so the next run refreshes again
		e, _ := vaultGet(testHost)
		e.Token, e.Exp = "", 0
		if err := vaultPut(testHost, e); err != nil {
			t.Fatal(err)
		}
	}
	if iss.refreshCount() != 2 {
		t.Fatalf("%d refreshes, want 2", iss.refreshCount())
	}
}

// loginBindingForTest reads the binding the test wrote to login.yaml.
func loginBindingForTest(t *testing.T) (kit.LoginBinding, string, bool, error) {
	t.Helper()
	f, err := kit.LoadLogin(os.Getenv("QRTX_LOGIN"))
	if err != nil {
		return kit.LoginBinding{}, "", false, err
	}
	b, ok := f.Hosts[testHost]
	return b, os.Getenv("QRTX_LOGIN"), ok, nil
}
