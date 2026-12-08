package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/api/idtoken"
)

const (
	testAudience = "/projects/0/locations/test/services/fake"
	testKey      = "fake-shared-key-123456"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// iap is a fake Google IAP: it signs assertions and serves the key set the
// validator fetches, through a client whose transport rewrites the IAP key URL
// to a local server.
type iap struct {
	key    *ecdsa.PrivateKey
	other  *ecdsa.PrivateKey
	srv    *httptest.Server
	down   bool
	mu     sync.Mutex
	client *http.Client
}

func newIAP(t *testing.T) *iap {
	t.Helper()
	f := &iap{}
	f.key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	f.other, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		down := f.down
		f.mu.Unlock()
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		x, y := f.key.PublicKey.X.FillBytes(make([]byte, 32)), f.key.PublicKey.Y.FillBytes(make([]byte, 32))
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "kid": "k1", "x": b64(x), "y": b64(y),
		}}})
	}))
	t.Cleanup(f.srv.Close)
	target, _ := url.Parse(f.srv.URL)
	f.client = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.URL.Scheme, r.URL.Host = target.Scheme, target.Host
		return http.DefaultTransport.RoundTrip(r)
	})}
	return f
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (f *iap) setDown(v bool) { f.mu.Lock(); f.down = v; f.mu.Unlock() }

func (f *iap) validator(t *testing.T) *idtoken.Validator {
	t.Helper()
	v, err := idtoken.NewValidator(context.Background(), idtoken.WithHTTPClient(f.client))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// claims is a valid payload; a test overrides what it breaks.
func claims(over map[string]any) map[string]any {
	c := map[string]any{
		"iss": iapIssuer, "aud": testAudience, "email": "ana@example.com",
		"iat": time.Now().Unix(), "exp": time.Now().Add(10 * time.Minute).Unix(),
	}
	for k, v := range over {
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
	}
	return c
}

// sign makes a token; alg and key are the fault knobs.
func (f *iap) sign(c map[string]any, alg string, key *ecdsa.PrivateKey) string {
	h, _ := json.Marshal(map[string]string{"alg": alg, "kid": "k1", "typ": "JWT"})
	p, _ := json.Marshal(c)
	in := b64(h) + "." + b64(p)
	sum := sha256.Sum256([]byte(in))
	r, s, _ := ecdsa.Sign(rand.Reader, key, sum[:])
	sig := append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	return in + "." + b64(sig)
}

func (f *iap) token(over map[string]any) string { return f.sign(claims(over), "ES256", f.key) }

// upstream is a fake Kaneo that records what the proxy sent.
type upstream struct {
	srv   *httptest.Server
	mu    sync.Mutex
	calls []*http.Request
	body  []string
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	u := &upstream{}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		u.mu.Lock()
		u.calls, u.body = append(u.calls, r), append(u.body, string(b))
		u.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) count() int { u.mu.Lock(); defer u.mu.Unlock(); return len(u.calls) }

func (u *upstream) last() *http.Request {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.calls) == 0 {
		return nil
	}
	return u.calls[len(u.calls)-1]
}

type rig struct {
	t    *testing.T
	iap  *iap
	up   *upstream
	h    *proxy
	logs *bytes.Buffer
	keyf string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, iap: newIAP(t), up: newUpstream(t), logs: &bytes.Buffer{}}
	r.keyf = filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(r.keyf, []byte(testKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(r.up.srv.URL)
	r.h = newProxy(r.iap.validator(t), testAudience, parseAllowlist("ana@example.com\n# note\n@corp.example.com\n"),
		func() (string, error) { b, err := os.ReadFile(r.keyf); return strings.TrimSpace(string(b)), err },
		"/healthz", u, log.New(r.logs, "", 0))
	return r
}

// do sends one request through the proxy and returns the answer and its body.
func (r *rig) do(method, target, body string, hdr map[string]string) (*http.Response, string) {
	r.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.h.ServeHTTP(rec, req)
	res := rec.Result()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func signed(tok string, more ...string) map[string]string {
	h := map[string]string{assertionHeader: tok}
	for i := 0; i+1 < len(more); i += 2 {
		h[more[i]] = more[i+1]
	}
	return h
}

func wantRefusal(t *testing.T, res *http.Response, body string, status int) {
	t.Helper()
	if res.StatusCode != status {
		t.Fatalf("status %d, want %d (%s)", res.StatusCode, status, body)
	}
	var m map[string]string
	if json.Unmarshal([]byte(body), &m) != nil || !strings.HasPrefix(m["message"], "kaneo proxy:") {
		t.Fatalf("refusal body %q is not the proxy's JSON message", body)
	}
}

// S8: the key is added, and the rest of the request is untouched.
func TestProxyInjectsKey(t *testing.T) {
	r := newRig(t)
	res, _ := r.do("POST", "/api/task/p1?x=1&y=2", `{"title":"t"}`, signed(r.iap.token(nil), "Proxy-Authorization", "Bearer gw", "Content-Type", "application/json"))
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	got := r.up.last()
	if got.Header.Get("Authorization") != "Bearer "+testKey || got.Header.Get("Proxy-Authorization") != "" {
		t.Fatalf("headers: %v", got.Header)
	}
	if got.Method != "POST" || got.URL.Path != "/api/task/p1" || got.URL.RawQuery != "x=1&y=2" || r.up.body[0] != `{"title":"t"}` {
		t.Fatalf("request changed: %s %s?%s %q", got.Method, got.URL.Path, got.URL.RawQuery, r.up.body[0])
	}
	if got.Header.Get(assertionHeader) != "" {
		t.Error("the signed assertion was passed to Kaneo")
	}
}

// S9: an empty Bearer counts as no credential.
func TestEmptyBearerIsAbsent(t *testing.T) {
	r := newRig(t)
	for _, v := range []string{"Bearer ", "Bearer", "  "} {
		r.do("GET", "/api/project/p1", "", signed(r.iap.token(nil), "Authorization", v))
		if got := r.up.last().Header.Get("Authorization"); got != "Bearer "+testKey {
			t.Fatalf("Authorization %q became %q", v, got)
		}
	}
}

type panicker struct{}

func (panicker) Validate(context.Context, string, string) (*idtoken.Payload, error) {
	panic("slice bounds out of range")
}

// S10: nothing without a valid assertion gets through, whatever else it holds.
func TestBadAssertion(t *testing.T) {
	r := newRig(t)
	good := r.iap.token(nil)
	parts := strings.Split(good, ".")
	short := parts[0] + "." + parts[1] + "." + b64(make([]byte, 10))
	cases := map[string]string{
		"missing":      "",
		"not a jwt":    "abc",
		"forged":       r.iap.sign(claims(nil), "ES256", r.iap.other),
		"short sig":    short,
		"wrong alg":    r.iap.sign(claims(nil), "RS256", r.iap.key),
		"alg none":     r.iap.sign(claims(nil), "none", r.iap.key),
		"expired":      r.iap.token(map[string]any{"exp": time.Now().Add(-time.Minute).Unix()}),
		"wrong aud":    r.iap.token(map[string]any{"aud": "/projects/1/other"}),
		"wrong iss":    r.iap.token(map[string]any{"iss": "https://accounts.google.com"}),
		"tampered":     parts[0] + "." + b64([]byte(`{"iss":"`+iapIssuer+`","aud":"`+testAudience+`","email":"ana@example.com","exp":99999999999}`)) + "." + parts[2],
		"garbage sig":  parts[0] + "." + parts[1] + ".!!!",
		"empty header": ".." + parts[2],
	}
	for name, tok := range cases {
		for _, own := range []map[string]string{nil, {"Authorization": "Bearer mine"}} {
			h := map[string]string{}
			if tok != "" {
				h[assertionHeader] = tok
			}
			for k, v := range own {
				h[k] = v
			}
			res, body := r.do("GET", "/api/project/p1", "", h)
			wantRefusal(t, res, body, 401)
			if r.up.count() != 0 {
				t.Fatalf("%s: the upstream was called", name)
			}
		}
	}
	// A panic inside the validator is an invalid assertion.
	u, _ := url.Parse(r.up.srv.URL)
	p := newProxy(panicker{}, testAudience, parseAllowlist("ana@example.com"), func() (string, error) { return testKey, nil }, "/healthz", u, log.New(io.Discard, "", 0))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/project/p1", nil)
	req.Header.Set(assertionHeader, good)
	p.ServeHTTP(rec, req)
	if rec.Code != 401 || r.up.count() != 0 {
		t.Fatalf("panic: status %d, upstream calls %d", rec.Code, r.up.count())
	}
}

// S11: who is let in.
func TestAllowlist(t *testing.T) {
	r := newRig(t)
	ok := func(email string) bool {
		res, _ := r.do("GET", "/api/project/p1", "", signed(r.iap.token(map[string]any{"email": email})))
		return res.StatusCode == 200
	}
	for email, want := range map[string]bool{
		"ana@example.com": true, "ANA@Example.com": true, "bo@corp.example.com": true,
		"bo@evil-corp.example.com": false, "x@sub.corp.example.com": false, "bo@example.com": false,
		"corp.example.com": false,
	} {
		if got := ok(email); got != want {
			t.Errorf("%s admitted=%v, want %v", email, got, want)
		}
	}
	for name, v := range map[string]any{"missing": nil, "number": 7, "empty": ""} {
		before := r.up.count()
		res, body := r.do("GET", "/api/project/p1", "", signed(r.iap.token(map[string]any{"email": v})))
		if v == nil {
			res, body = r.do("GET", "/api/project/p1", "", signed(r.iap.token(map[string]any{"email": nil})))
		}
		if res.StatusCode != 403 {
			t.Errorf("%s email: status %d (%s)", name, res.StatusCode, body)
		}
		if r.up.count() != before {
			t.Errorf("%s email reached the upstream", name)
		}
	}
	res, body := r.do("GET", "/api/project/p1", "", signed(r.iap.token(map[string]any{"email": "eve@elsewhere.test"})))
	wantRefusal(t, res, body, 403)
}

// S12: a missing setting stops the start and names itself.
func TestStartupRefuses(t *testing.T) {
	dir := t.TempDir()
	allow := filepath.Join(dir, "allow")
	empty := filepath.Join(dir, "empty")
	key := filepath.Join(dir, "key")
	os.WriteFile(allow, []byte("ana@example.com\n"), 0o600)
	os.WriteFile(empty, []byte("# only a note\n"), 0o600)
	os.WriteFile(key, []byte(testKey), 0o600)
	env := func(k string) string {
		if k == "FAKE_KEY" {
			return testKey
		}
		return ""
	}
	full := []string{"--audience", testAudience, "--upstream", "http://127.0.0.1:1", "--allow-file", allow, "--key-file", key}
	without := func(flag string) []string {
		var out []string
		for i := 0; i < len(full); i += 2 {
			if full[i] != flag {
				out = append(out, full[i], full[i+1])
			}
		}
		return out
	}
	if _, err := parseSettings(full, env, io.Discard); err != nil {
		t.Fatalf("a full set was refused: %v", err)
	}
	if _, err := parseSettings(append(without("--key-file"), "--key-env", "FAKE_KEY"), env, io.Discard); err != nil {
		t.Fatalf("--key-env: %v", err)
	}
	cases := map[string]struct {
		args []string
		want string
	}{
		"audience":   {without("--audience"), "--audience"},
		"upstream":   {without("--upstream"), "--upstream"},
		"allow":      {without("--allow-file"), "--allow-file"},
		"empty list": {append(without("--allow-file"), "--allow-file", empty), "--allow-file"},
		"no list":    {append(without("--allow-file"), "--allow-file", filepath.Join(dir, "none")), "--allow-file"},
		"no key":     {without("--key-file"), "--key-file"},
		"two keys":   {append(append([]string{}, full...), "--key-env", "FAKE_KEY"), "exactly one"},
		"empty env":  {append(without("--key-file"), "--key-env", "UNSET"), "--key-env"},
		"bad url":    {append(without("--upstream"), "--upstream", "ftp://x"), "--upstream"},
	}
	for name, c := range cases {
		_, err := parseSettings(c.args, env, io.Discard)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want it to name %q", name, err, c.want)
			continue
		}
		if strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), dir) {
			t.Errorf("%s: error shows a secret or a path: %v", name, err)
		}
	}
}

// S13: what the shared key may reach.
func TestInjectionTable(t *testing.T) {
	r := newRig(t)
	tok := r.iap.token(nil)
	forbidden := [][2]string{
		{"GET", "/api/auth/api-key"}, {"POST", "/api/auth/api-key/create"}, {"DELETE", "/api/auth/api-key/x"},
		{"GET", "/api/workspace-user/w1"}, {"POST", "/api/workspace/w1/invite"}, {"GET", "/api/billing/portal"},
		{"DELETE", "/api/task/t1"}, {"DELETE", "/api/project/p1"}, {"POST", "/api/column/p1"}, {"PATCH", "/api/task/t1"},
		{"PUT", "/api/task/column/t1"}, {"PUT", "/api/task/project/t1"}, {"PUT", "/api/task/title"},
		{"GET", "/"}, {"GET", "/api"}, {"GET", "/api/task"}, {"GET", "/api/task/t1/extra"},
		{"GET", "/api/task/../auth/api-key"}, {"GET", "/api/task/%2e%2e/auth"}, {"GET", "/api/task/a%2Fb"},
		{"GET", "//api/project/p1"}, {"GET", "/api/project/p%201"},
	}
	for _, f := range forbidden {
		res, body := r.do(f[0], f[1], "", signed(tok))
		if res.StatusCode != 403 && res.StatusCode != 404 {
			t.Errorf("%s %s: status %d", f[0], f[1], res.StatusCode)
		} else if res.StatusCode == 403 {
			wantRefusal(t, res, body, 403)
		}
	}
	if r.up.count() != 0 {
		t.Fatalf("%d forbidden requests reached the upstream", r.up.count())
	}
	for _, f := range []string{"title", "description", "priority", "status", "assignee"} {
		if res, _ := r.do("PUT", "/api/task/"+f+"/t1?x=/api/auth/api-key", "{}", signed(tok)); res.StatusCode != 200 {
			t.Errorf("PUT /api/task/%s/t1: status %d", f, res.StatusCode)
		}
	}
}

// S14: a request with its own credential keeps it and gets no key.
func TestOwnCredentialPassesThrough(t *testing.T) {
	r := newRig(t)
	tok := r.iap.token(nil)
	for _, h := range []map[string]string{
		{"Authorization": "Bearer mine"}, {"X-Api-Key": "mine"}, {"Cookie": "session=mine"},
	} {
		hdr := signed(tok)
		for k, v := range h {
			hdr[k] = v
		}
		// Even a path off the injection list passes: the key is not involved.
		res, _ := r.do("GET", "/api/auth/get-session", "", hdr)
		if res.StatusCode != 200 {
			t.Fatalf("%v: status %d", h, res.StatusCode)
		}
		got := r.up.last()
		for k, v := range h {
			if got.Header.Get(k) != v {
				t.Errorf("%s changed to %q", k, got.Header.Get(k))
			}
		}
		if strings.Contains(got.Header.Get("Authorization"), testKey) {
			t.Error("the shared key was added to a request that had its own credential")
		}
	}
}

// A repeated header cannot hide a real credential behind an empty first one.
func TestRepeatedHeaders(t *testing.T) {
	r := newRig(t)
	req := httptest.NewRequest("GET", "/api/project/p1", nil)
	req.Header.Set(assertionHeader, r.iap.token(nil))
	req.Header.Add("Authorization", "Bearer ")
	req.Header.Add("Authorization", "Bearer mine")
	req.Header.Add("Cookie", "")
	req.Header.Add("Cookie", "session=mine")
	r.h.ServeHTTP(httptest.NewRecorder(), req)
	got := r.up.last()
	if v := got.Header.Values("Authorization"); len(v) != 2 || v[1] != "Bearer mine" {
		t.Fatalf("Authorization values %q", v)
	}
	for _, v := range got.Header.Values("Authorization") {
		if strings.Contains(v, testKey) {
			t.Fatal("the shared key was added next to the person's own key")
		}
	}
}

// S17: only the health path needs no assertion.
func TestHealth(t *testing.T) {
	r := newRig(t)
	res, body := r.do("GET", "/healthz", "", nil)
	if res.StatusCode != 200 || strings.Contains(body, testKey) || r.up.count() != 0 {
		t.Fatalf("health: %d %q, upstream calls %d", res.StatusCode, body, r.up.count())
	}
	res, body = r.do("GET", "/healthz/x", "", nil)
	wantRefusal(t, res, body, 401)
	res, body = r.do("GET", "/api/project/p1", "", nil)
	wantRefusal(t, res, body, 401)
}

// S18: no keys means no entry; a dead upstream is a 502.
func TestKeySetAndUpstreamDown(t *testing.T) {
	r := newRig(t)
	r.iap.setDown(true)
	res, body := r.do("GET", "/api/project/p1", "", signed(r.iap.token(nil)))
	wantRefusal(t, res, body, 401)
	if r.up.count() != 0 {
		t.Fatal("a request passed with no key set")
	}
	r.iap.setDown(false)
	r.up.srv.Close()
	res, body = r.do("GET", "/api/project/p1", "", signed(r.iap.token(nil)))
	wantRefusal(t, res, body, 502)
	if strings.Contains(body, testKey) {
		t.Fatal("502 body holds the key")
	}
	r.keyf = filepath.Join(t.TempDir(), "missing")
	res, body = r.do("GET", "/api/project/p1", "", signed(r.iap.token(nil)))
	wantRefusal(t, res, body, 502)
}

// A rotated key file is used by the next request, with no restart.
func TestKeyFileIsReadEachRequest(t *testing.T) {
	r := newRig(t)
	r.do("GET", "/api/project/p1", "", signed(r.iap.token(nil)))
	os.WriteFile(r.keyf, []byte("fake-rotated-key-654321\n"), 0o600)
	r.do("GET", "/api/project/p1", "", signed(r.iap.token(nil)))
	if got := r.up.last().Header.Get("Authorization"); got != "Bearer fake-rotated-key-654321" {
		t.Fatalf("Authorization %q after rotation", got)
	}
}

// S16: logs and bodies hold neither the key nor the assertion.
func TestNoSecretsInLogsOrBodies(t *testing.T) {
	r := newRig(t)
	good := r.iap.token(nil)
	var bodies []string
	send := func(method, target string, h map[string]string) {
		res, b := r.do(method, target, "", h)
		_ = res
		bodies = append(bodies, b)
	}
	send("GET", "/api/project/p1?token="+testKey, signed(good))
	send("GET", "/api/project/p1", nil)
	send("GET", "/api/project/p1", signed("bad."+good))
	send("GET", "/api/project/p1", signed(r.iap.token(map[string]any{"email": "eve@x.test"})))
	send("GET", "/api/auth/api-key", signed(good))
	r.up.srv.Close()
	send("GET", "/api/project/p1", signed(good))
	all := r.logs.String() + strings.Join(bodies, "\n")
	for _, secret := range []string{testKey, good, strings.Split(good, ".")[2]} {
		if strings.Contains(all, secret) {
			t.Fatalf("a secret appears in logs or bodies: %.12s…", secret)
		}
	}
	lines := strings.Split(strings.TrimSpace(r.logs.String()), "\n")
	if len(lines) != 6 {
		t.Fatalf("%d log lines, want 6:\n%s", len(lines), r.logs.String())
	}
	if want := `"ana@example.com" GET "/api/project/p1" 200`; lines[0] != want {
		t.Errorf("first line %q, want %q", lines[0], want)
	}
	if want := `"eve@x.test" GET "/api/project/p1" 403`; lines[3] != want {
		t.Errorf("fourth line %q, want %q", lines[3], want)
	}
	if want := `"-" GET "/api/project/p1" 401`; lines[1] != want {
		t.Errorf("second line %q, want %q", lines[1], want)
	}
}
