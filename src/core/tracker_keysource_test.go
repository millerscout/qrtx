package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// keyProbeScript is a plugin for a host bound with token_command or
// token_keychain: capabilities names the host and scope, any other call records
// its request and environment and answers per $QRTX_FAKE_MODE.
const keyProbeScript = `#!/bin/sh
req=$(cat)
echo "$1" >> "$QRTX_FAKE_LOG/calls"
env > "$QRTX_FAKE_LOG/env-$1"
if [ "$1" = capabilities ]; then
  echo '{"result":{"protocols":["sdd.adapter/v1"],"ops":["capabilities","list_issues"],"host":"gh.example.test","cred_scope":"proj","auth_schemes":["api_key","gateway"]}}'
  exit 0
fi
echo "$req" >> "$QRTX_FAKE_LOG/requests"
case "$QRTX_FAKE_MODE" in
refuse) echo '{"error":{"code":"auth","message":"HTTP 401: refused","retry_credential":true}}'; exit 1 ;;
esac
echo '{"result":{}}'
`

type fakeSecrets map[string]string

func (f fakeSecrets) Get(service, user string) (string, error) {
	if v, ok := f[service+"/"+user]; ok {
		return v, nil
	}
	return "", errNoEntry
}
func (f fakeSecrets) Set(service, user, value string) error { f[service+"/"+user] = value; return nil }
func (f fakeSecrets) Delete(service, user string) error {
	if _, ok := f[service+"/"+user]; !ok {
		return errNoEntry
	}
	delete(f, service+"/"+user)
	return nil
}

// keyTracker is an execTracker for keyProbeScript with creds as credentials.yaml.
func keyTracker(t *testing.T, creds, mode string) (*execTracker, string) {
	t.Helper()
	skipOnWindows(t, "uses sh")
	withPluginDir(t, map[string]string{"qrtx-tracker-keyprobe": keyProbeScript})
	envFiles(t, creds, "")
	ambient(t)
	resetTokenCache(t)
	log := t.TempDir()
	t.Setenv("QRTX_FAKE_LOG", log)
	t.Setenv("QRTX_FAKE_MODE", mode)
	return &execTracker{name: "keyprobe", timeout: 5 * time.Second, stderr: os.Stderr}, log
}

func readLog(t *testing.T, log, name string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(log, name))
	return string(b)
}

// S23: core runs the token_command (with the host and scope in its
// environment), the plugin gets only the token and the allowlisted environment,
// and capabilities runs once.
func TestTokenCommandInCore(t *testing.T) {
	marks := t.TempDir()
	cmd := `echo "$QRTX_CRED_HOST $QRTX_CRED_SCOPE" > ` + filepath.Join(marks, "seen") + `; echo fake-cmd-token`
	e, log := keyTracker(t, "hosts:\n  gh.example.test:\n    token_command: '"+cmd+"'\n    scopes: ['*']\n", "")
	if _, err := e.Capabilities(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run("list_issues", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readLog(t, log, "requests"), `"token":"fake-cmd-token"`) {
		t.Fatalf("the envelope lacks the token:\n%s", readLog(t, log, "requests"))
	}
	if got := strings.TrimSpace(readLog(t, marks, "seen")); got != "gh.example.test proj" {
		t.Fatalf("the command saw %q", got)
	}
	if env := readLog(t, log, "env-list_issues"); strings.Contains(env, "FOO_SECRET") {
		t.Fatal("the plugin got the full environment")
	}
	if n := strings.Count(readLog(t, log, "calls"), "capabilities"); n != 1 {
		t.Fatalf("capabilities ran %d times", n)
	}
}

// S24: a failing or empty command, or a scope outside the binding, is an auth
// error naming the host before any plugin call.
func TestTokenCommandFails(t *testing.T) {
	for name, body := range map[string]string{
		"fails":       "hosts:\n  gh.example.test:\n    token_command: 'exit 3'\n    scopes: ['*']\n",
		"prints none": "hosts:\n  gh.example.test:\n    token_command: 'true'\n    scopes: ['*']\n",
		"scope":       "hosts:\n  gh.example.test:\n    token_command: 'echo fake-token'\n    scopes: ['other']\n",
	} {
		t.Run(name, func(t *testing.T) {
			e, log := keyTracker(t, body, "")
			if _, err := e.Capabilities(); err != nil {
				t.Fatal(err)
			}
			_, err := e.run("list_issues", nil)
			if err == nil || !strings.Contains(err.Error(), "gh.example.test") {
				t.Fatalf("want an auth error naming the host, got %v", err)
			}
			if strings.Contains(readLog(t, log, "calls"), "list_issues") {
				t.Fatal("the plugin was started")
			}
		})
	}
}

// S25: a keychain value goes in the envelope, a missing item names the command
// that stores it.
func TestTokenKeychainInCore(t *testing.T) {
	old := loginStore
	store := fakeSecrets{}
	loginStore = store
	t.Cleanup(func() { loginStore = old; resetKeychainTimeouts() })
	e, log := keyTracker(t, "hosts:\n  gh.example.test:\n    token_keychain: fake-item\n    scopes: ['*']\n", "")
	if _, err := e.Capabilities(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run("list_issues", nil); err == nil || !strings.Contains(err.Error(), "qrtx tracker secret set fake-item") {
		t.Fatalf("missing item: %v", err)
	}
	if err := SetCredentialSecret("fake-item", "fake-kc-token"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run("list_issues", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readLog(t, log, "requests"), `"token":"fake-kc-token"`) {
		t.Fatalf("the envelope lacks the keychain value:\n%s", readLog(t, log, "requests"))
	}
}

// S33: a refused token_command key is replayed once with a fresh run; a refused
// keychain key is not; both name credentials.yaml.
func TestCredentialReplay(t *testing.T) {
	count := filepath.Join(t.TempDir(), "runs")
	cmd := `echo x >> ` + count + `; echo fake-cmd-token`
	e, log := keyTracker(t, "hosts:\n  gh.example.test:\n    token_command: '"+cmd+"'\n    scopes: ['*']\n", "refuse")
	if _, err := e.Capabilities(); err != nil {
		t.Fatal(err)
	}
	_, err := e.run("list_issues", nil)
	if err == nil || !strings.Contains(err.Error(), "credentials.yaml") || strings.Contains(err.Error(), "oidc.yaml") {
		t.Fatalf("hint: %v", err)
	}
	if n := strings.Count(readLog(t, log, "requests"), "\n"); n != 2 {
		t.Fatalf("plugin calls %d, want 2 (one replay)", n)
	}
	if n := strings.Count(readLog(t, filepath.Dir(count), "runs"), "x"); n != 2 {
		t.Fatalf("command ran %d times, want 2", n)
	}

	old := loginStore
	loginStore = fakeSecrets{credentialKeychainService + "/fake-item": "fake-kc-token"}
	t.Cleanup(func() { loginStore = old; resetKeychainTimeouts() })
	e, log = keyTracker(t, "hosts:\n  gh.example.test:\n    token_keychain: fake-item\n    scopes: ['*']\n", "refuse")
	if _, err := e.Capabilities(); err != nil {
		t.Fatal(err)
	}
	_, err = e.run("list_issues", nil)
	if err == nil || !strings.Contains(err.Error(), "credentials.yaml") || !strings.Contains(err.Error(), "qrtx tracker secret set fake-item") {
		t.Fatalf("hint: %v", err)
	}
	if n := strings.Count(readLog(t, log, "requests"), "\n"); n != 1 {
		t.Fatalf("plugin calls %d, want 1 (no replay)", n)
	}

	// A keychain host that also has a gateway identity is not replayed either
	// (D21): the key is the same, and the 401 cannot say which party refused.
	e, log = keyTracker(t, "hosts:\n  gh.example.test:\n    token_keychain: fake-item\n    scopes: ['*']\n", "refuse")
	jwt := fakeJWT(map[string]any{"aud": "a", "exp": time.Now().Add(time.Hour).Unix()})
	oidc := "hosts:\n  gh.example.test:\n    gateway:\n      helper: [sh, -c, \"echo " + jwt + "\"]\n      audience: a\n      token: id\n    scopes: ['*']\n"
	if err := os.WriteFile(os.Getenv("QRTX_OIDC"), []byte(oidc), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Capabilities(); err != nil {
		t.Fatal(err)
	}
	_, err = e.run("list_issues", nil)
	if err == nil || !strings.Contains(err.Error(), "qrtx tracker secret set fake-item") {
		t.Fatalf("hint with a gateway: %v", err)
	}
	if n := strings.Count(readLog(t, log, "requests"), "\n"); n != 1 {
		t.Fatalf("plugin calls %d with a gateway, want 1 (no replay)", n)
	}
}

// S34: a plugin that fails capabilities with auth on a token_command host is
// told to update, with no retry.
func TestOldPluginHint(t *testing.T) {
	calls, _, err := capsRun(t, "need-env", tokenCmdHosts)
	if err == nil || calls != 1 || !strings.Contains(err.Error(), "qrtx plugin update") {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}
