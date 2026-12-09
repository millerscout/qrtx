package qrtx

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

const gwAud = "gw-aud"

// exBinding is the fake issuer's login binding with an exchange block.
func exBinding(iss *fakeIssuer, aud string) kit.LoginBinding {
	b := iss.binding()
	b.Exchange = &kit.LoginExchange{Audience: aud}
	return b
}

// exSeed stores an entry that needs a refresh (no usable token).
func exSeed(t *testing.T, iss *fakeIssuer) loginEntry {
	t.Helper()
	return seedLogin(t, iss, "rt-0", -time.Minute)
}

func noJWT(t *testing.T, s string) {
	t.Helper()
	if strings.Contains(s, "eyJ") {
		t.Fatalf("a token is in %q", s)
	}
}

// S1, S5, S7, S13, S16: the exchange form, the answer checks, the hints, and
// the scrubbing.
func TestLoginExchangeToken(t *testing.T) {
	t.Run("the form carries the RFC 8693 fields", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		b := exBinding(iss, gwAud)
		b.Exchange.Resource = "https://gw.example.com"
		subject := iss.idToken("")
		tok, exp, err := exchangeToken(testHost, b, iss.srv.URL+"/token", subject, "s3cret", time.Now())
		if err != nil || tok == "" || !exp.After(time.Now()) {
			t.Fatalf("tok %q exp %v err %v", tok, exp, err)
		}
		f := iss.exchForms[0]
		for k, want := range map[string]string{
			"grant_type": grantTokenExchange, "subject_token": subject, "subject_token_type": tokenTypeIDToken,
			"audience": gwAud, "client_id": "client-1", "client_secret": "s3cret", "resource": "https://gw.example.com",
		} {
			if f.Get(k) != want {
				t.Errorf("%s = %q, want %q", k, f.Get(k), want)
			}
		}
		if f.Get("actor_token") != "" || f.Get("scope") != "" || f.Get("requested_token_type") != "" {
			t.Errorf("sent more than planned: %v", f)
		}
	})
	t.Run("a bad answer is an auth-naming error with no token", func(t *testing.T) {
		cases := map[string]func(*fakeIssuer){
			"opaque":         func(i *fakeIssuer) { i.exchOpaque = true },
			"wrong audience": func(i *fakeIssuer) { i.exchAud = "someone-else" },
			"expired":        func(i *fakeIssuer) { i.exchLife = -time.Minute },
		}
		for name, edit := range cases {
			t.Run(name, func(t *testing.T) {
				loginEnv(t)
				iss := newFakeIssuer(t)
				edit(iss)
				tok, _, err := exchangeToken(testHost, exBinding(iss, gwAud), iss.srv.URL+"/token", iss.idToken(""), "", time.Now())
				if err == nil || tok != "" || !errors.Is(err, errExchange) || !strings.Contains(err.Error(), "token exchange for audience "+gwAud) {
					t.Fatalf("tok %q err %v", tok, err)
				}
				noJWT(t, err.Error())
			})
		}
	})
	t.Run("a subject failing expect stores no usable token", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.rotate = true
		exSeed(t, iss)
		b := exBinding(iss, gwAud)
		b.Expect.Email = "not-me@example.com"
		_, _, err := mintLogin(testHost, b, false)
		if ae := authCode(t, err); !strings.Contains(ae.Message, "identity mismatch") {
			t.Fatalf("%q", ae.Message)
		}
		noJWT(t, err.Error())
		e, gerr := vaultGet(testHost)
		if gerr != nil || e.RefreshToken != "rt-1" || e.Token != "" || iss.exchangeCount() != 0 {
			t.Fatalf("entry %+v %v, exchanges %d", e, gerr, iss.exchangeCount())
		}
	})
	t.Run("hints", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		b := exBinding(iss, gwAud)
		sub := iss.idToken("")
		iss.exchErr = "unsupported_grant_type"
		_, _, err := exchangeToken(testHost, b, iss.srv.URL+"/token", sub, "", time.Now())
		if err == nil || !strings.Contains(err.Error(), "RFC 8693") {
			t.Fatalf("unsupported_grant_type: %v", err)
		}
		iss.exchErr = "invalid_target"
		_, _, err = exchangeToken(testHost, b, iss.srv.URL+"/token", sub, "", time.Now())
		if err == nil || strings.Contains(err.Error(), "RFC 8693") || !strings.Contains(err.Error(), "invalid_target") {
			t.Fatalf("invalid_target: %v", err)
		}
		_, _, err = exchangeToken(testHost, b, "http://127.0.0.1:1/token", sub, "", time.Now())
		if err == nil || !strings.Contains(err.Error(), "RFC 8693") {
			t.Fatalf("network: %v", err)
		}
	})
	t.Run("an echoing issuer is scrubbed and only the stored endpoint is posted to", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.exchErr, iss.exchEcho = "invalid_target", true
		sub := iss.idToken("")
		_, _, err := exchangeToken(testHost, exBinding(iss, gwAud), iss.srv.URL+"/token", sub, "s3cret-value", time.Now())
		if err == nil || strings.Contains(err.Error(), sub) || strings.Contains(err.Error(), "s3cret-value") || !strings.Contains(err.Error(), "[redacted]") {
			t.Fatalf("%v", err)
		}
		iss.exchErr = ""
		before := iss.exchangeCount()
		for _, ep := range []string{"http://evil.example.com/token", "ftp://127.0.0.1/token", ""} {
			if _, _, err := exchangeToken(testHost, exBinding(iss, gwAud), ep, sub, "", time.Now()); err == nil {
				t.Errorf("posted to %q", ep)
			}
		}
		if iss.exchangeCount() != before {
			t.Fatal("a POST reached the issuer for an unusable endpoint")
		}
	})
	t.Run("the exchanged token is cached by its own exp, not the subject's", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.idLife = 90 * time.Second
		iss.rotate = true
		exSeed(t, iss)
		cred, exp, err := mintLogin(testHost, exBinding(iss, gwAud), false)
		if err != nil || cred.Token == "" {
			t.Fatal(err)
		}
		if exp.Before(time.Now().Add(30 * time.Minute)) {
			t.Fatalf("exp %v follows the subject", exp)
		}
		e, _ := vaultGet(testHost)
		if e.Exp != exp.Unix() || e.Token != cred.Token {
			t.Fatalf("entry %+v", e)
		}
	})
}

// S1, S6, S8, S14: refresh then exchange; a failed exchange keeps the rotated
// refresh token; a refused refresh still deletes; a 401 forces one more mint.
func TestLoginExchangeRefresh(t *testing.T) {
	t.Run("refresh then one exchange", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.rotate = true
		exSeed(t, iss)
		cred, _, err := mintLogin(testHost, exBinding(iss, gwAud), false)
		if err != nil || cred.Token == "" {
			t.Fatal(err)
		}
		if iss.refreshCount() != 1 || iss.exchangeCount() != 1 {
			t.Fatalf("refreshes %d exchanges %d", iss.refreshCount(), iss.exchangeCount())
		}
		if got := iss.exchForms[0].Get("subject_token"); got == "" || got == cred.Token {
			t.Fatalf("subject token %q", got)
		}
		if claims, _ := jwtClaims(cred.Token); claims["aud"] != gwAud {
			t.Fatalf("aud %v", claims["aud"])
		}
		e, _ := vaultGet(testHost)
		if e.RefreshToken != "rt-1" || e.Token != cred.Token {
			t.Fatalf("entry %+v", e)
		}
	})
	t.Run("a failed exchange keeps the entry and a fixed binding recovers", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.rotate = true
		exSeed(t, iss)
		for _, code := range []string{"invalid_target", "invalid_grant"} {
			iss.exchErr = code
			_, _, err := mintLogin(testHost, exBinding(iss, gwAud), false)
			ae := authCode(t, err)
			if !strings.Contains(ae.Message, "token exchange for audience "+gwAud+" failed") || strings.Contains(ae.Message, "revoked") {
				t.Fatalf("%s: %q", code, ae.Message)
			}
			e, gerr := vaultGet(testHost)
			if gerr != nil || e.Token != "" || e.RefreshToken != iss.currentRT {
				t.Fatalf("%s: entry %+v %v (issuer RT %s)", code, e, gerr, iss.currentRT)
			}
		}
		iss.exchErr = ""
		cred, _, err := mintLogin(testHost, exBinding(iss, gwAud), false)
		if err != nil || cred.Token == "" {
			t.Fatalf("after the fix: %v", err)
		}
	})
	t.Run("unsupported_grant_type keeps the entry and says RFC 8693", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.rotate, iss.exchErr = true, "unsupported_grant_type"
		exSeed(t, iss)
		_, _, err := mintLogin(testHost, exBinding(iss, gwAud), false)
		if ae := authCode(t, err); !strings.Contains(ae.Message, "RFC 8693") {
			t.Fatalf("%q", ae.Message)
		}
		if e, gerr := vaultGet(testHost); gerr != nil || e.RefreshToken != "rt-1" {
			t.Fatalf("entry %+v %v", e, gerr)
		}
	})
	t.Run("a refused refresh deletes the entry", func(t *testing.T) {
		loginEnv(t)
		iss := newFakeIssuer(t)
		iss.refreshErr = "invalid_grant"
		exSeed(t, iss)
		_, _, err := mintLogin(testHost, exBinding(iss, gwAud), false)
		if ae := authCode(t, err); !strings.Contains(ae.Message, "revoked") {
			t.Fatalf("%q", ae.Message)
		}
		if _, gerr := vaultGet(testHost); !errors.Is(gerr, errNoEntry) {
			t.Fatalf("entry kept: %v", gerr)
		}
		if iss.exchangeCount() != 0 {
			t.Fatal("exchanged after a refused refresh")
		}
	})
	t.Run("a 401 forces one refresh and exchange and one replay", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key bearer")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.Exchange = &kit.LoginExchange{Audience: gwAud} })
		iss.rotate = true
		exSeed(t, iss)
		failCredentials(t, dir, 1)
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if iss.refreshCount() != 2 || iss.exchangeCount() != 2 {
			t.Fatalf("refreshes %d exchanges %d, want 2 and 2", iss.refreshCount(), iss.exchangeCount())
		}
		resetTokenCache(t)
		failCredentials(t, dir, 5)
		err := listOnce(t, root)
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), hint()) {
			t.Fatalf("want auth naming login: %v", err)
		}
		if left, _ := os.ReadFile(filepath.Join(dir, "cred-fail")); strings.TrimSpace(string(left)) != "3" {
			t.Fatalf("plugin called %s more times than the 2 allowed", left)
		}
	})
}

// S9, S10: a healthy cached exchanged token costs no issuer request and, in the
// same process, no keychain read; a changed target audience misses the cache.
func TestLoginExchangeReuse(t *testing.T) {
	root, _, iss, store := loginRepo(t, "api_key bearer")
	rebindLogin(t, iss, func(b *kit.LoginBinding) { b.Exchange = &kit.LoginExchange{Audience: gwAud} })
	iss.rotate = true
	exSeed(t, iss)
	if err := listOnce(t, root); err != nil {
		t.Fatal(err)
	}
	ex, rf := iss.exchangeCount(), iss.refreshCount()
	calls := store.calls.Load()
	if err := listOnce(t, root); err != nil {
		t.Fatal(err)
	}
	if iss.exchangeCount() != ex || iss.refreshCount() != rf || store.calls.Load() != calls {
		t.Fatalf("same process: issuer %d/%d keychain %d", iss.exchangeCount()-ex, iss.refreshCount()-rf, store.calls.Load()-calls)
	}
	resetTokenCache(t) // a new process
	if err := listOnce(t, root); err != nil {
		t.Fatal(err)
	}
	if iss.exchangeCount() != ex || iss.refreshCount() != rf || store.calls.Load()-calls != 1 {
		t.Fatalf("new process: issuer %d/%d keychain reads %d, want 0/0/1", iss.exchangeCount()-ex, iss.refreshCount()-rf, store.calls.Load()-calls)
	}
	// S10: another audience, same process (memory cache kept) and same keychain entry.
	rebindLogin(t, iss, func(b *kit.LoginBinding) { b.Exchange = &kit.LoginExchange{Audience: "other-aud"} })
	if err := listOnce(t, root); err != nil {
		t.Fatal(err)
	}
	if iss.exchangeCount() != ex+1 || iss.exchForms[len(iss.exchForms)-1].Get("audience") != "other-aud" {
		t.Fatalf("no exchange for the new audience: %d", iss.exchangeCount())
	}
	// And a new process with a stale keychain token for the old audience.
	resetTokenCache(t)
	rebindLogin(t, iss, func(b *kit.LoginBinding) { b.Exchange = &kit.LoginExchange{Audience: gwAud} })
	if err := listOnce(t, root); err != nil {
		t.Fatal(err)
	}
	if iss.exchangeCount() != ex+2 {
		t.Fatalf("the token for the old audience was reused: %d", iss.exchangeCount())
	}
}

// S11: two callers find no usable token; one refreshes and exchanges, the other
// reuses the stored result.
func TestLoginExchangeLock(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	iss.rotate, iss.refreshDelay, iss.exchDelay = true, 60*time.Millisecond, 60*time.Millisecond
	exSeed(t, iss)
	b := exBinding(iss, gwAud)
	var wg sync.WaitGroup
	toks := make([]string, 2)
	errs := make([]error, 2)
	for i := range toks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _, err := mintLogin(testHost, b, false)
			toks[i], errs[i] = c.Token, err
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || toks[0] == "" || toks[0] != toks[1] {
		t.Fatalf("%v %v %q %q", errs[0], errs[1], toks[0], toks[1])
	}
	if iss.refreshCount() != 1 || iss.exchangeCount() != 1 {
		t.Fatalf("refreshes %d exchanges %d, want 1 and 1", iss.refreshCount(), iss.exchangeCount())
	}
}

// S12: interactive login performs the exchange before storing anything.
func TestLoginExchangeFlow(t *testing.T) {
	t.Run("success stores the refresh token and the exchanged token", func(t *testing.T) {
		_, store := loginEnv(t)
		iss := newFakeIssuer(t)
		openBrowser = browserVisit(t, nil)
		var out bytes.Buffer
		if err := RunLogin(testHost, exBinding(iss, gwAud), &out); err != nil {
			t.Fatal(err)
		}
		e, err := vaultGet(testHost)
		if err != nil || e.RefreshToken != "rt-0" || e.Token == "" || e.Exp == 0 {
			t.Fatalf("entry %+v %v", e, err)
		}
		if claims, _ := jwtClaims(e.Token); claims["aud"] != gwAud {
			t.Fatalf("stored aud %v", claims["aud"])
		}
		if iss.exchangeCount() != 1 || strings.Contains(out.String(), e.Token) || strings.Contains(out.String(), "rt-0") {
			t.Fatalf("exchanges %d, stdout %q", iss.exchangeCount(), out.String())
		}
		_ = store
	})
	t.Run("failure stores nothing", func(t *testing.T) {
		_, store := loginEnv(t)
		iss := newFakeIssuer(t)
		iss.exchErr = "invalid_target"
		openBrowser = browserVisit(t, nil)
		var out bytes.Buffer
		err := RunLogin(testHost, exBinding(iss, gwAud), &out)
		if err == nil || !strings.Contains(err.Error(), "nothing was stored") || !strings.Contains(err.Error(), "token exchange for audience") {
			t.Fatalf("%v", err)
		}
		noJWT(t, err.Error())
		if store.raw(testHost) != "" {
			t.Fatal("the keychain changed")
		}
	})
}

// S2, S17: the exchanged token lands in the slot `as` names, and the scheme
// check runs before the keychain and before any exchange.
func TestLoginExchangeSlot(t *testing.T) {
	read := func(t *testing.T, dir string) AdapterCredential {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, "cred-list_issues"))
		var c AdapterCredential
		if err != nil || json.Unmarshal(raw, &c) != nil {
			t.Fatalf("envelope credential %q: %v", raw, err)
		}
		return c
	}
	t.Run("gateway", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key gateway")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway"; b.Exchange = &kit.LoginExchange{Audience: gwAud} })
		iss.rotate = true
		exSeed(t, iss)
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		c := read(t, dir)
		claims, _ := jwtClaims(c.Gateway)
		if c.Token != "" || claims["aud"] != gwAud {
			t.Fatalf("credential %+v", c)
		}
	})
	t.Run("bearer", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key bearer")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.Exchange = &kit.LoginExchange{Audience: gwAud} })
		iss.rotate = true
		exSeed(t, iss)
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		c := read(t, dir)
		claims, _ := jwtClaims(c.Token)
		if c.Gateway != "" || claims["aud"] != gwAud {
			t.Fatalf("credential %+v", c)
		}
	})
	t.Run("a plugin without the scheme is refused first", func(t *testing.T) {
		root, _, iss, store := loginRepo(t, "api_key bearer")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway"; b.Exchange = &kit.LoginExchange{Audience: gwAud} })
		exSeed(t, iss)
		before := store.calls.Load()
		err := listOnce(t, root)
		if err == nil || !strings.Contains(err.Error(), "qrtx plugin update") {
			t.Fatalf("%v", err)
		}
		if store.calls.Load() != before || iss.exchangeCount() != 0 || iss.refreshCount() != 0 {
			t.Error("the keychain or the issuer was touched before the scheme check")
		}
	})
}

// S18: logout removes the one entry and revokes the refresh token only.
func TestLoginExchangeLogout(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	iss.rotate = true
	seed := exSeed(t, iss)
	seed.RevocationEndpoint = iss.srv.URL + "/revoke"
	if err := vaultPut(testHost, seed); err != nil {
		t.Fatal(err)
	}
	b := exBinding(iss, gwAud)
	if _, _, err := mintLogin(testHost, b, false); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := RunLogout(testHost, &b, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := vaultGet(testHost); !errors.Is(err, errNoEntry) {
		t.Fatalf("entry kept: %v", err)
	}
	if len(iss.revokeForms) != 1 || iss.revokeForms[0].Get("token") != "rt-1" {
		t.Fatalf("revocations %v", iss.revokeForms)
	}
}
