package kit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loginDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("QRTX_CREDENTIALS", filepath.Join(dir, "credentials.yaml"))
	t.Setenv("QRTX_OIDC", "")
	t.Setenv("QRTX_LOGIN", "")
	return dir
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

const goodLogin = `hosts:
  Kaneo.Example.com:
    issuer: https://idp.example.com
    client_id: abc
    scopes: ["*"]
`

// S15: login.yaml loads, refuses a literal secret, accepts client_secret_env,
// refuses a host also in oidc.yaml, and BindLogin never touches oidc.yaml.
func TestLoginFile(t *testing.T) {
	dir := loginDir(t)
	lp, err := LoginPath()
	if err != nil || lp != filepath.Join(dir, "login.yaml") {
		t.Fatalf("LoginPath = %q, %v", lp, err)
	}
	t.Setenv("QRTX_LOGIN", filepath.Join(dir, "other.yaml"))
	if p, _ := LoginPath(); p != filepath.Join(dir, "other.yaml") {
		t.Fatalf("QRTX_LOGIN ignored: %s", p)
	}
	t.Setenv("QRTX_LOGIN", "")

	if f, err := LoadLogin(lp); err != nil || len(f.Hosts) != 0 {
		t.Fatalf("missing file: %v %v", f, err)
	}

	t.Run("loads and defaults", func(t *testing.T) {
		writeFile(t, lp, goodLogin)
		f, err := LoadLogin(lp)
		if err != nil {
			t.Fatal(err)
		}
		b, ok := f.Hosts["kaneo.example.com"]
		if !ok {
			t.Fatalf("host not lowercased: %v", f.Hosts)
		}
		if b.TokenKind() != "id" || b.WantAudience() != "abc" || !b.ScopeAllowed("any/repo") {
			t.Fatalf("defaults: %+v", b)
		}
	})

	bad := map[string]string{
		"literal client_secret": "    client_secret: shh\n",
		"refresh_token":         "    refresh_token: shh\n",
		"literal token":         "    token: eyJhbGciOi\n",
		"unknown key":           "    flavour: x\n",
		"QRTX_ secret env":      "    client_secret_env: QRTX_SECRET\n",
		"secret as env name":    "    client_secret_env: \"s3cr3t value!\"\n",
		"access without aud":    "    token: access\n",
		"http issuer":           "    issuer: http://idp.example.com\n",
	}
	for name, extra := range bad {
		t.Run("refuses "+name, func(t *testing.T) {
			body := goodLogin + extra
			if name == "http issuer" {
				body = strings.Replace(goodLogin, "https://idp.example.com", "http://idp.example.com", 1)
			}
			writeFile(t, lp, body)
			if _, err := LoadLogin(lp); err == nil {
				t.Fatalf("accepted: %s", extra)
			}
		})
	}

	t.Run("accepts client_secret_env and loopback http", func(t *testing.T) {
		writeFile(t, lp, goodLogin+"    client_secret_env: IDP_SECRET\n")
		if _, err := LoadLogin(lp); err != nil {
			t.Fatal(err)
		}
		writeFile(t, lp, strings.Replace(goodLogin, "https://idp.example.com", "http://127.0.0.1:9", 1))
		if _, err := LoadLogin(lp); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("access with audience", func(t *testing.T) {
		writeFile(t, lp, goodLogin+"    token: access\n    audience: api://x\n")
		if _, err := LoadLogin(lp); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("host in both files names both", func(t *testing.T) {
		writeFile(t, lp, goodLogin)
		op := filepath.Join(dir, "oidc.yaml")
		writeFile(t, op, "hosts:\n  kaneo.example.com:\n    helper: [gcloud]\n    audience: a\n    token: id\n    scopes: ['*']\n")
		_, err := LoadLogin(lp)
		if err == nil || !strings.Contains(err.Error(), "login.yaml") || !strings.Contains(err.Error(), "oidc.yaml") {
			t.Fatalf("want error naming both files, got %v", err)
		}
		_ = os.Remove(op)
	})

	t.Run("BindLogin leaves oidc.yaml byte for byte", func(t *testing.T) {
		op := filepath.Join(dir, "oidc.yaml")
		oidc := "hosts:\n  other.example.com:\n    helper: [gcloud]\n    audience: a\n    token: id\n    scopes: ['*']\n"
		writeFile(t, op, oidc)
		_ = os.Remove(lp)
		b := LoginBinding{Issuer: "https://idp.example.com", ClientID: "abc", Scopes: []string{"*"}}
		changed, err := BindLogin(lp, "Kaneo.Example.com", b)
		if err != nil || !changed {
			t.Fatalf("bind: %v %v", changed, err)
		}
		if again, err := BindLogin(lp, "kaneo.example.com", b); err != nil || again {
			t.Fatalf("rebind changed=%v err=%v", again, err)
		}
		got, _ := os.ReadFile(op)
		if string(got) != oidc {
			t.Fatalf("oidc.yaml changed: %q", got)
		}
		if _, err := os.Stat(op + ".tmp"); err == nil {
			t.Fatal("stray tmp file")
		}
		raw, _ := os.ReadFile(lp)
		if !strings.Contains(string(raw), "kaneo.example.com") {
			t.Fatalf("login.yaml: %s", raw)
		}
		// A host already in oidc.yaml cannot be bound here.
		if _, err := BindLogin(lp, "other.example.com", b); err == nil {
			t.Fatal("bound a host that oidc.yaml has")
		}
	})
}

func TestLoginAs(t *testing.T) {
	dir := loginDir(t)
	lp := filepath.Join(dir, "login.yaml")
	head := "hosts:\n  k.example.com:\n    issuer: https://idp.example.com\n    client_id: abc\n    scopes: [\"*\"]\n"
	for _, c := range []struct{ as, slot string }{{"", "bearer"}, {"    as: bearer\n", "bearer"}, {"    as: gateway\n", "gateway"}} {
		writeFile(t, lp, head+c.as)
		f, err := LoadLogin(lp)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Hosts["k.example.com"].Slot(); got != c.slot {
			t.Fatalf("slot %q = %s, want %s", c.as, got, c.slot)
		}
	}
	for _, bad := range []string{"    as: both\n", "    as:\n", "    as: [gateway]\n", "    as: {a: b}\n"} {
		writeFile(t, lp, head+bad)
		_, err := LoadLogin(lp)
		if err == nil || !strings.Contains(err.Error(), "login.yaml") || !strings.Contains(err.Error(), "k.example.com") || !strings.Contains(err.Error(), "bearer or gateway") {
			t.Fatalf("%q: err = %v", bad, err)
		}
	}
	if err := (LoginBinding{Issuer: "https://i", ClientID: "c", Scopes: []string{"*"}, As: "x"}).Validate("h"); err == nil {
		t.Fatal("Validate accepted as: x")
	}
}
