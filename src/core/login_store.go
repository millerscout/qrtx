package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	keyring "github.com/zalando/go-keyring"
)

// The OS keychain holds the one long-lived credential qrtx keeps: the refresh
// token of `qrtx tracker login`. Only core reads it (D1). Everything here goes
// through secretStore so tests never touch a real keychain.

// loginKeychainService is the keychain service name; the user name is the host.
const loginKeychainService = "qrtx-login"

var (
	// errKeychainUnavailable means the OS has no usable keychain, or it refused the call.
	errKeychainUnavailable = errors.New("no usable OS keychain")
	// errKeychainTimeout means a keychain call did not answer in time (a locked keychain).
	errKeychainTimeout = fmt.Errorf("%w: the keychain did not answer in time", errKeychainUnavailable)
	// errNoEntry means nothing is stored for the host.
	errNoEntry = errors.New("no stored login")
	// errTooBig means the keychain refused a value as too large.
	errTooBig = errors.New("keychain value too large")
)

// secretStore is the raw keychain. Get returns errNoEntry for a missing key,
// Set errTooBig for a refused size and errKeychainUnavailable (wrapped) for
// anything else that went wrong.
type secretStore interface {
	Get(service, user string) (string, error)
	Set(service, user, value string) error
	Delete(service, user string) error
}

// keyringStore is the go-keyring implementation.
type keyringStore struct{}

func mapKeyringErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keyring.ErrNotFound):
		return errNoEntry
	case errors.Is(err, keyring.ErrSetDataTooBig):
		return errTooBig
	}
	return fmt.Errorf("%w: %v", errKeychainUnavailable, err)
}

func (keyringStore) Get(service, user string) (string, error) {
	v, err := keyring.Get(service, user)
	return v, mapKeyringErr(err)
}

func (keyringStore) Set(service, user, value string) error {
	return mapKeyringErr(keyring.Set(service, user, value))
}

func (keyringStore) Delete(service, user string) error {
	return mapKeyringErr(keyring.Delete(service, user))
}

// loginStore is the store login uses (a variable so tests swap in a fake).
var loginStore secretStore = keyringStore{}

// keychainTimeout bounds one keychain call (D14); a variable for tests.
var keychainTimeout = 5 * time.Second

// loginEntry is what the keychain holds for one host.
type loginEntry struct {
	RefreshToken string `json:"refresh_token"`
	// Token and Exp (unix seconds) are the last short-lived token, when it fit.
	Token string `json:"token,omitempty"`
	Exp   int64  `json:"exp,omitempty"`
	// Issuer and ClientID say which binding this login belongs to.
	Issuer   string `json:"issuer"`
	ClientID string `json:"client_id"`
	// The endpoints found at login, so a refresh needs no discovery.
	TokenEndpoint      string `json:"token_endpoint"`
	RevocationEndpoint string `json:"revocation_endpoint,omitempty"`
}

var (
	kcMu       sync.Mutex
	kcTimedOut = map[string]bool{}
)

// keychainTimedOut reports whether a keychain call for host already timed out
// in this process.
func keychainTimedOut(host string) bool {
	kcMu.Lock()
	defer kcMu.Unlock()
	return kcTimedOut[host]
}

// resetKeychainTimeouts forgets remembered timeouts (tests).
func resetKeychainTimeouts() {
	kcMu.Lock()
	defer kcMu.Unlock()
	kcTimedOut = map[string]bool{}
}

// keychainCall runs fn under keychainTimeout. The library takes no context, so
// a timeout abandons the goroutine; the host is then remembered and later
// calls fail at once, leaving at most one hung call per host (D14).
func keychainCall(host string, fn func() error) error {
	if keychainTimedOut(host) {
		return errKeychainTimeout
	}
	done := make(chan error, 1)
	go func() { done <- fn() }()
	t := time.NewTimer(keychainTimeout)
	defer t.Stop()
	select {
	case err := <-done:
		return err
	case <-t.C:
		kcMu.Lock()
		kcTimedOut[host] = true
		kcMu.Unlock()
		return errKeychainTimeout
	}
}

// vaultGet reads and decodes the entry of host.
func vaultGet(host string) (loginEntry, error) {
	var raw string
	err := keychainCall(host, func() (e error) { raw, e = loginStore.Get(loginKeychainService, host); return })
	if err != nil {
		return loginEntry{}, err
	}
	var e loginEntry
	if json.Unmarshal([]byte(raw), &e) != nil || e.RefreshToken == "" {
		return loginEntry{}, errNoEntry
	}
	return e, nil
}

// vaultPut stores e for host. A value the keychain refuses as too large is
// stored again without the cached token (S16); the refresh token alone is
// what login needs.
func vaultPut(host string, e loginEntry) error {
	put := func(e loginEntry) error {
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		return keychainCall(host, func() error { return loginStore.Set(loginKeychainService, host, string(b)) })
	}
	err := put(e)
	if errors.Is(err, errTooBig) && e.Token != "" {
		e.Token, e.Exp = "", 0
		err = put(e)
	}
	return err
}

// vaultDelete removes the entry of host; a missing entry is not an error.
func vaultDelete(host string) error {
	err := keychainCall(host, func() error { return loginStore.Delete(loginKeychainService, host) })
	if errors.Is(err, errNoEntry) {
		return nil
	}
	return err
}

// keychainHint says what to do on goos when no keychain answers. Every
// variant ends with the way on that writes no file: a `helper` or `source`
// binding in oidc.yaml (for example the gcloud-id-token preset).
func keychainHint(goos string) string {
	const way = "qrtx writes no fallback file; to go on without a keychain bind the host with a `helper` or `source` in oidc.yaml (for example `--oidc-helper gcloud-id-token`)"
	switch goos {
	case "linux":
		return "On Linux login needs a Secret Service session (gnome-keyring or KeePassXC with its Secret Service integration, on a desktop login or under `dbus-run-session`); a headless machine has none. " + way
	case "darwin":
		return "On macOS login stores the token in the login keychain; unlock it (Keychain Access, or `security unlock-keychain`) and run login again. " + way
	case "windows":
		return "On Windows login stores the token in Credential Manager, which did not answer; sign in to an interactive Windows session and run login again. " + way
	}
	return way
}

// vaultProbe checks that a keychain answers, before login opens anything
// (Q7). A missing probe key is the good answer.
func vaultProbe() error {
	const probe = "(probe)"
	err := keychainCall(probe, func() error {
		_, e := loginStore.Get(loginKeychainService, probe)
		return e
	})
	if err == nil || errors.Is(err, errNoEntry) {
		return nil
	}
	return err
}
