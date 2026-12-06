package qrtx

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// loginRepo is oidcRepo for a login binding: a fake-plugin repo whose plugin
// reports host kaneo.example.com, a login.yaml binding at the fake issuer, a
// fake keychain, and a browser that fails the test.
func loginRepo(t *testing.T, schemes string) (root, dir string, iss *fakeIssuer, store *fakeStore) {
	t.Helper()
	resetTokenCache(t)
	root, dir = fakeRepo(t, "")
	_, store = loginEnv(t)
	iss = newFakeIssuer(t)
	iss.store, iss.storeHost = store, testHost
	if _, err := kit.BindLogin(os.Getenv("QRTX_LOGIN"), testHost, iss.binding()); err != nil {
		t.Fatal(err)
	}
	write := func(name, v string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("host", testHost)
	write("cred-scope", "proj")
	if schemes != "" {
		write("schemes", schemes)
	}
	return root, dir, iss, store
}

func hasHint(err error) bool { return err != nil && strings.Contains(err.Error(), hint()) }

// S13: the plugin gets the minted token as the bearer; a wrong audience, an
// expect mismatch or a scope outside scopes is an auth error that names the
// cause and never the token.
func TestLoginMintEnvelopeAndChecks(t *testing.T) {
	t.Run("the token arrives in the envelope", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key bearer")
		seed := seedLogin(t, iss, "rt-0", time.Hour)
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "cred-list_issues"))
		var c AdapterCredential
		if err != nil || json.Unmarshal(raw, &c) != nil || c.Token != seed.Token {
			t.Fatalf("envelope credential %q: %v", raw, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "cred-capabilities")); err == nil {
			t.Error("capabilities carried a credential")
		}
		if iss.refreshCount() != 0 {
			t.Error("refreshed a token that had margin")
		}
	})
	cases := map[string]struct {
		edit func(*kit.LoginBinding)
		want string
	}{
		"wrong audience": {func(b *kit.LoginBinding) { b.Audience = "someone-else" }, "audience mismatch"},
		"expect email":   {func(b *kit.LoginBinding) { b.Expect.Email = "not-me@example.com" }, "identity mismatch"},
		"scope outside":  {func(b *kit.LoginBinding) { b.Scopes = []string{"other-project"} }, "login.yaml"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, dir, iss, _ := loginRepo(t, "api_key bearer")
			seed := seedLogin(t, iss, "rt-0", time.Hour)
			b := iss.binding()
			c.edit(&b)
			if err := os.Remove(os.Getenv("QRTX_LOGIN")); err != nil {
				t.Fatal(err)
			}
			if _, err := kit.BindLogin(os.Getenv("QRTX_LOGIN"), testHost, b); err != nil {
				t.Fatal(err)
			}
			err := listOnce(t, root)
			if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), seed.Token) {
				t.Fatalf("want %q, got %v", c.want, err)
			}
			if _, serr := os.Stat(filepath.Join(dir, "cred-list_issues")); serr == nil {
				t.Fatal("the plugin ran with a credential that failed its checks")
			}
		})
	}
	t.Run("a plugin without bearer is refused", func(t *testing.T) {
		root, _, iss, _ := loginRepo(t, "api_key")
		seedLogin(t, iss, "rt-0", time.Hour)
		err := listOnce(t, root)
		if err == nil || !strings.Contains(err.Error(), "login.yaml") || !strings.Contains(err.Error(), "qrtx plugin update") {
			t.Fatalf("%v", err)
		}
	})
}

// S14: a rejected credential is dropped in memory and in the keychain entry
// (the refresh token stays), one refresh and one replay, no third attempt, and
// a later process does not reload the rejected token.
func TestLoginMintRetry(t *testing.T) {
	t.Run("replay succeeds", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key bearer")
		seed := seedLogin(t, iss, "rt-0", time.Hour)
		failCredentials(t, dir, 1)
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if iss.refreshCount() != 1 {
			t.Fatalf("%d refreshes, want 1", iss.refreshCount())
		}
		if len(iss.storeSawToken) != 1 || iss.storeSawToken[0] {
			t.Fatalf("the rejected token was still in the keychain at the refresh: %v", iss.storeSawToken)
		}
		raw, _ := os.ReadFile(filepath.Join(dir, "cred-list_issues"))
		var c AdapterCredential
		_ = json.Unmarshal(raw, &c)
		if c.Token == "" || c.Token == seed.Token {
			t.Fatal("the replay carried the rejected token")
		}
	})
	t.Run("replay fails, no third attempt", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key bearer")
		seedLogin(t, iss, "rt-0", time.Hour)
		failCredentials(t, dir, 5)
		err := listOnce(t, root)
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), hint()) {
			t.Fatalf("want auth naming login: %v", err)
		}
		if left, _ := os.ReadFile(filepath.Join(dir, "cred-fail")); strings.TrimSpace(string(left)) != "3" {
			t.Fatalf("plugin was called %s more times than the 2 allowed", left)
		}
		e, gerr := vaultGet(testHost)
		if gerr != nil || e.Token != "" || e.RefreshToken != "rt-0" {
			t.Fatalf("keychain entry %+v %v", e, gerr)
		}
		// A later process starts with an empty memory cache and must refresh, not reload.
		resetTokenCache(t)
		_ = os.Remove(filepath.Join(dir, "cred-fail"))
		before := iss.refreshCount()
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if iss.refreshCount() != before+1 {
			t.Fatal("the later process reloaded a token instead of refreshing")
		}
	})
}

// S8: invalid_grant gives an auth error naming login from check, a drain and
// a hook-style call; queued writes stay; no browser (the default stub fails
// the test); the entry is deleted and the issuer sees no further request.
func TestLoginMintInvalidGrant(t *testing.T) {
	root, _, iss, store := loginRepo(t, "api_key bearer")
	iss.refreshErr = "invalid_grant"
	seedLogin(t, iss, "rt-0", -time.Minute)
	e, err := queueEntry(root, "k1", OpCreateIssue, "fake", "", "", CreateIssueInput{Title: "queued"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(root, []OutboxEntry{e}); err != nil {
		t.Fatal(err)
	}
	if err := listOnce(t, root); !hasHint(err) || adapterCode(err) != ErrCodeAuth {
		t.Fatalf("check: %v", err)
	}
	if store.raw(testHost) != "" {
		t.Fatal("the dead entry was kept")
	}
	for i := 0; i < 2; i++ {
		tr, _ := OpenTracker(root)
		rep := DrainOutbox(root, tr)
		if rep.Pending != 1 || rep.Sent != 0 {
			t.Fatalf("drain %d: %+v", i, rep)
		}
	}
	list, _ := ListOutbox(root)
	if len(list) != 1 || list[0].Failed || !strings.Contains(list[0].LastError, hint()) {
		t.Fatalf("outbox %+v", list)
	}
	if err := listOnce(t, root); !hasHint(err) { // a hook-style call
		t.Fatalf("hook: %v", err)
	}
	if iss.refreshCount() != 1 {
		t.Fatalf("issuer saw %d refreshes, want 1", iss.refreshCount())
	}
}

// S23 through the mint path: a locked keychain leaves at most one hung call
// across repeated drains, and the error names login.
func TestLoginMintKeychainLocked(t *testing.T) {
	root, _, iss, store := loginRepo(t, "api_key bearer")
	seedLogin(t, iss, "rt-0", time.Hour)
	base := store.calls.Load() // the seeding call
	store.block = make(chan struct{})
	keychainTimeout = 50 * time.Millisecond
	resetKeychainTimeouts()
	for i := 0; i < 5; i++ {
		err := listOnce(t, root)
		if !hasHint(err) {
			t.Fatalf("drain %d: %v", i, err)
		}
	}
	if n := store.calls.Load() - base; n != 1 {
		t.Fatalf("%d keychain calls, want 1", n)
	}
}

// S9: the refresh token appears in no file, stdout or stderr, outbox entry or
// plugin request; the short-lived token only in the credential field; and a
// plugin or issuer text that echoes a token is scrubbed.
func TestLoginMintLeaks(t *testing.T) {
	root, dir, iss, _ := loginRepo(t, "api_key bearer")
	iss.rotate = true
	iss.currentRT = "rt-SECRETMARK-0"
	openBrowser = browserVisit(t, nil)
	var out bytes.Buffer
	if err := RunLogin(testHost, iss.binding(), &out); err != nil {
		t.Fatal(err)
	}
	openBrowser = func(string) error { t.Error("a browser was opened"); return nil }
	// Expire the stored token so the next operation refreshes and rotates.
	e, _ := vaultGet(testHost)
	e.Token, e.Exp = "", 0
	if err := vaultPut(testHost, e); err != nil {
		t.Fatal(err)
	}
	stdout := captureStd(t, func() {
		tr, err := OpenTracker(root)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := tr.ListIssues(IssueFilter{}); err != nil {
			t.Error(err)
		}
		if _, err := tr.CreateIssue(CreateIssueInput{Title: "leak check"}); err != nil {
			t.Error(err)
		}
	})
	cur, _ := vaultGet(testHost)
	if cur.RefreshToken == "rt-SECRETMARK-0" || cur.Token == "" {
		t.Fatalf("the refresh did not rotate: %+v", cur)
	}
	needles := []string{"rt-SECRETMARK-0", cur.RefreshToken}
	if raw, err := os.ReadFile(filepath.Join(dir, "cred-list_issues")); err != nil || !strings.Contains(string(raw), cur.Token) {
		t.Fatalf("the short-lived token did not reach the plugin's credential field: %v", err)
	}
	for _, s := range needles {
		if strings.Contains(stdout, s) || strings.Contains(out.String(), s) || strings.Contains(stdout, cur.Token) {
			t.Fatalf("token in output: %q %q", stdout, out.String())
		}
	}
	login, _ := kit.LoginPath()
	for _, r := range []string{root, filepath.Dir(login), filepath.Dir(outboxPath(root))} {
		_ = filepath.WalkDir(r, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			b, _ := os.ReadFile(p)
			for _, n := range append(append([]string(nil), needles...), cur.Token) {
				if strings.Contains(string(b), n) {
					t.Errorf("token found in %s", p)
				}
			}
			return nil
		})
	}
	// The plugin's recorded requests never hold the refresh token.
	for _, op := range []string{"list_issues", "create_issue"} {
		raw, err := os.ReadFile(filepath.Join(dir, "cred-"+op))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range needles {
			if strings.Contains(string(raw), s) {
				t.Errorf("refresh token in the %s request", op)
			}
		}
	}

	t.Run("a plugin that echoes the credential", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(dir, "echo-cred"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(filepath.Join(dir, "echo-cred"))
		err := listOnce(t, root)
		if err == nil || strings.Contains(err.Error(), cur.Token) || !strings.Contains(err.Error(), "[redacted]") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("an error that holds a secret is scrubbed by every layer", func(t *testing.T) {
		rememberLoginSecrets("rt-ECHOED-by-issuer")
		msg := "boom rt-ECHOED-by-issuer boom"
		ce := &TrackerCallError{Backend: "fake", Op: "list_issues", Err: errors.New(msg)}
		if strings.Contains(ce.Error(), "rt-ECHOED") {
			t.Fatalf("%s", ce.Error())
		}
		if strings.Contains(redactCredential(msg, nil), "rt-ECHOED") {
			t.Fatal("redactCredential leaks")
		}
		var w bytes.Buffer
		rw := newRedactWriter(&w, loginSecretList()...)
		_, _ = rw.Write([]byte(msg + "\n"))
		_ = rw.Close()
		if strings.Contains(w.String(), "rt-ECHOED") {
			t.Fatalf("stderr scrub leaks: %q", w.String())
		}
	})
}

// D10: hint texts for a login host name login.yaml, not oidc.yaml.
func TestLoginMintHints(t *testing.T) {
	root, dir, iss, _ := loginRepo(t, "api_key bearer")
	seedLogin(t, iss, "rt-0", time.Hour)
	failCredentials(t, dir, 5)
	err := listOnce(t, root)
	if err == nil || strings.Contains(err.Error(), "oidc.yaml") || !strings.Contains(err.Error(), "login.yaml") {
		t.Fatalf("a login host's hint must name login.yaml: %v", err)
	}
	if h := oidcHint(); !strings.Contains(h, "login.yaml") || strings.Contains(h, "oidc.yaml") {
		t.Fatalf("oidcHint %q", h)
	}
}

// D10: a login-only machine does not run a plugin that reports no host unauthenticated.
func TestLoginMintNoHost(t *testing.T) {
	root, dir, iss, _ := loginRepo(t, "api_key bearer")
	seedLogin(t, iss, "rt-0", time.Hour)
	if err := os.Remove(filepath.Join(dir, "host")); err != nil {
		t.Fatal(err)
	}
	err := listOnce(t, root)
	if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "reported no host") {
		t.Fatalf("%v", err)
	}
}

// rebindLogin rewrites the host's login.yaml entry with edit applied.
func rebindLogin(t *testing.T, iss *fakeIssuer, edit func(*kit.LoginBinding)) {
	t.Helper()
	b := iss.binding()
	edit(&b)
	if err := os.Remove(os.Getenv("QRTX_LOGIN")); err != nil {
		t.Fatal(err)
	}
	if _, err := kit.BindLogin(os.Getenv("QRTX_LOGIN"), testHost, b); err != nil {
		t.Fatal(err)
	}
}

// S1, S4, S8, S9, S11: an `as: gateway` host puts the minted token in the
// gateway slot with Token empty, keeps it there after a forced refresh, checks
// the plugin's gateway scheme before the keychain, and keeps the checks.
func TestLoginGatewayMint(t *testing.T) {
	read := func(t *testing.T, dir string) AdapterCredential {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, "cred-list_issues"))
		var c AdapterCredential
		if err != nil || json.Unmarshal(raw, &c) != nil {
			t.Fatalf("envelope credential %q: %v", raw, err)
		}
		return c
	}
	t.Run("the token arrives in the gateway slot", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key gateway")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway" })
		seed := seedLogin(t, iss, "rt-0", time.Hour)
		for i := 0; i < 2; i++ { // the second run reuses the cached credential
			if err := listOnce(t, root); err != nil {
				t.Fatal(err)
			}
			if c := read(t, dir); c.Gateway != seed.Token || c.Token != "" {
				t.Fatalf("run %d: credential %+v", i, c)
			}
		}
		if iss.refreshCount() != 0 {
			t.Error("refreshed a token that had margin")
		}
	})
	t.Run("a forced refresh stays in the gateway slot", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key gateway")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway" })
		seed := seedLogin(t, iss, "rt-0", time.Hour)
		failCredentials(t, dir, 1)
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if c := read(t, dir); c.Token != "" || c.Gateway == "" || c.Gateway == seed.Token {
			t.Fatalf("replay credential %+v", c)
		}
		if iss.refreshCount() != 1 {
			t.Fatalf("%d refreshes, want 1", iss.refreshCount())
		}
		if len(iss.storeSawToken) != 1 || iss.storeSawToken[0] {
			t.Fatalf("the rejected token was still in the keychain at the refresh: %v", iss.storeSawToken)
		}
	})
	t.Run("a plugin without gateway is refused before the keychain", func(t *testing.T) {
		root, dir, iss, store := loginRepo(t, "api_key bearer")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway" })
		seedLogin(t, iss, "rt-0", time.Hour)
		before := store.calls.Load()
		err := listOnce(t, root)
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "qrtx plugin update") || !strings.Contains(err.Error(), "gateway") {
			t.Fatalf("%v", err)
		}
		if store.calls.Load() != before {
			t.Error("the keychain was read before the scheme check")
		}
		if _, serr := os.Stat(filepath.Join(dir, "cred-list_issues")); serr == nil {
			t.Fatal("the plugin ran")
		}
	})
	t.Run("a bearer host needs bearer, not gateway", func(t *testing.T) {
		root, _, iss, _ := loginRepo(t, "api_key gateway")
		seedLogin(t, iss, "rt-0", time.Hour)
		if err := listOnce(t, root); err == nil || !strings.Contains(err.Error(), "qrtx plugin update") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("audience check still refuses and never prints the token", func(t *testing.T) {
		root, _, iss, _ := loginRepo(t, "api_key gateway")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway"; b.Audience = "someone-else" })
		seed := seedLogin(t, iss, "rt-0", time.Hour)
		err := listOnce(t, root)
		if err == nil || !strings.Contains(err.Error(), "audience mismatch") || strings.Contains(err.Error(), seed.Token) {
			t.Fatalf("%v", err)
		}
	})
}

// S5, S7: a gateway credential rejected twice gets one replay, then a hint
// that names the gateway identity and the login command, says nothing about
// which party refused, and never mentions the tracker key.
func TestRejectedHintGateway(t *testing.T) {
	t.Run("login host, end to end", func(t *testing.T) {
		root, dir, iss, _ := loginRepo(t, "api_key gateway")
		rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway" })
		seed := seedLogin(t, iss, "rt-0", time.Hour)
		failCredentials(t, dir, 5)
		err := listOnce(t, root)
		if err == nil || adapterCode(err) != ErrCodeAuth {
			t.Fatalf("want auth: %v", err)
		}
		msg := err.Error()
		for _, want := range []string{"gateway identity", "qrtx tracker login " + testHost} {
			if !strings.Contains(msg, want) {
				t.Errorf("hint lacks %q: %s", want, msg)
			}
		}
		for _, bad := range []string{"the service refused", "tracker key", "api key", seed.Token} {
			if strings.Contains(msg, bad) {
				t.Errorf("hint must not contain %q: %s", bad, msg)
			}
		}
		if left, _ := os.ReadFile(filepath.Join(dir, "cred-fail")); strings.TrimSpace(string(left)) != "3" {
			t.Fatalf("plugin was called %s more times than the 2 allowed", left)
		}
	})
	t.Run("unit wording", func(t *testing.T) {
		t.Setenv("QRTX_OIDC", filepath.Join(t.TempDir(), "oidc.yaml"))
		t.Setenv("QRTX_LOGIN", filepath.Join(t.TempDir(), "login.yaml"))
		rejected := &AdapterError{Code: ErrCodeAuth, RetryCredential: true}
		h := rejectedHint(&AdapterCredential{Gateway: "g"}, rejected, "h.example.com")
		if !strings.Contains(h, "gateway slot") || !strings.Contains(h, "oidc.yaml") || strings.Contains(h, "service refused") {
			t.Errorf("oidc gateway-only: %q", h)
		}
		if rejectedHint(&AdapterCredential{Gateway: "g"}, &AdapterError{Code: ErrCodeAuth}, "h") != "" {
			t.Error("a non-401 got a hint")
		}
	})
}

// S9: a plugin that echoes a gateway-slot token has it replaced.
func TestLoginGatewayEchoRedacted(t *testing.T) {
	root, dir, iss, _ := loginRepo(t, "api_key gateway")
	rebindLogin(t, iss, func(b *kit.LoginBinding) { b.As = "gateway" })
	seed := seedLogin(t, iss, "rt-0", time.Hour)
	if err := os.WriteFile(filepath.Join(dir, "echo-cred"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	err := listOnce(t, root)
	if err == nil || strings.Contains(err.Error(), seed.Token) || !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("%v", err)
	}
}
