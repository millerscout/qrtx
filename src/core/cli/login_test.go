package cli

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// memKeychain is the fake keychain the login CLI tests use; none touches the
// developer's real keychain.
type memKeychain struct {
	mu  sync.Mutex
	m   map[string]string
	err error
}

func (k *memKeychain) Get(service, user string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return "", k.err
	}
	v, ok := k.m[service+"/"+user]
	if !ok {
		return "", qrtx.ErrLoginNoEntry
	}
	return v, nil
}

func (k *memKeychain) Set(service, user, value string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return k.err
	}
	k.m[service+"/"+user] = value
	return nil
}

func (k *memKeychain) Delete(service, user string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return k.err
	}
	if _, ok := k.m[service+"/"+user]; !ok {
		return qrtx.ErrLoginNoEntry
	}
	delete(k.m, service+"/"+user)
	return nil
}

func (k *memKeychain) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.m)
}

// loginIssuer is a loopback OIDC issuer; revoked counts revocation calls.
type loginIssuer struct {
	srv     *httptest.Server
	mu      sync.Mutex
	nonce   string
	revoked int
}

func newLoginIssuer(t *testing.T) *loginIssuer {
	t.Helper()
	li := &loginIssuer{}
	jwt := func(claims map[string]any) string {
		enc := func(v any) string {
			b, _ := json.Marshal(v)
			return base64.RawURLEncoding.EncodeToString(b)
		}
		return enc(map[string]any{"alg": "none"}) + "." + enc(claims) + ".sig"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": li.srv.URL, "authorization_endpoint": li.srv.URL + "/authorize", "token_endpoint": li.srv.URL + "/token", "revocation_endpoint": li.srv.URL + "/revoke"})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		li.mu.Lock()
		li.nonce = q.Get("nonce")
		li.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=c1&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		li.mu.Lock()
		nonce := li.nonce
		li.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id_token":      jwt(map[string]any{"iss": li.srv.URL, "aud": "cli-client", "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix()}),
			"refresh_token": "cli-refresh-token", "expires_in": 3600,
		})
	})
	mux.HandleFunc("/revoke", func(w http.ResponseWriter, r *http.Request) {
		li.mu.Lock()
		li.revoked++
		li.mu.Unlock()
	})
	li.srv = httptest.NewServer(mux)
	t.Cleanup(li.srv.Close)
	return li
}

func (li *loginIssuer) revokes() int {
	li.mu.Lock()
	defer li.mu.Unlock()
	return li.revoked
}

// loginSetup points the config files at a temp dir, builds the kaneo plugin
// from this tree, and installs the fake keychain and a browser stub that
// follows the authorization URL (or fails the test when disabled).
func loginSetup(t *testing.T) (dir string, kc *memKeychain, li *loginIssuer, browserCalls *int) {
	t.Helper()
	noTerminal(t)
	creds := tempCreds(t)
	dir = filepath.Dir(creds)
	t.Setenv("QRTX_OIDC", filepath.Join(dir, "oidc.yaml"))
	t.Setenv("QRTX_LOGIN", filepath.Join(dir, "login.yaml"))
	bin := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "qrtx-tracker-kaneo"), "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build kaneo plugin: %v\n%s", err, out)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	li = newLoginIssuer(t)
	kc = &memKeychain{m: map[string]string{}}
	calls := 0
	restore := qrtx.SetLoginHooks(kc, func(u string) error {
		calls++
		resp, err := http.Get(u)
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	})
	t.Cleanup(restore)
	return dir, kc, li, &calls
}

func bindFlags(li *loginIssuer, root string) []string {
	return []string{"tracker", "setup", "kaneo", "--url", "https://kaneo.example.com", "--project", "p1",
		"--login-issuer", li.srv.URL, "--login-client-id", "cli-client", "--login-scope", "offline_access", "--yes"}
}

// S18, S11, S12, S22.
func TestTrackerLogin(t *testing.T) {
	dir, kc, li, browserCalls := loginSetup(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds := filepath.Join(dir, "credentials.yaml")
	oidc := filepath.Join(dir, "oidc.yaml")
	if _, err := kit.BindHost(creds, "other.example.com", kit.Binding{TokenEnv: "OTHER_KEY", Scopes: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	credsBefore, _ := os.ReadFile(creds)

	t.Run("S18 setup writes login.yaml only and refuses a literal secret", func(t *testing.T) {
		bad := append(bindFlags(li, root), "--login-client-secret", "hunter2-literal")
		if _, _, err := run(t, bad...); err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Fatalf("literal secret flag: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "login.yaml")); err == nil {
			t.Fatal("login.yaml written after a refused flag")
		}
		out, _, err := run(t, bindFlags(li, root)...)
		if err != nil && !strings.Contains(err.Error(), "check(s) failed") {
			t.Fatalf("setup: %v\n%s", err, out)
		}
		f, lerr := kit.LoadLogin(filepath.Join(dir, "login.yaml"))
		b := f.Hosts["kaneo.example.com"]
		if lerr != nil || b.Issuer != li.srv.URL || b.ClientID != "cli-client" || len(b.LoginScopes) != 1 || b.LoginScopes[0] != "offline_access" {
			t.Fatalf("login.yaml: %+v %v", b, lerr)
		}
		if after, _ := os.ReadFile(creds); string(after) != string(credsBefore) {
			t.Errorf("credentials.yaml changed:\n%s", after)
		}
		if _, err := os.Stat(oidc); err == nil {
			t.Error("oidc.yaml was created")
		}
		if *browserCalls != 0 || kc.count() != 0 {
			t.Error("setup opened a browser or wrote the keychain")
		}
	})

	t.Run("S22 login and logout need no repository", func(t *testing.T) {
		t.Setenv(qrtx.EnvRepo, "")
		t.Chdir(t.TempDir())
		out, _, err := run(t, "tracker", "login", "kaneo.example.com")
		if err != nil || !strings.Contains(out, "logged in to kaneo.example.com") {
			t.Fatalf("login: %q %v", out, err)
		}
		if strings.Contains(out, "cli-refresh-token") {
			t.Fatalf("a token was printed: %q", out)
		}
		if kc.count() != 1 || *browserCalls != 1 {
			t.Fatalf("keychain %d, browser %d", kc.count(), *browserCalls)
		}
		// S11: logout removes the entry and calls the revocation endpoint.
		out, _, err = run(t, "tracker", "logout", "kaneo.example.com")
		if err != nil || !strings.Contains(out, "logged out of kaneo.example.com") || kc.count() != 0 || li.revokes() != 1 {
			t.Fatalf("logout: %q %v keychain %d revokes %d", out, err, kc.count(), li.revokes())
		}
		// Nothing stored: exit 0 and say so.
		out, _, err = run(t, "tracker", "logout", "kaneo.example.com")
		if err != nil || !strings.Contains(out, "nothing stored") || li.revokes() != 1 {
			t.Fatalf("second logout: %q %v", out, err)
		}
	})

	t.Run("S11 the next call fails with the login hint", func(t *testing.T) {
		out, errOut, err := run(t, "tracker", "check")
		if err == nil || !strings.Contains(out+errOut+err.Error(), "qrtx tracker login kaneo.example.com") {
			t.Fatalf("check after logout: %v\n%s%s", err, out, errOut)
		}
	})

	t.Run("S12 no keychain refuses before any browser or file", func(t *testing.T) {
		before := *browserCalls
		kc.mu.Lock()
		kc.err = qrtx.ErrLoginKeychainUnavailable
		kc.mu.Unlock()
		defer func() { kc.mu.Lock(); kc.err = nil; kc.mu.Unlock() }()
		entries, _ := os.ReadDir(dir)
		_, _, err := run(t, "tracker", "login", "kaneo.example.com")
		if err == nil || !strings.Contains(err.Error(), "helper") || !strings.Contains(err.Error(), "source") {
			t.Fatalf("%v", err)
		}
		after, _ := os.ReadDir(dir)
		if *browserCalls != before || len(after) != len(entries) {
			t.Fatalf("browser opened or files written: %d files before, %d after", len(entries), len(after))
		}
	})

	t.Run("an unbound host is refused", func(t *testing.T) {
		if _, _, err := run(t, "tracker", "login", "nowhere.example.com"); err == nil || !strings.Contains(err.Error(), "no binding") {
			t.Fatalf("%v", err)
		}
		if _, _, err := run(t, "tracker", "login"); err == nil {
			t.Fatal("login without a host accepted")
		}
	})
}

// S10: --login-as gateway is written (and reported as a change on a bearer
// host); bearer or no flag leaves no `as` key; an invalid value is refused
// before anything is written; oidc.yaml and credentials.yaml stay untouched.
func TestSetupLoginAs(t *testing.T) {
	dir, _, li, _ := loginSetup(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	lp := filepath.Join(dir, "login.yaml")
	setup := func(extra ...string) (string, error) {
		out, _, err := run(t, append(bindFlags(li, root), extra...)...)
		if err != nil && strings.Contains(err.Error(), "check(s) failed") {
			err = nil
		}
		return out, err
	}
	creds := filepath.Join(dir, "credentials.yaml")
	if _, err := kit.BindHost(creds, "kaneo.example.com", kit.Binding{TokenEnv: "KANEO_KEY", Scopes: []string{"p1"}}); err != nil {
		t.Fatal(err)
	}
	credsBefore, _ := os.ReadFile(creds)
	defer func() {
		if after, _ := os.ReadFile(creds); string(after) != string(credsBefore) {
			t.Errorf("credentials.yaml changed:\n%s", after)
		}
	}()
	asOf := func() string {
		f, err := kit.LoadLogin(lp)
		if err != nil {
			t.Fatal(err)
		}
		return f.Hosts["kaneo.example.com"].As
	}
	if _, err := setup("--login-as", "both"); err == nil || !strings.Contains(err.Error(), "bearer or gateway") {
		t.Fatalf("invalid --login-as: %v", err)
	}
	if _, err := os.Stat(lp); err == nil {
		t.Fatal("login.yaml written after an invalid --login-as")
	}
	if _, _, err := run(t, "tracker", "setup", "kaneo", "--url", "https://kaneo.example.com", "--project", "p1", "--token-env", "KANEO_KEY", "--login-as", "gateway", "--yes"); err == nil || !strings.Contains(err.Error(), "--login-issuer") {
		t.Fatalf("--login-as without --login-issuer: %v", err)
	}
	if _, err := setup("--login-as", "bearer"); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(lp); strings.Contains(string(raw), "as:") || asOf() != "" {
		t.Fatalf("bearer wrote an as key:\n%s", raw)
	}
	out, err := setup("--login-as", "gateway")
	if err != nil || asOf() != "gateway" || !strings.Contains(out, "updated    "+lp) {
		t.Fatalf("gateway: %v as=%q\n%s", err, asOf(), out)
	}
	if out, err = setup("--login-as", "gateway"); err != nil || !strings.Contains(out, "unchanged  "+lp) {
		t.Fatalf("rerun should be unchanged: %v\n%s", err, out)
	}
	if _, err = setup(); err != nil || asOf() != "" {
		t.Fatalf("no flag: %v as=%q", err, asOf())
	}
	if _, err := os.Stat(filepath.Join(dir, "oidc.yaml")); err == nil {
		t.Error("oidc.yaml was created")
	}
}

// S15: --login-exchange-audience writes the exchange block (reported as a
// change on a host bound without it); no flag leaves no key; an empty audience
// or a resource without an audience is refused before anything is written.
func TestSetupLoginExchange(t *testing.T) {
	dir, _, li, _ := loginSetup(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	lp := filepath.Join(dir, "login.yaml")
	setup := func(extra ...string) (string, error) {
		out, _, err := run(t, append(bindFlags(li, root), extra...)...)
		if err != nil && strings.Contains(err.Error(), "check(s) failed") {
			err = nil
		}
		return out, err
	}
	creds := filepath.Join(dir, "credentials.yaml")
	if _, err := kit.BindHost(creds, "kaneo.example.com", kit.Binding{TokenEnv: "KANEO_KEY", Scopes: []string{"p1"}}); err != nil {
		t.Fatal(err)
	}
	credsBefore, _ := os.ReadFile(creds)
	defer func() {
		if after, _ := os.ReadFile(creds); string(after) != string(credsBefore) {
			t.Errorf("credentials.yaml changed:\n%s", after)
		}
		if _, err := os.Stat(filepath.Join(dir, "oidc.yaml")); err == nil {
			t.Error("oidc.yaml was created")
		}
	}()
	exOf := func() *kit.LoginExchange {
		f, err := kit.LoadLogin(lp)
		if err != nil {
			t.Fatal(err)
		}
		return f.Hosts["kaneo.example.com"].Exchange
	}
	for name, extra := range map[string][]string{
		"empty audience":      {"--login-exchange-audience", ""},
		"resource alone":      {"--login-exchange-resource", "https://gw"},
		"audience flag eaten": {"--login-exchange-audience", "--yes"},
		"with --audience":     {"--audience", "x", "--login-exchange-audience", "gw"},
	} {
		if _, err := setup(extra...); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := os.Stat(lp); err == nil {
			t.Fatalf("%s: login.yaml written", name)
		}
	}
	if _, _, err := run(t, "tracker", "setup", "kaneo", "--url", "https://kaneo.example.com", "--project", "p1", "--token-env", "KANEO_KEY", "--login-exchange-audience", "gw", "--yes"); err == nil || !strings.Contains(err.Error(), "--login-issuer") {
		t.Fatalf("--login-exchange-audience without --login-issuer: %v", err)
	}
	if _, err := setup(); err != nil || exOf() != nil {
		t.Fatalf("no flag: %v %+v", err, exOf())
	}
	if raw, _ := os.ReadFile(lp); strings.Contains(string(raw), "exchange") {
		t.Fatalf("default host has an exchange key:\n%s", raw)
	}
	out, err := setup("--login-exchange-audience", "gw-aud", "--login-exchange-resource", "https://gw.example.com")
	if ex := exOf(); err != nil || ex == nil || ex.Audience != "gw-aud" || ex.Resource != "https://gw.example.com" || !strings.Contains(out, "updated    "+lp) {
		t.Fatalf("exchange: %v %+v\n%s", err, ex, out)
	}
	if out, err = setup("--login-exchange-audience", "gw-aud", "--login-exchange-resource", "https://gw.example.com"); err != nil || !strings.Contains(out, "unchanged  "+lp) {
		t.Fatalf("rerun should be unchanged: %v\n%s", err, out)
	}
	if _, err = setup(); err != nil || exOf() != nil {
		t.Fatalf("flag dropped: %v %+v", err, exOf())
	}
}
