package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// commandBinding is a Google-shaped binding whose secret comes from command.
func commandBinding(iss *fakeIssuer, command string) kit.LoginBinding {
	b := iss.binding()
	b.ClientSecretCommand = command
	b.As, b.LoginScopes = "gateway", []string{"email"}
	return b
}

// countingCommand prints out and appends a line to counter on every run. The
// output is printed in chunks of five characters so the command text never
// holds a secret whole.
func countingCommand(counter, out string) string {
	format, args := "", ""
	for i := 0; i < len(out); i += 5 {
		end := min(i+5, len(out))
		format += "%s"
		args += " '" + out[i:end] + "'"
	}
	return "echo run >> '" + counter + "'; printf '" + format + "'" + args
}

func runCount(t *testing.T, counter string) int {
	t.Helper()
	b, err := os.ReadFile(counter)
	if err != nil {
		return 0
	}
	return strings.Count(string(b), "run")
}

// S3, S4, S5, S7, S8, S9, S10, S17, S18: client_secret_command at login,
// refresh and logout.
func TestClientSecretCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh syntax")
	}
	setup := func(t *testing.T) (*fakeIssuer, *fakeStore, string) {
		t.Helper()
		_, store := loginEnv(t)
		iss := newFakeIssuer(t)
		googleFake(t, iss)
		return iss, store, filepath.Join(t.TempDir(), "runs")
	}

	t.Run("client JSON and one line reach login and refresh", func(t *testing.T) {
		for name, out := range map[string]string{
			"json": googleClientJSON,
			"line": googleSecret,
		} {
			t.Run(name, func(t *testing.T) {
				iss, store, counter := setup(t)
				b := commandBinding(iss, countingCommand(counter, out))
				openBrowser = browserVisit(t, nil)
				var buf bytes.Buffer
				if err := RunLogin(testHost, b, &buf); err != nil {
					t.Fatal(err)
				}
				if len(iss.codeForms) != 1 || iss.codeForms[0].Get("client_secret") != googleSecret {
					t.Fatalf("code form: %v", iss.codeForms)
				}
				e, err := vaultGet(testHost)
				if err != nil {
					t.Fatal(err)
				}
				e.Token, e.Exp = "", 0
				if err := vaultPut(testHost, e); err != nil {
					t.Fatal(err)
				}
				if _, _, err := mintLogin(testHost, b, false); err != nil {
					t.Fatal(err)
				}
				if iss.refreshCount() != 1 || iss.refreshForm[0].Get("client_secret") != googleSecret {
					t.Fatalf("refresh forms: %v", iss.refreshForm)
				}
				if n := runCount(t, counter); n != 2 {
					t.Fatalf("command ran %d times, want 2 (login, refresh)", n)
				}
				if strings.Contains(store.raw(testHost), googleSecret) || strings.Contains(buf.String(), googleSecret) {
					t.Fatal("the secret leaked")
				}
			})
		}
	})

	t.Run("environment and host reach the command", func(t *testing.T) {
		iss, _, _ := setup(t)
		t.Setenv("QRTX_TEST_MARK", "mark-1")
		b := commandBinding(iss, `printf '%s-%s' "$QRTX_TEST_MARK" "$QRTX_CRED_HOST"`)
		got, err := clientSecret(testHost, b)
		if err != nil || got != "mark-1-"+testHost {
			t.Fatalf("%q %v", got, err)
		}
	})

	t.Run("a multi-line output is refused without quoting it", func(t *testing.T) {
		iss, _, _ := setup(t)
		_, err := clientSecret(testHost, commandBinding(iss, `printf 'LINE%s\nLINE%s' ONE TWO`))
		if err == nil || !strings.Contains(err.Error(), "must hold one line or an OAuth client JSON") || strings.Contains(err.Error(), "LINEONE") {
			t.Fatalf("%v", err)
		}
	})

	t.Run("a failing or empty command names the host and command, not stdout", func(t *testing.T) {
		iss, _, _ := setup(t)
		cmd := `printf 'LEAK%s' ED; echo 'permission denied on secret' >&2; exit 1`
		_, err := clientSecret(testHost, commandBinding(iss, cmd))
		if err == nil || !strings.Contains(err.Error(), testHost) || !strings.Contains(err.Error(), "exit status 1") ||
			!strings.Contains(err.Error(), "permission denied on secret") || strings.Contains(err.Error(), "LEAKED") {
			t.Fatalf("%v", err)
		}
		_, err = clientSecret(testHost, commandBinding(iss, "true"))
		if err == nil || !strings.Contains(err.Error(), "printed no client secret") || !strings.Contains(err.Error(), testHost) {
			t.Fatalf("%v", err)
		}
	})

	t.Run("a timeout names the command", func(t *testing.T) {
		iss, _, _ := setup(t)
		old := clientSecretCommandTimeout
		clientSecretCommandTimeout = 200 * time.Millisecond
		t.Cleanup(func() { clientSecretCommandTimeout = old })
		_, err := clientSecret(testHost, commandBinding(iss, "sleep 20"))
		if err == nil || !strings.Contains(err.Error(), "timed out") || !strings.Contains(err.Error(), "sleep 20") {
			t.Fatalf("%v", err)
		}
	})

	t.Run("a program not on PATH says to use its full path", func(t *testing.T) {
		iss, _, _ := setup(t)
		t.Setenv("PATH", "/usr/bin:/bin")
		_, err := clientSecret(testHost, commandBinding(iss, "qrtx-no-such-program-xyz"))
		if err == nil || !strings.Contains(err.Error(), "full path") || !strings.Contains(err.Error(), "qrtx-no-such-program-xyz") {
			t.Fatalf("%v", err)
		}
		_, err = clientSecret(testHost, commandBinding(iss, "/bin/echo FULLPATH-SECRET"))
		if err != nil {
			t.Fatalf("full path under a short PATH: %v", err)
		}
	})

	t.Run("a command that fails at refresh keeps the stored login", func(t *testing.T) {
		iss, store, counter := setup(t)
		good := commandBinding(iss, countingCommand(counter, googleSecret))
		seed := seedLogin(t, iss, "rt-0", -time.Minute)
		bad := commandBinding(iss, "echo ECHOED-WRONG >&2; exit 2")
		_, _, err := mintLogin(testHost, bad, false)
		if ae := authCode(t, err); !strings.Contains(ae.Message, hint()) || !strings.Contains(ae.Message, testHost) {
			t.Fatalf("%q", ae.Message)
		}
		if e, gerr := vaultGet(testHost); gerr != nil || e.RefreshToken != "rt-0" || e.Token != seed.Token {
			t.Fatalf("entry %+v, %v", e, gerr)
		}
		if iss.refreshCount() != 0 {
			t.Fatal("the issuer was called without a secret")
		}
		if _, _, err := mintLogin(testHost, good, false); err != nil {
			t.Fatalf("next call with a working command: %v", err)
		}
		_ = store
	})

	t.Run("the secret is scrubbed from an issuer's echo", func(t *testing.T) {
		iss, _, counter := setup(t)
		iss.needSecret = "a-different-secret"
		seedLogin(t, iss, "rt-0", -time.Minute)
		b := commandBinding(iss, countingCommand(counter, googleSecret))
		_, _, err := mintLogin(testHost, b, false)
		if err == nil || strings.Contains(err.Error(), googleSecret) {
			t.Fatalf("%v", err)
		}
	})

	t.Run("logout runs the command for revocation and survives its failure", func(t *testing.T) {
		iss, store, counter := setup(t)
		seed := seedLogin(t, iss, "rt-0", time.Hour)
		seed.RevocationEndpoint = iss.srv.URL + "/revoke"
		if err := vaultPut(testHost, seed); err != nil {
			t.Fatal(err)
		}
		b := commandBinding(iss, countingCommand(counter, googleSecret))
		var out bytes.Buffer
		if err := RunLogout(testHost, &b, &out); err != nil || !strings.Contains(out.String(), "revoked") {
			t.Fatalf("%q %v", out.String(), err)
		}
		if runCount(t, counter) != 1 || len(iss.revokeForms) != 1 || iss.revokeForms[0].Get("client_secret") != googleSecret {
			t.Fatalf("runs %d forms %v", runCount(t, counter), iss.revokeForms)
		}
		if err := vaultPut(testHost, seed); err != nil {
			t.Fatal(err)
		}
		bad := commandBinding(iss, "exit 1")
		out.Reset()
		if err := RunLogout(testHost, &bad, &out); err != nil || store.raw(testHost) != "" {
			t.Fatalf("%q %v raw=%q", out.String(), err, store.raw(testHost))
		}
		if !strings.Contains(out.String(), "client_secret_command for "+testHost) || len(iss.revokeForms) != 1 {
			t.Fatalf("logout did not say why the issuer was not asked: %q (revocations %d)", out.String(), len(iss.revokeForms))
		}
	})

	t.Run("the secret is in no file and the limit is under the lock wait", func(t *testing.T) {
		iss, _, counter := setup(t)
		b := commandBinding(iss, countingCommand(counter, googleSecret))
		openBrowser = browserVisit(t, nil)
		var buf bytes.Buffer
		if err := RunLogin(testHost, b, &buf); err != nil {
			t.Fatal(err)
		}
		if _, err := kit.BindLogin(os.Getenv("QRTX_LOGIN"), testHost, b); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{os.Getenv("QRTX_LOGIN"), os.Getenv("QRTX_CREDENTIALS")} {
			if raw, _ := os.ReadFile(p); strings.Contains(string(raw), googleSecret) {
				t.Fatalf("%s holds the secret", p)
			}
		}
		if clientSecretCommandTimeout >= loginLockWait {
			t.Fatalf("command limit %s is not under the lock wait %s", clientSecretCommandTimeout, loginLockWait)
		}
	})
}

// S3, S8: login, then a tracker call through the plugin: the refresh carries
// the secret the command printed, and the plugin's credential envelope and
// environment do not.
func TestClientSecretCommandEndToEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh syntax")
	}
	root, dir, iss, store := loginRepo(t, "api_key gateway")
	googleFake(t, iss)
	iss.idLife = time.Minute // inside the refresh margin, so the call refreshes
	counter := filepath.Join(t.TempDir(), "runs")
	cmd := countingCommand(counter, googleClientJSON)
	rebindLogin(t, iss, func(b *kit.LoginBinding) {
		b.As, b.ClientSecretCommand, b.LoginScopes = "gateway", cmd, []string{"email"}
	})
	openBrowser = browserVisit(t, nil)
	b, _, _, err := loginBindingForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	if err := RunLogin(testHost, b, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	iss.idLife = time.Hour
	if err := listOnce(t, root); err != nil {
		t.Fatal(err)
	}
	if iss.refreshCount() == 0 {
		t.Fatal("no refresh ran, so the command was not used at refresh")
	}
	for _, f := range iss.refreshForm {
		if f.Get("client_secret") != googleSecret {
			t.Fatalf("refresh form: %v", f)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		if strings.Contains(string(raw), googleSecret) {
			t.Fatalf("%s, written for the plugin, holds the client secret", e.Name())
		}
	}
	if strings.Contains(store.raw(testHost), googleSecret) {
		t.Fatal("the keychain entry holds the client secret")
	}
	if runCount(t, counter) < 2 {
		t.Fatalf("command ran %d times, want login and refresh", runCount(t, counter))
	}
}
