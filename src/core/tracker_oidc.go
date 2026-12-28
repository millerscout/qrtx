package qrtx

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// helperTimeout bounds one OIDC helper run (a variable so tests can shorten it).
var helperTimeout = 60 * time.Second

func oidcAuthErr(format string, a ...any) error {
	return &AdapterError{Code: ErrCodeAuth, Message: fmt.Sprintf(format, a...)}
}

// mintCredential mints the short-lived credential an oidc binding describes
// for host and scope: the tracker token and, when the binding has one, the
// gateway identity. The scope is checked first, so a helper never runs for a
// scope the binding does not list. Only a gateway token whose block says
// `cache: keychain` leaves memory (mintGatewayExp); errors name the helper and
// what differed, never a token.
func mintCredential(b kit.OIDCBinding, host, scope string) (AdapterCredential, error) {
	c, _, err := mintCredentialExp(b, host, scope, false)
	return c, err
}

// mintCredentialExp is mintCredential that also returns the earliest `exp` of
// the tokens it minted; the zero time means a token has no readable `exp`, so
// the credential must not be reused. fresh skips a cached gateway token.
func mintCredentialExp(b kit.OIDCBinding, host, scope string, fresh bool) (AdapterCredential, time.Time, error) {
	if !b.ScopeAllowed(scope) {
		shown := scope
		if shown == "" {
			shown = "(none reported)" // the plugin reported neither cred_scope nor scope
		}
		return AdapterCredential{}, time.Time{}, oidcAuthErr("%s is not in the scopes bound to host %s in oidc.yaml", shown, host)
	}
	var c AdapterCredential
	var exp time.Time
	known := true
	note := func(e time.Time) {
		switch {
		case e.IsZero():
			known = false
		case exp.IsZero() || e.Before(exp):
			exp = e
		}
	}
	if b.Set() {
		tok, e, err := mintTokenExp(b.Mint, host, scope)
		if err != nil {
			return AdapterCredential{}, time.Time{}, err
		}
		c.Token = tok
		note(e)
	}
	if b.Gateway != nil {
		tok, e, err := mintGatewayExp(*b.Gateway, host, scope, fresh)
		if err != nil {
			return AdapterCredential{}, time.Time{}, fmt.Errorf("gateway: %w", err)
		}
		c.Gateway = tok
		note(e)
	}
	if !known {
		exp = time.Time{}
	}
	return c, exp, nil
}

// mintToken runs one Mint (helper or source) and checks the token's claims.
func mintToken(m kit.Mint, host, scope string) (string, error) {
	tok, _, err := mintTokenExp(m, host, scope)
	return tok, err
}

// mintTokenExp is mintToken that also returns the token's `exp` (zero when it
// has none) and refuses a token that has already expired.
func mintTokenExp(m kit.Mint, host, scope string) (string, time.Time, error) {
	var tok string
	var err error
	what := "oidc source " + m.Source
	switch {
	case len(m.Helper) > 0:
		tok, err = runOIDCHelper(m.Helper, host, scope)
		what = fmt.Sprintf("oidc helper %q", m.Helper[0])
	case m.Source != "":
		tok, err = mintFromSource(m, host)
	default:
		err = oidcAuthErr("host %s has no oidc helper or source", host)
	}
	if err != nil {
		return "", time.Time{}, err
	}
	if err := checkClaims(m, tok, host); err != nil {
		return "", time.Time{}, err
	}
	exp, ok := tokenExpiry(tok)
	if ok && !exp.After(time.Now()) {
		return "", time.Time{}, oidcAuthErr("the token minted by %s for host %s has expired (exp %s); sign in again or fix the clock", what, host, exp.UTC().Format(time.RFC3339))
	}
	return tok, exp, nil
}

// tokenExpiry reads the numeric `exp` claim of a JWT. ok is false for an
// opaque token, a JWT with no `exp` and a non-numeric `exp`: core does not
// verify the claim, so it neither refuses nor reuses such a token.
func tokenExpiry(tok string) (time.Time, bool) {
	claims, isJWT := jwtClaims(tok)
	if !isJWT {
		return time.Time{}, false
	}
	secs, ok := claims["exp"].(float64)
	if !ok || secs <= 0 {
		return time.Time{}, false
	}
	return time.Unix(int64(secs), 0), true
}

// runOIDCHelper runs the helper by argv (never a shell) in core's own
// environment, with the host and scope as QRTX_CRED_HOST and QRTX_CRED_SCOPE.
func runOIDCHelper(argv []string, host, scope string) (string, error) {
	// Only the helper's name appears in messages: its arguments may carry an
	// audience, an account or a secret (Rule 8), and oidc.yaml has them.
	name := argv[0]
	// A leading ~, $HOME, ${HOME} and %USERPROFILE% in any argument expand to
	// the home directory now, so one oidc.yaml works on every OS and user;
	// other variables stay literal and the file keeps its text.
	args := make([]string, len(argv))
	for i, a := range argv {
		e, err := kit.ExpandHome(a)
		if err != nil {
			return "", oidcAuthErr("oidc helper %q for host %s did not run: %v; set HOME (or USERPROFILE on Windows), or write the helper path without ~", name, host, err)
		}
		args[i] = e
	}
	ctx, cancel := context.WithTimeout(context.Background(), helperTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "QRTX_CRED_HOST="+host, "QRTX_CRED_SCOPE="+scope)
	cmd.WaitDelay = time.Second
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", oidcAuthErr("oidc helper %q for host %s timed out after %s; run the helper yourself, with the arguments in oidc.yaml, to see why", name, host, helperTimeout)
		}
		// The helper's stderr is not echoed: a helper may print a token there.
		return "", oidcAuthErr("oidc helper %q for host %s failed (%v); sign in with it first, then run it yourself, with the arguments in oidc.yaml, to see why", name, host, err)
	}
	tok := strings.TrimSpace(out.String())
	if tok == "" {
		return "", oidcAuthErr("oidc helper %q for host %s printed no token; sign in with it first, then run it yourself, with the arguments in oidc.yaml, to check", name, host)
	}
	return tok, nil
}

// jwtClaims decodes the claims of a JWT without verifying its signature (the
// service does). ok is false when tok is not a JWT.
func jwtClaims(tok string) (map[string]any, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil, false
	}
	var claims map[string]any
	if json.Unmarshal(raw, &claims) != nil {
		return nil, false
	}
	return claims, true
}

// checkClaims compares aud and the expected email and sub with the token's
// claims. An id token must be a JWT; an access token is checked only when it
// parses as one.
func checkClaims(m kit.Mint, tok, host string) error {
	claims, isJWT := jwtClaims(tok)
	if !isJWT {
		if m.Token == "id" {
			return oidcAuthErr("the id token minted for host %s is not a JWT, so audience %q cannot be checked", host, m.Audience)
		}
		if m.Expect.Email != "" || m.Expect.Sub != "" {
			return oidcAuthErr("the access token minted for host %s is not a JWT, so the expected identity cannot be checked", host)
		}
		return nil
	}
	if m.Audience != "" {
		var got []string
		switch a := claims["aud"].(type) {
		case string:
			got = []string{a}
		case []any:
			for _, v := range a {
				if s, ok := v.(string); ok {
					got = append(got, s)
				}
			}
		}
		if !containsString(got, m.Audience) {
			return oidcAuthErr("audience mismatch for host %s: expected %q, got %q", host, m.Audience, strings.Join(got, ","))
		}
	}
	for _, c := range []struct{ name, want string }{{"email", m.Expect.Email}, {"sub", m.Expect.Sub}} {
		if c.want == "" {
			continue
		}
		got, _ := claims[c.name].(string)
		if got != c.want {
			return oidcAuthErr("identity mismatch for host %s: expected %s %q, got %q", host, c.name, c.want, got)
		}
	}
	return nil
}

// mintFromSource mints from a built-in CI source. The ambient identity
// (GitHub's request variables, the metadata server) is read here, in core,
// and never handed to a plugin; nothing is written to disk.
func mintFromSource(m kit.Mint, host string) (string, error) {
	switch m.Source {
	case "github":
		return mintGitHubActions(m.Audience, host)
	case "google-metadata":
		return mintGoogleMetadata(m.Audience, host)
	}
	return "", oidcAuthErr("oidc source %q for host %s is not supported", m.Source, host)
}

// googleMetadataURL is the identity endpoint of the Google metadata server
// (a variable so tests can point it at a fake).
var googleMetadataURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity"

// fetchToken GETs rawURL with audience added and the given headers and
// returns the response body (at most 64 KiB). Errors never include the URL's
// query or any header value.
func fetchToken(rawURL, audience string, headers map[string]string) ([]byte, int, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, 0, fmt.Errorf("invalid URL")
	}
	q := u.Query()
	q.Set("audience", audience)
	u.RawQuery = q.Encode()
	ctx, cancel := context.WithTimeout(context.Background(), helperTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, fmt.Errorf("invalid URL")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // drop the URL, which carries the audience query
		}
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return body, resp.StatusCode, err
}

// mintGitHubActions requests an ID token for audience from the Actions
// runtime. It needs `permissions: id-token: write` on the job.
func mintGitHubActions(audience, host string) (string, error) {
	reqURL, reqTok := os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"), os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	if reqURL == "" || reqTok == "" {
		return "", oidcAuthErr("host %s uses the github oidc source, but ACTIONS_ID_TOKEN_REQUEST_URL and ACTIONS_ID_TOKEN_REQUEST_TOKEN are not set; give the job `permissions: id-token: write`", host)
	}
	body, status, err := fetchToken(reqURL, audience, map[string]string{"Authorization": "Bearer " + reqTok, "Accept": "application/json"})
	if err != nil {
		return "", oidcAuthErr("github oidc source for host %s: the token request failed: %v", host, err)
	}
	if status != http.StatusOK {
		return "", oidcAuthErr("github oidc source for host %s: the token request answered HTTP %d; check `permissions: id-token: write`", host, status)
	}
	var out struct {
		Value string `json:"value"`
	}
	if json.Unmarshal(body, &out) != nil || out.Value == "" {
		return "", oidcAuthErr("github oidc source for host %s: the token response had no value", host)
	}
	return out.Value, nil
}

// mintGoogleMetadata requests an identity token for audience from the Google
// metadata server (Compute Engine, Cloud Run, GKE workload identity).
func mintGoogleMetadata(audience, host string) (string, error) {
	body, status, err := fetchToken(googleMetadataURL, audience, map[string]string{"Metadata-Flavor": "Google"})
	if err != nil {
		return "", oidcAuthErr("google-metadata oidc source for host %s: the metadata server is unreachable (%v); this source works only on Google Cloud", host, err)
	}
	if status != http.StatusOK {
		return "", oidcAuthErr("google-metadata oidc source for host %s: the metadata server answered HTTP %d", host, status)
	}
	tok := strings.TrimSpace(string(body))
	if tok == "" {
		return "", oidcAuthErr("google-metadata oidc source for host %s: the metadata server returned no token", host)
	}
	return tok, nil
}
