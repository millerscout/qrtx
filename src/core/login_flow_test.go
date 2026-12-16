package qrtx

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// testJWT builds an unsigned JWT; core never verifies the signature (D6).
func testJWT(claims map[string]any) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]any{"alg": "none", "typ": "JWT"}) + "." + enc(claims) + ".sig"
}

// fakeIssuer is an OIDC issuer on a loopback httptest server. Nothing here
// leaves 127.0.0.1.
type fakeIssuer struct {
	srv      *httptest.Server
	clientID string

	mu          sync.Mutex
	authQuery   url.Values
	codeForms   []url.Values
	refreshForm []url.Values
	revokeForms []url.Values
	challenge   string
	inflight    int
	maxInflight int
	// storeSawToken records, per refresh, whether the keychain entry still held a cached token.
	storeSawToken []bool
	storeHost     string
	store         *fakeStore

	// behaviour knobs
	rotate        bool
	refreshErr    string // error code answered to a refresh
	refreshDelay  time.Duration
	hang          chan struct{} // when set, /token waits for it or the client giving up
	stateOverride string
	nonceOverride string
	issClaim      string // overrides the id token iss
	audClaim      string
	discIssuer    string // overrides the issuer the document names
	authEndpoint  string // overrides the authorization endpoint
	tokenEndpoint string
	opaqueAccess  bool
	noRevoke      bool
	noRefresh     bool
	idLife        time.Duration
	rtSeq         int
	currentRT     string
	errDesc       string
	needSecret    string // when set, code and refresh grants must carry this client_secret
	refreshNoRT   bool   // the refresh answer carries no refresh_token
	omitEmail     bool   // the ID token has no email claim
	emailClaim    string // overrides the ID token's email claim

	// token exchange (RFC 8693) knobs
	exchForms  []url.Values
	exchErr    string        // error code answered to an exchange
	exchEcho   bool          // the error description echoes the subject token
	exchOpaque bool          // answer an opaque token
	exchAud    string        // overrides the aud of the exchanged token
	exchLife   time.Duration // 0 = an hour; negative = already expired
	exchSeq    int
	exchDelay  time.Duration
}

func (f *fakeIssuer) exchangeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.exchForms)
}

// exchanged is the token the issuer answers an exchange with.
func (f *fakeIssuer) exchanged(aud string) string {
	if f.exchOpaque {
		return "opaque-exchanged-token"
	}
	if f.exchAud != "" {
		aud = f.exchAud
	}
	life := f.exchLife
	if life == 0 {
		life = time.Hour
	}
	f.mu.Lock()
	f.exchSeq++
	n := f.exchSeq
	f.mu.Unlock()
	return testJWT(map[string]any{"iss": f.srv.URL, "aud": aud, "exp": time.Now().Add(life).Unix(), "jti": n})
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	f := &fakeIssuer{clientID: "client-1", idLife: time.Hour, currentRT: "rt-0"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", f.discovery)
	mux.HandleFunc("/authorize", f.authorize)
	mux.HandleFunc("/token", f.token)
	mux.HandleFunc("/revoke", f.revoke)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeIssuer) binding() kit.LoginBinding {
	return kit.LoginBinding{Issuer: f.srv.URL, ClientID: f.clientID, Scopes: []string{"*"}}
}

func (f *fakeIssuer) discovery(w http.ResponseWriter, r *http.Request) {
	iss := f.srv.URL
	if f.discIssuer != "" {
		iss = f.discIssuer
	}
	doc := map[string]any{"issuer": iss, "authorization_endpoint": f.srv.URL + "/authorize", "token_endpoint": f.srv.URL + "/token"}
	if f.authEndpoint != "" {
		doc["authorization_endpoint"] = f.authEndpoint
	}
	if f.tokenEndpoint != "" {
		doc["token_endpoint"] = f.tokenEndpoint
	}
	if !f.noRevoke {
		doc["revocation_endpoint"] = f.srv.URL + "/revoke"
	}
	_ = json.NewEncoder(w).Encode(doc)
}

// authorize plays the browser's sign-in: it records the request and redirects
// back to the loopback redirect_uri with a code.
func (f *fakeIssuer) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f.mu.Lock()
	f.authQuery = q
	f.challenge = q.Get("code_challenge")
	state := q.Get("state")
	if f.stateOverride != "" {
		state = f.stateOverride
	}
	f.mu.Unlock()
	http.Redirect(w, r, q.Get("redirect_uri")+"?code=code-1&state="+url.QueryEscape(state), http.StatusFound)
}

func (f *fakeIssuer) idToken(nonce string) string {
	iss, aud := f.srv.URL, f.clientID
	if f.issClaim != "" {
		iss = f.issClaim
	}
	if f.audClaim != "" {
		aud = f.audClaim
	}
	claims := map[string]any{"iss": iss, "aud": aud, "sub": "u1", "email": "me@example.com", "exp": time.Now().Add(f.idLife).Unix()}
	if f.omitEmail {
		delete(claims, "email")
	}
	if f.emailClaim != "" {
		claims["email"] = f.emailClaim
	}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	return testJWT(claims)
}

func (f *fakeIssuer) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	form := r.PostForm
	f.mu.Lock()
	f.inflight++
	if f.inflight > f.maxInflight {
		f.maxInflight = f.inflight
	}
	hang, delay := f.hang, f.refreshDelay
	f.mu.Unlock()
	defer func() { f.mu.Lock(); f.inflight--; f.mu.Unlock() }()
	if hang != nil {
		select {
		case <-hang:
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	fail := func(code string) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": code, "error_description": f.errDesc})
	}
	if g := form.Get("grant_type"); f.needSecret != "" && (g == "authorization_code" || g == "refresh_token") && form.Get("client_secret") != f.needSecret {
		// Google answers a desktop client without its secret like this; the
		// description echoes the request, as a careless issuer might.
		f.errDesc = "client_secret is missing or wrong: " + form.Get("client_secret")
		fail("invalid_client")
		return
	}
	switch g := form.Get("grant_type"); g {
	case "authorization_code":
		f.mu.Lock()
		f.codeForms = append(f.codeForms, form)
		nonce := f.authQuery.Get("nonce")
		if f.nonceOverride != "" {
			nonce = f.nonceOverride
		}
		f.mu.Unlock()
		sum := sha256.Sum256([]byte(form.Get("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge || form.Get("code") != "code-1" {
			fail("invalid_grant")
			return
		}
		out := map[string]any{"id_token": f.idToken(nonce), "access_token": f.accessToken(), "expires_in": 3600}
		if !f.noRefresh {
			out["refresh_token"] = f.currentRT
		}
		_ = json.NewEncoder(w).Encode(out)
	case "refresh_token":
		if delay > 0 {
			time.Sleep(delay)
		}
		f.mu.Lock()
		f.refreshForm = append(f.refreshForm, form)
		if f.store != nil {
			f.storeSawToken = append(f.storeSawToken, strings.Contains(f.store.raw(f.storeHost), `"token":`))
		}
		bad := f.refreshErr
		if bad == "" && form.Get("refresh_token") != f.currentRT {
			bad = "invalid_grant"
		}
		var next string
		if bad == "" {
			f.rtSeq++
			if f.rotate {
				f.currentRT = fmt.Sprintf("rt-%d", f.rtSeq)
			}
			next = f.currentRT
		}
		f.mu.Unlock()
		if bad != "" {
			fail(bad)
			return
		}
		ans := map[string]any{"id_token": f.idToken(""), "access_token": f.accessToken(), "refresh_token": next, "expires_in": 3600}
		if f.refreshNoRT {
			delete(ans, "refresh_token") // Google does not rotate: the answer has none
		}
		_ = json.NewEncoder(w).Encode(ans)
	case grantTokenExchange:
		f.mu.Lock()
		f.exchForms = append(f.exchForms, form)
		bad, echo, xd := f.exchErr, f.exchEcho, f.exchDelay
		f.mu.Unlock()
		if xd > 0 {
			time.Sleep(xd)
		}
		if bad != "" {
			if echo {
				f.errDesc = "bad subject " + form.Get("subject_token") + " secret " + form.Get("client_secret")
			}
			fail(bad)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": f.exchanged(form.Get("audience")), "issued_token_type": "urn:ietf:params:oauth:token-type:access_token", "token_type": "Bearer", "expires_in": 3600})
	default:
		fail("unsupported_grant_type")
	}
}

func (f *fakeIssuer) accessToken() string {
	if f.opaqueAccess {
		return "opaque-access-token"
	}
	return testJWT(map[string]any{"iss": f.srv.URL, "aud": "api", "exp": time.Now().Add(time.Hour).Unix()})
}

func (f *fakeIssuer) revoke(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	f.revokeForms = append(f.revokeForms, r.PostForm)
	f.mu.Unlock()
}

func (f *fakeIssuer) refreshCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.refreshForm)
}

// loginEnv points login.yaml, credentials.yaml and oidc.yaml at a temp dir and
// swaps in a fake keychain; the browser defaults to one that fails the test.
func loginEnv(t *testing.T) (dir string, store *fakeStore) {
	t.Helper()
	dir = t.TempDir()
	t.Setenv("QRTX_CREDENTIALS", filepath.Join(dir, "credentials.yaml"))
	t.Setenv("QRTX_LOGIN", filepath.Join(dir, "login.yaml"))
	t.Setenv("QRTX_OIDC", filepath.Join(dir, "oidc.yaml"))
	store = useFakeStore(t)
	oldBrowser, oldCB, oldHTTP := openBrowser, loginCallbackTimeout, loginHTTPTimeout
	openBrowser = func(string) error { t.Error("a browser was opened"); return nil }
	t.Cleanup(func() { openBrowser, loginCallbackTimeout, loginHTTPTimeout = oldBrowser, oldCB, oldHTTP })
	return dir, store
}

// browserVisit is a browser stub that follows the authorization URL, which
// ends at the loopback callback.
func browserVisit(t *testing.T, seen *string) func(string) error {
	return func(u string) error {
		if seen != nil {
			*seen = u
		}
		resp, err := http.Get(u)
		if err != nil {
			return err
		}
		resp.Body.Close()
		return nil
	}
}

func dialFails(t *testing.T, redirect string) bool {
	t.Helper()
	u, _ := url.Parse(redirect)
	c, err := net.DialTimeout("tcp", u.Host, time.Second)
	if err == nil {
		c.Close()
		return false
	}
	return true
}

const testHost = "kaneo.example.com"

// S1
func TestLoginFlowSuccess(t *testing.T) {
	_, store := loginEnv(t)
	iss := newFakeIssuer(t)
	iss.rotate = false
	var authURL string
	openBrowser = browserVisit(t, &authURL)
	var out bytes.Buffer
	if err := RunLogin(testHost, iss.binding(), &out); err != nil {
		t.Fatal(err)
	}
	q := iss.authQuery
	if q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("nonce") == "" || q.Get("response_type") != "code" || q.Get("client_id") != "client-1" {
		t.Fatalf("auth query: %v", q)
	}
	if !strings.Contains(q.Get("scope"), "openid") {
		t.Fatalf("scope: %q", q.Get("scope"))
	}
	redirect := q.Get("redirect_uri")
	if !strings.HasPrefix(redirect, "http://127.0.0.1:") || !strings.HasSuffix(redirect, "/callback") {
		t.Fatalf("redirect_uri: %q", redirect)
	}
	if len(iss.codeForms) != 1 || iss.codeForms[0].Get("code_verifier") == "" || iss.codeForms[0].Get("redirect_uri") != redirect {
		t.Fatalf("code form: %v", iss.codeForms)
	}
	e, err := vaultGet(testHost)
	if err != nil || e.RefreshToken != "rt-0" || e.TokenEndpoint != iss.srv.URL+"/token" || e.RevocationEndpoint == "" || e.Token == "" {
		t.Fatalf("entry %+v, %v", e, err)
	}
	if !strings.Contains(out.String(), "logged in to "+testHost) {
		t.Fatalf("stdout: %q", out.String())
	}
	for _, secret := range []string{"rt-0", e.Token, "code-1", iss.codeForms[0].Get("code_verifier")} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("stdout holds a secret: %q", out.String())
		}
	}
	if !dialFails(t, redirect) {
		t.Fatal("listener still open after login")
	}
	_ = store
}

// S2
func TestLoginFlowStateMismatch(t *testing.T) {
	_, store := loginEnv(t)
	iss := newFakeIssuer(t)
	iss.stateOverride = "evil"
	openBrowser = browserVisit(t, nil)
	var out bytes.Buffer
	err := RunLogin(testHost, iss.binding(), &out)
	if err == nil || !strings.Contains(err.Error(), "state") {
		t.Fatalf("want a state error, got %v", err)
	}
	if store.raw(testHost) != "" || len(iss.codeForms) != 0 {
		t.Fatal("stored or exchanged after a bad state")
	}
	if !dialFails(t, iss.authQuery.Get("redirect_uri")) {
		t.Fatal("listener left open")
	}
}

// S3
func TestLoginFlowBadIDToken(t *testing.T) {
	for name, set := range map[string]func(*fakeIssuer){
		"nonce": func(f *fakeIssuer) { f.nonceOverride = "other" },
		"iss":   func(f *fakeIssuer) { f.issClaim = "https://evil.example.com" },
		"aud":   func(f *fakeIssuer) { f.audClaim = "someone-else" },
	} {
		t.Run(name, func(t *testing.T) {
			_, store := loginEnv(t)
			iss := newFakeIssuer(t)
			set(iss)
			openBrowser = browserVisit(t, nil)
			err := RunLogin(testHost, iss.binding(), &bytes.Buffer{})
			if err == nil {
				t.Fatal("login accepted a bad id token")
			}
			if store.raw(testHost) != "" {
				t.Fatal("stored after a bad id token")
			}
		})
	}
}

// S4
func TestLoginFlowTimeout(t *testing.T) {
	_, store := loginEnv(t)
	iss := newFakeIssuer(t)
	loginCallbackTimeout = 100 * time.Millisecond
	var authURL string
	openBrowser = func(u string) error { authURL = u; return nil } // the person never comes back
	err := RunLogin(testHost, iss.binding(), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no sign-in came back") {
		t.Fatalf("got %v", err)
	}
	u, _ := url.Parse(authURL)
	redirect := u.Query().Get("redirect_uri")
	ru, _ := url.Parse(redirect)
	ln, lerr := net.Listen("tcp4", ru.Host)
	if lerr != nil {
		t.Fatalf("port not free after the timeout: %v", lerr)
	}
	ln.Close()
	if store.raw(testHost) != "" {
		t.Fatal("stored after a timeout")
	}
}

// S5
func TestLoginFlowOneCallback(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	var second string
	openBrowser = func(u string) error {
		if err := browserVisit(t, nil)(u); err != nil {
			return err
		}
		pu, _ := url.Parse(u)
		resp, err := http.Get(pu.Query().Get("redirect_uri") + "?code=evil&state=x")
		if err != nil {
			second = "refused: " + err.Error()
			return nil
		}
		resp.Body.Close()
		second = fmt.Sprintf("status %d", resp.StatusCode)
		return nil
	}
	if err := RunLogin(testHost, iss.binding(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if second == "" || second == "status 200" {
		t.Fatalf("second callback was accepted: %q", second)
	}
	if e, _ := vaultGet(testHost); e.RefreshToken != "rt-0" || len(iss.codeForms) != 1 {
		t.Fatalf("second callback changed the result: %+v %d", e, len(iss.codeForms))
	}
}

// S6
func TestLoginFlowDiscoveryChecks(t *testing.T) {
	t.Run("different issuer", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.discIssuer = "https://evil.example.com"
		err := RunLogin(testHost, iss.binding(), &bytes.Buffer{}) // the default browser fails the test if called
		if err == nil || !strings.Contains(err.Error(), "issuer") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("http endpoint on another host", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.authEndpoint = "http://idp.example.com/authorize"
		if err := RunLogin(testHost, iss.binding(), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "https") {
			t.Fatalf("got %v", err)
		}
		iss.authEndpoint = ""
		iss.tokenEndpoint = "http://idp.example.com/token"
		if err := RunLogin(testHost, iss.binding(), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "https") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("http issuer on a non loopback host", func(t *testing.T) {
		loginEnv(t)
		b := kit.LoginBinding{Issuer: "http://idp.example.com", ClientID: "c", Scopes: []string{"*"}}
		if err := RunLogin(testHost, b, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "https") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("loopback http is accepted", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		openBrowser = browserVisit(t, nil)
		if err := RunLogin(testHost, iss.binding(), &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
	})
}

// S17
func TestLoginFlowBrowserFails(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	done := make(chan struct{})
	openBrowser = func(u string) error {
		go func() { // the person opens the printed address by hand
			defer close(done)
			time.Sleep(50 * time.Millisecond)
			if resp, err := http.Get(u); err == nil {
				resp.Body.Close()
			}
		}()
		return fmt.Errorf("no browser here")
	}
	var out bytes.Buffer
	err := RunLogin(testHost, iss.binding(), &out)
	<-done
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), iss.srv.URL+"/authorize?") {
		t.Fatalf("authorization URL not printed: %q", out.String())
	}
	if _, err := vaultGet(testHost); err != nil {
		t.Fatal("login did not keep waiting and finish")
	}
}

// S19
func TestLoginFlowOpaqueAccessToken(t *testing.T) {
	_, store := loginEnv(t)
	iss := newFakeIssuer(t)
	iss.opaqueAccess = true
	openBrowser = browserVisit(t, nil)
	b := iss.binding()
	b.Token, b.Audience = "access", "api"
	err := RunLogin(testHost, b, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "audience") || !strings.Contains(err.Error(), "cannot be checked") {
		t.Fatalf("got %v", err)
	}
	if store.raw(testHost) != "" {
		t.Fatal("stored an unusable entry")
	}
	if strings.Contains(err.Error(), "opaque-access-token") {
		t.Fatal("error holds the token")
	}
}

// S12 at the flow level: no keychain, no browser, no listener, no file.
func TestLoginFlowNoKeychain(t *testing.T) {
	dir, store := loginEnv(t)
	store.err = ErrLoginKeychainUnavailable
	iss := newFakeIssuer(t)
	err := RunLogin(testHost, iss.binding(), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "helper") || !strings.Contains(err.Error(), "source") {
		t.Fatalf("got %v", err)
	}
	if iss.authQuery != nil {
		t.Fatal("discovery or authorization ran")
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 0 {
		t.Fatalf("files written: %v", ents)
	}
}
