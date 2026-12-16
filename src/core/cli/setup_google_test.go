package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

const (
	googleTestClientID = "123-abc.apps.googleusercontent.com"
	googleTestSecret   = "GOCSPX-fake-setup-secret"
	googleTestClient   = `{"installed":{"client_id":"` + googleTestClientID + `","client_secret":"` + googleTestSecret + `","auth_uri":"https://accounts.google.com/o/oauth2/v2/auth","token_uri":"https://oauth2.googleapis.com/token"}}`
)

// googleSetupEnv is a temp home with the OAuth client file in it, a repo, and
// credentials, login and oidc files in a temp dir.
func googleSetupEnv(t *testing.T) (home, client, creds, login, oidc string) {
	t.Helper()
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	// Build the plugin before HOME moves: go keeps its caches under HOME.
	bin := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "qrtx-tracker-kaneo"), "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build kaneo plugin: %v\n%s", err, out)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	creds = tempCreds(t)
	login = filepath.Join(filepath.Dir(creds), "login.yaml")
	oidc = filepath.Join(filepath.Dir(creds), "oidc.yaml")
	t.Setenv("QRTX_LOGIN", login)
	t.Setenv("QRTX_OIDC", oidc)
	dir := filepath.Join(home, ".config", "qrtx")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	client = filepath.Join(dir, "client.json")
	if err := os.WriteFile(client, []byte(googleTestClient), 0o600); err != nil {
		t.Fatal(err)
	}
	return
}

func googleArgs(extra ...string) []string {
	return append([]string{"tracker", "setup", "kaneo", "--url", "https://kaneo.example.test", "--project", "p1", "--yes"}, extra...)
}

// S8, S9, S10, S23: --login-google-iap writes login.yaml and the keyless
// credentials binding in one call, reruns unchanged, refuses the flags it
// replaces and a host oidc.yaml binds before writing, and restores the first
// file when the second write fails.
func TestSetupLoginGoogleIAP(t *testing.T) {
	t.Run("one call writes both bindings and a rerun changes nothing", func(t *testing.T) {
		_, client, creds, login, _ := googleSetupEnv(t)
		out, _, err := run(t, googleArgs("--login-google-iap", "--oauth-client", client)...)
		// The closing read-only check cannot reach the fake host; the bindings are written before it.
		if err != nil && !strings.Contains(err.Error(), "check(s) failed") {
			t.Fatalf("setup: %v\n%s", err, out)
		}
		lf, lerr := kit.LoadLogin(login)
		if lerr != nil {
			t.Fatal(lerr)
		}
		b, ok := lf.Hosts["kaneo.example.test"]
		if !ok {
			t.Fatalf("no host in login.yaml: %+v", lf)
		}
		if b.Issuer != "https://accounts.google.com" || b.ClientID != googleTestClientID || b.As != "gateway" ||
			b.Audience != googleTestClientID || b.ClientSecretFile != "~/.config/qrtx/client.json" ||
			len(b.LoginScopes) != 1 || b.LoginScopes[0] != "email" || b.ClientSecretEnv != "" {
			t.Fatalf("binding: %+v", b)
		}
		binds, berr := kit.LoadBindings(creds)
		if berr != nil || !binds["kaneo.example.test"].Keyless {
			t.Fatalf("credentials: %+v, %v", binds, berr)
		}
		for _, p := range []string{login, creds} {
			raw, _ := os.ReadFile(p)
			if strings.Contains(string(raw), googleTestSecret) {
				t.Fatalf("%s holds the client secret", p)
			}
		}
		if strings.Contains(out, googleTestSecret) {
			t.Fatalf("stdout holds the client secret:\n%s", out)
		}
		out, _, _ = run(t, googleArgs("--login-google-iap", "--oauth-client", client)...)
		if strings.Count(out, "unchanged") < 2 {
			t.Errorf("a rerun did not report both files unchanged:\n%s", out)
		}
		out, _, _ = run(t, googleArgs("--login-google-iap", "--oauth-client", client, "--audience", "other.apps.googleusercontent.com")...)
		if strings.Contains(out, "unchanged  "+login) || !strings.Contains(out, "other.apps.googleusercontent.com") {
			t.Errorf("a new --audience was not written:\n%s", out)
		}
	})

	t.Run("a file outside the home keeps its absolute path", func(t *testing.T) {
		_, _, _, login, _ := googleSetupEnv(t)
		elsewhere := filepath.Join(t.TempDir(), "c.json")
		if err := os.WriteFile(elsewhere, []byte(googleTestClient), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, err := run(t, googleArgs("--login-google-iap", "--oauth-client", elsewhere)...)
		if err != nil && !strings.Contains(err.Error(), "check(s) failed") {
			t.Fatal(err)
		}
		lf, _ := kit.LoadLogin(login)
		if got := lf.Hosts["kaneo.example.test"].ClientSecretFile; got != elsewhere {
			t.Fatalf("client_secret_file = %q, want %q", got, elsewhere)
		}
	})

	t.Run("flags it replaces and other backends are refused before writing", func(t *testing.T) {
		_, client, creds, login, _ := googleSetupEnv(t)
		for name, extra := range map[string][]string{
			"login-issuer":   {"--login-issuer", "https://idp.example.test", "--login-client-id", "c"},
			"oidc-helper":    {"--oidc-helper", "gcloud-id-token", "--audience", "A"},
			"token-env":      {"--token-env", "FAKE_KEY"},
			"token-command":  {"--token-command", "echo fake"},
			"token-keychain": {"--token-keychain", "kaneo"},
			"login-as":       {"--login-as", "bearer"},
		} {
			_, _, err := run(t, googleArgs(append([]string{"--login-google-iap", "--oauth-client", client}, extra...)...)...)
			if err == nil || !strings.Contains(err.Error(), "--login-google-iap") {
				t.Errorf("%s: want a refusal naming --login-google-iap, got %v", name, err)
			}
		}
		_, _, err := run(t, "tracker", "setup", "jira", "--login-google-iap", "--oauth-client", client, "--url", "https://x.example.test", "--project", "P", "--yes")
		if err == nil || !strings.Contains(err.Error(), "kaneo only") {
			t.Errorf("jira: %v", err)
		}
		_, _, err = run(t, googleArgs("--login-google-iap", "--oauth-client", filepath.Join(t.TempDir(), "missing.json"))...)
		if err == nil || !strings.Contains(err.Error(), "cannot be read") {
			t.Errorf("missing client file: %v", err)
		}
		for _, p := range []string{login, creds} {
			if _, serr := os.Stat(p); serr == nil {
				t.Errorf("%s was written by a refused setup", p)
			}
		}
	})

	t.Run("a host oidc.yaml binds is refused and nothing is written", func(t *testing.T) {
		_, client, creds, login, oidc := googleSetupEnv(t)
		ob := kit.OIDCBinding{Mint: kit.Mint{Helper: []string{"gcloud", "auth", "print-identity-token"}, Audience: "A", Token: "id"}, Scopes: []string{"p1"}}
		if _, err := kit.BindOIDC(oidc, "kaneo.example.test", ob); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(oidc)
		_, _, err := run(t, googleArgs("--login-google-iap", "--oauth-client", client)...)
		if err == nil || !strings.Contains(err.Error(), "oidc.yaml") || !strings.Contains(err.Error(), "remove that entry") {
			t.Fatalf("%v", err)
		}
		after, _ := os.ReadFile(oidc)
		if string(before) != string(after) {
			t.Error("oidc.yaml was changed")
		}
		for _, p := range []string{login, creds} {
			if _, serr := os.Stat(p); serr == nil {
				t.Errorf("%s was written", p)
			}
		}
	})

	t.Run("a failed second write puts the first file back", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs a read-only directory that the user cannot write")
		}
		_, client, creds, login, _ := googleSetupEnv(t)
		// login.yaml lives where it can be written; credentials.yaml's directory cannot.
		loginDir := t.TempDir()
		login = filepath.Join(loginDir, "login.yaml")
		t.Setenv("QRTX_LOGIN", login)
		prior := "hosts:\n  other.example.test:\n    issuer: https://idp.example.test\n    client_id: c\n    scopes: [\"*\"]\n"
		if err := os.WriteFile(login, []byte(prior), 0o600); err != nil {
			t.Fatal(err)
		}
		credDir := filepath.Dir(creds)
		if err := os.MkdirAll(credDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(credDir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(credDir, 0o700) })
		_, _, err := run(t, googleArgs("--login-google-iap", "--oauth-client", client)...)
		if err == nil || !strings.Contains(err.Error(), creds) || !strings.Contains(err.Error(), login) {
			t.Fatalf("want an error naming both files, got %v", err)
		}
		if got, _ := os.ReadFile(login); string(got) != prior {
			t.Fatalf("login.yaml was not restored:\n%s", got)
		}
	})
}
