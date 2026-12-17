package kit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"gopkg.in/yaml.v3"
)

// Binding is one host's entry in the user-level credentials file. It names
// where the secret comes from, never the secret itself, and which repos or
// projects (scopes) the credential may be used for.
type Binding struct {
	TokenEnv     string   `yaml:"token_env,omitempty"`
	EmailEnv     string   `yaml:"email_env,omitempty"`
	TokenCommand string   `yaml:"token_command,omitempty"`
	Scopes       []string `yaml:"scopes,omitempty"`
	// Keyless means the tracker takes no key from this machine: the request
	// carries only a gateway identity, and a proxy in front adds the key.
	Keyless bool `yaml:"keyless,omitempty"`
	// TokenKeychain names an OS keychain item (service qrtx-credential) that
	// holds the key. Only qrtx core reads it, and sends the key to the plugin.
	TokenKeychain string `yaml:"token_keychain,omitempty"`
	// Owner, Expires and Rotated (YYYY-MM-DD) say who answers for a static
	// secret and when it lapses; `qrtx tracker check` warns near Expires.
	Owner   string `yaml:"owner,omitempty"`
	Expires string `yaml:"expires,omitempty"`
	Rotated string `yaml:"rotated,omitempty"`
}

// hasSource reports whether the binding names a key source.
func (b Binding) hasSource() bool {
	return b.TokenEnv != "" || b.TokenCommand != "" || b.TokenKeychain != ""
}

// ScopeAllowed reports whether scope (a repo or project) may use this binding.
func (b Binding) ScopeAllowed(scope string) bool { return scopeAllowed(b, scope) }

// DateLayout is the date format of a binding's expires and rotated.
const DateLayout = "2006-01-02"

// Creds is a resolved credential for one request.
type Creds struct {
	Token string
	Email string
	// Keyless is set for a keyless binding: Token stays empty and the request
	// needs a gateway identity (NewClient checks it).
	Keyless bool
	// Gateway is a gateway identity (an OIDC token for an identity-aware
	// proxy), sent in Proxy-Authorization beside the tracker credential.
	Gateway string
}

// CredentialsPath is $QRTX_CREDENTIALS, else <user config dir>/qrtx/credentials.yaml
// ($XDG_CONFIG_HOME or ~/.config on Unix, %AppData% on Windows).
func CredentialsPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("QRTX_CREDENTIALS")); p != "" {
		return p, nil
	}
	var dir string
	switch x := os.Getenv("XDG_CONFIG_HOME"); {
	case runtime.GOOS == "windows":
		d, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = d
	case x != "":
		dir = x
	default:
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "qrtx", "credentials.yaml"), nil
}

var bindingKeys = map[string]bool{"token_env": true, "email_env": true, "token_command": true, "scopes": true, "keyless": true, "token_keychain": true, "owner": true, "expires": true, "rotated": true}

// metaDate reads a date value of a binding: a YYYY-MM-DD string (YAML may hand
// back a timestamp for an unquoted one).
func metaDate(v any) (string, bool) {
	switch d := v.(type) {
	case time.Time:
		return d.Format(DateLayout), true
	case string:
		if t, err := time.Parse(DateLayout, d); err == nil {
			return t.Format(DateLayout), true
		}
	}
	return "", false
}

var secretKeys = map[string]bool{"token": true, "password": true, "secret": true, "api_token": true, "api_key": true}

// LoadBindings reads the credentials file. A missing file has no bindings.
func LoadBindings(path string) (map[string]Binding, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]Binding{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Hosts map[string]map[string]any `yaml:"hosts"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	out := map[string]Binding{}
	for host, fields := range doc.Hosts {
		for k := range fields {
			if secretKeys[k] {
				return nil, fmt.Errorf("%s: host %s has %q: literal tokens are not allowed; use token_env or token_command", path, host, k)
			}
			if !bindingKeys[k] {
				return nil, fmt.Errorf("%s: host %s has unknown key %q", path, host, k)
			}
		}
		// The re-marshal below would let a string such as "yes" pass for a
		// bool, so the raw value must already be one.
		if v, ok := fields["keyless"]; ok {
			if _, isBool := v.(bool); !isBool {
				return nil, fmt.Errorf("%s: host %s: keyless must be true or false", path, host)
			}
		}
		// Dates are read from the raw value (YAML turns an unquoted one into a
		// timestamp) and kept out of the re-marshal below.
		meta := map[string]string{}
		for _, k := range []string{"expires", "rotated"} {
			if v, ok := fields[k]; ok {
				d, okd := metaDate(v)
				if !okd {
					return nil, fmt.Errorf("%s: host %s: %s must be a date written YYYY-MM-DD", path, host, k)
				}
				meta[k] = d
				delete(fields, k)
			}
		}
		if v, ok := fields["owner"]; ok {
			if _, isStr := v.(string); !isStr {
				return nil, fmt.Errorf("%s: host %s: owner must be a string", path, host)
			}
		}
		b, _ := yaml.Marshal(fields)
		var bind Binding
		if err := yaml.Unmarshal(b, &bind); err != nil {
			return nil, fmt.Errorf("%s: host %s: %v", path, host, err)
		}
		bind.Expires, bind.Rotated = meta["expires"], meta["rotated"]
		if bind.Keyless && (bind.hasSource() || bind.EmailEnv != "") {
			return nil, fmt.Errorf("%s: host %s: keyless cannot be combined with token_env, token_command, token_keychain or email_env", path, host)
		}
		if bind.TokenKeychain != "" && (bind.TokenEnv != "" || bind.TokenCommand != "") {
			return nil, fmt.Errorf("%s: host %s: token_keychain cannot be combined with token_env or token_command", path, host)
		}
		out[strings.ToLower(host)] = bind
	}
	return out, nil
}

func authErr(format string, a ...any) error {
	return &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: fmt.Sprintf(format, a...)}
}

// unboundError is the auth error for a host with no binding at all. capabilities
// tolerates it (core learns host and auth_schemes before any binding, S17) but
// still fails for a bound host whose scope or secret is wrong, as before.
type unboundError struct{ *tracker.AdapterError }

func (e *unboundError) Unwrap() error { return e.AdapterError }

func isUnbound(err error) bool {
	var u *unboundError
	return errors.As(err, &u)
}

// hostIsKeyless reports whether credentials.yaml binds hostport keyless (an
// unreadable file or a missing entry counts as not keyless).
func hostIsKeyless(hostport string) bool {
	path, err := CredentialsPath()
	if err != nil {
		return false
	}
	binds, err := LoadBindings(path)
	if err != nil {
		return false
	}
	return binds[strings.ToLower(hostport)].Keyless
}

// bindingEmail resolves the email_env of hostport's binding ("" when the host
// has no binding, or none names an email). An empty variable is an auth error,
// as it is in ResolveCredentials.
func bindingEmail(hostport string) (string, error) {
	path, err := CredentialsPath()
	if err != nil {
		return "", nil
	}
	binds, err := LoadBindings(path)
	if err != nil {
		return "", nil
	}
	host := strings.ToLower(hostport)
	b := binds[host]
	if b.EmailEnv == "" {
		return "", nil
	}
	email := strings.TrimSpace(os.Getenv(b.EmailEnv))
	if email == "" {
		return "", authErr("environment variable %s (bound to host %s in %s) is empty", b.EmailEnv, host, path)
	}
	return email, nil
}

func scopeAllowed(b Binding, scope string) bool {
	for _, s := range b.Scopes {
		if s == "*" || strings.EqualFold(s, scope) {
			return true
		}
	}
	return false
}

// Credentials resolves the credential bound to hostport (exact, port
// included when the URL has one) for scope (a repo or project). An unbound
// host, a scope outside the binding's scopes, or an empty source is an auth
// error naming what is missing and the file.
func Credentials(hostport, scope string) (Creds, error) {
	return ResolveCredentials(hostport, scope, ResolveOptions{})
}

// ResolveOptions changes how ResolveCredentials treats a key source.
type ResolveOptions struct {
	// Keychain reads a token_keychain item. Only qrtx core sets it; a plugin
	// leaves it nil and refuses such a binding.
	Keychain func(name string) (string, error)
	// NoRun checks a token_command or token_keychain binding (file, scope)
	// without running the command or reading the keychain, for capabilities.
	NoRun bool
}

// ResolveCredentials is Credentials with options: core resolves token_command
// and token_keychain bindings with it and hands the value to the plugin.
func ResolveCredentials(hostport, scope string, opt ResolveOptions) (Creds, error) {
	path, err := CredentialsPath()
	if err != nil {
		return Creds{}, authErr("cannot locate the credentials file: %v", err)
	}
	binds, err := LoadBindings(path)
	if err != nil {
		return Creds{}, authErr("%v", err)
	}
	host := strings.ToLower(hostport)
	b, ok := binds[host]
	if !ok {
		return Creds{}, &unboundError{authErr("host %s is not bound in %s; run `qrtx tracker setup` or add hosts.%s there", host, path, host).(*tracker.AdapterError)}
	}
	if !scopeAllowed(b, scope) {
		return Creds{}, authErr("%s is not in the scopes bound to host %s in %s", scope, host, path)
	}
	var c Creds
	switch {
	case b.Keyless:
		// No key from this machine: the gateway identity travels alone.
		return Creds{Keyless: true}, nil
	case b.TokenEnv != "":
		c.Token = strings.TrimSpace(os.Getenv(b.TokenEnv))
		if c.Token == "" {
			return Creds{}, authErr("environment variable %s (bound to host %s in %s) is empty", b.TokenEnv, host, path)
		}
	case b.TokenCommand != "":
		if opt.NoRun {
			return Creds{}, nil
		}
		tok, err := runTokenCommand(b.TokenCommand, host, scope)
		if err != nil {
			return Creds{}, authErr("token_command for host %s in %s: %v", host, path, err)
		}
		c.Token = tok
	case b.TokenKeychain != "":
		if opt.NoRun {
			return Creds{}, nil
		}
		if opt.Keychain == nil {
			return Creds{}, authErr("host %s in %s uses token_keychain %q, which only qrtx core reads: run `qrtx self-update` and `qrtx plugin update`", host, path, b.TokenKeychain)
		}
		tok, err := opt.Keychain(b.TokenKeychain)
		if err != nil {
			return Creds{}, authErr("token_keychain %q for host %s in %s: %v; store the key with `qrtx tracker secret set %s`", b.TokenKeychain, host, path, err, b.TokenKeychain)
		}
		c.Token = strings.TrimSpace(tok)
		if c.Token == "" {
			return Creds{}, authErr("token_keychain %q for host %s in %s is empty; store the key with `qrtx tracker secret set %s`", b.TokenKeychain, host, path, b.TokenKeychain)
		}
	default:
		return Creds{}, authErr("host %s in %s has no token_env, token_command or token_keychain", host, path)
	}
	if b.EmailEnv != "" {
		c.Email = strings.TrimSpace(os.Getenv(b.EmailEnv))
		if c.Email == "" {
			return Creds{}, authErr("environment variable %s (bound to host %s in %s) is empty", b.EmailEnv, host, path)
		}
	}
	return c, nil
}

// ClientSecretCommandTimeout is how long client_secret_command may run. It
// stays under core's login lock wait (40 seconds): the command runs inside
// login.lock.
const ClientSecretCommandTimeout = 30 * time.Second

// RunSecretCommand runs a shell command (sh -c, cmd /C on Windows) with env
// and stops it after timeout, closing its pipes a few seconds later even when
// a child it started still holds them. stdin is not connected. It returns
// stdout and stderr as printed; the caller decides what may be shown.
func RunSecretCommand(command string, env []string, timeout time.Duration) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Env = env
	cmd.WaitDelay = 2 * time.Second
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	if err != nil && ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("timed out after %s", timeout)
	}
	return out.String(), errb.String(), err
}

func runTokenCommand(command, host, scope string) (string, error) {
	stdout, stderr, err := RunSecretCommand(command, append(os.Environ(), "QRTX_CRED_HOST="+host, "QRTX_CRED_SCOPE="+scope), 10*time.Second)
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, CommandDetail(stderr, stdout))
	}
	tok := strings.TrimSpace(stdout)
	if tok == "" {
		return "", fmt.Errorf("printed no token")
	}
	return tok, nil
}

// CommandDetail is what a failing token_command may say: the first line of its
// stderr, cut to 200 characters, with whatever it printed on stdout (a token
// that came out before the failure) replaced by [redacted].
func CommandDetail(stderr, stdout string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	if secret := strings.TrimSpace(stdout); secret != "" {
		line = strings.ReplaceAll(line, secret, "[redacted]")
	}
	if r := []rune(line); len(r) > 200 {
		line = string(r[:200])
	}
	return line
}

// sameBinding reports whether two bindings would write the same entry.
func sameBinding(a, b Binding) bool {
	return a.TokenEnv == b.TokenEnv && a.EmailEnv == b.EmailEnv && a.TokenCommand == b.TokenCommand &&
		a.TokenKeychain == b.TokenKeychain && a.Keyless == b.Keyless &&
		a.Owner == b.Owner && a.Expires == b.Expires && a.Rotated == b.Rotated &&
		strings.Join(a.Scopes, "\x00") == strings.Join(b.Scopes, "\x00")
}

// BindHost adds or merges a binding for host in the credentials file at path.
// Scopes are merged; the sources are replaced. It returns changed=false and
// leaves the file untouched when nothing would change.
func BindHost(path, host string, b Binding) (bool, error) {
	if b.Keyless && (b.hasSource() || b.EmailEnv != "") {
		return false, fmt.Errorf("binding for %s: keyless cannot be combined with token_env, token_command, token_keychain or email_env", host)
	}
	if b.TokenKeychain != "" && (b.TokenEnv != "" || b.TokenCommand != "") {
		return false, fmt.Errorf("binding for %s: token_keychain cannot be combined with token_env or token_command", host)
	}
	if !b.Keyless && !b.hasSource() {
		return false, fmt.Errorf("binding for %s needs token_env, token_command, token_keychain or keyless", host)
	}
	if len(b.Scopes) == 0 {
		return false, fmt.Errorf("binding for %s needs at least one scope", host)
	}
	binds, err := LoadBindings(path)
	if err != nil {
		return false, err
	}
	host = strings.ToLower(host)
	merged := b
	if have, ok := binds[host]; ok {
		set := map[string]bool{}
		var scopes []string
		for _, s := range append(append([]string{}, have.Scopes...), b.Scopes...) {
			if !set[s] {
				set[s] = true
				scopes = append(scopes, s)
			}
		}
		merged.Scopes = scopes
		// A setup run names no metadata; the binding keeps what it had.
		if merged.Owner == "" && merged.Expires == "" && merged.Rotated == "" {
			merged.Owner, merged.Expires, merged.Rotated = have.Owner, have.Expires, have.Rotated
		}
		if sameBinding(have, merged) {
			return false, nil
		}
	}
	binds[host] = merged
	hosts := make([]string, 0, len(binds))
	for h := range binds {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	var buf bytes.Buffer
	buf.WriteString("# qrtx tracker credentials: where each host's token comes from, never the token.\n# Written by `qrtx tracker setup`; see docs/providers.md.\nhosts:\n")
	for _, h := range hosts {
		one, _ := yaml.Marshal(map[string]Binding{h: binds[h]})
		for _, line := range strings.Split(strings.TrimRight(string(one), "\n"), "\n") {
			buf.WriteString("  " + line + "\n")
		}
	}
	if err := WriteSecretFile(path, buf.Bytes()); err != nil {
		return false, err
	}
	return true, nil
}
