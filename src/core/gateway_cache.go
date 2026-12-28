package qrtx

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// A `gateway:` block with `cache: keychain` keeps its helper's token in the OS
// keychain until the token's `exp`, so the next process does not run the helper.
// Nothing else is kept, and there is no file fallback: every keychain failure
// is silent and the helper runs as it would without the cache.

// gatewayKeychainService is the keychain service name; the user name is
// gatewayEntryUser.
const gatewayKeychainService = "qrtx-gateway"

type gatewayEntry struct {
	// Mint is gatewayMintHash of what made Token.
	Mint  string `json:"mint"`
	Token string `json:"token"`
}

func gatewayEntryUser(host, scope string) string { return host + " " + scope }

// gatewayMintHash ties an entry to its binding and to the variables that
// commonly choose a helper's identity, so an edited binding or another cloud
// account's environment does not get the token. It is a hash because helper
// arguments may carry a secret (Rule 8).
func gatewayMintHash(m kit.Mint) string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		name = strings.ToUpper(name)
		if name == "HOME" || name == "USERPROFILE" || slices.ContainsFunc(
			[]string{"CLOUDSDK_", "GOOGLE_", "AWS_", "AZURE_"},
			func(p string) bool { return strings.HasPrefix(name, p) }) {
			env = append(env, kv)
		}
	}
	slices.Sort(env)
	b, _ := json.Marshal(struct {
		Mint kit.Mint
		Env  []string
	}{m, env})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// keychainServed remembers the tokens this process read from the keychain: a
// service refusing one is worth a replay, whatever the tracker's own key is.
var keychainServed sync.Map

func servedFromKeychain(tok string) bool {
	_, ok := keychainServed.Load(tok)
	return tok != "" && ok
}

func reusable(exp time.Time) bool { return time.Now().Add(tokenReuseMargin).Before(exp) }

// mintGatewayExp is mintTokenExp for a gateway slot, through the keychain when
// the slot asks for it. fresh never reads the keychain.
func mintGatewayExp(m kit.Mint, host, scope string, fresh bool) (string, time.Time, error) {
	if m.Cache != kit.CacheKeychain {
		return mintTokenExp(m, host, scope)
	}
	hash := gatewayMintHash(m)
	if !fresh {
		if tok, exp, ok := readGatewayToken(m, hash, host, scope); ok {
			keychainServed.Store(tok, true)
			return tok, exp, nil
		}
	}
	tok, exp, err := mintTokenExp(m, host, scope)
	if err != nil {
		return "", time.Time{}, err
	}
	saveGatewayToken(gatewayEntry{Mint: hash, Token: tok}, exp, host, scope)
	return tok, exp, nil
}

// readGatewayToken returns the stored token when it is still usable for m. An
// entry that has expired, or is about to, is deleted.
func readGatewayToken(m kit.Mint, hash, host, scope string) (string, time.Time, bool) {
	var raw string
	err := keychainCall(host, func() (e error) {
		raw, e = loginStore.Get(gatewayKeychainService, gatewayEntryUser(host, scope))
		return
	})
	if err != nil {
		return "", time.Time{}, false
	}
	var e gatewayEntry
	if json.Unmarshal([]byte(raw), &e) != nil {
		return "", time.Time{}, false
	}
	// A token with no readable exp gives the zero time, which is never reusable.
	exp, _ := tokenExpiry(e.Token)
	if !reusable(exp) {
		deleteGatewayToken(host, scope)
		return "", time.Time{}, false
	}
	if e.Mint != hash || checkClaims(m, e.Token, host) != nil {
		return "", time.Time{}, false
	}
	return e.Token, exp, true
}

// saveGatewayToken stores e while its token is reusable, else leaves no entry.
func saveGatewayToken(e gatewayEntry, exp time.Time, host, scope string) {
	if reusable(exp) {
		b, err := json.Marshal(e)
		if err == nil && keychainCall(host, func() error {
			return loginStore.Set(gatewayKeychainService, gatewayEntryUser(host, scope), string(b))
		}) == nil {
			return
		}
	}
	deleteGatewayToken(host, scope)
}

func deleteGatewayToken(host, scope string) {
	_ = keychainCall(host, func() error { return loginStore.Delete(gatewayKeychainService, gatewayEntryUser(host, scope)) })
}

// cachesGateway reports whether oidc.yaml asks to cache host's gateway token.
func cachesGateway(host string) bool {
	p, err := kit.OIDCPath()
	if err != nil {
		return false
	}
	f, err := kit.LoadOIDC(p)
	if err != nil {
		return false
	}
	g := f.Hosts[host].Gateway
	return g != nil && g.Cache == kit.CacheKeychain
}
