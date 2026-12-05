package qrtx

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/millerscout/qrtx/providers/kit"
)

// helperTimeout bounds one OIDC helper run (a variable so tests can shorten it).
var helperTimeout = 60 * time.Second

func oidcAuthErr(format string, a ...any) error {
	return &AdapterError{Code: ErrCodeAuth, Message: fmt.Sprintf(format, a...)}
}

// mintCredential mints the short-lived credential an oidc binding describes
// for host and scope: the tracker token and, when the binding has one, the
// gateway identity. The scope is checked first, so a helper never runs for a
// scope the binding does not list. The token stays in memory; errors name the
// helper and what differed, never a token.
func mintCredential(b kit.OIDCBinding, host, scope string) (AdapterCredential, error) {
	if !b.ScopeAllowed(scope) {
		return AdapterCredential{}, oidcAuthErr("%s is not in the scopes bound to host %s in oidc.yaml", scope, host)
	}
	var c AdapterCredential
	var err error
	if b.Set() {
		if c.Token, err = mintToken(b.Mint, host, scope); err != nil {
			return AdapterCredential{}, err
		}
	}
	if b.Gateway != nil {
		if c.Gateway, err = mintToken(*b.Gateway, host, scope); err != nil {
			return AdapterCredential{}, fmt.Errorf("gateway: %w", err)
		}
	}
	return c, nil
}

// mintToken runs one Mint (helper or source) and checks the token's claims.
func mintToken(m kit.Mint, host, scope string) (string, error) {
	var tok string
	var err error
	switch {
	case len(m.Helper) > 0:
		tok, err = runOIDCHelper(m.Helper, host, scope)
	case m.Source != "":
		tok, err = mintFromSource(m, host)
	default:
		err = oidcAuthErr("host %s has no oidc helper or source", host)
	}
	if err != nil {
		return "", err
	}
	if err := checkClaims(m, tok, host); err != nil {
		return "", err
	}
	return tok, nil
}

// runOIDCHelper runs the helper by argv (never a shell) in core's own
// environment, with the host and scope as QRTX_CRED_HOST and QRTX_CRED_SCOPE.
func runOIDCHelper(argv []string, host, scope string) (string, error) {
	name := argv[0]
	run := strings.Join(argv, " ")
	ctx, cancel := context.WithTimeout(context.Background(), helperTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, argv[1:]...)
	cmd.Env = append(os.Environ(), "QRTX_CRED_HOST="+host, "QRTX_CRED_SCOPE="+scope)
	cmd.WaitDelay = time.Second
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", oidcAuthErr("oidc helper %q for host %s timed out after %s; run `%s` yourself to see why", name, host, helperTimeout, run)
		}
		return "", oidcAuthErr("oidc helper %q for host %s failed (%v)%s; sign in with it first, then run `%s` to check", name, host, err, stderrNote(errb.String()), run)
	}
	tok := strings.TrimSpace(out.String())
	if tok == "" {
		return "", oidcAuthErr("oidc helper %q for host %s printed no token; sign in with it first, then run `%s` to check", name, host, run)
	}
	return tok, nil
}

func stderrNote(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return ": " + truncateRunes(s, 200)
}

// jwtClaims decodes the claims of a JWT without verifying its signature (the
// service does). ok is false when tok is not a JWT.
func jwtClaims(tok string) (map[string]any, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil, false
	}
	var claims map[string]any
	if json.Unmarshal(raw, &claims) != nil {
		return nil, false
	}
	return claims, true
}

// checkClaims compares aud and the expected email and sub with the token's
// claims. An id token must be a JWT; an access token is checked only when it
// parses as one.
func checkClaims(m kit.Mint, tok, host string) error {
	claims, isJWT := jwtClaims(tok)
	if !isJWT {
		if m.Token == "id" {
			return oidcAuthErr("the id token minted for host %s is not a JWT, so audience %q cannot be checked", host, m.Audience)
		}
		if m.Expect.Email != "" || m.Expect.Sub != "" {
			return oidcAuthErr("the access token minted for host %s is not a JWT, so the expected identity cannot be checked", host)
		}
		return nil
	}
	if m.Audience != "" {
		var got []string
		switch a := claims["aud"].(type) {
		case string:
			got = []string{a}
		case []any:
			for _, v := range a {
				if s, ok := v.(string); ok {
					got = append(got, s)
				}
			}
		}
		if !containsString(got, m.Audience) {
			return oidcAuthErr("audience mismatch for host %s: expected %q, got %q", host, m.Audience, strings.Join(got, ","))
		}
	}
	for _, c := range []struct{ name, want string }{{"email", m.Expect.Email}, {"sub", m.Expect.Sub}} {
		if c.want == "" {
			continue
		}
		got, _ := claims[c.name].(string)
		if got != c.want {
			return oidcAuthErr("identity mismatch for host %s: expected %s %q, got %q", host, c.name, c.want, got)
		}
	}
	return nil
}

// mintFromSource mints from a built-in CI source (task 3).
func mintFromSource(m kit.Mint, host string) (string, error) {
	return "", oidcAuthErr("oidc source %q for host %s is not supported yet", m.Source, host)
}
