package qrtx

import (
	"errors"
	"fmt"
	"strings"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// credentialKeychainService is the keychain service of token_keychain items;
// the account is the name credentials.yaml gives (D13).
const credentialKeychainService = "qrtx-credential"

// credentialSecretGet reads the token_keychain item name.
func credentialSecretGet(name string) (string, error) {
	var v string
	err := keychainCall("credential:"+name, func() (e error) { v, e = loginStore.Get(credentialKeychainService, name); return })
	if errors.Is(err, errNoEntry) {
		return "", errors.New("not stored")
	}
	return v, err
}

// SetCredentialSecret stores value as the token_keychain item name.
func SetCredentialSecret(name, value string) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(value) == "" {
		return errors.New("a name and a value are both needed")
	}
	return keychainCall("credential:"+name, func() error { return loginStore.Set(credentialKeychainService, name, value) })
}

// ClearCredentialSecret removes the token_keychain item name and reports
// whether it was there.
func ClearCredentialSecret(name string) (bool, error) {
	err := keychainCall("credential:"+name, func() error { return loginStore.Delete(credentialKeychainService, name) })
	if errors.Is(err, errNoEntry) {
		return false, nil
	}
	return err == nil, err
}

// Where a resolved key came from, for the replay rule and the hint (D21).
const (
	keyFromCommand  = "token_command"
	keyFromKeychain = "token_keychain"
)

// withKey adds the key of a token_command or token_keychain binding to cred,
// resolved by core so the plugin needs neither the command's environment nor
// the keychain (D12). A token minted by oidc.yaml or login.yaml already takes
// the key's place, and a token_env binding stays with the plugin.
func (e *execTracker) withKey(cred *AdapterCredential) (*AdapterCredential, error) {
	e.keyFrom, e.keyName = "", ""
	if e.host == "" || (cred != nil && cred.Token != "") {
		return cred, nil
	}
	path, err := kit.CredentialsPath()
	if err != nil {
		return cred, nil
	}
	binds, err := kit.LoadBindings(path)
	if err != nil {
		return cred, nil // the plugin reports the unreadable file itself
	}
	b, ok := binds[strings.ToLower(e.host)]
	if !ok || (b.TokenCommand == "" && b.TokenKeychain == "") {
		return cred, nil
	}
	c, err := kit.ResolveCredentials(e.host, e.credScope(), kit.ResolveOptions{Keychain: credentialSecretGet})
	if err != nil {
		var ae *AdapterError
		if errors.As(err, &ae) {
			return nil, ae
		}
		return nil, &AdapterError{Code: ErrCodeAuth, Message: err.Error()}
	}
	out := AdapterCredential{}
	if cred != nil {
		out = *cred
	}
	out.Token = c.Token
	if b.TokenKeychain != "" {
		e.keyFrom, e.keyName = keyFromKeychain, b.TokenKeychain
	} else {
		e.keyFrom = keyFromCommand
	}
	return &out, nil
}

// keyHint says which binding supplied a key the service refused.
func (e *execTracker) keyHint() string {
	switch e.keyFrom {
	case keyFromKeychain:
		return fmt.Sprintf("; the key for %s came from token_keychain %q in credentials.yaml and the service refused it: store a new one with `qrtx tracker secret set %s`", e.host, e.keyName, e.keyName)
	case keyFromCommand:
		return fmt.Sprintf("; the key for %s came from its token_command in credentials.yaml and the service refused it: run that command yourself to see what it prints", e.host)
	}
	return ""
}
