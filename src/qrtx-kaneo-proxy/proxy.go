package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"regexp"
	"strings"

	"google.golang.org/api/idtoken"
)

const (
	assertionHeader = "X-Goog-IAP-JWT-Assertion"
	iapIssuer       = "https://cloud.google.com/iap"
	// es256SigLen is the size of an ES256 signature (r and s, 32 bytes each).
	es256SigLen = 64
)

// verifier checks a signed IAP assertion; *idtoken.Validator satisfies it.
type verifier interface {
	Validate(ctx context.Context, idToken, audience string) (*idtoken.Payload, error)
}

// proxy verifies the IAP assertion of each request, checks the caller against
// an allowlist, and adds the shared Kaneo key to a request that has none, but
// only for a method and path the Kaneo plugin uses (D5, D9).
type proxy struct {
	verify   verifier
	audience string
	allow    *allowlist
	key      func() (string, error)
	health   string
	upstream *httputil.ReverseProxy
	logf     func(format string, args ...any)
}

func newProxy(v verifier, audience string, allow *allowlist, key func() (string, error), health string, upstream *url.URL, logger *log.Logger) *proxy {
	p := &proxy{verify: v, audience: audience, allow: allow, key: key, health: health, logf: logger.Printf}
	rp := httputil.NewSingleHostReverseProxy(upstream)
	rp.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
		refuse(w, http.StatusBadGateway, "the proxy could not reach Kaneo")
	}
	p.upstream = rp
	return p
}

// refuse answers with a JSON message that says who refused (D9): the Kaneo
// plugin words every 403 as a key refusal, so the proxy names itself.
func refuse(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "kaneo proxy: " + msg})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == p.health {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
		return
	}
	rec := &recorder{ResponseWriter: w}
	email := "-"
	defer func() {
		// One line per request: who, what and the answer, never a credential
		// or a query string (Q12).
		p.logf("%q %s %q %d", email, r.Method, r.URL.Path, rec.status)
	}()

	who, err := p.identify(r)
	if err != nil {
		refuse(rec, http.StatusUnauthorized, "no valid Google IAP identity on this request")
		return
	}
	if who != "" {
		email = who
	}
	// A valid assertion with no usable email claim is not on the list (S11).
	if who == "" || !p.allow.has(who) {
		refuse(rec, http.StatusForbidden, "this Google account is not on the proxy allowlist")
		return
	}

	// The assertion is for this proxy only, and is not passed to Kaneo.
	r.Header.Del(assertionHeader)
	if hasOwnCredential(r) {
		p.upstream.ServeHTTP(rec, r)
		return
	}
	if !injectable(r) {
		refuse(rec, http.StatusForbidden, "this method and path are not served with the shared key; use your own Kaneo key")
		return
	}
	key, err := p.key()
	if err != nil || key == "" {
		refuse(rec, http.StatusBadGateway, "the proxy has no key to send")
		return
	}
	r.Header.Del("Proxy-Authorization")
	r.Header.Set("Authorization", "Bearer "+key)
	p.upstream.ServeHTTP(rec, r)
}

// identify checks the assertion and returns the signed-in email. Any failure,
// including a panic inside the validator, is an error (Q7).
func (p *proxy) identify(r *http.Request) (email string, err error) {
	defer func() {
		if recover() != nil {
			email, err = "", fmt.Errorf("assertion could not be checked")
		}
	}()
	token := r.Header.Get(assertionHeader)
	if token == "" {
		return "", fmt.Errorf("no assertion")
	}
	if err := checkShape(token); err != nil {
		return "", err
	}
	pl, err := p.verify.Validate(r.Context(), token, p.audience)
	if err != nil {
		return "", err
	}
	if pl.Issuer != iapIssuer {
		return "", fmt.Errorf("wrong issuer")
	}
	email, _ = pl.Claims["email"].(string)
	return email, nil
}

// checkShape refuses a token whose header is not ES256 or whose signature is
// not 64 bytes, before the validator slices it.
func checkShape(token string) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return fmt.Errorf("not a JWT")
	}
	hb, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return fmt.Errorf("bad header")
	}
	var h struct {
		Alg string `json:"alg"`
	}
	if json.Unmarshal(hb, &h) != nil || h.Alg != "ES256" {
		return fmt.Errorf("wrong algorithm")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != es256SigLen {
		return fmt.Errorf("bad signature")
	}
	return nil
}

// hasOwnCredential reports whether the request authenticates itself: an
// Authorization with a token, an x-api-key or a cookie. An empty "Bearer " is
// what a keyless client without the fix sent, and counts as none (Q9).
func hasOwnCredential(r *http.Request) bool {
	// Every value counts: a repeated header must not hide a real credential
	// behind an empty first one.
	for _, a := range r.Header.Values("Authorization") {
		if a = strings.TrimSpace(a); a != "" && !strings.EqualFold(a, "bearer") {
			return true
		}
	}
	for _, name := range []string{"X-Api-Key", "Cookie"} {
		for _, v := range r.Header.Values(name) {
			if strings.TrimSpace(v) != "" {
				return true
			}
		}
	}
	return false
}

// route is one method and path the Kaneo plugin sends. A "{}" segment is an id;
// a "{a|b}" segment is one of the listed words.
type route struct {
	method  string
	pattern string
}

// injectRoutes is the whole set of calls the shared key is added to (D9,
// Q11). The plugin's flows are replayed against it in plugin_flows_test.go.
var injectRoutes = []route{
	{"GET", "/api/column/{}"},
	{"GET", "/api/project/{}"},
	{"GET", "/api/task/{}"},
	{"GET", "/api/task/tasks/{}"},
	{"GET", "/api/label/task/{}"},
	{"GET", "/api/label/workspace/{}"},
	{"GET", "/api/custom-field/project/{}"},
	{"GET", "/api/custom-field/project/{}/values"},
	{"GET", "/api/custom-field/task/{}"},
	{"GET", "/api/task-relation/project/{}"},
	{"POST", "/api/task/{}"},
	{"POST", "/api/comment/{}"},
	{"POST", "/api/label"},
	{"POST", "/api/custom-field"},
	{"POST", "/api/task-relation"},
	{"PUT", "/api/task/{title|description|priority|status|assignee}/{}"},
	{"PUT", "/api/custom-field/value"},
	{"DELETE", "/api/label/{}/task"},
	{"DELETE", "/api/task-relation/{}"},
}

var idSegment = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// injectable reports whether the request is on the injection list. The query
// is ignored; a path that is not in its plain form is refused so that an
// encoded slash or dot cannot reach a different route upstream.
func injectable(r *http.Request) bool {
	p := r.URL.Path
	if r.URL.RawPath != "" || path.Clean(p) != p {
		return false
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for _, rt := range injectRoutes {
		if rt.method == r.Method && matchRoute(strings.Split(strings.TrimPrefix(rt.pattern, "/"), "/"), segs) {
			return true
		}
	}
	return false
}

func matchRoute(pattern, segs []string) bool {
	if len(pattern) != len(segs) {
		return false
	}
	for i, want := range pattern {
		switch {
		case want == "{}":
			if !idSegment.MatchString(segs[i]) {
				return false
			}
		case strings.HasPrefix(want, "{") && strings.HasSuffix(want, "}"):
			ok := false
			for _, w := range strings.Split(want[1:len(want)-1], "|") {
				ok = ok || segs[i] == w
			}
			if !ok {
				return false
			}
		case segs[i] != want:
			return false
		}
	}
	return true
}

// allowlist holds exact addresses and "@domain" entries, compared without
// regard to case.
type allowlist struct {
	emails  map[string]bool
	domains map[string]bool
}

func parseAllowlist(text string) *allowlist {
	a := &allowlist{emails: map[string]bool{}, domains: map[string]bool{}}
	for _, line := range strings.Split(text, "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		line = strings.ToLower(strings.TrimSpace(line))
		switch {
		case line == "":
		case strings.HasPrefix(line, "@"):
			a.domains[line[1:]] = true
		default:
			a.emails[line] = true
		}
	}
	return a
}

func (a *allowlist) empty() bool { return len(a.emails)+len(a.domains) == 0 }

func (a *allowlist) has(email string) bool {
	email = strings.ToLower(email)
	if a.emails[email] {
		return true
	}
	i := strings.LastIndex(email, "@")
	return i > 0 && a.domains[email[i+1:]]
}
