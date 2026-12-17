package cli

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// printing is a shell command that prints out in chunks of five characters, so
// the command text (which lands in login.yaml) never holds a secret in it.
func printing(out string) string {
	format, args := "", ""
	for i := 0; i < len(out); i += 5 {
		end := min(i+5, len(out))
		format += "%s"
		args += " '" + out[i:end] + "'"
	}
	return "printf '" + format + "'" + args
}

// S11, S12, S13, S14: --oauth-client-command writes client_secret_command and
// the client id the command's JSON names, never the secret; a bad output, a
// failing command and conflicting flags write nothing.
func TestSetupLoginGoogleIAPCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh syntax")
	}
	notWritten := func(t *testing.T, paths ...string) {
		t.Helper()
		for _, p := range paths {
			if _, err := os.Stat(p); err == nil {
				t.Errorf("%s was written", p)
			}
		}
	}

	t.Run("the binding names the command, not the secret, and a rerun changes nothing", func(t *testing.T) {
		_, _, creds, login, _ := googleSetupEnv(t)
		cmd := printing(googleTestClient)
		out, _, err := run(t, googleArgs("--login-google-iap", "--oauth-client-command", cmd)...)
		if err != nil && !strings.Contains(err.Error(), "check(s) failed") {
			t.Fatalf("setup: %v\n%s", err, out)
		}
		lf, lerr := kit.LoadLogin(login)
		if lerr != nil {
			t.Fatal(lerr)
		}
		b := lf.Hosts["kaneo.example.test"]
		if b.Issuer != "https://accounts.google.com" || b.ClientID != googleTestClientID || b.As != "gateway" ||
			b.Audience != googleTestClientID || b.ClientSecretCommand != cmd || b.ClientSecretFile != "" ||
			len(b.LoginScopes) != 1 || b.LoginScopes[0] != "email" {
			t.Fatalf("binding: %+v", b)
		}
		binds, berr := kit.LoadBindings(creds)
		if berr != nil || !binds["kaneo.example.test"].Keyless {
			t.Fatalf("credentials: %+v, %v", binds, berr)
		}
		for _, p := range []string{login, creds} {
			if raw, _ := os.ReadFile(p); strings.Contains(string(raw), googleTestSecret) {
				t.Fatalf("%s holds the client secret", p)
			}
		}
		if strings.Contains(out, googleTestSecret) {
			t.Fatalf("stdout holds the client secret:\n%s", out)
		}
		out, _, _ = run(t, googleArgs("--login-google-iap", "--oauth-client-command", cmd)...)
		if strings.Count(out, "unchanged") < 2 {
			t.Errorf("a rerun did not report both files unchanged:\n%s", out)
		}
	})

	t.Run("a one-line secret, a JSON without client_id and a failing command write nothing", func(t *testing.T) {
		_, _, creds, login, _ := googleSetupEnv(t)
		for name, tc := range map[string]struct{ cmd, want string }{
			"one line":     {printing(googleTestSecret), "OAuth client JSON"},
			"no client id": {printing(`{"installed":{"client_secret":"` + googleTestSecret + `"}}`), "client_id"},
			"fails":        {"printf 'LEAK%s' ED; echo 'denied by policy' >&2; exit 4", "denied by policy"},
			"prints none":  {"true", "printed nothing"},
		} {
			_, _, err := run(t, googleArgs("--login-google-iap", "--oauth-client-command", tc.cmd)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "kaneo.example.test") ||
				!strings.Contains(err.Error(), "--oauth-client-command") || strings.Contains(err.Error(), googleTestSecret) || strings.Contains(err.Error(), "LEAKED") {
				t.Errorf("%s: %v", name, err)
			}
		}
		notWritten(t, login, creds)
	})

	t.Run("conflicting and missing flags are refused before the command runs", func(t *testing.T) {
		_, client, creds, login, _ := googleSetupEnv(t)
		marker := t.TempDir() + "/ran"
		cmd := "touch " + marker + "; " + printing(googleTestClient)
		_, _, err := run(t, googleArgs("--login-google-iap", "--oauth-client", client, "--oauth-client-command", cmd)...)
		if err == nil || !strings.Contains(err.Error(), "--oauth-client-command") || !strings.Contains(err.Error(), "--oauth-client") {
			t.Errorf("both flags: %v", err)
		}
		_, _, err = run(t, googleArgs("--oauth-client-command", cmd)...)
		if err == nil || !strings.Contains(err.Error(), "--login-google-iap") {
			t.Errorf("without --login-google-iap: %v", err)
		}
		_, _, err = run(t, googleArgs("--login-google-iap")...)
		if err == nil || !strings.Contains(err.Error(), "--oauth-client") {
			t.Errorf("neither flag: %v", err)
		}
		if _, serr := os.Stat(marker); serr == nil {
			t.Error("the command ran")
		}
		notWritten(t, login, creds)
	})
}
