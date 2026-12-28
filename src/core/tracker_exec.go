package qrtx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/millerscout/qrtx/src/core/wiki"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// execTracker runs qrtx-tracker-<name> (see pluginPath), one process per
// operation.
type execTracker struct {
	name    string
	config  json.RawMessage
	timeout time.Duration
	stderr  io.Writer
	caps    *TrackerCaps
	// host is the credential host the plugin reported in capabilities ("" until then).
	host string
	// keyFrom and keyName say where the key core put in the last envelope came
	// from (token_command or token_keychain), "" when it put none (D21).
	keyFrom, keyName string
	// guard, when set, refuses writes (see Tracker.checkHandEdit).
	guard func() error
	// resolve, when set, completes config before the first plugin call: it is
	// how a tracker built from a trackers.yaml rule gets its project.
	resolve func(*execTracker) error
	// placeID and placeRepo name a project resolved that way.
	placeID, placeRepo string
	// bound, when set, is the deadline of a hook's plugin runs.
	bound *pluginBound
}

func (e *execTracker) refused() error {
	if e.guard == nil {
		return nil
	}
	return e.guard()
}

func newExecTracker(name string, config map[string]any, timeout time.Duration) (*execTracker, error) {
	if err := checkBackendName(name); err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if len(config) > 0 {
		b, err := json.Marshal(config)
		if err != nil {
			return nil, fmt.Errorf("tracker.config: %w", err)
		}
		raw = b
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &execTracker{name: name, config: raw, timeout: timeout, stderr: os.Stderr}, nil
}

func (e *execTracker) bin() string { return "qrtx-tracker-" + e.name }

// pluginDirs lists the directories searched for a plugin before PATH. Tests
// stub it, and hosts set it with SetPluginDirs.
var pluginDirs = executableDirs

// SetPluginDirs replaces the directories searched for tracker plugins before
// PATH; by default they are the running executable's. A host that embeds
// qrtx under another binary (see DaemonCommand) sets it to where its plugins
// are installed.
func SetPluginDirs(dirs func() []string) { pluginDirs = dirs }

// executableDirs is the directory of the running executable, as started and
// then with symlinks resolved (Homebrew links bin/ into Cellar/). A daemon
// started from an app with a minimal PATH finds the plugins installed next to
// qrtx this way.
func executableDirs() []string {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	dirs := []string{filepath.Dir(exe)}
	if real, err := filepath.EvalSymlinks(exe); err == nil && filepath.Dir(real) != dirs[0] {
		dirs = append(dirs, filepath.Dir(real))
	}
	return dirs
}

// pluginPath finds the executable name in pluginDirs, then on PATH. A miss is
// an unavailable *AdapterError naming every place searched.
func pluginPath(name string) (string, error) {
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	var searched []string
	for _, dir := range pluginDirs() {
		// LookPath checks a path with a separator as it is: it must be an
		// executable file.
		if path, err := exec.LookPath(filepath.Join(dir, file)); err == nil {
			return path, nil
		}
		searched = append(searched, dir)
	}
	// Plugins `qrtx plugin install` put in the plugin directory come after the
	// directories a host chose and before PATH.
	if dir := PluginInstallDir(); dir != "" {
		if path, err := exec.LookPath(filepath.Join(dir, file)); err == nil {
			return path, nil
		}
		searched = append(searched, dir)
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	searched = append(searched, "PATH")
	return "", &AdapterError{Code: ErrCodeUnavailable, Message: name + " not found in " + strings.Join(searched, ", ") + "; install it with: " + installHint(name)}
}

// FindPlugin returns the path of the plugin that serves a tracker backend.
func FindPlugin(backend string) (string, error) { return pluginPath("qrtx-tracker-" + backend) }

// TrackerCallError names the backend and operation of a failed call. It
// wraps an *AdapterError when the plugin (or the transport) reported one.
type TrackerCallError struct {
	Backend string
	Op      string
	Err     error
}

func (e *TrackerCallError) Error() string {
	// Every login secret this process has seen is scrubbed here, so no error that
	// reaches stdout, e.fail's callers or an outbox LastError can carry one.
	return scrubLoginSecrets(fmt.Sprintf("tracker %s %s: %v", e.Backend, e.Op, e.Err))
}

func (e *TrackerCallError) Unwrap() error { return e.Err }

func (e *execTracker) fail(op string, err error) error {
	return &TrackerCallError{Backend: e.name, Op: op, Err: err}
}

func (e *execTracker) run(op string, args any) (json.RawMessage, error) {
	path, err := pluginPath(e.bin())
	if err != nil {
		return nil, e.fail(op, err)
	}
	var cred *AdapterCredential
	if op != OpCapabilities {
		if cred, err = e.mint(false); err != nil {
			return nil, e.fail(op, err)
		}
	}
	if e.bound != nil {
		e.timeout = e.bound.left(e.timeout)
	}
	// Every call runs with the allowlisted environment. Core resolves a
	// token_command or token_keychain key itself (withKey), so a plugin that
	// still tries to run the command inside capabilities fails with auth: it
	// predates this and needs updating.
	raw, err := runPlugin(path, "tracker", "QRTX_TRACKER_DEADLINE", op, e.config, args, e.timeout, e.stderr, e.host, cred)
	var ae *AdapterError
	isAE := err != nil && errors.As(err, &ae)
	if isAE && op == OpCapabilities && ae.Code == ErrCodeAuth && hasTokenCommandBinding() {
		ae.Message += "; a plugin built before core resolved token_command keys runs the command itself without your environment: run `qrtx plugin update`"
	}
	if isAE && e.keyFrom == keyFromKeychain && cred != nil && !servedFromKeychain(cred.Gateway) {
		// The same stored key would be refused again, so it is not replayed.
		// A gateway token kept from an earlier process can be minted anew.
		ae.RetryCredential = false
	}
	if err != nil && cred != nil && errors.As(err, &ae) && ae.Code == ErrCodeAuth && ae.RetryCredential {
		// The service rejected the minted credential (it expired): mint a
		// fresh one, bypassing and replacing any reused token, and replay
		// once. A second failure is returned as is.
		fresh, merr := e.mint(true)
		if merr != nil {
			return nil, e.fail(op, merr)
		}
		cred = fresh
		raw, err = runPlugin(path, "tracker", "QRTX_TRACKER_DEADLINE", op, e.config, args, e.timeout, e.stderr, e.host, fresh)
	}
	if err != nil && cred != nil && errors.As(err, &ae) && ae.Code == ErrCodeAuth {
		// Do not keep serving a credential the service refused, and say which
		// binding made it: the service's own message knows nothing of oidc.yaml.
		e.dropCachedCredential(ae.RetryCredential)
		if e.keyFrom != "" {
			ae.Message += e.keyHint()
		} else {
			ae.Message += rejectedHint(cred, ae, e.host)
		}
	}
	if err != nil {
		// The plugin's messages about the project itself start "project ".
		if e.placeID != "" && errors.As(err, &ae) && ae.Code == ErrCodeNotFound && strings.HasPrefix(ae.Message, "project ") {
			ae.Message += "; if it is gone for good, run " + forgetHint(e.placeRepo)
		}
		return nil, e.fail(op, err)
	}
	return raw, nil
}

// rejectedHint names the oidc.yaml binding behind a credential the service
// refused, so a user knows to check the helper, the audience or the service.
//
// Only a minted token or gateway identity the request was refused with a 401
// for gets it; a refusal of the plugin's own key alone is not the binding's
// doing. A 401 cannot say whether the gateway or the tracker refused it, so
// the gateway wording names the minted identity and claims no refusing party.
func rejectedHint(cred *AdapterCredential, ae *AdapterError, host string) string {
	if cred == nil || (cred.Token == "" && cred.Gateway == "") || !ae.RetryCredential {
		return ""
	}
	if cred.Token == "" {
		if _, ok := loginBinding(host); ok {
			return fmt.Sprintf("; the request for %s was refused after sending the gateway identity minted from your login (login.yaml): check the audience, or sign in again with `qrtx tracker login %s`", host, host)
		}
		p, err := kit.OIDCPath()
		if err != nil {
			return ""
		}
		return fmt.Sprintf("; the request for %s was refused after sending the gateway identity minted by its gateway slot in %s: check the helper and audience, or remove the binding", host, p)
	}
	if _, ok := loginBinding(host); ok {
		return fmt.Sprintf("; the credential for %s was minted from your login (login.yaml) and the service refused it: check the audience, or sign in again with `qrtx tracker login %s`", host, host)
	}
	p, err := kit.OIDCPath()
	if err != nil {
		return ""
	}
	return fmt.Sprintf("; the credential for %s was minted by its binding in %s and the service refused it: check the helper and audience, or remove the binding", host, p)
}

// oidcHint is appended to an auth failure of a plugin's first call when
// oidc.yaml binds any host: a released plugin resolves credentials before it
// answers capabilities, so it cannot say whether it supports an oidc host.
func oidcHint() string {
	var files []string
	if p, err := kit.OIDCPath(); err == nil {
		if f, err := kit.LoadOIDC(p); err == nil && len(f.Hosts) > 0 {
			files = append(files, "oidc.yaml")
		}
	}
	if p, err := kit.LoginPath(); err == nil {
		if f, err := kit.LoadLogin(p); err == nil && len(f.Hosts) > 0 {
			files = append(files, "login.yaml")
		}
	}
	if len(files) == 0 {
		return ""
	}
	return "; if this host is bound in " + strings.Join(files, " or ") + ", the plugin may predate OIDC support: run `qrtx plugin update`"
}

// loginBinding returns host's binding in login.yaml. An unreadable or missing
// file has none.
func loginBinding(host string) (kit.LoginBinding, bool) {
	p, err := kit.LoginPath()
	if err != nil {
		return kit.LoginBinding{}, false
	}
	f, err := kit.LoadLogin(p)
	if err != nil {
		return kit.LoginBinding{}, false
	}
	b, ok := f.Hosts[strings.ToLower(host)]
	return b, ok
}

// mint mints the credential for the host the plugin reported when oidc.yaml
// binds that host. A token with more than a minute left is reused within the
// process (fresh skips and replaces it). A plugin that does not declare the
// scheme the binding needs is refused before any helper runs (D9).
func (e *execTracker) mint(fresh bool) (*AdapterCredential, error) {
	cred, err := e.mintBinding(fresh)
	if err != nil {
		return nil, err
	}
	return e.withKey(cred)
}

// mintBinding is the credential of the host's oidc.yaml or login.yaml binding.
func (e *execTracker) mintBinding(fresh bool) (*AdapterCredential, error) {
	if e.caps == nil {
		return nil, nil
	}
	path, err := kit.OIDCPath()
	if err != nil {
		return nil, nil
	}
	f, err := kit.LoadOIDC(path)
	if err != nil {
		return nil, &AdapterError{Code: ErrCodeAuth, Message: err.Error()}
	}
	// login.yaml is read after oidc.yaml, so an oidc.yaml error aborts first (D10).
	var lf kit.LoginFile
	if lp, lerr := kit.LoginPath(); lerr == nil {
		if lf, err = kit.LoadLogin(lp); err != nil {
			return nil, &AdapterError{Code: ErrCodeAuth, Message: err.Error()}
		}
	}
	if e.host == "" {
		// A plugin that declares bearer or gateway promised to report its
		// host; without it core cannot tell which oidc or login binding applies.
		// An api_key-only plugin cannot be tied to a bound host and goes on.
		if len(f.Hosts)+len(lf.Hosts) > 0 && (containsString(e.caps.AuthSchemes, "bearer") || containsString(e.caps.AuthSchemes, "gateway")) {
			return nil, &AdapterError{Code: ErrCodeAuth, Message: fmt.Sprintf("plugin %s declares auth_schemes %v but reported no host in capabilities, so no oidc.yaml or login.yaml binding can apply; run `qrtx plugin update`", e.bin(), e.caps.AuthSchemes)}
		}
		return nil, nil
	}
	b, ok := f.Hosts[e.host]
	if !ok {
		if lb, isLogin := lf.Hosts[e.host]; isLogin {
			return e.mintLoginHost(lb, fresh)
		}
		return nil, nil
	}
	need := []string{}
	if b.Set() {
		need = append(need, "bearer")
	}
	if b.Gateway != nil {
		need = append(need, "gateway")
	}
	for _, s := range need {
		if !containsString(e.caps.AuthSchemes, s) {
			return nil, &AdapterError{Code: ErrCodeAuth, Message: fmt.Sprintf("host %s is bound in oidc.yaml, but plugin %s does not declare the %q auth scheme (it declares %v); run `qrtx plugin update`", e.host, e.bin(), s, e.caps.AuthSchemes)}
		}
	}
	scope := e.credScope()
	key := tokenKey(e.host, scope)
	if !fresh {
		if c, ok := cachedCredential(key); ok {
			return &c, nil
		}
	}
	// Before any helper runs, so a failed mint leaves no refused token behind.
	if fresh && b.Gateway != nil && b.Gateway.Cache == kit.CacheKeychain {
		deleteGatewayToken(e.host, scope)
	}
	c, exp, err := mintCredentialExp(b, e.host, scope, fresh)
	if err != nil {
		dropCredential(key)
		return nil, err
	}
	storeCredential(key, c, exp)
	return &c, nil
}

// credScope is the scope the plugin reported for its credential.
func (e *execTracker) credScope() string {
	if e.caps == nil {
		return ""
	}
	if e.caps.CredScope != "" {
		return e.caps.CredScope
	}
	return e.caps.Scope
}

// mintLoginHost mints the credential of a host bound in login.yaml through the
// same bearer envelope path as an oidc binding: the plugin must declare
// bearer, the scope must be allowed, and the token is reused in memory.
// fresh forces a refresh. Core never opens a browser here (Q2).
func (e *execTracker) mintLoginHost(b kit.LoginBinding, fresh bool) (*AdapterCredential, error) {
	slot := b.Slot()
	if !containsString(e.caps.AuthSchemes, slot) {
		return nil, &AdapterError{Code: ErrCodeAuth, Message: fmt.Sprintf("host %s is bound in login.yaml (as: %s), but plugin %s does not declare the %q auth scheme (it declares %v); run `qrtx plugin update`", e.host, slot, e.bin(), slot, e.caps.AuthSchemes)}
	}
	scope := e.credScope()
	if !b.ScopeAllowed(scope) {
		shown := scope
		if shown == "" {
			shown = "(none reported)"
		}
		return nil, &AdapterError{Code: ErrCodeAuth, Message: fmt.Sprintf("%s is not in the scopes bound to host %s in login.yaml; edit its scopes there, or sign in with `qrtx tracker login %s`", shown, e.host, e.host)}
	}
	key := loginTokenKey(e.host, scope, b)
	if !fresh {
		if c, ok := cachedCredential(key); ok {
			c = loginSlotCredential(c, slot)
			return &c, nil
		}
	}
	c, exp, err := mintLogin(e.host, b, fresh)
	if err != nil {
		dropCredential(key)
		return nil, err
	}
	c = loginSlotCredential(c, slot)
	storeCredential(key, c, exp)
	return &c, nil
}

// loginSlotCredential moves a minted login token into the gateway slot for an
// `as: gateway` host, leaving Token empty so the plugin resolves its own key.
func loginSlotCredential(c AdapterCredential, slot string) AdapterCredential {
	if slot == "gateway" && c.Token != "" {
		c.Gateway = c.Token
		c.Token = ""
	}
	return c
}

// dropCachedCredential forgets the reused credential of this host and scope,
// and, when the service rejected the credential itself (rejected), for a login
// host the cached token in its keychain entry too, so a later process does not
// reload a token the service refused. A plain auth error leaves the login entry
// alone, but drops a cached gateway token: a proxy may refuse the account
// without asking for a retry, and the next process must run the helper.
func (e *execTracker) dropCachedCredential(rejected bool) {
	dropCredential(tokenKey(e.host, e.credScope()))
	if cachesGateway(e.host) {
		deleteGatewayToken(e.host, e.credScope())
	}
	lb, ok := loginBinding(e.host)
	if ok {
		dropCredential(loginTokenKey(e.host, e.credScope(), lb))
	}
	if !rejected {
		return
	}
	if ok {
		dropLoginToken(e.host)
	}
}

// tokenReuseMargin is how much life a cached token must have left to be reused.
const tokenReuseMargin = 60 * time.Second

type cachedToken struct {
	cred AdapterCredential
	exp  time.Time
}

var (
	tokenMu    sync.Mutex
	tokenCache = map[string]cachedToken{}
)

func tokenKey(host, scope string) string { return host + "\x00" + scope }

// loginTokenKey is tokenKey for a login host; an exchange host adds its target
// audience, so an edited exchange.audience never reuses a token minted for the
// old one in a long-lived process.
func loginTokenKey(host, scope string, b kit.LoginBinding) string {
	k := tokenKey(host, scope)
	if b.Exchange != nil {
		k += "\x00exchange=" + b.Exchange.Audience + "\x00" + b.Exchange.Resource
	}
	return k
}

// cachedCredential returns the reused credential for key while it has more
// than tokenReuseMargin left. This cache lives in memory only.
func cachedCredential(key string) (AdapterCredential, bool) {
	tokenMu.Lock()
	defer tokenMu.Unlock()
	t, ok := tokenCache[key]
	if !ok || !time.Now().Add(tokenReuseMargin).Before(t.exp) {
		return AdapterCredential{}, false
	}
	return t.cred, true
}

// storeCredential keeps a credential for reuse only when every token in it
// has a readable exp (zero exp means one has not); otherwise it forgets key.
func storeCredential(key string, c AdapterCredential, exp time.Time) {
	tokenMu.Lock()
	defer tokenMu.Unlock()
	if exp.IsZero() {
		delete(tokenCache, key)
		return
	}
	tokenCache[key] = cachedToken{cred: c, exp: exp}
}

func dropCredential(key string) {
	tokenMu.Lock()
	defer tokenMu.Unlock()
	delete(tokenCache, key)
}

// runPlugin runs the plugin at path once for op: it writes one request of the
// given envelope kind to stdin, reads one response and returns its result. A
// failure is an *AdapterError (a missing code becomes unavailable), never
// wrapped; deadlineEnv names the variable that carries the plugin's deadline.
func runPlugin(path, kind, deadlineEnv, op string, config json.RawMessage, args any, timeout time.Duration, stderr io.Writer, host string, cred *AdapterCredential) (json.RawMessage, error) {
	var argRaw json.RawMessage
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		argRaw = b
	}
	req, err := json.Marshal(AdapterRequest{Protocol: AdapterProtocol, Kind: kind, Op: op, Config: config, Args: argRaw, Credential: cred})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, op)
	cmd.Stdin = bytes.NewReader(req)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = stderr
	// Scrub every credential core knows of (the minted or resolved envelope
	// values and the host's token_env value) from the plugin's stderr and errors.
	bound := boundSecrets(host)
	if cred != nil || len(bound) > 0 {
		secrets := append(loginSecretList(), bound...)
		if cred != nil {
			secrets = append(secrets, cred.Token, cred.Gateway)
		}
		rw := newRedactWriter(stderr, secrets...)
		defer rw.Close()
		cmd.Stderr = rw
	}
	cmd.Env = append(pluginEnviron(kind, host), deadlineEnv+"="+time.Now().Add(pluginDeadline(timeout)).UTC().Format(time.RFC3339Nano))
	cmd.WaitDelay = time.Second
	runErr := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, &AdapterError{Code: ErrCodeUnavailable, Message: fmt.Sprintf("timed out after %s", timeout)}
	}
	var resp AdapterResponse
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &resp); err != nil {
		msg := "no JSON response"
		if out.Len() > 0 {
			msg = "non-JSON output: " + truncateRunes(strings.TrimSpace(out.String()), 80)
		}
		if runErr != nil {
			msg += " (" + runErr.Error() + ")"
		}
		return nil, &AdapterError{Code: ErrCodeUnavailable, Message: redactCredential(msg, cred, bound...)}
	}
	if resp.Error != nil {
		if resp.Error.Code == "" {
			resp.Error.Code = ErrCodeUnavailable
		}
		resp.Error.Message = redactCredential(resp.Error.Message, cred, bound...)
		if len(resp.Error.Detail) > 0 {
			resp.Error.Detail = json.RawMessage(redactCredential(string(resp.Error.Detail), cred, bound...))
		}
		return nil, resp.Error
	}
	if runErr != nil {
		return nil, &AdapterError{Code: ErrCodeUnavailable, Message: runErr.Error()}
	}
	if resp.Result == nil {
		return nil, &AdapterError{Code: ErrCodeUnavailable, Message: "response has neither result nor error"}
	}
	return resp.Result, nil
}

// redactCredential removes the minted token and gateway identity from s, so a
// plugin that echoes them in an error does not put them in qrtx's output.
// The plugin's stderr is scrubbed by redactWriter.
func redactCredential(s string, cred *AdapterCredential, extra ...string) string {
	s = scrubLoginSecrets(s)
	secrets := append([]string{}, extra...)
	if cred != nil {
		secrets = append(secrets, cred.Token, cred.Gateway)
	}
	for _, secret := range secrets {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "[redacted]")
		}
	}
	return s
}

// minSecretLen is the shortest bound environment value core redacts: a shorter
// one would mangle ordinary words in output.
const minSecretLen = 6

// boundSecrets is the value of every token_env variable bound for host (every
// host when host is empty), which the plugin reads itself and core therefore
// never sees in an envelope. They join the envelope credential in what core
// scrubs from plugin stderr and errors (D15).
func boundSecrets(host string) []string {
	p, err := kit.CredentialsPath()
	if err != nil {
		return nil
	}
	binds, err := kit.LoadBindings(p)
	if err != nil {
		return nil
	}
	host = strings.ToLower(host)
	var out []string
	for h, b := range binds {
		if (host != "" && h != host) || b.TokenEnv == "" {
			continue
		}
		if v := strings.TrimSpace(os.Getenv(b.TokenEnv)); len(v) >= minSecretLen {
			out = append(out, v)
		}
	}
	return out
}

// redactLineMax bounds the line redactWriter buffers (a variable for tests).
var redactLineMax = 1 << 20

// redactWriter passes a plugin's stderr on line by line with the secrets
// replaced by [redacted]. A token can arrive across two writes, so a line is
// held until its newline (or Close); a line over redactLineMax is withheld,
// because the text before a cut could end in half a token.
type redactWriter struct {
	mu       sync.Mutex
	w        io.Writer
	secrets  []string
	buf      []byte
	dropping bool
	closed   bool
}

func newRedactWriter(w io.Writer, secrets ...string) *redactWriter {
	rw := &redactWriter{w: w}
	for _, s := range secrets {
		if s != "" {
			rw.secrets = append(rw.secrets, s)
		}
	}
	return rw
}

func (r *redactWriter) scrub(b []byte) []byte {
	s := string(b)
	for _, secret := range r.secrets {
		s = strings.ReplaceAll(s, secret, "[redacted]")
	}
	return []byte(s)
}

func (r *redactWriter) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return len(p), nil
	}
	rest := p
	for len(rest) > 0 {
		i := bytes.IndexByte(rest, '\n')
		chunk := rest
		if i >= 0 {
			chunk = rest[:i+1]
		}
		rest = rest[len(chunk):]
		if !r.dropping {
			r.buf = append(r.buf, chunk...)
			if len(r.buf) > redactLineMax {
				r.buf, r.dropping = nil, true
			}
		}
		if i < 0 {
			continue
		}
		var out []byte
		if r.dropping {
			out = []byte("[line too long, withheld]\n")
		} else {
			out = r.scrub(r.buf)
		}
		r.buf, r.dropping = nil, false
		if _, err := r.w.Write(out); err != nil {
			return len(p) - len(rest), err
		}
	}
	return len(p), nil
}

// Close writes what is left of an unfinished line, scrubbed, and ignores any
// later write (a killed plugin's copy goroutine can still be writing).
func (r *redactWriter) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	var out []byte
	switch {
	case r.dropping:
		out = []byte("[line too long, withheld]\n")
	case len(r.buf) > 0:
		out = r.scrub(r.buf)
	}
	r.buf = nil
	if len(out) == 0 {
		return nil
	}
	_, err := r.w.Write(out)
	return err
}

// pluginBaseEnv reports whether a plugin may see the variable name by default:
// the process basics, locale, proxy and certificate settings, XDG and Windows
// profile directories, the race detector's GORACE and every QRTX_ variable.
func pluginBaseEnv(name string) bool {
	up := strings.ToUpper(name)
	switch up {
	case "PATH", "HOME", "USERPROFILE", "SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "TMPDIR", "TEMP", "TMP",
		"APPDATA", "LOCALAPPDATA", "PROGRAMDATA", "USER", "USERNAME", "LOGNAME", "SHELL", "TERM", "TZ", "LANG", "LANGUAGE",
		"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY",
		// GORACE tunes a race-built binary (CI sets atexit_sleep_ms=0, since
		// the test binary runs as the plugin); it holds no secret.
		"GORACE":
		return true
	}
	for _, p := range []string{"XDG_", "LC_", "SSL_CERT_", "QRTX_"} {
		if strings.HasPrefix(up, p) {
			return true
		}
	}
	return false
}

// wikiCloudEnv reports whether name is a variable the object-store wiki
// plugins' SDK credential chains read (qrtx-wiki-s3, qrtx-wiki-gcs): they
// cannot say beforehand which one they need, so a wiki plugin gets them by
// prefix.
func wikiCloudEnv(name string) bool {
	up := strings.ToUpper(name)
	for _, p := range []string{"AWS_", "GOOGLE_", "CLOUDSDK_", "AZURE_"} {
		if strings.HasPrefix(up, p) {
			return true
		}
	}
	return false
}

// wikiGitEnv reports whether name is a variable the git-backed wiki plugin
// (qrtx-wiki-github) needs for git and ssh to find the user's own identity:
// the ssh agent socket and git's GIT_* settings (GIT_SSH_COMMAND,
// GIT_ASKPASS, GIT_CONFIG_*). Tokens (GH_TOKEN, GITHUB_TOKEN) are not passed:
// a credential helper reads its own store through HOME.
func wikiGitEnv(name string) bool {
	up := strings.ToUpper(name)
	return up == "SSH_AUTH_SOCK" || strings.HasPrefix(up, "GIT_")
}

// pluginEnviron is the environment a plugin starts with: the base set, the
// env_allow list from oidc.yaml, and the token_env and email_env variables of
// the bound hosts (only host's once a plugin has reported it, else every
// host's, because released plugins resolve them before answering
// capabilities). A token_command or token_keychain key is resolved by core and
// sent in the envelope, so it never widens the environment: no plugin sees the
// process environment because of how a host's key is stored. An unreadable
// credentials file leaves the base set; the plugin reports the error itself.
func pluginEnviron(kind, host string) []string {
	wikiKind := kind == wiki.Kind
	all := os.Environ()
	allow := map[string]bool{}
	if p, err := kit.OIDCPath(); err == nil {
		if f, err := kit.LoadOIDC(p); err == nil {
			for _, n := range f.EnvAllow {
				allow[n] = true
			}
		}
	}
	if p, err := kit.CredentialsPath(); err == nil {
		if binds, err := kit.LoadBindings(p); err == nil {
			host = strings.ToLower(host)
			for h, b := range binds {
				if host != "" && h != host {
					continue
				}
				if b.TokenEnv != "" {
					allow[b.TokenEnv] = true
				}
				if b.EmailEnv != "" {
					allow[b.EmailEnv] = true
				}
			}
		}
	}
	env := make([]string, 0, len(all))
	for _, kv := range all {
		name, _, _ := strings.Cut(kv, "=")
		if allow[name] || pluginBaseEnv(name) || (wikiKind && (wikiCloudEnv(name) || wikiGitEnv(name))) {
			env = append(env, kv)
		}
	}
	return withoutLoginSecrets(env)
}

// hasTokenCommandBinding reports whether credentials.yaml binds any host with
// token_command (an unreadable file counts as none).
func hasTokenCommandBinding() bool {
	p, err := kit.CredentialsPath()
	if err != nil {
		return false
	}
	binds, err := kit.LoadBindings(p)
	if err != nil {
		return false
	}
	for _, b := range binds {
		if b.TokenCommand != "" {
			return true
		}
	}
	return false
}

// call checks capabilities (once per process) before any other operation.
func (e *execTracker) call(op string, args any, out any) error {
	caps, err := e.Capabilities()
	if err != nil {
		return err
	}
	if !caps.Has(op) {
		return e.fail(op, &AdapterError{Code: ErrCodeUnsupported, Message: "not declared in capabilities"})
	}
	raw, err := e.run(op, args)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return e.fail(op, &AdapterError{Code: ErrCodeUnavailable, Message: "malformed result: " + err.Error()})
	}
	return nil
}

func (e *execTracker) Capabilities() (caps TrackerCaps, err error) {
	if e.bound != nil {
		defer func() {
			if err != nil {
				e.bound.failed.Store(true)
			}
		}()
	}
	if e.caps != nil {
		return *e.caps, nil
	}
	if e.resolve != nil {
		if err := e.resolve(e); err != nil {
			return TrackerCaps{}, e.fail(OpEnsurePlace, err)
		}
		e.resolve = nil
	}
	raw, err := e.run(OpCapabilities, struct{}{})
	if err != nil {
		var ae *AdapterError
		if errors.As(err, &ae) && ae.Code == ErrCodeAuth {
			if h := oidcHint(); h != "" {
				wrapped := *ae
				wrapped.Message += h
				return TrackerCaps{}, e.fail(OpCapabilities, &wrapped)
			}
		}
		return TrackerCaps{}, err
	}
	if err := json.Unmarshal(raw, &caps); err != nil {
		return TrackerCaps{}, e.fail(OpCapabilities, &AdapterError{Code: ErrCodeUnavailable, Message: "malformed capabilities: " + err.Error()})
	}
	if !containsString(caps.Protocols, AdapterProtocol) {
		return TrackerCaps{}, e.fail(OpCapabilities, &AdapterError{Code: ErrCodeUnsupported,
			Message: fmt.Sprintf("plugin speaks %v, qrtx speaks [%s]; no shared protocol version", caps.Protocols, AdapterProtocol)})
	}
	e.caps = &caps
	e.host = strings.ToLower(caps.Host)
	return caps, nil
}

func (e *execTracker) checkIssue(op string, is Issue) (Issue, error) {
	if err := is.Validate(); err != nil {
		return Issue{}, e.fail(op, &AdapterError{Code: ErrCodeUnavailable, Message: "invalid issue in result: " + err.Error()})
	}
	return is, nil
}

// maxListPages caps the pages one ListIssues call follows.
var maxListPages = 50

func (e *execTracker) ListIssues(f IssueFilter) ([]Issue, error) {
	all, _, err := e.listComplete(f)
	return all, err
}

// listComplete is ListIssues that also says whether the listing ended on its
// own (complete) or at the page cap (not complete).
func (e *execTracker) listComplete(f IssueFilter) ([]Issue, bool, error) {
	return e.listKept(f, nil)
}

// listKept is listComplete over the issues keep accepts (nil keeps all), so a
// dropped issue never counts toward f.Limit.
func (e *execTracker) listKept(f IssueFilter, keep func(Issue) bool) ([]Issue, bool, error) {
	var all []Issue
	complete := false
	for page := 0; page < maxListPages; page++ {
		var res struct {
			Issues []Issue `json:"issues"`
			Cursor string  `json:"cursor"`
		}
		if err := e.call(OpListIssues, map[string]any{"filter": f}, &res); err != nil {
			return nil, false, err
		}
		for _, is := range res.Issues {
			if _, err := e.checkIssue(OpListIssues, is); err != nil {
				return nil, false, err
			}
			if keep == nil || keep(is) {
				all = append(all, is)
			}
		}
		if res.Cursor == "" || (f.Limit > 0 && len(all) >= f.Limit) {
			complete = true
			break
		}
		f.Cursor = res.Cursor
	}
	if f.Limit > 0 && len(all) > f.Limit {
		all = all[:f.Limit]
	}
	if all == nil {
		all = []Issue{}
	}
	return all, complete, nil
}

func (e *execTracker) GetIssue(id string) (Issue, error) {
	var is Issue
	if err := e.call(OpGetIssue, map[string]any{"id": id}, &is); err != nil {
		return Issue{}, err
	}
	return e.checkIssue(OpGetIssue, is)
}

// needParent refuses a parent write to a plugin that does not declare parent
// support, before anything is sent: such a plugin would ignore the field.
func (e *execTracker) needParent(op string) error {
	caps, err := e.Capabilities()
	if err != nil {
		return err
	}
	if !caps.Parent {
		return e.fail(op, noParentSupport())
	}
	return nil
}

// needAssign refuses an assignee write to a plugin that does not declare
// assign, before anything is sent: such a plugin would ignore the field.
func (e *execTracker) needAssign(op string) error {
	caps, err := e.Capabilities()
	if err != nil {
		return err
	}
	if !caps.Assign {
		return e.fail(op, noAssignSupport())
	}
	return nil
}

func noAssignSupport() *AdapterError {
	return &AdapterError{Code: ErrCodeUnsupported, Message: "the backend does not declare assign support (is its plugin up to date?)"}
}

func noParentSupport() *AdapterError {
	return &AdapterError{Code: ErrCodeUnsupported, Message: "the backend does not declare parent support (is its plugin up to date?)"}
}

func (e *execTracker) CreateIssue(in CreateIssueInput) (Issue, error) {
	if err := e.refused(); err != nil {
		return Issue{}, err
	}
	if in.Parent != "" {
		if err := e.needParent(OpCreateIssue); err != nil {
			return Issue{}, err
		}
	}
	var is Issue
	if err := e.call(OpCreateIssue, in, &is); err != nil {
		return Issue{}, err
	}
	return e.checkIssue(OpCreateIssue, is)
}

func (e *execTracker) UpdateIssue(id string, in UpdateIssueInput) (Issue, error) {
	if err := e.refused(); err != nil {
		return Issue{}, err
	}
	args := map[string]any{"id": id}
	if in.Title != nil {
		args["title"] = *in.Title
	}
	if in.Description != nil {
		args["description"] = *in.Description
	}
	if in.Labels != nil {
		args["labels"] = in.Labels
	}
	if len(in.AddRefs) > 0 {
		args["add_sdd"] = in.AddRefs
	}
	if len(in.AddLinks) > 0 {
		args["add_links"] = in.AddLinks
	}
	if len(in.RemoveLinks) > 0 {
		args["remove_links"] = in.RemoveLinks
	}
	if in.Priority != nil {
		args["priority"] = *in.Priority
	}
	if in.SetParent != nil {
		if err := e.needParent(OpUpdateIssue); err != nil {
			return Issue{}, err
		}
		args["set_parent"] = *in.SetParent
	}
	if in.SetAssignee != nil {
		if err := e.needAssign(OpUpdateIssue); err != nil {
			return Issue{}, err
		}
		args["set_assignee"] = *in.SetAssignee
	}
	var is Issue
	if err := e.call(OpUpdateIssue, args, &is); err != nil {
		return Issue{}, err
	}
	return e.checkIssue(OpUpdateIssue, is)
}

func (e *execTracker) TransitionIssue(id, category, native string) (Issue, error) {
	if err := e.refused(); err != nil {
		return Issue{}, err
	}
	args := map[string]any{"id": id, "category": category}
	if native != "" {
		args["native"] = native
	}
	var is Issue
	if err := e.call(OpTransitionIssue, args, &is); err != nil {
		return Issue{}, err
	}
	return e.checkIssue(OpTransitionIssue, is)
}

func (e *execTracker) Comment(id, markdown, clientRef string) error {
	if err := e.refused(); err != nil {
		return err
	}
	return e.call(OpComment, map[string]any{"id": id, "markdown": markdown, "client_ref": clientRef}, nil)
}

// adapterCode returns the adapter error code inside err, or "".
func adapterCode(err error) string {
	var ae *AdapterError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

// pluginDeadline is the deadline handed to the plugin: a margin before qrtx
// kills it, so a stalled request is reported by the plugin with what it was
// doing instead of an opaque "timed out" from sdd.
func pluginDeadline(timeout time.Duration) time.Duration {
	margin := timeout / 10
	if margin > 3*time.Second {
		margin = 3 * time.Second
	}
	return timeout - margin
}
