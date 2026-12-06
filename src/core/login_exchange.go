package qrtx

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// Token exchange (RFC 8693) for a login host with an `exchange` block: the fresh
// ID token is the subject token and the issuer answers a token for the target
// audience.
const (
	grantTokenExchange = "urn:ietf:params:oauth:grant-type:token-exchange"
	tokenTypeIDToken   = "urn:ietf:params:oauth:token-type:id_token"
)

// errExchange is an exchange failure. It is never errInvalidGrant, so an
// issuer's invalid_grant answer to the exchange cannot reach the deletion that
// follows a revoked refresh token.
var errExchange = errors.New("token exchange failed")

// exchangeError carries the exchange's message and matches errExchange.
type exchangeError struct{ msg string }

func (e *exchangeError) Error() string        { return e.msg }
func (e *exchangeError) Is(target error) bool { return target == errExchange }

// adapterMessage is the text of an adapter error, or the error's own text.
func adapterMessage(err error) string {
	var ae *AdapterError
	if errors.As(err, &ae) {
		return ae.Message
	}
	return err.Error()
}

// exchangeToken trades subject (the fresh ID token) for a token of the host's
// target audience at endpoint, the token endpoint stored with the login. It
// checks the answer (a JWT, the target audience, not expired) and returns it
// with its expiry. Every error wraps errExchange, names the exchange and holds
// no token.
func exchangeToken(host string, b kit.LoginBinding, endpoint, subject, secret string, now time.Time) (string, time.Time, error) {
	ex := b.Exchange
	if ex == nil {
		return "", time.Time{}, &exchangeError{fmt.Sprintf("host %s has no exchange binding", host)}
	}
	rememberLoginSecrets(subject, secret)
	fail := func(cause string, hint bool, secrets ...string) error {
		msg := fmt.Sprintf("the token exchange for audience %s failed: %s", ex.Audience, cause)
		if hint {
			msg += " (the issuer may not support RFC 8693 token exchange)"
		}
		return &exchangeError{scrubSecrets(msg, append([]string{subject, secret}, secrets...)...)}
	}
	iu, perr := url.Parse(b.Issuer)
	if perr != nil || !endpointOK(endpoint, iu) {
		return "", time.Time{}, fail("the stored token endpoint is not usable", false)
	}
	form := url.Values{
		"grant_type":         {grantTokenExchange},
		"subject_token":      {subject},
		"subject_token_type": {tokenTypeIDToken},
		"audience":           {ex.Audience},
		"client_id":          {b.ClientID},
	}
	if ex.Resource != "" {
		form.Set("resource", ex.Resource)
	}
	if secret != "" {
		form.Set("client_secret", secret)
	}
	tr, err := postToken(endpoint, form, subject, secret)
	if err != nil {
		msg := err.Error()
		hint := strings.HasPrefix(msg, "token request failed") || strings.Contains(msg, "unsupported_grant_type") ||
			strings.Contains(msg, "did not answer JSON")
		return "", time.Time{}, fail(msg, hint)
	}
	rememberLoginSecrets(tr.AccessToken, tr.IDToken, tr.RefreshToken)
	secrets := []string{tr.AccessToken, tr.IDToken, tr.RefreshToken}
	if tr.AccessToken == "" {
		return "", time.Time{}, fail("the issuer returned no access_token", false, secrets...)
	}
	tok := tr.AccessToken
	if _, isJWT := jwtClaims(tok); !isJWT {
		return "", time.Time{}, fail("the token it returned is not a JWT, so its audience cannot be checked", false, secrets...)
	}
	if err := checkClaims(b.Mint(), tok, host); err != nil {
		return "", time.Time{}, fail(adapterMessage(err), false, secrets...)
	}
	exp, ok := tokenExpiry(tok)
	if !ok {
		if secs, err := tr.ExpiresIn.Int64(); err == nil && secs > 0 {
			exp, ok = now.Add(time.Duration(secs)*time.Second), true
		}
	}
	if ok && !exp.After(now) {
		return "", time.Time{}, fail("the token it returned has already expired; check the clock", false, secrets...)
	}
	if !ok {
		exp = time.Time{}
	}
	return tok, exp, nil
}

// refreshExchange finishes a refresh for an exchange host: it keeps the rotated
// refresh token first (D5), checks the subject ID token, exchanges it and
// stores the exchanged token. An exchange failure keeps the entry (Q4).
func refreshExchange(host string, b kit.LoginBinding, e loginEntry, tr tokenResponse, secret string, now time.Time) (AdapterCredential, time.Time, error) {
	secrets := []string{e.RefreshToken, tr.RefreshToken, tr.IDToken, tr.AccessToken, secret}
	next := e
	rotated := tr.RefreshToken != "" && tr.RefreshToken != e.RefreshToken
	if rotated {
		next.RefreshToken = tr.RefreshToken
	}
	next.Token, next.Exp = "", 0
	if err := vaultPut(host, next); err != nil && rotated {
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "the new login for %s could not be stored in the OS keychain (%v)", host, scrubSecrets(err.Error(), secrets...))
	}
	if tr.IDToken == "" {
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "the issuer returned no id_token to exchange for host %s; check that the login scopes include openid", host)
	}
	if err := checkIDToken(tr.IDToken, b.Issuer, b.ClientID, "", now); err != nil {
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "%s", scrubSecrets(err.Error(), secrets...))
	}
	if err := checkClaims(b.SubjectMint(), tr.IDToken, host); err != nil {
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "%s", scrubSecrets(adapterMessage(err), secrets...))
	}
	tok, exp, err := exchangeToken(host, b, e.TokenEndpoint, tr.IDToken, secret, now)
	if err != nil {
		return AdapterCredential{}, time.Time{}, loginAuthErr(host, "%s", scrubSecrets(err.Error(), append(secrets, tok)...))
	}
	next.Token = tok
	if !exp.IsZero() {
		next.Exp = exp.Unix()
	}
	_ = vaultPut(host, next) // best effort: the refresh token is already kept
	return AdapterCredential{Token: tok}, exp, nil
}
