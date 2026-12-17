package qrtx

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// loginLockWait is how long a refresh waits for login.lock (D8): longer than
// any refresh takes (35 seconds at the worst, D14) and shorter than Windows'
// 60 second stale-lock takeover. A variable for tests.
var loginLockWait = 40 * time.Second

// Secrets this process has seen (refresh tokens, minted tokens, client secrets)
// are kept in memory so that any error message or stderr line that would
// carry one is scrubbed, whichever layer produced it (Q3, S9). Never written
// anywhere.
var (
	secretsMu    sync.Mutex
	knownSecrets []string
)

const knownSecretsMax = 64

// rememberLoginSecrets adds secrets to the scrub list (empty ones are skipped).
func rememberLoginSecrets(secrets ...string) {
	secretsMu.Lock()
	defer secretsMu.Unlock()
next:
	for _, s := range secrets {
		if s == "" {
			continue
		}
		for _, k := range knownSecrets {
			if k == s {
				continue next
			}
		}
		knownSecrets = append(knownSecrets, s)
		if len(knownSecrets) > knownSecretsMax {
			knownSecrets = knownSecrets[1:]
		}
	}
}

// loginSecretList is a copy of the scrub list.
func loginSecretList() []string {
	secretsMu.Lock()
	defer secretsMu.Unlock()
	return append([]string(nil), knownSecrets...)
}

// scrubLoginSecrets replaces every remembered secret in s with [redacted].
func scrubLoginSecrets(s string) string { return scrubSecrets(s, loginSecretList()...) }

// withoutLoginSecrets drops from env every variable that login.yaml names as a
// client_secret_env, so core alone reads it even when a plugin is given the
// full environment (D3).
func withoutLoginSecrets(env []string) []string {
	p, err := kit.LoginPath()
	if err != nil {
		return env
	}
	f, err := kit.LoadLogin(p)
	if err != nil {
		return env
	}
	secret := map[string]bool{}
	for _, b := range f.Hosts {
		if b.ClientSecretEnv != "" {
			secret[b.ClientSecretEnv] = true
		}
	}
	if len(secret) == 0 {
		return env
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !secret[name] {
			out = append(out, kv)
		}
	}
	return out
}

// loginAuthErr is an auth error that names the login command.
func loginAuthErr(host, format string, a ...any) error {
	return &AdapterError{Code: ErrCodeAuth, Message: fmt.Sprintf(format, a...) + "; " + loginHint(host)}
}

// withLoginLock runs fn holding login.lock, which sits beside login.yaml. The
// lock is the person's and covers every host, not one repository (D8). A wait
// that times out is an auth error naming login, not the sync text.
func withLoginLock(host string, fn func() error) error {
	unlock, err := takeLoginLock()
	if err != nil {
		return loginAuthErr(host, "waiting for the login lock failed (%v)", err)
	}
	defer unlock()
	return fn()
}

func loginLockPath() (string, error) {
	p, err := kit.LoginPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "login.lock"), nil
}

func takeLoginLock() (func(), error) {
	path, err := loginLockPath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return lockWithin(path, loginLockWait)
}

// storeLoginEntry stores e under login.lock. Login holds the lock only here,
// never while it waits for the browser (Q10).
func storeLoginEntry(host string, e loginEntry) error {
	return withLoginLock(host, func() error { return vaultPut(host, e) })
}

// usableToken reports whether e holds a cached short-lived token with more
// than tokenReuseMargin left that still passes the binding's claim checks.
func usableToken(e loginEntry, b kit.LoginBinding, host string, now time.Time) (string, time.Time, bool) {
	if e.Token == "" || e.Exp == 0 {
		return "", time.Time{}, false
	}
	exp := time.Unix(e.Exp, 0)
	if !now.Add(tokenReuseMargin).Before(exp) {
		return "", time.Time{}, false
	}
	if checkClaims(b.Mint(), e.Token, host) != nil {
		return "", time.Time{}, false
	}
	return e.Token, exp, true
}

// readLoginEntry reads host's entry and maps every failure to an auth error
// naming login.
func readLoginEntry(host string, b kit.LoginBinding) (loginEntry, error) {
	e, err := vaultGet(host)
	switch {
	case errors.Is(err, errNoEntry):
		return loginEntry{}, loginAuthErr(host, "not logged in to %s", host)
	case err != nil:
		return loginEntry{}, loginAuthErr(host, "the OS keychain could not be read (%v)", err)
	}
	rememberLoginSecrets(e.RefreshToken, e.Token)
	if e.Issuer != b.Issuer || e.ClientID != b.ClientID {
		return loginEntry{}, loginAuthErr(host, "the stored login for %s was made for another issuer or client", host)
	}
	return e, nil
}

// mintLogin returns the short-lived credential of a login binding and its
// expiry (D13). It reuses the stored token while it has margin; otherwise it
// refreshes under login.lock, re-reading the entry after taking it so two
// processes never present the same rotated-out refresh token (Q4). fresh
// forces a refresh and drops the cached token from the entry first. It never
// opens a browser or a listener (Q2), and an error never holds a token.
func mintLogin(host string, b kit.LoginBinding, fresh bool) (AdapterCredential, time.Time, error) {
	e, err := readLoginEntry(host, b)
	if err != nil {
		return AdapterCredential{}, time.Time{}, err
	}
	if !fresh {
		if tok, exp, ok := usableToken(e, b, host, time.Now()); ok {
			return AdapterCredential{Token: tok}, exp, nil
		}
	}
	unlock, lerr := takeLoginLock()
	if lerr != nil {
		// The wait ended. Use what another process stored when it is valid and
		// the keychain answers; after a keychain timeout skip the re-read (D14).
		if !keychainTimedOut(host) {
			if e2, rerr := readLoginEntry(host, b); rerr == nil && !fresh {
				if tok, exp, ok := usableToken(e2, b, host, time.Now()); ok {
					return AdapterCredential{Token: tok}, exp, nil
				}
			}
		}
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "another qrtx process holds the login lock and no valid token is stored (%v)", lerr)
	}
	defer unlock()
	e, err = readLoginEntry(host, b) // after the lock: the winner may have rotated it
	if err != nil {
		return AdapterCredential{}, time.Time{}, err
	}
	if !fresh {
		if tok, exp, ok := usableToken(e, b, host, time.Now()); ok {
			return AdapterCredential{Token: tok}, exp, nil
		}
	} else if e.Token != "" {
		e.Token, e.Exp = "", 0
		if err := vaultPut(host, e); err != nil {
			return AdapterCredential{}, time.Time{}, loginAuthErr(host, "the OS keychain could not be updated (%v)", err)
		}
	}
	return refreshLogin(host, b, e)
}

// refreshLogin posts the refresh token and stores the answer. The caller holds login.lock.
func refreshLogin(host string, b kit.LoginBinding, e loginEntry) (AdapterCredential, time.Time, error) {
	secret, err := clientSecret(host, b)
	if err != nil {
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "%v", err)
	}
	iu, perr := url.Parse(e.Issuer)
	if perr != nil || !endpointOK(e.TokenEndpoint, iu) {
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "the stored token endpoint is not usable")
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {e.RefreshToken}, "client_id": {b.ClientID}}
	if secret != "" {
		form.Set("client_secret", secret)
	}
	tr, err := postToken(e.TokenEndpoint, form, e.RefreshToken, secret)
	if err != nil {
		if errors.Is(err, errInvalidGrant) {
			// Revoked or expired: delete the dead entry so no later call posts it again (D15).
			_ = vaultDelete(host)
			return AdapterCredential{}, time.Time{}, loginAuthErr(host, "the login for %s was revoked or has expired", host)
		}
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "refreshing the login for %s failed: %s", host, scrubSecrets(err.Error(), e.RefreshToken, secret))
	}
	secrets := []string{e.RefreshToken, tr.RefreshToken, tr.IDToken, tr.AccessToken, secret}
	rememberLoginSecrets(secrets...)
	now := time.Now()
	if b.Exchange != nil {
		return refreshExchange(host, b, e, tr, secret, now)
	}
	if tr.IDToken != "" {
		if err := checkIDToken(tr.IDToken, b.Issuer, b.ClientID, "", now); err != nil {
			return AdapterCredential{}, time.Time{}, loginAuthErr(host, "%s", scrubSecrets(err.Error(), secrets...))
		}
	}
	tok, exp, err := pickToken(b, host, tr, now)
	if err != nil {
		var ae *AdapterError
		msg := err.Error()
		if errors.As(err, &ae) {
			msg = ae.Message
		}
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "%s", scrubSecrets(msg, secrets...))
	}
	next := e
	rotated := tr.RefreshToken != "" && tr.RefreshToken != e.RefreshToken
	if rotated {
		next.RefreshToken = tr.RefreshToken
	}
	next.Token, next.Exp = tok, 0
	if !exp.IsZero() {
		next.Exp = exp.Unix()
	}
	if err := vaultPut(host, next); err != nil && rotated {
		// The old refresh token is now dead and the new one could not be kept.
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "the new login for %s could not be stored in the OS keychain (%v)", host, scrubSecrets(err.Error(), secrets...))
	}
	return AdapterCredential{Token: tok}, exp, nil
}

// dropLoginToken removes the cached short-lived token from host's keychain
// entry, keeping the refresh token, so a later process does not reload a token
// the service rejected (S14). Best effort: a failure leaves the entry as it was.
func dropLoginToken(host string) {
	if keychainTimedOut(host) {
		return
	}
	_ = withLoginLock(host, func() error {
		e, err := vaultGet(host)
		if err != nil || e.Token == "" {
			return err
		}
		e.Token, e.Exp = "", 0
		return vaultPut(host, e)
	})
}
