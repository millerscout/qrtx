package qrtx

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// Authorization code + PKCE on a loopback listener (RFC 8252), for any OIDC
// issuer through discovery. Only login opens a browser or a listener (Q2).

// Timeouts, variables so tests can shorten them.
var (
	// loginHTTPTimeout bounds every HTTP request login and refresh make (D14).
	loginHTTPTimeout = 15 * time.Second
	// loginCallbackTimeout is how long login waits for the browser to come back.
	loginCallbackTimeout = 5 * time.Minute
)

// openBrowser launches the system browser at url (stubbed in tests).
var openBrowser = defaultOpenBrowser

func defaultOpenBrowser(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// SetLoginHooks replaces the keychain and the browser launcher login uses and
// returns a function that restores them. Nil leaves one as it is. It is the
// seam that keeps tests off the developer's real keychain and browser.
func SetLoginHooks(store interface {
	Get(service, user string) (string, error)
	Set(service, user, value string) error
	Delete(service, user string) error
}, browser func(url string) error) (restore func()) {
	oldStore, oldBrowser := loginStore, openBrowser
	if store != nil {
		loginStore = store
	}
	if browser != nil {
		openBrowser = browser
	}
	resetKeychainTimeouts()
	return func() {
		loginStore, openBrowser = oldStore, oldBrowser
		resetKeychainTimeouts()
	}
}

// ErrLoginNoEntry and ErrLoginKeychainUnavailable are what a keychain given to
// SetLoginHooks returns for a missing key and for an unusable keychain.
var (
	ErrLoginNoEntry             = errNoEntry
	ErrLoginKeychainUnavailable = errKeychainUnavailable
)

// loginHTTP is the client for every login request: a 15 second timeout and no
// redirects (a redirect could carry a code or token elsewhere).
func loginHTTP() *http.Client {
	return &http.Client{
		Timeout:       loginHTTPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// httpErr drops the URL from a transport error and names a timeout plainly.
func httpErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("timed out after %s", loginHTTPTimeout)
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return fmt.Errorf("timed out after %s", loginHTTPTimeout)
	}
	return err
}

// oidcDiscovery is the part of the discovery document login uses.
type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	RevocationEndpoint    string `json:"revocation_endpoint"`
}

// endpointOK reports whether an endpoint may be used: https, or http on the
// same loopback host as an http loopback issuer (Q9).
func endpointOK(endpoint string, issuer *url.URL) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		return kit.IsLoopbackHost(issuer.Hostname()) && u.Hostname() == issuer.Hostname()
	}
	return false
}

// discoverIssuer fetches the discovery document of issuer and checks it (Q9):
// https only (plain http for a loopback issuer), the discovered issuer equal
// to the configured one, and every endpoint used https or the same loopback host.
func discoverIssuer(issuer string) (oidcDiscovery, error) {
	iu, err := url.Parse(issuer)
	if err != nil || iu.Host == "" {
		return oidcDiscovery{}, fmt.Errorf("issuer %q is not a URL", issuer)
	}
	if iu.Scheme != "https" && !(iu.Scheme == "http" && kit.IsLoopbackHost(iu.Hostname())) {
		return oidcDiscovery{}, fmt.Errorf("issuer %q must use https", issuer)
	}
	resp, err := loginHTTP().Get(strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration")
	if err != nil {
		return oidcDiscovery{}, fmt.Errorf("discovery at %s failed: %v", issuer, httpErr(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return oidcDiscovery{}, fmt.Errorf("discovery at %s answered HTTP %d", issuer, resp.StatusCode)
	}
	var d oidcDiscovery
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil {
		return oidcDiscovery{}, fmt.Errorf("discovery at %s is not JSON", issuer)
	}
	if d.Issuer != issuer {
		return oidcDiscovery{}, fmt.Errorf("discovery document names issuer %q, not the configured %q; refusing", d.Issuer, issuer)
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" {
		return oidcDiscovery{}, fmt.Errorf("discovery at %s has no authorization_endpoint or token_endpoint", issuer)
	}
	for name, ep := range map[string]string{"authorization_endpoint": d.AuthorizationEndpoint, "token_endpoint": d.TokenEndpoint, "revocation_endpoint": d.RevocationEndpoint} {
		if ep != "" && !endpointOK(ep, iu) {
			return oidcDiscovery{}, fmt.Errorf("discovery at %s: %s %q is not https; refusing", issuer, name, ep)
		}
	}
	return d, nil
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// pkceChallenge is the S256 code challenge of verifier.
func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// tokenResponse is the part of a token endpoint answer login uses.
type tokenResponse struct {
	AccessToken  string      `json:"access_token"`
	IDToken      string      `json:"id_token"`
	RefreshToken string      `json:"refresh_token"`
	ExpiresIn    json.Number `json:"expires_in"`
	Error        string      `json:"error"`
	ErrorDesc    string      `json:"error_description"`
}

// errInvalidGrant is an issuer's invalid_grant answer: the refresh token is revoked or expired.
var errInvalidGrant = errors.New("invalid_grant")

// scrubSecrets replaces each non-empty secret in s with [redacted].
func scrubSecrets(s string, secrets ...string) string {
	for _, sec := range secrets {
		if sec != "" {
			s = strings.ReplaceAll(s, sec, "[redacted]")
		}
	}
	return s
}

// postToken posts a form to a token endpoint and decodes the answer. An error
// answer becomes an error holding the issuer's error code and a short,
// scrubbed description; invalid_grant wraps errInvalidGrant. secrets are
// replaced in anything that reaches an error.
func postToken(endpoint string, form url.Values, secrets ...string) (tokenResponse, error) {
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, fmt.Errorf("token request: invalid endpoint")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := loginHTTP().Do(req)
	if err != nil {
		return tokenResponse{}, fmt.Errorf("token request failed: %s", scrubSecrets(httpErr(err).Error(), secrets...))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tr tokenResponse
	jsonErr := json.Unmarshal(body, &tr)
	if resp.StatusCode != http.StatusOK || tr.Error != "" {
		code := tr.Error
		if code == "" || len(code) > 40 || strings.ContainsAny(code, " \t\r\n\"<>") {
			code = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		msg := code
		if d := strings.TrimSpace(tr.ErrorDesc); d != "" && jsonErr == nil {
			if len(d) > 200 {
				d = d[:200]
			}
			msg += ": " + d
		}
		msg = scrubSecrets(msg, secrets...)
		if tr.Error == "invalid_grant" {
			return tokenResponse{}, fmt.Errorf("%w (%s)", errInvalidGrant, msg)
		}
		return tokenResponse{}, fmt.Errorf("the issuer refused the token request: %s", msg)
	}
	if jsonErr != nil {
		return tokenResponse{}, fmt.Errorf("the token endpoint did not answer JSON")
	}
	return tr, nil
}

// googleIssuer is the issuer URL of Google sign-in. Google's token endpoint
// only returns a refresh token when the authorization request carries
// access_type=offline and prompt=consent, and refuses the offline_access
// scope, so core treats this issuer specially. A variable so tests can point
// it at a loopback fake (D9).
var googleIssuer = "https://accounts.google.com"

// isGoogleIssuer reports whether issuer is Google sign-in.
func isGoogleIssuer(issuer string) bool { return issuer == googleIssuer }

// checkIDToken checks iss, aud, exp and, when nonce is set, nonce of an ID
// token. The signature is not verified: the token came straight from the token
// endpoint over TLS (D6).
func checkIDToken(tok, issuer, clientID, nonce string, now time.Time) error {
	claims, ok := jwtClaims(tok)
	if !ok {
		return fmt.Errorf("the id token is not a JWT")
	}
	iss, _ := claims["iss"].(string)
	// Google documents two spellings of its issuer in an ID token.
	if iss != issuer && !(isGoogleIssuer(issuer) && iss == "accounts.google.com") {
		return fmt.Errorf("the id token's iss %q is not the issuer %q", iss, issuer)
	}
	var aud []string
	switch a := claims["aud"].(type) {
	case string:
		aud = []string{a}
	case []any:
		for _, v := range a {
			if s, ok := v.(string); ok {
				aud = append(aud, s)
			}
		}
	}
	if !containsString(aud, clientID) {
		return fmt.Errorf("the id token's aud %q does not include the client id", strings.Join(aud, ","))
	}
	if nonce != "" {
		got, _ := claims["nonce"].(string)
		if subtle.ConstantTimeCompare([]byte(got), []byte(nonce)) != 1 {
			return fmt.Errorf("the id token's nonce does not match this login")
		}
	}
	if exp, ok := tokenExpiry(tok); ok && !exp.After(now) {
		return fmt.Errorf("the id token has already expired")
	}
	return nil
}

// idTokenAccount is the email claim of an ID token that checkIDToken has
// already accepted, for the line login prints; "" when it has none or when it
// would not print on one line (a control character, or an unreasonable length).
// It is read from nowhere else and is never stored.
func idTokenAccount(tok string) string {
	claims, ok := jwtClaims(tok)
	if !ok {
		return ""
	}
	email, _ := claims["email"].(string)
	email = strings.TrimSpace(email)
	if email == "" || len(email) > 254 {
		return ""
	}
	for _, r := range email {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return email
}

// pickToken chooses the token a binding mints from a token response, checks its
// claims and returns it with its expiry (zero when unknown). An access token
// must be a JWT, since an opaque one cannot be checked against the audience (Q11).
func pickToken(b kit.LoginBinding, host string, r tokenResponse, now time.Time) (string, time.Time, error) {
	var tok string
	switch b.TokenKind() {
	case "access":
		tok = r.AccessToken
		if tok == "" {
			return "", time.Time{}, oidcAuthErr("the issuer returned no access_token for host %s", host)
		}
		if _, isJWT := jwtClaims(tok); !isJWT {
			return "", time.Time{}, oidcAuthErr("the access token for host %s is not a JWT, so audience %q cannot be checked; use token: id, or an issuer that issues JWT access tokens", host, b.WantAudience())
		}
	default:
		tok = r.IDToken
		if tok == "" {
			return "", time.Time{}, oidcAuthErr("the issuer returned no id_token for host %s; check that the login scopes include openid", host)
		}
	}
	if err := checkClaims(b.Mint(), tok, host); err != nil {
		return "", time.Time{}, err
	}
	exp, ok := tokenExpiry(tok)
	if !ok {
		if secs, err := r.ExpiresIn.Int64(); err == nil && secs > 0 {
			exp, ok = now.Add(time.Duration(secs)*time.Second), true
		}
	}
	if ok && !exp.After(now) {
		return "", time.Time{}, oidcAuthErr("the token the issuer returned for host %s has already expired; check the clock", host)
	}
	if !ok {
		exp = time.Time{}
	}
	return tok, exp, nil
}

// callbackResult is what the loopback listener received.
type callbackResult struct {
	code, state, errCode string
}

// loopbackListener accepts exactly one request to /callback and then closes.
type loopbackListener struct {
	ln       net.Listener
	srv      *http.Server
	redirect string
	result   chan callbackResult
	once     sync.Once
}

func newLoopbackListener() (*loopbackListener, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("cannot listen on 127.0.0.1: %v", err)
	}
	l := &loopbackListener{ln: ln, result: make(chan callbackResult, 1)}
	l.redirect = fmt.Sprintf("http://%s/callback", ln.Addr().String())
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", l.handle)
	l.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = l.srv.Serve(ln) }()
	return l, nil
}

func (l *loopbackListener) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	first := false
	// Only a request addressed to the loopback address itself counts, so a
	// DNS-rebinding page cannot use the slot.
	if r.Host == l.ln.Addr().String() && r.Method == http.MethodGet {
		l.once.Do(func() {
			first = true
			q := r.URL.Query()
			l.result <- callbackResult{code: q.Get("code"), state: q.Get("state"), errCode: q.Get("error")}
		})
	}
	if !first {
		http.Error(w, "this sign-in link was already used or is not valid", http.StatusForbidden)
		return
	}
	fmt.Fprintln(w, "qrtx: sign-in received. You can close this tab and return to the terminal.")
}

// Close stops the listener at once and lets the answer to the browser finish
// (up to two seconds) before connections are cut.
func (l *loopbackListener) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := l.srv.Shutdown(ctx); err != nil {
		_ = l.srv.Close()
	}
}

// clientSecretCommandTimeout bounds client_secret_command. It stays under
// loginLockWait: the command runs inside login.lock, and a second caller must
// wait it out rather than fail on the lock (D11).
var clientSecretCommandTimeout = kit.ClientSecretCommandTimeout

// clientSecretCommandEnv is the environment of client_secret_command: core's
// own plus the host, as token_command gets (D4).
func clientSecretCommandEnv(host string) []string {
	return append(os.Environ(), "QRTX_CRED_HOST="+host)
}

// runClientSecretCommand runs b.ClientSecretCommand and returns the secret it
// prints. The raw output is remembered for scrubbing before anything else, and
// errors name the host and the command, never stdout.
func runClientSecretCommand(host string, b kit.LoginBinding) (string, error) {
	stdout, stderr, err := kit.RunSecretCommand(b.ClientSecretCommand, clientSecretCommandEnv(host), clientSecretCommandTimeout)
	rememberLoginSecrets(strings.TrimSpace(stdout))
	fail := func(format string, a ...any) (string, error) {
		return "", fmt.Errorf("client_secret_command for %s (%s) %s", host, b.ClientSecretCommand, scrubLoginSecrets(fmt.Sprintf(format, a...)))
	}
	if err != nil {
		hint := ""
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 127 {
			hint = "; the program was not found on PATH here (hooks and the daemon may have a shorter PATH than your shell): name it by its full path"
		}
		return fail("failed: %v: %s%s", err, kit.CommandDetail(stderr, stdout), hint)
	}
	if strings.TrimSpace(stdout) == "" {
		return fail("printed no client secret")
	}
	secret, reason := parseClientSecret(stdout)
	if reason != "" {
		return fail("output %s", reason)
	}
	rememberLoginSecrets(secret)
	return secret, nil
}

// clientSecret reads the secret a binding names: from core's own environment
// (client_secret_env), from a file (client_secret_file) or from a command
// (client_secret_command). The value is remembered so every error core prints
// replaces it with [redacted].
func clientSecret(host string, b kit.LoginBinding) (string, error) {
	if b.ClientSecretCommand != "" {
		return runClientSecretCommand(host, b)
	}
	if b.ClientSecretFile != "" {
		s, err := readClientSecretFile(b.ClientSecretFile)
		if err != nil {
			return "", err
		}
		rememberLoginSecrets(s)
		return s, nil
	}
	if b.ClientSecretEnv == "" {
		return "", nil
	}
	s := os.Getenv(b.ClientSecretEnv)
	if s == "" {
		return "", fmt.Errorf("client_secret_env names %s, which is not set", b.ClientSecretEnv)
	}
	return s, nil
}

var (
	secretFileWarnMu sync.Mutex
	secretFileWarned = map[string]bool{}
	// secretFileWarnOut is where the looser-than-0600 warning goes (tests swap it).
	secretFileWarnOut io.Writer = os.Stderr
)

// readClientSecretFile reads the client secret from path (after expanding ~,
// $HOME and %USERPROFILE%). The file is an OAuth client JSON (installed, web
// or top-level client_secret) or a one-line secret. Errors name the path,
// never the contents. A Unix file looser than 0600 works and warns once: a
// shared desktop client secret is not confidential and often arrives copied
// with a wider mode.
func readClientSecretFile(raw string) (string, error) {
	path, err := kit.ExpandHome(raw)
	if err != nil {
		return "", fmt.Errorf("client_secret_file %s: %v", raw, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("client_secret_file %s cannot be read (%s)", raw, pathErrReason(err))
	}
	if info.IsDir() || info.Size() > 1<<20 {
		return "", fmt.Errorf("client_secret_file %s is not a client secret file", raw)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("client_secret_file %s cannot be read (%s)", raw, pathErrReason(err))
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		secretFileWarnMu.Lock()
		if !secretFileWarned[path] {
			secretFileWarned[path] = true
			fmt.Fprintf(secretFileWarnOut, "warning: client_secret_file %s is readable by other users (mode %04o); `chmod 600` it when you can\n", raw, info.Mode().Perm())
		}
		secretFileWarnMu.Unlock()
	}
	secret, reason := parseClientSecret(string(body))
	if reason != "" {
		return "", fmt.Errorf("client_secret_file %s %s", raw, reason)
	}
	return secret, nil
}

// parseClientSecret reads the client secret from text: an OAuth client JSON
// (installed, web or top-level client_secret) or one line. A non-empty reason
// says what is wrong with it, never quoting it.
func parseClientSecret(text string) (secret, reason string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "is empty"
	}
	if strings.HasPrefix(text, "{") {
		var doc struct {
			Installed *struct {
				ClientSecret string `json:"client_secret"`
			} `json:"installed"`
			Web *struct {
				ClientSecret string `json:"client_secret"`
			} `json:"web"`
			ClientSecret string `json:"client_secret"`
		}
		if json.Unmarshal([]byte(text), &doc) != nil {
			return "", "is not valid JSON"
		}
		switch {
		case doc.Installed != nil && doc.Installed.ClientSecret != "":
			return doc.Installed.ClientSecret, ""
		case doc.Web != nil && doc.Web.ClientSecret != "":
			return doc.Web.ClientSecret, ""
		case doc.ClientSecret != "":
			return doc.ClientSecret, ""
		}
		return "", "has no client_secret"
	}
	if strings.ContainsAny(text, "\r\n \t") {
		return "", "must hold one line or an OAuth client JSON"
	}
	return text, ""
}

// pathErrReason is the OS reason of a file error without the path.
func pathErrReason(err error) string {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return "unreadable"
}

// buildAuthURL is the authorization request URL.
func buildAuthURL(d oidcDiscovery, b kit.LoginBinding, redirect, state, nonce, challenge string) (string, error) {
	u, err := url.Parse(d.AuthorizationEndpoint)
	if err != nil {
		return "", err
	}
	scopes := []string{"openid"}
	for _, s := range b.LoginScopes {
		// Google refuses offline_access; it gets access_type=offline below.
		if isGoogleIssuer(b.Issuer) && s == "offline_access" {
			continue
		}
		if s != "" && !containsString(scopes, s) {
			scopes = append(scopes, s)
		}
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", b.ClientID)
	q.Set("redirect_uri", redirect)
	q.Set("scope", strings.Join(scopes, " "))
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	if isGoogleIssuer(b.Issuer) {
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// loginHint is the sentence every non-interactive failure ends with.
func loginHint(host string) string { return "run `qrtx tracker login " + host + "`" }

// RunLogin signs a person in at the issuer b names and stores the refresh
// token in the OS keychain. It is the only code path that opens a browser or a
// listener. Nothing is printed except the host and, when the browser cannot
// be launched, the authorization URL.
func RunLogin(host string, b kit.LoginBinding, stdout io.Writer) error {
	host = strings.ToLower(host)
	if err := vaultProbe(); err != nil {
		return fmt.Errorf("login needs an OS keychain to hold the refresh token, and none answered (%v). %s", err, keychainHint(runtime.GOOS))
	}
	secret, err := clientSecret(host, b)
	if err != nil {
		return fmt.Errorf("login for %s: %v", host, err)
	}
	d, err := discoverIssuer(b.Issuer)
	if err != nil {
		return err
	}
	verifier, err := randomString(32)
	if err != nil {
		return err
	}
	state, err := randomString(16)
	if err != nil {
		return err
	}
	nonce, err := randomString(16)
	if err != nil {
		return err
	}
	l, err := newLoopbackListener()
	if err != nil {
		return err
	}
	defer l.Close()
	authURL, err := buildAuthURL(d, b, l.redirect, state, nonce, pkceChallenge(verifier))
	if err != nil {
		return fmt.Errorf("authorization endpoint: %v", err)
	}
	if err := openBrowser(authURL); err != nil {
		fmt.Fprintf(stdout, "Could not open a browser. Open this address to sign in, then come back:\n%s\n", authURL)
	} else {
		fmt.Fprintf(stdout, "Opening your browser to sign in to %s ...\n", host)
	}
	var cb callbackResult
	timer := time.NewTimer(loginCallbackTimeout)
	defer timer.Stop()
	select {
	case cb = <-l.result:
	case <-timer.C:
		return fmt.Errorf("no sign-in came back within %s; run `qrtx tracker login %s` again", loginCallbackTimeout, host)
	}
	l.Close() // one callback only: nothing else is accepted from here on
	if subtle.ConstantTimeCompare([]byte(cb.state), []byte(state)) != 1 {
		return fmt.Errorf("the sign-in answer carried a different state; refusing (nothing was stored)")
	}
	if cb.errCode != "" {
		code := cb.errCode
		if len(code) > 40 || strings.ContainsAny(code, " \t\r\n\"<>") {
			code = "an error"
		}
		return fmt.Errorf("the issuer ended the sign-in with %s", code)
	}
	if cb.code == "" {
		return fmt.Errorf("the sign-in answer carried no code")
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {cb.code},
		"redirect_uri":  {l.redirect},
		"client_id":     {b.ClientID},
		"code_verifier": {verifier},
	}
	if secret != "" {
		form.Set("client_secret", secret)
	}
	rememberLoginSecrets(secret)
	tr, err := postToken(d.TokenEndpoint, form, secret, verifier, cb.code)
	if err != nil {
		return fmt.Errorf("code exchange: %v", err)
	}
	rememberLoginSecrets(tr.RefreshToken, tr.IDToken, tr.AccessToken)
	if tr.IDToken == "" {
		return fmt.Errorf("the issuer returned no id_token; check that the login scopes include openid")
	}
	if err := checkIDToken(tr.IDToken, b.Issuer, b.ClientID, nonce, time.Now()); err != nil {
		return fmt.Errorf("%v (nothing was stored)", err)
	}
	if tr.RefreshToken == "" {
		if isGoogleIssuer(b.Issuer) {
			return fmt.Errorf("Google returned no refresh token; sign in again and accept the consent screen (Google refuses the offline_access scope; qrtx asks for offline access itself)")
		}
		return fmt.Errorf("the issuer returned no refresh token; add offline_access (or the issuer's equivalent) to login_scopes")
	}
	var tok string
	var exp time.Time
	if b.Exchange != nil {
		if err := checkClaims(b.SubjectMint(), tr.IDToken, host); err != nil {
			return fmt.Errorf("%s (nothing was stored)", scrubSecrets(adapterMessage(err), tr.RefreshToken, tr.IDToken, tr.AccessToken))
		}
		tok, exp, err = exchangeToken(host, b, d.TokenEndpoint, tr.IDToken, secret, time.Now())
		if err != nil {
			return fmt.Errorf("%s (nothing was stored)", scrubSecrets(err.Error(), tr.RefreshToken, tr.IDToken, tr.AccessToken, tok))
		}
	} else {
		tok, exp, err = pickToken(b, host, tr, time.Now())
		if err != nil {
			return fmt.Errorf("%s (nothing was stored)", scrubSecrets(err.Error(), tr.RefreshToken, tr.IDToken, tr.AccessToken))
		}
	}
	e := loginEntry{RefreshToken: tr.RefreshToken, Token: tok, Issuer: b.Issuer, ClientID: b.ClientID, TokenEndpoint: d.TokenEndpoint, RevocationEndpoint: d.RevocationEndpoint}
	if !exp.IsZero() {
		e.Exp = exp.Unix()
	}
	if err := storeLoginEntry(host, e); err != nil {
		return fmt.Errorf("storing the login in the keychain failed: %v", scrubSecrets(err.Error(), tr.RefreshToken, tr.IDToken, tr.AccessToken))
	}
	if who := idTokenAccount(tr.IDToken); who != "" {
		fmt.Fprintf(stdout, "logged in to %s as %s\n", host, who)
	} else {
		fmt.Fprintf(stdout, "logged in to %s\n", host)
	}
	return nil
}

// RunLogout deletes the stored login of host and revokes it at the issuer when
// one is advertised. A host with nothing stored is not an error.
func RunLogout(host string, b *kit.LoginBinding, stdout io.Writer) error {
	host = strings.ToLower(host)
	// Under login.lock, so a refresh in flight cannot write a rotated token back after logout.
	return withLoginLock(host, func() error {
		e, err := vaultGet(host)
		if errors.Is(err, errNoEntry) {
			// An undecodable entry reads as missing; delete it anyway (idempotent).
			_ = vaultDelete(host)
			fmt.Fprintf(stdout, "nothing stored for %s\n", host)
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading the keychain failed: %v", err)
		}
		rememberLoginSecrets(e.RefreshToken, e.Token)
		revoked := ""
		if e.RevocationEndpoint != "" {
			if rerr := revokeLogin(host, e, b); rerr != nil {
				revoked = fmt.Sprintf(" (the issuer's revocation failed: %s)", scrubSecrets(rerr.Error(), e.RefreshToken, e.Token))
			} else {
				revoked = " and revoked it at the issuer"
			}
		}
		if err := vaultDelete(host); err != nil {
			return fmt.Errorf("removing the keychain entry failed: %v", err)
		}
		fmt.Fprintf(stdout, "logged out of %s: removed the stored login%s\n", host, revoked)
		return nil
	})
}

// revokeLogin posts the refresh token to the revocation endpoint (RFC 7009).
func revokeLogin(host string, e loginEntry, b *kit.LoginBinding) error {
	iu, err := url.Parse(e.Issuer)
	if err != nil || !endpointOK(e.RevocationEndpoint, iu) {
		return fmt.Errorf("the stored revocation endpoint is not https")
	}
	form := url.Values{"token": {e.RefreshToken}, "token_type_hint": {"refresh_token"}, "client_id": {e.ClientID}}
	secret := ""
	if b != nil {
		var serr error
		if secret, serr = clientSecret(host, *b); serr != nil && b.ClientSecretCommand != "" {
			// Logout goes on and removes the entry; the message says why the
			// issuer was not asked (the error names the host and command only).
			return fmt.Errorf("not asked: %v", serr)
		}
	}
	if secret != "" {
		form.Set("client_secret", secret)
	}
	req, err := http.NewRequest(http.MethodPost, e.RevocationEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("invalid revocation endpoint")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := loginHTTP().Do(req)
	if err != nil {
		return httpErr(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}
