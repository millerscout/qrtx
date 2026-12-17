package kit

import (
	"bytes"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// LoginBinding is one host's entry in login.yaml: how `qrtx tracker login`
// signs a person in at an OIDC issuer, and which token core then mints from
// the stored refresh token. It names an environment variable for a client
// secret, never the secret, and holds no token.
type LoginBinding struct {
	Issuer string `yaml:"issuer"`
	// ClientID is the public client id; it is also the default audience.
	ClientID string `yaml:"client_id"`
	// ClientSecretEnv names an environment variable core reads at the token
	// exchange, for an IdP that insists on a secret even with PKCE.
	ClientSecretEnv string `yaml:"client_secret_env,omitempty"`
	// ClientSecretFile names a file holding the client secret: the OAuth
	// client JSON (installed.client_secret or web.client_secret) or a one-line
	// file. It is a path, never the secret; a leading ~, $HOME and
	// %USERPROFILE% are expanded when core reads it. Google's desktop client
	// secret is not confidential and is shared by file.
	ClientSecretFile string `yaml:"client_secret_file,omitempty"`
	// ClientSecretCommand is a shell command that prints the client secret on
	// stdout, as an OAuth client JSON or one line. Core runs it whenever it
	// needs the secret (login, refresh, logout) and keeps the output in memory
	// only. It is a reference, never the secret; not with the other two keys.
	ClientSecretCommand string `yaml:"client_secret_command,omitempty"`
	// LoginScopes are the OAuth scopes asked for at sign-in (openid is added).
	LoginScopes []string `yaml:"login_scopes,omitempty"`
	// Audience must appear in the minted token's aud; default ClientID.
	Audience string `yaml:"audience,omitempty"`
	// Token is the kind handed to the plugin: id (default) or access. An access
	// token is accepted only when it is a JWT, and then Audience is required.
	Token string `yaml:"token,omitempty"`
	// As is where the minted token goes: bearer (default, the tracker's
	// Authorization) or gateway (Proxy-Authorization, the tracker key stays
	// in credentials.yaml).
	As     string   `yaml:"as,omitempty"`
	Expect Expect   `yaml:"expect,omitempty"`
	Scopes []string `yaml:"scopes,omitempty"` // repos or projects the credential may serve
	// Exchange, when set, makes core trade the fresh ID token for a token whose
	// aud is Exchange.Audience (RFC 8693) and hand that token to the plugin.
	Exchange *LoginExchange `yaml:"exchange,omitempty"`
}

// LoginExchange is the RFC 8693 token-exchange target of a login host.
type LoginExchange struct {
	// Audience is the aud the exchanged token must carry.
	Audience string `yaml:"audience"`
	// Resource is the optional single resource indicator sent with the exchange.
	Resource string `yaml:"resource,omitempty"`
}

// LoginFile is the parsed login.yaml.
type LoginFile struct {
	Hosts map[string]LoginBinding
}

// LoginPath is $QRTX_LOGIN, else login.yaml beside the credentials file.
func LoginPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("QRTX_LOGIN")); p != "" {
		return p, nil
	}
	cp, err := CredentialsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(cp), "login.yaml"), nil
}

var loginHostKeys = map[string]bool{
	"issuer": true, "client_id": true, "client_secret_env": true, "client_secret_file": true, "client_secret_command": true, "login_scopes": true,
	"audience": true, "token": true, "as": true, "expect": true, "scopes": true,
	"exchange": true,
}

var loginExchangeKeys = map[string]bool{"audience": true, "resource": true}

// Slot returns the credential slot the minted token fills: bearer or gateway.
func (b LoginBinding) Slot() string {
	if b.As == "gateway" {
		return "gateway"
	}
	return "bearer"
}

// loginSecretKeys are refused in a login binding. The shared secretKeys has no
// client_secret, so login keeps its own list.
var loginSecretKeys = map[string]bool{
	"client_secret": true, "token_secret": true, "password": true, "refresh_token": true,
	"api_key": true, "api_token": true, "secret": true, "access_token": true, "id_token": true,
}

var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ScopeAllowed reports whether scope (a repo or project) is in the binding's scopes.
func (b LoginBinding) ScopeAllowed(scope string) bool {
	for _, s := range b.Scopes {
		if s == "*" || strings.EqualFold(s, scope) {
			return true
		}
	}
	return false
}

// WantAudience is the audience the minted token must carry.
func (b LoginBinding) WantAudience() string {
	if b.Audience != "" {
		return b.Audience
	}
	return b.ClientID
}

// TokenKind is id unless the binding says access.
func (b LoginBinding) TokenKind() string {
	if b.Token == "" {
		return "id"
	}
	return b.Token
}

// Mint is the oidc-style view of the binding, for the claim checks on the
// minted token. For an exchange host that is the exchanged token: it must carry
// the target audience, and expect is judged on the subject ID token instead.
func (b LoginBinding) Mint() Mint {
	if b.Exchange != nil {
		return Mint{Audience: b.Exchange.Audience, Token: "id"}
	}
	return Mint{Audience: b.WantAudience(), Token: b.TokenKind(), Expect: b.Expect}
}

// SubjectMint is the client-id view with expect, for the claim checks on the
// ID token that an exchange host presents as the subject token.
func (b LoginBinding) SubjectMint() Mint {
	return Mint{Audience: b.WantAudience(), Token: "id", Expect: b.Expect}
}

// IsLoopbackHost reports whether host (no port) is a loopback address or
// "localhost".
func IsLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// Validate checks one binding as LoadLogin does, for callers that build one.
func (b LoginBinding) Validate(host string) error {
	if b.Issuer == "" || b.ClientID == "" {
		return fmt.Errorf("login binding for %s needs issuer and client_id", host)
	}
	u, err := url.Parse(b.Issuer)
	if err != nil || u.Host == "" {
		return fmt.Errorf("login binding for %s: issuer %q is not a URL", host, b.Issuer)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && IsLoopbackHost(u.Hostname())) {
		return fmt.Errorf("login binding for %s: issuer %q must be https", host, b.Issuer)
	}
	if b.ClientSecretEnv != "" {
		if !envNameRE.MatchString(b.ClientSecretEnv) {
			return fmt.Errorf("login binding for %s: client_secret_env must be an environment variable name, not a secret", host)
		}
		if strings.HasPrefix(strings.ToUpper(b.ClientSecretEnv), "QRTX_") {
			return fmt.Errorf("login binding for %s: client_secret_env must not start with QRTX_ (that prefix reaches plugins)", host)
		}
	}
	if b.ClientSecretFile != "" && b.ClientSecretEnv != "" {
		return fmt.Errorf("login binding for %s: set client_secret_env or client_secret_file, not both", host)
	}
	if b.ClientSecretCommand != "" && (b.ClientSecretFile != "" || b.ClientSecretEnv != "") {
		return fmt.Errorf("login binding for %s: set one of client_secret_command, client_secret_file or client_secret_env, not several", host)
	}
	if b.ClientSecretCommand != "" && strings.TrimSpace(b.ClientSecretCommand) == "" {
		return fmt.Errorf("login binding for %s: client_secret_command must be a command", host)
	}
	if b.ClientSecretFile != "" && strings.TrimSpace(b.ClientSecretFile) == "" {
		return fmt.Errorf("login binding for %s: client_secret_file must be a path", host)
	}
	switch b.Token {
	case "", "id":
	case "access":
		if b.Audience == "" {
			return fmt.Errorf("login binding for %s: token: access needs an audience (an access token usually carries the API's audience, not the client_id)", host)
		}
	default:
		return fmt.Errorf("login binding for %s: token must be id or access", host)
	}
	switch b.As {
	case "", "bearer", "gateway":
	default:
		return fmt.Errorf("login binding for %s: as must be bearer or gateway", host)
	}
	if b.Exchange != nil {
		if strings.TrimSpace(b.Exchange.Audience) == "" {
			return fmt.Errorf("login binding for %s: exchange needs an audience (allowed keys: audience, resource)", host)
		}
		if b.Audience != "" {
			return fmt.Errorf("login binding for %s: exchange cannot be combined with a top-level audience (the target is exchange.audience; allowed keys: audience, resource)", host)
		}
		if b.Token == "access" {
			return fmt.Errorf("login binding for %s: exchange cannot be combined with token: access (the subject is always the ID token; allowed exchange keys: audience, resource)", host)
		}
	}
	if len(b.Scopes) == 0 {
		return fmt.Errorf("login binding for %s needs at least one scope", host)
	}
	return nil
}

// LoadLogin reads login.yaml. A missing file is empty. A literal secret, an
// unknown key, an incomplete binding, or a host that oidc.yaml also binds is
// an error naming the file and host.
func LoadLogin(path string) (LoginFile, error) {
	out := LoginFile{Hosts: map[string]LoginBinding{}}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	var top map[string]any
	if err := yaml.Unmarshal(raw, &top); err != nil {
		return out, fmt.Errorf("%s: %v", path, err)
	}
	for k := range top {
		if k != "hosts" {
			if loginSecretKeys[k] || secretKeys[k] {
				return out, fmt.Errorf("%s: has %q: literal secrets are not allowed", path, k)
			}
			return out, fmt.Errorf("%s: unknown key %q", path, k)
		}
	}
	var doc struct {
		Hosts map[string]map[string]any `yaml:"hosts"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return out, fmt.Errorf("%s: %v", path, err)
	}
	for host, fields := range doc.Hosts {
		for k, v := range fields {
			if k == "token" {
				if s, ok := v.(string); !ok || (s != "id" && s != "access") {
					return LoginFile{}, fmt.Errorf("%s: host %s has a literal token; token must be id or access", path, host)
				}
				continue
			}
			if k == "as" {
				if s, ok := v.(string); !ok || (s != "bearer" && s != "gateway") {
					return LoginFile{}, fmt.Errorf("%s: host %s: as must be bearer or gateway", path, host)
				}
				continue
			}
			if k == "client_secret_file" {
				if s, ok := v.(string); !ok || strings.TrimSpace(s) == "" {
					return LoginFile{}, fmt.Errorf("%s: host %s: client_secret_file must be a non-empty path string", path, host)
				}
				continue
			}
			if k == "client_secret_command" {
				if s, ok := v.(string); !ok || strings.TrimSpace(s) == "" {
					return LoginFile{}, fmt.Errorf("%s: host %s: client_secret_command must be a non-empty command string", path, host)
				}
				continue
			}
			if loginSecretKeys[k] || secretKeys[k] {
				return LoginFile{}, fmt.Errorf("%s: host %s has %q: literal secrets are not allowed; use client_secret_env to name an environment variable, client_secret_file to name a file or client_secret_command to name a command", path, host, k)
			}
			if k == "exchange" {
				m, ok := v.(map[string]any)
				if !ok {
					return LoginFile{}, fmt.Errorf("%s: host %s: exchange must be a map (allowed keys: audience, resource)", path, host)
				}
				for ek, ev := range m {
					if loginSecretKeys[ek] || secretKeys[ek] {
						return LoginFile{}, fmt.Errorf("%s: host %s: exchange has %q: literal secrets are not allowed (allowed keys: audience, resource)", path, host, ek)
					}
					if !loginExchangeKeys[ek] {
						return LoginFile{}, fmt.Errorf("%s: host %s: exchange has unknown key %q (allowed: audience, resource)", path, host, ek)
					}
					if s, ok := ev.(string); !ok || (ek == "audience" && strings.TrimSpace(s) == "") {
						return LoginFile{}, fmt.Errorf("%s: host %s: exchange.%s must be a non-empty string (allowed keys: audience, resource)", path, host, ek)
					}
				}
				if _, ok := m["audience"]; !ok {
					return LoginFile{}, fmt.Errorf("%s: host %s: exchange needs an audience (allowed keys: audience, resource)", path, host)
				}
				continue
			}
			if !loginHostKeys[k] {
				return LoginFile{}, fmt.Errorf("%s: host %s has unknown key %q", path, host, k)
			}
		}
		b, _ := yaml.Marshal(fields)
		var bind LoginBinding
		if err := yaml.Unmarshal(b, &bind); err != nil {
			return LoginFile{}, fmt.Errorf("%s: host %s: %v", path, host, err)
		}
		if err := bind.Validate(host); err != nil {
			return LoginFile{}, fmt.Errorf("%s: %s", path, err)
		}
		out.Hosts[strings.ToLower(host)] = bind
	}
	if len(out.Hosts) > 0 {
		if err := checkLoginOIDCOverlap(path, out); err != nil {
			return LoginFile{}, err
		}
	}
	return out, nil
}

// checkLoginOIDCOverlap refuses a host bound in both files. An oidc.yaml that
// cannot be read is not this file's error: the mint path reports it first.
func checkLoginOIDCOverlap(loginPath string, f LoginFile) error {
	op, err := OIDCPath()
	if err != nil {
		return nil
	}
	o, err := LoadOIDC(op)
	if err != nil {
		return nil
	}
	for h := range f.Hosts {
		if _, ok := o.Hosts[h]; ok {
			return fmt.Errorf("host %s is bound in both %s and %s; keep one", h, loginPath, op)
		}
	}
	return nil
}

// BindLogin adds or replaces host's binding in the login.yaml at path. It
// returns changed=false and leaves the file untouched when nothing changes. It
// never reads or writes oidc.yaml beyond checking for the same host.
func BindLogin(path, host string, b LoginBinding) (bool, error) {
	host = strings.ToLower(host)
	if err := b.Validate(host); err != nil {
		return false, err
	}
	f, err := LoadLogin(path)
	if err != nil {
		return false, err
	}
	if have, ok := f.Hosts[host]; ok {
		a, _ := yaml.Marshal(have)
		c, _ := yaml.Marshal(b)
		if bytes.Equal(a, c) {
			return false, nil
		}
	}
	f.Hosts[host] = b
	if err := checkLoginOIDCOverlap(path, f); err != nil {
		return false, err
	}
	hosts := make([]string, 0, len(f.Hosts))
	for h := range f.Hosts {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	var buf bytes.Buffer
	buf.WriteString("# qrtx login bindings: how `qrtx tracker login <host>` signs in, never a token or secret.\n# The refresh token lives only in the OS keychain; see docs/providers.md.\nhosts:\n")
	for _, h := range hosts {
		one, _ := yaml.Marshal(map[string]LoginBinding{h: f.Hosts[h]})
		for _, line := range strings.Split(strings.TrimRight(string(one), "\n"), "\n") {
			buf.WriteString("  " + line + "\n")
		}
	}
	if err := WriteSecretFile(path, buf.Bytes()); err != nil {
		return false, err
	}
	return true, nil
}

// homeDir is the user's home directory (a variable so tests can fail it).
var homeDir = os.UserHomeDir

// ExpandHome expands a leading "~/" (or "~\"), "$HOME", "${HOME}" and
// "%USERPROFILE%" in s to the user's home directory, and nothing else: any
// other variable stays literal, so a path or a helper argument never reads
// the environment by surprise. It errors when s needs the home directory and
// none can be determined. The expansion happens when the value is used; the
// file that holds s keeps the unexpanded text.
func ExpandHome(s string) (string, error) {
	needs := s == "~" || strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) ||
		strings.Contains(s, "$HOME") || strings.Contains(s, "${HOME}") ||
		strings.Contains(strings.ToUpper(s), "%USERPROFILE%")
	if !needs {
		return s, nil
	}
	home, err := homeDir()
	if err != nil || home == "" {
		return "", fmt.Errorf("cannot expand %q: the home directory is unknown", s)
	}
	if s == "~" || strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) {
		s = home + s[1:]
	}
	s = strings.ReplaceAll(s, "${HOME}", home)
	// $HOME only as a whole name: $HOMEDIR stays literal.
	s = homeVarRE.ReplaceAllString(s, strings.ReplaceAll(home, "$", "$$")+"${1}")
	s = userProfileRE.ReplaceAllLiteralString(s, home)
	return s, nil
}

var (
	homeVarRE     = regexp.MustCompile(`\$HOME([^A-Za-z0-9_]|$)`)
	userProfileRE = regexp.MustCompile(`(?i)%USERPROFILE%`)
)
