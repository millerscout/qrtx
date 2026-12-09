package kit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
)

// AuthFunc sets the credential headers on a request.
type AuthFunc func(r *http.Request, c Creds)

// BearerAuth sets Authorization: Bearer <token>.
// A keyless host has no token, and an empty header would only be refused.
func BearerAuth(r *http.Request, c Creds) {
	if c.Token != "" {
		r.Header.Set("Authorization", "Bearer "+c.Token)
	}
}

// BasicAuth sets HTTP basic auth with email and token. With no token it sets
// nothing, as BearerAuth does.
func BasicAuth(r *http.Request, c Creds) {
	if c.Token != "" {
		r.SetBasicAuth(c.Email, c.Token)
	}
}

// GatewayAuth sets Proxy-Authorization: Bearer <gateway> when the credentials
// carry a gateway identity. It runs beside the plugin's AuthFunc and leaves
// Authorization, the tracker's own credential, alone.
func GatewayAuth(r *http.Request, c Creds) {
	if c.Gateway != "" {
		r.Header.Set("Proxy-Authorization", "Bearer "+c.Gateway)
	}
}

// Client is an HTTP client for one API base URL and scope. Credentials are
// resolved for the base URL's host before any request is made.
type Client struct {
	Base      *url.URL
	Headers   http.Header
	creds     Creds
	auth      AuthFunc
	hc        *http.Client
	deadline  time.Time
	sleep     func(time.Duration)
	userAgent string
	// minted is true when core put a credential in the envelope, so a 401 is
	// worth one replay with a fresh one.
	minted bool
}

// Deadline is $QRTX_TRACKER_DEADLINE (set by qrtx for each plugin call), or 20s
// from now.
func Deadline() time.Time {
	if v := os.Getenv("QRTX_TRACKER_DEADLINE"); v != "" {
		if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
			return t
		}
	}
	return time.Now().Add(20 * time.Second)
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// NewClient checks base (https, or http only for a loopback host), resolves
// the credentials bound to its host for scope, and returns a client that
// refuses redirects to another scheme, host or port.
func NewClient(base, scope, userAgent string, auth AuthFunc) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" {
		return nil, &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: fmt.Sprintf("API URL %q is not a URL", base)}
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && isLoopback(u.Hostname()):
	default:
		return nil, &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: fmt.Sprintf("API URL %s must use https", base)}
	}
	cur.host, cur.scope = strings.ToLower(u.Host), scope
	var creds Creds
	switch {
	case cur.deferCreds:
		// capabilities makes no request, so a host with no binding at all must
		// still answer (core needs its host and auth_schemes first). A bound
		// host keeps failing as before when its scope or secret is wrong, so
		// setup can still tell a place its credentials do not cover.
		var err error
		// A token_command or token_keychain binding is checked, not run: core
		// resolves it for later calls, and capabilities must not need it (D20).
		if creds, err = ResolveCredentials(u.Host, scope, ResolveOptions{NoRun: true}); err != nil && !isUnbound(err) {
			return nil, err
		}
	case cur.credential != nil && cur.credential.Token != "":
		creds.Token = cur.credential.Token
		// A minted token does not read the binding, so a keyless host would
		// send it as the key: refuse that here (D2).
		if hostIsKeyless(u.Host) {
			return nil, authErr("host %s is bound keyless in credentials.yaml but a minted token was supplied; a keyless host takes only a gateway identity (oidc.yaml gateway: or login.yaml as: gateway)", strings.ToLower(u.Host))
		}
		// The token skips Credentials, so a Basic-auth host still needs the
		// email its binding names.
		email, eerr := bindingEmail(u.Host)
		if eerr != nil {
			return nil, eerr
		}
		creds.Email = email
	default:
		var err error
		if creds, err = Credentials(u.Host, scope); err != nil {
			return nil, err
		}
	}
	if cur.credential != nil {
		creds.Gateway = cur.credential.Gateway
	}
	// capabilities (deferCreds) makes no request and must still answer, so core
	// can learn the host and mint the identity; every other call needs one.
	if creds.Keyless && !cur.deferCreds && creds.Gateway == "" {
		return nil, authErr("host %s is bound keyless in credentials.yaml but no gateway identity reached the request; a keyless host needs one (oidc.yaml gateway: or login.yaml as: gateway)", strings.ToLower(u.Host))
	}
	c := &Client{Base: u, Headers: http.Header{}, minted: cur.credential != nil && (cur.credential.Token != "" || cur.credential.Gateway != ""), creds: creds, auth: auth, deadline: Deadline(), sleep: time.Sleep, userAgent: userAgent}
	c.hc = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		first := via[0].URL
		if req.URL.Scheme != first.Scheme || !strings.EqualFold(req.URL.Host, first.Host) {
			return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: fmt.Sprintf("refused redirect from %s to %s://%s", first.Host, req.URL.Scheme, req.URL.Host)}
		}
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	}}
	return c, nil
}

// Request is one API call.
type Request struct {
	Method string
	Path   string // joined to the base path; may carry a query
	Query  url.Values
	Body   any
	// Safe marks a non-idempotent request as safe to retry (a create guarded
	// by client_ref). GET, PUT and PATCH are always safe.
	Safe bool
}

// Do sends req and decodes a JSON response into out (when non-nil). It
// returns the response headers. Failures are *tracker.AdapterError.
func (c *Client) Do(req Request, out any) (http.Header, error) {
	safe := req.Safe || req.Method == http.MethodGet || req.Method == http.MethodPut || req.Method == http.MethodPatch
	for attempt := 0; ; attempt++ {
		hdr, status, body, err := c.once(req)
		if err == nil && status < 300 {
			if out != nil && len(bytes.TrimSpace(body)) > 0 {
				if err := json.Unmarshal(body, out); err != nil {
					return hdr, &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: "malformed API response: " + err.Error()}
				}
			}
			return hdr, nil
		}
		aerr := mapFailure(status, hdr, body, err)
		if status == http.StatusUnauthorized && c.minted {
			aerr.RetryCredential = true
		}
		var ae *tracker.AdapterError
		if errors.As(err, &ae) {
			aerr = ae // refused redirect
		}
		retryable := aerr.Code == tracker.ErrCodeUnavailable || aerr.Code == tracker.ErrCodeRateLimited
		if attempt > 0 || !safe || !retryable || (ae != nil && strings.HasPrefix(ae.Message, "refused redirect")) {
			return hdr, aerr
		}
		wait := time.Second
		if aerr.RetryAfter > 0 {
			wait = time.Duration(aerr.RetryAfter) * time.Second
		}
		if time.Now().Add(wait + time.Second).After(c.deadline) {
			return hdr, aerr
		}
		c.sleep(wait)
	}
}

func (c *Client) once(req Request) (http.Header, int, []byte, error) {
	u := *c.Base
	p := req.Path
	if i := strings.Index(p, "?"); i >= 0 {
		u.RawQuery = p[i+1:]
		p = p[:i]
	}
	u.Path = strings.TrimRight(c.Base.Path, "/") + "/" + strings.TrimLeft(p, "/")
	if req.Query != nil {
		q := u.Query()
		for k, vs := range req.Query {
			for _, v := range vs {
				q.Add(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}
	var rd io.Reader
	if req.Body != nil {
		b, err := json.Marshal(req.Body)
		if err != nil {
			return nil, 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	ctx, cancel := context.WithDeadline(context.Background(), c.deadline)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, req.Method, u.String(), rd)
	if err != nil {
		return nil, 0, nil, err
	}
	for k, vs := range c.Headers {
		for _, v := range vs {
			r.Header.Add(k, v)
		}
	}
	r.Header.Set("Accept", firstNonEmpty(r.Header.Get("Accept"), "application/json"))
	if req.Body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("User-Agent", c.userAgent)
	c.auth(r, c.creds)
	GatewayAuth(r, c.creds)
	resp, err := c.hc.Do(r)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			var ae *tracker.AdapterError
			if errors.As(ue.Err, &ae) {
				return nil, 0, nil, ae
			}
		}
		return nil, 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return resp.Header, resp.StatusCode, body, err
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func apiMessage(body []byte) string {
	var m struct {
		Message       string   `json:"message"`
		ErrorMessages []string `json:"errorMessages"`
		Errors        any      `json:"errors"`
	}
	if json.Unmarshal(body, &m) == nil {
		if m.Message != "" {
			if m.Errors != nil {
				b, _ := json.Marshal(m.Errors)
				return m.Message + ": " + string(b)
			}
			return m.Message
		}
		if len(m.ErrorMessages) > 0 {
			return strings.Join(m.ErrorMessages, "; ")
		}
		if m.Errors != nil {
			b, _ := json.Marshal(m.Errors)
			return string(b)
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func retryAfter(h http.Header) int {
	if v := h.Get("Retry-After"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
			return n
		}
	}
	if h.Get("X-Ratelimit-Remaining") == "0" {
		if reset, err := strconv.ParseInt(h.Get("X-Ratelimit-Reset"), 10, 64); err == nil {
			if d := time.Until(time.Unix(reset, 0)); d > 0 {
				return int(d.Seconds()) + 1
			}
		}
	}
	return 0
}

func mapFailure(status int, h http.Header, body []byte, err error) *tracker.AdapterError {
	if err != nil {
		return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: err.Error()}
	}
	msg := fmt.Sprintf("HTTP %d: %s", status, apiMessage(body))
	switch {
	case status == http.StatusTooManyRequests || (status == http.StatusForbidden && (h.Get("X-Ratelimit-Remaining") == "0" || h.Get("Retry-After") != "")):
		return &tracker.AdapterError{Code: tracker.ErrCodeRateLimited, Message: msg, RetryAfter: retryAfter(h)}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: msg}
	case status == http.StatusNotFound || status == http.StatusGone:
		return &tracker.AdapterError{Code: tracker.ErrCodeNotFound, Message: msg}
	case status >= 500:
		return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: msg, RetryAfter: retryAfter(h)}
	case status >= 300 && status < 400:
		return &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: msg}
	default:
		return &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: msg}
	}
}

// SetHTTPTransport replaces the transport (tests use it for TLS fakes). The
// redirect policy is kept.
func (c *Client) SetHTTPTransport(rt http.RoundTripper) { c.hc.Transport = rt }
