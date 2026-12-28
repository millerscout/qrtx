package qrtx

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

const gwHost = "kaneo.example.com"

const gwUser = service + "/" + gwHost + " proj"

const service = gatewayKeychainService

// gwJWT is a fake gateway token; a zero life gives no exp.
func gwJWT(sub string, life time.Duration) string {
	claims := map[string]any{"aud": []string{"A", "B"}, "sub": sub}
	if life != 0 {
		claims["exp"] = time.Now().Add(life).Unix()
	}
	return fakeJWT(claims)
}

type gwFixture struct {
	t                     *testing.T
	root, dir, file, oidc string
	store                 *fakeStore
	binding               kit.OIDCBinding
}

// newGatewayFixture is oidcRepo with a gateway-only binding that asks for the
// keychain cache, and a fake keychain.
func newGatewayFixture(t *testing.T, tok string, mut func(*kit.OIDCBinding)) *gwFixture {
	t.Helper()
	store := useFakeStore(t)
	root, dir, file := oidcRepo(t, "ok", tok, "api_key bearer gateway")
	f := &gwFixture{t: t, root: root, dir: dir, file: file, store: store, oidc: os.Getenv("QRTX_OIDC")}
	o, err := kit.LoadOIDC(f.oidc)
	if err != nil {
		t.Fatal(err)
	}
	gw := o.Hosts[gwHost].Mint
	gw.Cache = kit.CacheKeychain
	f.binding = kit.OIDCBinding{Gateway: &gw, Scopes: []string{"*"}}
	if mut != nil {
		mut(&f.binding)
	}
	f.bind()
	return f
}

func (f *gwFixture) bind() {
	f.t.Helper()
	if _, err := kit.BindOIDC(f.oidc, gwHost, f.binding); err != nil {
		f.t.Fatal(err)
	}
}

// process lists issues as a new qrtx process would: nothing in memory.
func (f *gwFixture) process() error {
	f.t.Helper()
	tokenMu.Lock()
	tokenCache = map[string]cachedToken{}
	tokenMu.Unlock()
	keychainServed.Clear()
	_ = os.Remove(filepath.Join(f.dir, "cred-list_issues"))
	return listOnce(f.t, f.root)
}

func (f *gwFixture) mustProcess() {
	f.t.Helper()
	if err := f.process(); err != nil {
		f.t.Fatal(err)
	}
}

func (f *gwFixture) sent() AdapterCredential {
	f.t.Helper()
	var c AdapterCredential
	raw, err := os.ReadFile(filepath.Join(f.dir, "cred-list_issues"))
	if err != nil || json.Unmarshal(raw, &c) != nil {
		f.t.Fatalf("no credential reached the plugin: %v", err)
	}
	return c
}

func (f *gwFixture) stored() string {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()
	var e gatewayEntry
	_ = json.Unmarshal([]byte(f.store.m[gwUser]), &e)
	return e.Token
}

func (f *gwFixture) setToken(tok string) {
	f.t.Helper()
	if err := os.WriteFile(f.file, []byte(tok+"\n"), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *gwFixture) runs(want int) {
	f.t.Helper()
	if got := helperRuns(f.file); got != want {
		f.t.Fatalf("helper ran %d times, want %d", got, want)
	}
}

func (f *gwFixture) flag(name, v string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(v), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// S1, S2: reused across processes only when asked.
func TestGatewayCacheReuse(t *testing.T) {
	tok := gwJWT("fake-one", time.Hour)
	f := newGatewayFixture(t, tok, nil)
	f.mustProcess()
	f.mustProcess()
	f.runs(1)
	if f.sent().Gateway != tok {
		t.Fatal("the second process did not send the stored token")
	}

	off := newGatewayFixture(t, tok, func(b *kit.OIDCBinding) { b.Gateway.Cache = "" })
	off.mustProcess()
	off.mustProcess()
	off.runs(2)
	if n := off.store.calls.Load(); n != 0 {
		t.Fatalf("keychain called %d times without the opt-in", n)
	}
}

// S3: no readable exp, or under a minute left, is never kept.
func TestGatewayCacheNotStored(t *testing.T) {
	for name, tok := range map[string]string{
		"no exp":   gwJWT("fake-noexp", 0),
		"30s left": gwJWT("fake-short", 30*time.Second),
		"opaque":   "fake-opaque-token",
	} {
		f := newGatewayFixture(t, tok, func(b *kit.OIDCBinding) { b.Gateway.Token = "access" })
		f.mustProcess()
		f.mustProcess()
		f.runs(2)
		if len(f.store.m) != 0 {
			t.Errorf("%s: stored %d entries", name, len(f.store.m))
		}
	}
}

// S4: only the gateway token is kept, and in the keychain only.
func TestGatewayCacheHoldsGatewayOnly(t *testing.T) {
	gwTok := gwJWT("fake-gateway", time.Hour)
	f := newGatewayFixture(t, gwTok, nil)
	trackerTok := gwJWT("fake-tracker", time.Hour)
	own, _ := helperBinding(t, "ok", trackerTok, nil)
	f.binding.Mint = own.Mint
	f.bind()
	f.mustProcess()
	if len(f.store.m) != 1 || f.stored() != gwTok {
		t.Fatalf("keychain holds %v", f.store.m)
	}
	for k, v := range f.store.m {
		if strings.Contains(v, trackerTok) {
			t.Fatalf("tracker token stored under %s", k)
		}
	}
	for _, top := range []string{f.root, filepath.Dir(f.oidc)} {
		_ = filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasPrefix(p, f.dir) || p == f.file {
				return nil
			}
			if b, _ := os.ReadFile(p); strings.Contains(string(b), gwTok) {
				t.Errorf("token written to %s", p)
			}
			return nil
		})
	}
}

// S5, S8, S13: an expired or foreign entry is not sent.
func TestGatewayCacheStale(t *testing.T) {
	first := gwJWT("fake-first", time.Hour)
	second := gwJWT("fake-second", time.Hour)
	for name, change := range map[string]func(*gwFixture){
		"expired": func(f *gwFixture) {
			b, _ := json.Marshal(gatewayEntry{Mint: gatewayMintHash(*f.binding.Gateway), Token: gwJWT("fake-old", -time.Hour)})
			f.store.m[gwUser] = string(b)
		},
		"audience": func(f *gwFixture) { f.binding.Gateway.Audience = "B"; f.bind() },
		"expected identity": func(f *gwFixture) {
			f.binding.Gateway.Expect.Sub = "fake-second"
			f.bind()
		},
		"helper": func(f *gwFixture) {
			f.binding.Gateway.Helper = append(f.binding.Gateway.Helper, "extra")
			f.bind()
		},
		"cloud account": func(f *gwFixture) { f.t.Setenv("CLOUDSDK_ACTIVE_CONFIG_NAME", "fake-other") },
		"home":          func(f *gwFixture) { f.t.Setenv("HOME", f.t.TempDir()) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newGatewayFixture(t, first, nil)
			f.mustProcess()
			f.setToken(second)
			change(f)
			f.mustProcess()
			f.runs(2)
			if f.sent().Gateway != second || f.stored() != second {
				t.Fatal("the stale token was sent or kept")
			}
		})
	}
	t.Run("scope", func(t *testing.T) {
		f := newGatewayFixture(t, first, nil)
		f.mustProcess()
		f.setToken(second)
		f.flag("cred-scope", "other")
		f.mustProcess()
		f.runs(2)
		if f.sent().Gateway != second {
			t.Fatal("another scope got the stored token")
		}
	})
}

// S6, S7, S11, S12: what a refusal does to the entry.
func TestGatewayCacheRefused(t *testing.T) {
	first := gwJWT("fake-first", time.Hour)
	second := gwJWT("fake-second", time.Hour)
	warm := func(t *testing.T) *gwFixture {
		f := newGatewayFixture(t, first, nil)
		f.mustProcess()
		f.setToken(second)
		return f
	}
	t.Run("401 mints once and keeps the new token", func(t *testing.T) {
		f := warm(t)
		f.flag("cred-fail", "1")
		f.mustProcess()
		f.runs(2)
		if f.stored() != second {
			t.Fatal("the entry does not hold the new token")
		}
	})
	t.Run("refused again after the replay", func(t *testing.T) {
		f := warm(t)
		f.flag("cred-fail", "2")
		if err := f.process(); adapterCode(err) != ErrCodeAuth {
			t.Fatalf("want auth, got %v", err)
		}
		f.runs(2)
		if len(f.store.m) != 0 {
			t.Fatal("a refused token was kept")
		}
	})
	t.Run("plain auth error", func(t *testing.T) {
		f := warm(t)
		f.flag("cred-auth", "")
		if err := f.process(); adapterCode(err) != ErrCodeAuth {
			t.Fatalf("want auth, got %v", err)
		}
		f.runs(1)
		if len(f.store.m) != 0 {
			t.Fatal("a refused token was kept")
		}
	})
	t.Run("fresh mint fails", func(t *testing.T) {
		f := warm(t)
		f.setToken("") // the helper now prints no token
		f.flag("cred-fail", "1")
		if err := f.process(); adapterCode(err) != ErrCodeAuth {
			t.Fatalf("want auth, got %v", err)
		}
		if len(f.store.m) != 0 {
			t.Fatal("the refused token survived a failed mint")
		}
	})
	t.Run("tracker key in the keychain", func(t *testing.T) {
		f := newGatewayFixture(t, first, nil)
		f.store.m[credentialKeychainService+"/fake-item"] = "fake-kc-key"
		creds := "hosts:\n  " + gwHost + ":\n    token_keychain: fake-item\n    scopes: ['*']\n"
		if err := os.WriteFile(os.Getenv("QRTX_CREDENTIALS"), []byte(creds), 0o600); err != nil {
			t.Fatal(err)
		}
		f.mustProcess()
		if f.sent().Token != "fake-kc-key" {
			t.Fatalf("the tracker key did not come from the keychain: %+v", f.sent())
		}
		f.setToken(second)
		f.flag("cred-fail", "1")
		f.mustProcess()
		f.runs(2)
		if f.sent().Gateway != second {
			t.Fatal("the replay did not send a fresh gateway token")
		}
	})
}

// S9: a keychain that fails never fails the command.
func TestGatewayCacheKeychainFails(t *testing.T) {
	tok := gwJWT("fake-one", time.Hour)
	for name, breakIt := range map[string]func(*fakeStore){
		"unavailable": func(s *fakeStore) { s.err = errKeychainUnavailable },
		"too big":     func(s *fakeStore) { s.maxSize = 1 },
		"hangs": func(s *fakeStore) {
			keychainTimeout = 20 * time.Millisecond
			s.block = make(chan struct{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGatewayFixture(t, tok, nil)
			breakIt(f.store)
			f.mustProcess()
			resetKeychainTimeouts()
			f.mustProcess()
			f.runs(2)
			if f.sent().Gateway != tok {
				t.Fatal("no fresh token was sent")
			}
		})
	}
}
