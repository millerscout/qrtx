package qrtx

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/providers/kit"
)

// fakeHelperMain is the OIDC helper the tests run: `fake-helper MODE FILE`.
// ok prints FILE's contents, fail exits 3, empty prints nothing, sleep hangs.
// Each run appends the host and scope it saw to FILE.ran.
func fakeHelperMain() int {
	if len(os.Args) < 3 {
		return 2
	}
	mode, file := os.Args[1], os.Args[2]
	if f, err := os.OpenFile(file+".ran", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s %s\n", os.Getenv("QRTX_CRED_HOST"), os.Getenv("QRTX_CRED_SCOPE"))
		f.Close()
	}
	switch mode {
	case "ok":
		b, _ := os.ReadFile(file)
		fmt.Print(string(b))
		return 0
	case "fail":
		fmt.Fprintln(os.Stderr, "not signed in")
		return 3
	case "empty":
		return 0
	case "sleep":
		time.Sleep(10 * time.Second)
	}
	return 0
}

// fakeJWT builds an unsigned JWT with the given claims. The value is fake.
func fakeJWT(claims map[string]any) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]string{"alg": "none"}) + "." + enc(claims) + ".fakesig"
}

// helperRuns is how many times the fake helper ran.
func helperRuns(file string) int {
	b, _ := os.ReadFile(file + ".ran")
	return len(strings.Fields(string(b))) / 2
}

func helperBinding(t *testing.T, mode, token string, mut func(*kit.OIDCBinding)) (kit.OIDCBinding, string) {
	t.Helper()
	bin := installHelper(t, "fake-helper")
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := kit.OIDCBinding{
		Mint:   kit.Mint{Helper: []string{filepath.Join(bin, "fake-helper"), mode, file}, Audience: "A", Token: "id"},
		Scopes: []string{"proj"},
	}
	if mut != nil {
		mut(&b)
	}
	return b, file
}

// S3, S4, S5, S10: minting through a helper.
func TestOIDCHelper(t *testing.T) {
	good := fakeJWT(map[string]any{"aud": "A", "email": "me@corp.example", "sub": "s1"})
	t.Run("success passes host and scope", func(t *testing.T) {
		b, file := helperBinding(t, "ok", good, nil)
		c, err := mintCredential(b, "kaneo.example.com", "proj")
		if err != nil || c.Token != good {
			t.Fatalf("%v", err)
		}
		if got, _ := os.ReadFile(file + ".ran"); strings.TrimSpace(string(got)) != "kaneo.example.com proj" {
			t.Fatalf("helper saw %q", got)
		}
	})
	t.Run("audience may be a list", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", fakeJWT(map[string]any{"aud": []string{"x", "A"}}), nil)
		if _, err := mintCredential(b, "h", "proj"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("failures name the helper, never a token", func(t *testing.T) {
		for _, mode := range []string{"fail", "empty"} {
			b, _ := helperBinding(t, mode, good, nil)
			_, err := mintCredential(b, "h", "proj")
			if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "fake-helper") || strings.Contains(err.Error(), good) {
				t.Errorf("%s: %v", mode, err)
			}
		}
	})
	t.Run("timeout", func(t *testing.T) {
		old := helperTimeout
		helperTimeout = 300 * time.Millisecond
		defer func() { helperTimeout = old }()
		b, _ := helperBinding(t, "sleep", good, nil)
		_, err := mintCredential(b, "h", "proj")
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "timed out") {
			t.Fatal(err)
		}
	})
	t.Run("audience mismatch", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", fakeJWT(map[string]any{"aud": "other"}), nil)
		_, err := mintCredential(b, "h", "proj")
		if err == nil || !strings.Contains(err.Error(), `expected "A", got "other"`) {
			t.Fatal(err)
		}
	})
	t.Run("identity mismatch", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", good, func(b *kit.OIDCBinding) { b.Expect = kit.Expect{Email: "you@corp.example"} })
		_, err := mintCredential(b, "h", "proj")
		if err == nil || !strings.Contains(err.Error(), "you@corp.example") || !strings.Contains(err.Error(), "me@corp.example") || strings.Contains(err.Error(), good) {
			t.Fatal(err)
		}
		b, _ = helperBinding(t, "ok", good, func(b *kit.OIDCBinding) { b.Expect = kit.Expect{Sub: "s2"} })
		if _, err := mintCredential(b, "h", "proj"); err == nil || !strings.Contains(err.Error(), "sub") {
			t.Fatal(err)
		}
	})
	t.Run("scope outside the binding does not run the helper", func(t *testing.T) {
		b, file := helperBinding(t, "ok", good, nil)
		_, err := mintCredential(b, "h", "elsewhere")
		if err == nil || adapterCode(err) != ErrCodeAuth || helperRuns(file) != 0 {
			t.Fatalf("%v runs=%d", err, helperRuns(file))
		}
	})
	t.Run("access token that is not a JWT is accepted", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", "opaque-fake-access", func(b *kit.OIDCBinding) { b.Token = "access" })
		if c, err := mintCredential(b, "h", "proj"); err != nil || c.Token != "opaque-fake-access" {
			t.Fatal(err)
		}
	})
	t.Run("gateway is minted beside the token", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", good, nil)
		gw, _ := helperBinding(t, "ok", fakeJWT(map[string]any{"aud": "G"}), func(b *kit.OIDCBinding) { b.Audience = "G" })
		b.Gateway = &gw.Mint
		c, err := mintCredential(b, "h", "proj")
		if err != nil || c.Token == "" || c.Gateway == "" || c.Gateway == c.Token {
			t.Fatal(err)
		}
	})
}
