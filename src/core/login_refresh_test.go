package qrtx

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// seedLogin stores an entry for testHost as login would have, with a cached
// token that expires after life (negative = already expired).
func seedLogin(t *testing.T, iss *fakeIssuer, rt string, life time.Duration) loginEntry {
	t.Helper()
	b := iss.binding()
	e := loginEntry{RefreshToken: rt, Issuer: b.Issuer, ClientID: b.ClientID, TokenEndpoint: iss.srv.URL + "/token"}
	if life != 0 {
		e.Token = testJWT(map[string]any{"iss": b.Issuer, "aud": b.ClientID, "exp": time.Now().Add(life).Unix()})
		e.Exp = time.Now().Add(life).Unix()
	}
	if err := vaultPut(testHost, e); err != nil {
		t.Fatal(err)
	}
	return e
}

func authCode(t *testing.T, err error) *AdapterError {
	t.Helper()
	var ae *AdapterError
	if !errors.As(err, &ae) || ae.Code != ErrCodeAuth {
		t.Fatalf("want an auth error, got %v", err)
	}
	return ae
}

func hint() string { return "qrtx tracker login " + testHost }

// S7
func TestLoginRefreshExpiredToken(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	iss.rotate, iss.currentRT = true, "rt-0"
	seedLogin(t, iss, "rt-0", -time.Minute)
	cred, exp, err := mintLogin(testHost, iss.binding(), false)
	if err != nil || cred.Token == "" || !exp.After(time.Now()) {
		t.Fatalf("cred %+v exp %v err %v", cred, exp, err)
	}
	e, _ := vaultGet(testHost)
	if e.RefreshToken != "rt-1" || e.Token != cred.Token {
		t.Fatalf("entry %+v", e)
	}
	// A token with margin is reused without another refresh.
	again, _, err := mintLogin(testHost, iss.binding(), false)
	if err != nil || again.Token != cred.Token || iss.refreshCount() != 1 {
		t.Fatalf("reuse: %v %d", err, iss.refreshCount())
	}
}

// S8
func TestLoginRefreshInvalidGrant(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	iss.refreshErr = "invalid_grant"
	seedLogin(t, iss, "rt-0", -time.Minute)
	for i := 0; i < 3; i++ {
		_, _, err := mintLogin(testHost, iss.binding(), false)
		ae := authCode(t, err)
		if !strings.Contains(ae.Message, hint()) {
			t.Fatalf("call %d: %q", i, ae.Message)
		}
	}
	if iss.refreshCount() != 1 {
		t.Fatalf("issuer saw %d refreshes, want 1 (the dead entry is deleted)", iss.refreshCount())
	}
	if _, err := vaultGet(testHost); !errors.Is(err, errNoEntry) {
		t.Fatalf("entry kept: %v", err)
	}
}

// S10
func TestLoginRefreshTwoProcesses(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	iss.rotate, iss.refreshDelay = true, 80*time.Millisecond
	seedLogin(t, iss, "rt-0", -time.Minute)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	toks := make([]string, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _, err := mintLogin(testHost, iss.binding(), false)
			errs[i], toks[i] = err, c.Token
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("errs %v %v", errs[0], errs[1])
	}
	if iss.maxInflight != 1 || iss.refreshCount() != 1 {
		t.Fatalf("max in flight %d, refreshes %d; want 1 and 1", iss.maxInflight, iss.refreshCount())
	}
	if toks[0] == "" || toks[0] != toks[1] {
		t.Fatalf("tokens differ: %q %q", toks[0], toks[1])
	}
}

// S14, the refresh half: a forced refresh drops the cached token from the
// entry first and keeps the refresh token.
func TestLoginRefreshForced(t *testing.T) {
	_, store := loginEnv(t)
	iss := newFakeIssuer(t)
	iss.store, iss.storeHost = store, testHost
	seed := seedLogin(t, iss, "rt-0", time.Hour)
	cred, _, err := mintLogin(testHost, iss.binding(), true)
	if err != nil || cred.Token == "" || cred.Token == seed.Token {
		t.Fatalf("cred %+v err %v", cred, err)
	}
	if len(iss.storeSawToken) != 1 || iss.storeSawToken[0] {
		t.Fatalf("the cached token was still in the keychain during the refresh: %v", iss.storeSawToken)
	}
	// A rejected credential is dropped from the entry too; the refresh token stays.
	dropLoginToken(testHost)
	e, err := vaultGet(testHost)
	if err != nil || e.Token != "" || e.RefreshToken != "rt-0" {
		t.Fatalf("entry %+v %v", e, err)
	}
}

// S20: a hung issuer ends within the HTTP timeout with an auth error naming login.
func TestLoginRefreshIssuerHangs(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	iss.hang = make(chan struct{})
	t.Cleanup(func() { close(iss.hang) })
	loginHTTPTimeout = 100 * time.Millisecond
	seedLogin(t, iss, "rt-0", -time.Minute)
	start := time.Now()
	_, _, err := mintLogin(testHost, iss.binding(), false)
	if ae := authCode(t, err); !strings.Contains(ae.Message, hint()) {
		t.Fatalf("%q", ae.Message)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
	if _, err := vaultGet(testHost); err != nil {
		t.Fatal("a timeout deleted the entry")
	}
}

// S20, S23: a hung keychain ends within its timeout with the login hint, and
// later calls fail at once without reaching the keychain again.
func TestLoginRefreshKeychainHangs(t *testing.T) {
	_, store := loginEnv(t)
	iss := newFakeIssuer(t)
	store.block = make(chan struct{})
	keychainTimeout = 50 * time.Millisecond
	start := time.Now()
	_, _, err := mintLogin(testHost, iss.binding(), false)
	if ae := authCode(t, err); !strings.Contains(ae.Message, hint()) {
		t.Fatalf("%q", ae.Message)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
	for i := 0; i < 5; i++ {
		s := time.Now()
		if _, _, err := mintLogin(testHost, iss.binding(), false); err == nil || time.Since(s) > 20*time.Millisecond {
			t.Fatalf("drain %d: %v after %s", i, err, time.Since(s))
		}
	}
	if n := store.calls.Load(); n != 1 {
		t.Fatalf("%d keychain calls outstanding, want 1", n)
	}
	if iss.refreshCount() != 0 {
		t.Fatal("refreshed with a hung keychain")
	}
}

// S20: another process holds login.lock past the wait.
func TestLoginRefreshLockTimeout(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	oldWait := loginLockWait
	loginLockWait = 150 * time.Millisecond
	t.Cleanup(func() { loginLockWait = oldWait })
	lockPath, err := loginLockPath()
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := takeLoginLock()
	if err != nil {
		t.Fatal(err)
	}
	_ = lockPath

	t.Run("no valid token stored", func(t *testing.T) {
		seedLogin(t, iss, "rt-0", -time.Minute)
		_, _, err := mintLogin(testHost, iss.binding(), false)
		if ae := authCode(t, err); !strings.Contains(ae.Message, hint()) {
			t.Fatalf("%q", ae.Message)
		}
		if iss.refreshCount() != 0 {
			t.Fatal("refreshed without the lock")
		}
	})
	t.Run("the holder stores a valid token meanwhile", func(t *testing.T) {
		seedLogin(t, iss, "rt-0", -time.Minute)
		stored := make(chan struct{})
		go func() {
			defer close(stored)
			time.Sleep(40 * time.Millisecond)
			seedLogin(t, iss, "rt-0", time.Hour)
		}()
		defer func() { <-stored }()
		cred, _, err := mintLogin(testHost, iss.binding(), false)
		if err != nil || cred.Token == "" {
			t.Fatalf("%v", err)
		}
		if iss.refreshCount() != 0 {
			t.Fatal("refreshed without the lock")
		}
	})
	unlock()
}

// S21: login does not hold login.lock while it waits for the browser.
func TestLoginRefreshLoginHoldsNoLock(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	iss.currentRT = "rt-other"
	seedLogin(t, iss, "rt-other", -time.Minute) // expired: its refresh needs login.lock
	var lockErr, mintErr error
	openBrowser = func(u string) error {
		unlock, err := takeLoginLock() // would wait the full loginLockWait if login held it
		if err != nil {
			lockErr = err
		} else {
			unlock()
		}
		_, _, mintErr = mintLogin(testHost, iss.binding(), false)
		return browserVisit(t, nil)(u)
	}
	oldWait := loginLockWait
	loginLockWait = 200 * time.Millisecond
	t.Cleanup(func() { loginLockWait = oldWait })
	if err := RunLogin("other.example.com", iss.binding(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if lockErr != nil || mintErr != nil {
		t.Fatalf("lock %v, refresh %v", lockErr, mintErr)
	}
}

// A stored login made for another issuer is not used.
func TestLoginRefreshWrongBinding(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	seedLogin(t, iss, "rt-0", time.Hour)
	b := iss.binding()
	b.ClientID = "another-client"
	_, _, err := mintLogin(testHost, b, false)
	authCode(t, err)
}

// An issuer error text holding a token never reaches the error.
func TestLoginRefreshScrubsIssuerText(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	iss.refreshErr = "server_error"
	iss.errDesc = "boom for rt-0 and rt-0"
	seedLogin(t, iss, "rt-0", -time.Minute)
	_, _, err := mintLogin(testHost, iss.binding(), false)
	ae := authCode(t, err)
	if strings.Contains(ae.Message, "rt-0") || !strings.Contains(ae.Message, "[redacted]") {
		t.Fatalf("%q", ae.Message)
	}
}
