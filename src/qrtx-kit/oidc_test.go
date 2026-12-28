package kit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeOIDC(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "oidc.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOIDCBindingLoad(t *testing.T) {
	good := "env_allow: [CLOUDSDK_CONFIG]\nhosts:\n  Kaneo.Example.com:\n    helper: [fake-helper, --x]\n    audience: A\n    token: id\n    expect: {email: a@b.c}\n    scopes: ['*']\n"
	f, err := LoadOIDC(writeOIDC(t, good))
	if err != nil {
		t.Fatal(err)
	}
	b, ok := f.Hosts["kaneo.example.com"]
	if !ok || b.Audience != "A" || b.Token != "id" || b.Helper[0] != "fake-helper" || b.Expect.Email != "a@b.c" || f.EnvAllow[0] != "CLOUDSDK_CONFIG" {
		t.Fatalf("parsed %+v", f)
	}
	if f, err := LoadOIDC(filepath.Join(t.TempDir(), "none.yaml")); err != nil || len(f.Hosts) != 0 {
		t.Fatalf("missing file: %v %v", f, err)
	}
	cases := map[string]string{
		"missing audience":      "hosts:\n  h:\n    helper: [x]\n    token: id\n    scopes: ['*']\n",
		"helper and source":     "hosts:\n  h:\n    helper: [x]\n    source: github\n    audience: A\n    token: id\n    scopes: ['*']\n",
		"no source":             "hosts:\n  h:\n    audience: A\n    token: id\n    scopes: ['*']\n",
		"literal token":         "hosts:\n  h:\n    helper: [x]\n    audience: A\n    token: eyJhbGciOi.secret\n    scopes: ['*']\n",
		"literal api_key":       "hosts:\n  h:\n    helper: [x]\n    audience: A\n    token: id\n    api_key: abc\n    scopes: ['*']\n",
		"literal gateway token": "hosts:\n  h:\n    gateway: {helper: [x], audience: A, token: abcdef}\n    scopes: ['*']\n",
		"unknown key":           "hosts:\n  h:\n    helper: [x]\n    audience: A\n    token: id\n    bogus: 1\n    scopes: ['*']\n",
		"no scopes":             "hosts:\n  h:\n    helper: [x]\n    audience: A\n    token: id\n",
		"bad token kind":        "hosts:\n  h:\n    helper: [x]\n    audience: A\n    scopes: ['*']\n",
	}
	for name, body := range cases {
		if _, err := LoadOIDC(writeOIDC(t, body)); err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "secret") && name == "literal token" {
			t.Errorf("%s: error echoes the value: %v", name, err)
		}
	}
}

func TestOIDCBindingGatewayOnly(t *testing.T) {
	p := writeOIDC(t, "hosts:\n  h:\n    gateway: {source: github, audience: G, token: id}\n    scopes: ['*']\n")
	f, err := LoadOIDC(p)
	if err != nil || f.Hosts["h"].Gateway == nil || f.Hosts["h"].Set() {
		t.Fatalf("%+v %v", f, err)
	}
}

// credentials.yaml, read by released plugins, is never touched by oidc.yaml.
func TestOIDCBindingLeavesCredentialsAlone(t *testing.T) {
	dir := t.TempDir()
	creds := filepath.Join(dir, "credentials.yaml")
	oidc := filepath.Join(dir, "oidc.yaml")
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("QRTX_OIDC", oidc)
	if _, err := BindHost(creds, "tracker.example.com", Binding{TokenEnv: "T", Scopes: []string{"a/b"}}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(creds)
	changed, err := BindOIDC(oidc, "kaneo.example.com", OIDCBinding{Mint: Mint{Helper: OIDCPresets["gcloud-id-token"]("A"), Audience: "A", Token: "id"}, Scopes: []string{"p"}})
	if err != nil || !changed {
		t.Fatalf("%v %v", changed, err)
	}
	after, _ := os.ReadFile(creds)
	if string(before) != string(after) {
		t.Fatal("credentials.yaml changed")
	}
	if _, err := LoadBindings(creds); err != nil {
		t.Fatal(err)
	}
	f, err := LoadOIDC(oidc)
	if err != nil || f.Hosts["kaneo.example.com"].Helper[0] != "gcloud" {
		t.Fatalf("%+v %v", f, err)
	}
	if changed, err := BindOIDC(oidc, "kaneo.example.com", f.Hosts["kaneo.example.com"]); err != nil || changed {
		t.Fatalf("rebind: %v %v", changed, err)
	}
	p, _ := OIDCPath()
	if p != oidc {
		t.Fatal(p)
	}
	t.Setenv("QRTX_OIDC", "")
	p, _ = OIDCPath()
	if p != filepath.Join(dir, "oidc.yaml") {
		t.Fatalf("default path %s", p)
	}
}

// S10: cache: keychain only on a gateway helper.
func TestOIDCCacheKey(t *testing.T) {
	const h = "helper: [h], audience: A, token: id"
	f, err := LoadOIDC(writeOIDC(t, "hosts:\n  h:\n    gateway: {"+h+", cache: keychain}\n    scopes: ['*']\n"))
	if err != nil || f.Hosts["h"].Gateway.Cache != CacheKeychain {
		t.Fatalf("gateway cache: %+v %v", f, err)
	}
	for name, body := range map[string]string{
		"tracker slot": "hosts:\n  h:\n    " + "helper: [h]\n    audience: A\n    token: id\n    cache: keychain\n    scopes: ['*']\n",
		"source":       "hosts:\n  h:\n    gateway: {source: github, audience: A, token: id, cache: keychain}\n    scopes: ['*']\n",
		"other value":  "hosts:\n  h:\n    gateway: {" + h + ", cache: file}\n    scopes: ['*']\n",
		"empty value":  "hosts:\n  h:\n    gateway: {" + h + ", cache: ''}\n    scopes: ['*']\n",
		"null value":   "hosts:\n  h:\n    gateway: {" + h + ", cache: }\n    scopes: ['*']\n",
	} {
		p := writeOIDC(t, body)
		if _, err := LoadOIDC(p); err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "h") || !strings.Contains(err.Error(), "cache") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
