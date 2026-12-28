package kit

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Expect is the identity a minted token must carry. An empty field is not
// checked.
type Expect struct {
	Email string `yaml:"email,omitempty" json:"email,omitempty"`
	Sub   string `yaml:"sub,omitempty" json:"sub,omitempty"`
}

// Mint says how core mints one short-lived token: through a helper (an argv
// list, never a shell string) or a built-in CI source, for one audience.
type Mint struct {
	Helper   []string `yaml:"helper,omitempty"`
	Source   string   `yaml:"source,omitempty"` // github | google-metadata
	Audience string   `yaml:"audience,omitempty"`
	Token    string   `yaml:"token,omitempty"` // id | access
	Expect   Expect   `yaml:"expect,omitempty"`
	// Cache is "keychain" to reuse a gateway helper's token across processes
	// until it expires; only a gateway: block with a helper takes it.
	Cache string `yaml:"cache,omitempty"`
}

// CacheKeychain is the one value of Mint.Cache.
const CacheKeychain = "keychain"

// Set reports whether m names a way to mint a token.
func (m Mint) Set() bool { return len(m.Helper) > 0 || m.Source != "" }

// OIDCBinding is one host's entry in oidc.yaml. The inline Mint is the
// tracker credential; Gateway, when set, is the gateway identity sent in
// Proxy-Authorization (the tracker's own key then still comes from
// credentials.yaml).
type OIDCBinding struct {
	Mint    `yaml:",inline"`
	Gateway *Mint    `yaml:"gateway,omitempty"`
	Scopes  []string `yaml:"scopes,omitempty"`
}

// OIDCFile is the parsed oidc.yaml.
type OIDCFile struct {
	// EnvAllow names extra environment variables plugins may see.
	EnvAllow []string
	Hosts    map[string]OIDCBinding
}

// OIDCPath is $QRTX_OIDC, else oidc.yaml beside the credentials file.
func OIDCPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("QRTX_OIDC")); p != "" {
		return p, nil
	}
	cp, err := CredentialsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(cp), "oidc.yaml"), nil
}

var oidcHostKeys = map[string]bool{"helper": true, "source": true, "audience": true, "token": true, "expect": true, "gateway": true, "scopes": true}
var mintKeys = map[string]bool{"helper": true, "source": true, "audience": true, "token": true, "expect": true, "cache": true}

// OIDCPresets are the helper argv lists setup can write by name. Each is a
// fixed argv built from the audience, never a shell string.
var OIDCPresets = map[string]func(audience string) []string{
	"gcloud-id-token": func(audience string) []string {
		return []string{"gcloud", "auth", "print-identity-token", "--audiences=" + audience}
	},
}

func checkMintKeys(path, host string, fields map[string]any, allowed map[string]bool) error {
	for k, v := range fields {
		if k == "token" {
			if s, ok := v.(string); !ok || (s != "id" && s != "access") {
				return fmt.Errorf("%s: host %s has a literal token; token must be id or access, and tokens are minted at run time", path, host)
			}
			continue
		}
		if secretKeys[k] {
			return fmt.Errorf("%s: host %s has %q: literal tokens are not allowed", path, host, k)
		}
		if !allowed[k] {
			return fmt.Errorf("%s: host %s has unknown key %q", path, host, k)
		}
	}
	return nil
}

func checkMint(path, host, what string, m Mint) error {
	if len(m.Helper) > 0 && m.Source != "" {
		return fmt.Errorf("%s: host %s%s has both helper and source; choose one", path, host, what)
	}
	if m.Source != "" && m.Source != "github" && m.Source != "google-metadata" {
		return fmt.Errorf("%s: host %s%s has unknown source %q (github or google-metadata)", path, host, what, m.Source)
	}
	if m.Audience == "" {
		return fmt.Errorf("%s: host %s%s needs an audience", path, host, what)
	}
	if m.Token != "id" && m.Token != "access" {
		return fmt.Errorf("%s: host %s%s needs token: id or access", path, host, what)
	}
	return nil
}

// ScopeAllowed reports whether scope (a repo or project) is in the binding's scopes.
func (b OIDCBinding) ScopeAllowed(scope string) bool {
	for _, s := range b.Scopes {
		if s == "*" || strings.EqualFold(s, scope) {
			return true
		}
	}
	return false
}

// Validate checks one binding as LoadOIDC does, for callers that build one.
func (b OIDCBinding) Validate(host string) error {
	if !b.Set() && b.Gateway == nil {
		return fmt.Errorf("oidc binding for %s needs a helper or a source", host)
	}
	// LoadOIDC already refuses a top-level cache key; this covers built bindings.
	if b.Cache != "" {
		return fmt.Errorf("oidc binding for %s: cache goes only in the gateway: block", host)
	}
	if g := b.Gateway; g != nil && g.Cache != "" {
		if g.Cache != CacheKeychain {
			return fmt.Errorf("oidc binding for %s: gateway cache must be %s", host, CacheKeychain)
		}
		if len(g.Helper) == 0 {
			return fmt.Errorf("oidc binding for %s: gateway cache needs a helper", host)
		}
	}
	if b.Set() {
		if err := checkMint("oidc", host, "", b.Mint); err != nil {
			return err
		}
	}
	if b.Gateway != nil {
		if !b.Gateway.Set() {
			return fmt.Errorf("oidc binding for %s: gateway needs a helper or a source", host)
		}
		if err := checkMint("oidc", host, " gateway", *b.Gateway); err != nil {
			return err
		}
	}
	if len(b.Scopes) == 0 {
		return fmt.Errorf("oidc binding for %s needs at least one scope", host)
	}
	return nil
}

// LoadOIDC reads oidc.yaml. A missing file is empty. A literal token, an
// unknown key, a binding with no source or both helper and source, or one
// without audience is an error naming the file and host.
func LoadOIDC(path string) (OIDCFile, error) {
	out := OIDCFile{Hosts: map[string]OIDCBinding{}}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	var doc struct {
		EnvAllow []string                  `yaml:"env_allow"`
		Hosts    map[string]map[string]any `yaml:"hosts"`
	}
	var top map[string]any
	if err := yaml.Unmarshal(raw, &top); err != nil {
		return out, fmt.Errorf("%s: %v", path, err)
	}
	for k := range top {
		if k != "env_allow" && k != "hosts" {
			if secretKeys[k] {
				return out, fmt.Errorf("%s: has %q: literal tokens are not allowed", path, k)
			}
			return out, fmt.Errorf("%s: unknown key %q", path, k)
		}
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return out, fmt.Errorf("%s: %v", path, err)
	}
	out.EnvAllow = doc.EnvAllow
	for host, fields := range doc.Hosts {
		if err := checkMintKeys(path, host, fields, oidcHostKeys); err != nil {
			return OIDCFile{}, err
		}
		if gw, ok := fields["gateway"].(map[string]any); ok {
			if err := checkMintKeys(path, host+" gateway", gw, mintKeys); err != nil {
				return OIDCFile{}, err
			}
			// An empty or null value would decode as no cache key at all.
			if v, has := gw["cache"]; has && v != CacheKeychain {
				return OIDCFile{}, fmt.Errorf("%s: host %s: gateway cache must be %s", path, host, CacheKeychain)
			}
		}
		b, _ := yaml.Marshal(fields)
		var bind OIDCBinding
		if err := yaml.Unmarshal(b, &bind); err != nil {
			return OIDCFile{}, fmt.Errorf("%s: host %s: %v", path, host, err)
		}
		if err := bind.Validate(host); err != nil {
			return OIDCFile{}, fmt.Errorf("%s: %s", path, strings.TrimPrefix(err.Error(), "oidc: "))
		}
		out.Hosts[strings.ToLower(host)] = bind
	}
	return out, nil
}

// BindOIDC adds or replaces host's binding in the oidc.yaml at path. It
// returns changed=false and leaves the file untouched when nothing changes.
func BindOIDC(path, host string, b OIDCBinding) (bool, error) {
	host = strings.ToLower(host)
	if err := b.Validate(host); err != nil {
		return false, err
	}
	f, err := LoadOIDC(path)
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
	hosts := make([]string, 0, len(f.Hosts))
	for h := range f.Hosts {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	var buf bytes.Buffer
	buf.WriteString("# qrtx OIDC bindings: how core mints a short-lived token for each host, never the token.\n# Written by `qrtx tracker setup`; see docs/providers.md.\n")
	if len(f.EnvAllow) > 0 {
		e, _ := yaml.Marshal(map[string][]string{"env_allow": f.EnvAllow})
		buf.Write(e)
	}
	buf.WriteString("hosts:\n")
	for _, h := range hosts {
		one, _ := yaml.Marshal(map[string]OIDCBinding{h: f.Hosts[h]})
		for _, line := range strings.Split(strings.TrimRight(string(one), "\n"), "\n") {
			buf.WriteString("  " + line + "\n")
		}
	}
	if err := WriteSecretFile(path, buf.Bytes()); err != nil {
		return false, err
	}
	return true, nil
}
