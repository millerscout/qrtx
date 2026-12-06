package qrtx

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// fakeHelperMain is the OIDC helper the tests run: `fake-helper MODE FILE`.
// ok prints FILE's contents, fail exits 3, empty prints nothing, sleep hangs.
// Each run appends the host and scope it saw to FILE.ran.
func fakeHelperMain() int {
	if len(os.Args) < 3 {
		return 2
	}
	mode, file := os.Args[1], os.Args[2]
	if f, err := os.OpenFile(file+".ran", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s %s\n", os.Getenv("QRTX_CRED_HOST"), os.Getenv("QRTX_CRED_SCOPE"))
		f.Close()
	}
	switch mode {
	case "ok":
		b, _ := os.ReadFile(file)
		fmt.Print(string(b))
		return 0
	case "fail":
		fmt.Fprintln(os.Stderr, "not signed in")
		return 3
	case "empty":
		return 0
	case "sleep":
		time.Sleep(10 * time.Second)
	}
	return 0
}

// fakeJWT builds an unsigned JWT with the given claims. The value is fake.
func fakeJWT(claims map[string]any) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	return enc(map[string]string{"alg": "none"}) + "." + enc(claims) + ".fakesig"
}

// helperRuns is how many times the fake helper ran.
func helperRuns(file string) int {
	b, _ := os.ReadFile(file + ".ran")
	return len(strings.Fields(string(b))) / 2
}

func helperBinding(t *testing.T, mode, token string, mut func(*kit.OIDCBinding)) (kit.OIDCBinding, string) {
	t.Helper()
	bin := installHelper(t, "fake-helper")
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := kit.OIDCBinding{
		Mint:   kit.Mint{Helper: []string{filepath.Join(bin, "fake-helper"), mode, file}, Audience: "A", Token: "id"},
		Scopes: []string{"proj"},
	}
	if mut != nil {
		mut(&b)
	}
	return b, file
}

// S3, S4, S5, S10: minting through a helper.
func TestOIDCHelper(t *testing.T) {
	good := fakeJWT(map[string]any{"aud": "A", "email": "me@corp.example", "sub": "s1"})
	t.Run("success passes host and scope", func(t *testing.T) {
		b, file := helperBinding(t, "ok", good, nil)
		c, err := mintCredential(b, "kaneo.example.com", "proj")
		if err != nil || c.Token != good {
			t.Fatalf("%v", err)
		}
		if got, _ := os.ReadFile(file + ".ran"); strings.TrimSpace(string(got)) != "kaneo.example.com proj" {
			t.Fatalf("helper saw %q", got)
		}
	})
	t.Run("audience may be a list", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", fakeJWT(map[string]any{"aud": []string{"x", "A"}}), nil)
		if _, err := mintCredential(b, "h", "proj"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("failures name the helper, never a token", func(t *testing.T) {
		for _, mode := range []string{"fail", "empty"} {
			b, _ := helperBinding(t, mode, good, nil)
			_, err := mintCredential(b, "h", "proj")
			if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "fake-helper") || strings.Contains(err.Error(), good) || strings.Contains(err.Error(), "not signed in") {
				t.Errorf("%s: %v (helper stderr must not be echoed)", mode, err)
			}
		}
	})
	t.Run("timeout", func(t *testing.T) {
		old := helperTimeout
		helperTimeout = 300 * time.Millisecond
		defer func() { helperTimeout = old }()
		b, _ := helperBinding(t, "sleep", good, nil)
		_, err := mintCredential(b, "h", "proj")
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "timed out") {
			t.Fatal(err)
		}
	})
	t.Run("audience mismatch", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", fakeJWT(map[string]any{"aud": "other"}), nil)
		_, err := mintCredential(b, "h", "proj")
		if err == nil || !strings.Contains(err.Error(), `expected "A", got "other"`) {
			t.Fatal(err)
		}
	})
	t.Run("identity mismatch", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", good, func(b *kit.OIDCBinding) { b.Expect = kit.Expect{Email: "you@corp.example"} })
		_, err := mintCredential(b, "h", "proj")
		if err == nil || !strings.Contains(err.Error(), "you@corp.example") || !strings.Contains(err.Error(), "me@corp.example") || strings.Contains(err.Error(), good) {
			t.Fatal(err)
		}
		b, _ = helperBinding(t, "ok", good, func(b *kit.OIDCBinding) { b.Expect = kit.Expect{Sub: "s2"} })
		if _, err := mintCredential(b, "h", "proj"); err == nil || !strings.Contains(err.Error(), "sub") {
			t.Fatal(err)
		}
	})
	t.Run("scope outside the binding does not run the helper", func(t *testing.T) {
		b, file := helperBinding(t, "ok", good, nil)
		_, err := mintCredential(b, "h", "elsewhere")
		if err == nil || adapterCode(err) != ErrCodeAuth || helperRuns(file) != 0 {
			t.Fatalf("%v runs=%d", err, helperRuns(file))
		}
	})
	t.Run("access token that is not a JWT is accepted", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", "opaque-fake-access", func(b *kit.OIDCBinding) { b.Token = "access" })
		if c, err := mintCredential(b, "h", "proj"); err != nil || c.Token != "opaque-fake-access" {
			t.Fatal(err)
		}
	})
	t.Run("gateway is minted beside the token", func(t *testing.T) {
		b, _ := helperBinding(t, "ok", good, nil)
		gw, _ := helperBinding(t, "ok", fakeJWT(map[string]any{"aud": "G"}), func(b *kit.OIDCBinding) { b.Audience = "G" })
		b.Gateway = &gw.Mint
		c, err := mintCredential(b, "h", "proj")
		if err != nil || c.Token == "" || c.Gateway == "" || c.Gateway == c.Token {
			t.Fatal(err)
		}
	})
}

// oidcRepo is a fake-plugin repo whose plugin reports host kaneo.example.com
// and the given auth schemes, with an oidc.yaml binding that mints through
// the fake helper in mode. It returns the repo, the fake plugin's dir and the
// token file.
func oidcRepo(t *testing.T, mode, token, schemes string) (root, dir, tokenFile string) {
	t.Helper()
	resetTokenCache(t)
	root, dir = fakeRepo(t, "")
	b, file := helperBinding(t, mode, token, nil)
	b.Scopes = []string{"*"}
	cfg := t.TempDir()
	t.Setenv("QRTX_CREDENTIALS", filepath.Join(cfg, "credentials.yaml"))
	oidc := filepath.Join(cfg, "oidc.yaml")
	t.Setenv("QRTX_OIDC", oidc)
	if _, err := kit.BindOIDC(oidc, "kaneo.example.com", b); err != nil {
		t.Fatal(err)
	}
	write := func(name, v string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("host", "kaneo.example.com")
	write("cred-scope", "proj")
	if schemes != "" {
		write("schemes", schemes)
	}
	return root, dir, file
}

// S3: the plugin receives the minted token in the envelope, after capabilities.
func TestOIDCBindingEnvelope(t *testing.T) {
	tok := fakeJWT(map[string]any{"aud": "A", "sub": "fake-envelope"})
	root, dir, file := oidcRepo(t, "ok", tok, "api_key bearer")
	tr, err := OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tr.ListIssues(IssueFilter{}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "cred-list_issues"))
	var c AdapterCredential
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Token != tok {
		t.Fatalf("envelope credential %q: %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cred-capabilities")); err == nil {
		t.Error("capabilities carried a credential")
	}
	if got, _ := os.ReadFile(file + ".ran"); strings.TrimSpace(string(got)) != "kaneo.example.com proj" {
		t.Errorf("helper saw %q (want the plugin's host and cred_scope)", got)
	}
}

// S13: a plugin without auth_schemes cannot serve an oidc host, and no helper runs.
func TestOIDCBindingRefusesOldPlugin(t *testing.T) {
	tok := fakeJWT(map[string]any{"aud": "A"})
	t.Run("capabilities lack auth_schemes", func(t *testing.T) {
		root, _, file := oidcRepo(t, "ok", tok, "")
		tr, _ := OpenTracker(root)
		_, err := tr.ListIssues(IssueFilter{})
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "qrtx plugin update") || helperRuns(file) != 0 {
			t.Fatalf("%v runs=%d", err, helperRuns(file))
		}
	})
	t.Run("capabilities fail with auth first", func(t *testing.T) {
		root, dir, file := oidcRepo(t, "ok", tok, "api_key bearer")
		setFakeMode(t, dir, "auth")
		tr, _ := OpenTracker(root)
		_, err := tr.ListIssues(IssueFilter{})
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "qrtx plugin update") || helperRuns(file) != 0 {
			t.Fatalf("%v runs=%d", err, helperRuns(file))
		}
	})
}

// S4: a failing helper leaves the queued write in the outbox.
func TestOIDCHelperOutbox(t *testing.T) {
	root, _, file := oidcRepo(t, "fail", "unused", "api_key bearer")
	e, err := queueEntry(root, "k1", OpCreateIssue, "fake", "", "", CreateIssueInput{Title: "queued"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(root, []OutboxEntry{e}); err != nil {
		t.Fatal(err)
	}
	tr, _ := OpenTracker(root)
	rep := DrainOutbox(root, tr)
	if rep.Pending != 1 || rep.Sent != 0 {
		t.Fatalf("report %+v", rep)
	}
	if list, _ := ListOutbox(root); len(list) != 1 {
		t.Fatalf("outbox %v", list)
	}
	if helperRuns(file) == 0 {
		t.Fatal("helper never ran")
	}
}

// S1: an expired token is refused before the plugin runs.
func TestOIDCExpired(t *testing.T) {
	tok := fakeJWT(map[string]any{"aud": "A", "exp": time.Now().Add(-10 * time.Second).Unix()})
	root, dir, _ := oidcRepo(t, "ok", tok, "api_key bearer")
	tr, err := OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tr.ListIssues(IssueFilter{})
	if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "kaneo.example.com") || !strings.Contains(err.Error(), "expired") || strings.Contains(err.Error(), tok) {
		t.Fatalf("error %v", err)
	}
	if _, serr := os.Stat(filepath.Join(dir, "cred-list_issues")); serr == nil {
		t.Error("the plugin ran with an expired token")
	}
}

// S2: a token with a future exp, no exp, a non-numeric exp, or an opaque access token is accepted.
func TestOIDCNoExp(t *testing.T) {
	cases := map[string]string{
		"future":     fakeJWT(map[string]any{"aud": "A", "exp": time.Now().Add(time.Hour).Unix()}),
		"no exp":     fakeJWT(map[string]any{"aud": "A"}),
		"string exp": fakeJWT(map[string]any{"aud": "A", "exp": "soon"}),
		"opaque":     "opaque-fake-access",
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			b, _ := helperBinding(t, "ok", tok, func(b *kit.OIDCBinding) {
				if name == "opaque" {
					b.Token = "access"
				}
			})
			c, err := mintCredential(b, "h", "proj")
			if err != nil || c.Token != tok {
				t.Fatalf("%v", err)
			}
		})
	}
}

// listOnce opens the tracker afresh (as every command does) and lists once.
func listOnce(t *testing.T, root string) error {
	t.Helper()
	tr, err := OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tr.ListIssues(IssueFilter{})
	return err
}

// S3, S4, S5: a token with time left is reused across operations and never written down.
func TestOIDCReuse(t *testing.T) {
	long := fakeJWT(map[string]any{"aud": "A", "exp": time.Now().Add(time.Hour).Unix()})
	t.Run("reused while it has time left", func(t *testing.T) {
		root, dir, file := oidcRepo(t, "ok", long, "api_key bearer")
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		first, _ := os.ReadFile(filepath.Join(dir, "cred-list_issues"))
		_ = os.Remove(filepath.Join(dir, "cred-list_issues"))
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		second, _ := os.ReadFile(filepath.Join(dir, "cred-list_issues"))
		if helperRuns(file) != 1 || len(first) == 0 || string(first) != string(second) {
			t.Fatalf("helper ran %d times; envelopes %q / %q", helperRuns(file), first, second)
		}
		// The token is on disk only where the test put it (the helper's token file and the fake plugin's record).
		cfg := filepath.Dir(os.Getenv("QRTX_OIDC"))
		for _, top := range []string{root, cfg} {
			_ = filepath.WalkDir(top, func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() || strings.HasPrefix(p, dir) || p == file {
					return nil
				}
				if b, _ := os.ReadFile(p); strings.Contains(string(b), long) {
					t.Errorf("token written to %s", p)
				}
				return nil
			})
		}
	})
	t.Run("not reused with under a minute left or no exp", func(t *testing.T) {
		for name, tok := range map[string]string{
			"30s left": fakeJWT(map[string]any{"aud": "A", "exp": time.Now().Add(30 * time.Second).Unix()}),
			"no exp":   fakeJWT(map[string]any{"aud": "A"}),
		} {
			root, _, file := oidcRepo(t, "ok", tok, "api_key bearer")
			for i := 0; i < 2; i++ {
				if err := listOnce(t, root); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
			if helperRuns(file) != 2 {
				t.Errorf("%s: helper ran %d times, want 2", name, helperRuns(file))
			}
		}
	})
	t.Run("another scope mints its own", func(t *testing.T) {
		root, dir, file := oidcRepo(t, "ok", long, "api_key bearer")
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "cred-scope"), []byte("other"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if helperRuns(file) != 2 {
			t.Fatalf("helper ran %d times, want 2 (one per scope)", helperRuns(file))
		}
	})
}

// S6, S15: a replay mints fresh and replaces the reused token; an auth error drops it.
func TestOIDCReuseRetry(t *testing.T) {
	long := fakeJWT(map[string]any{"aud": "A", "exp": time.Now().Add(time.Hour).Unix()})
	t.Run("retry_credential replays with a fresh mint", func(t *testing.T) {
		root, dir, file := oidcRepo(t, "ok", long, "api_key bearer")
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "cred-fail"), []byte("1"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if helperRuns(file) != 2 {
			t.Fatalf("helper ran %d times, want 2 (cached token rejected, then a fresh mint)", helperRuns(file))
		}
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if helperRuns(file) != 2 {
			t.Fatalf("helper ran %d times after the replay, want the new token reused", helperRuns(file))
		}
	})
	t.Run("a plain auth error drops the reused token", func(t *testing.T) {
		root, dir, file := oidcRepo(t, "ok", long, "api_key bearer")
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		flag := filepath.Join(dir, "cred-auth")
		if err := os.WriteFile(flag, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := listOnce(t, root); err == nil || adapterCode(err) != ErrCodeAuth {
			t.Fatalf("want an auth error, got %v", err)
		}
		_ = os.Remove(flag)
		if err := listOnce(t, root); err != nil {
			t.Fatal(err)
		}
		if helperRuns(file) != 2 {
			t.Fatalf("helper ran %d times, want 2 (minted again after the refusal)", helperRuns(file))
		}
	})
}

// captureStd runs fn with os.Stdout and os.Stderr redirected and returns what was written.
func captureStd(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oo, oe := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	func() {
		defer func() { os.Stdout, os.Stderr = oo, oe; w.Close() }()
		fn()
	}()
	return <-done
}

// S9: the token reaches the plugin and nowhere else.
func TestOIDCHelperLeak(t *testing.T) {
	tok := fakeJWT(map[string]any{"aud": "A", "sub": "LEAKMARK-fake-token"})
	root, dir, _ := oidcRepo(t, "ok", tok, "api_key bearer")
	var tr *Tracker
	out := captureStd(t, func() {
		var err error
		if tr, err = OpenTracker(root); err != nil {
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
	if _, err := os.Stat(filepath.Join(dir, "cred-list_issues")); err != nil {
		t.Fatal("plugin never got a credential; the scan would prove nothing")
	}
	needles := []string{tok, "LEAKMARK", strings.Split(tok, ".")[1]}
	if strings.Contains(out, "LEAKMARK") || strings.Contains(out, tok) {
		t.Errorf("token in stdout/stderr: %q", out)
	}
	// Every file qrtx wrote: the repo, the config dir (credentials.yaml,
	// oidc.yaml) and the outbox. The fake plugin's own recording dir is its
	// private fixture, not qrtx output.
	oidcPath, _ := kit.OIDCPath()
	roots := []string{root, filepath.Dir(oidcPath), filepath.Dir(outboxPath(root))}
	for _, r := range roots {
		_ = filepath.WalkDir(r, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			b, _ := os.ReadFile(p)
			for _, n := range needles {
				if strings.Contains(string(b), n) {
					t.Errorf("token found in %s", p)
				}
			}
			return nil
		})
	}
}

func failCredentials(t *testing.T, dir string, n int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "cred-fail"), []byte(fmt.Sprint(n)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// S7: an expired credential is replayed once with a fresh one, never twice.
func TestCredentialRetry(t *testing.T) {
	tok := fakeJWT(map[string]any{"aud": "A"})
	t.Run("replay succeeds", func(t *testing.T) {
		root, dir, file := oidcRepo(t, "ok", tok, "api_key bearer")
		failCredentials(t, dir, 1)
		tr, _ := OpenTracker(root)
		if _, err := tr.ListIssues(IssueFilter{}); err != nil {
			t.Fatal(err)
		}
		if n := helperRuns(file); n != 2 {
			t.Fatalf("helper ran %d times, want 2 (first mint and the refresh)", n)
		}
	})
	t.Run("replay fails, no third attempt", func(t *testing.T) {
		root, dir, file := oidcRepo(t, "ok", tok, "api_key bearer")
		failCredentials(t, dir, 5)
		tr, _ := OpenTracker(root)
		_, err := tr.ListIssues(IssueFilter{})
		if err == nil || adapterCode(err) != ErrCodeAuth {
			t.Fatalf("want auth: %v", err)
		}
		if n := helperRuns(file); n != 2 {
			t.Fatalf("helper ran %d times, want 2", n)
		}
		if left, _ := os.ReadFile(filepath.Join(dir, "cred-fail")); strings.TrimSpace(string(left)) != "3" {
			t.Fatalf("plugin was called %s more times than the 2 allowed", left)
		}
	})
	t.Run("valid credential is never refreshed", func(t *testing.T) {
		root, dir, file := oidcRepo(t, "ok", tok, "api_key bearer")
		seedFake(t, dir, Issue{ID: "F-1", Title: "one", Status: IssueStatus{Category: CategoryUnstarted}})
		tr, _ := OpenTracker(root)
		for i := 0; i < 3; i++ {
			if _, err := tr.GetIssue("F-1"); err != nil {
				t.Fatal(err)
			}
		}
		if n := helperRuns(file); n != 3 {
			t.Fatalf("helper ran %d times for 3 operations", n)
		}
	})
}

// A credential the service keeps refusing after the one replay fails with an
// auth error that names the host and its oidc.yaml binding, and not the token.
func TestOIDCRejectedAfterReplay(t *testing.T) {
	tok := fakeJWT(map[string]any{"aud": "A"})
	root, dir, _ := oidcRepo(t, "ok", tok, "api_key bearer")
	failCredentials(t, dir, 5)
	tr, _ := OpenTracker(root)
	_, err := tr.ListIssues(IssueFilter{})
	if err == nil || adapterCode(err) != ErrCodeAuth {
		t.Fatalf("want auth: %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "kaneo.example.com") || !strings.Contains(msg, "oidc.yaml") || strings.Contains(msg, tok) {
		t.Fatalf("message must name the host and binding and hold no token: %s", msg)
	}
}

// The hint is for a minted token that got a 401, not for a gateway-only
// credential or a refusal of the plugin's own key.
func TestRejectedHintOnlyForMintedToken(t *testing.T) {
	t.Setenv("QRTX_OIDC", filepath.Join(t.TempDir(), "oidc.yaml"))
	rejected := &AdapterError{Code: ErrCodeAuth, RetryCredential: true}
	plain := &AdapterError{Code: ErrCodeAuth}
	if h := rejectedHint(&AdapterCredential{Token: "t"}, rejected, "h.example.com"); !strings.Contains(h, "h.example.com") || !strings.Contains(h, "oidc.yaml") {
		t.Errorf("minted token, 401: %q", h)
	}
	for name, h := range map[string]string{
		"gateway, no 401": rejectedHint(&AdapterCredential{Gateway: "g"}, plain, "h"),
		"not a 401":       rejectedHint(&AdapterCredential{Token: "t"}, plain, "h"),
		"no credential":   rejectedHint(nil, rejected, "h"),
	} {
		if h != "" {
			t.Errorf("%s: want no hint, got %q", name, h)
		}
	}
}

// S3, S4: a plugin that declares bearer or gateway must report its host.
func TestOIDCBindingNoHost(t *testing.T) {
	tok := fakeJWT(map[string]any{"aud": "A"})
	noHost := func(t *testing.T, schemes string) (string, string) {
		root, dir, file := oidcRepo(t, "ok", tok, schemes)
		if err := os.Remove(filepath.Join(dir, "host")); err != nil {
			t.Fatal(err)
		}
		return root, file
	}
	t.Run("declares gateway, no host", func(t *testing.T) {
		root, file := noHost(t, "api_key gateway")
		tr, _ := OpenTracker(root)
		_, err := tr.ListIssues(IssueFilter{})
		if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "reported no host") || !strings.Contains(err.Error(), "qrtx plugin update") || helperRuns(file) != 0 {
			t.Fatalf("%v runs=%d", err, helperRuns(file))
		}
	})
	t.Run("api_key only, no host", func(t *testing.T) {
		root, _ := noHost(t, "api_key")
		tr, _ := OpenTracker(root)
		if _, err := tr.ListIssues(IssueFilter{}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("no oidc.yaml hosts", func(t *testing.T) {
		root, _ := noHost(t, "api_key gateway")
		t.Setenv("QRTX_OIDC", filepath.Join(t.TempDir(), "none.yaml"))
		tr, _ := OpenTracker(root)
		if _, err := tr.ListIssues(IssueFilter{}); err != nil {
			t.Fatal(err)
		}
	})
}

// S5: a plugin that reports no scope is named "(none reported)" in the scope error.
func TestOIDCHelperUnreportedScope(t *testing.T) {
	b, file := helperBinding(t, "ok", fakeJWT(map[string]any{"aud": "A"}), nil)
	_, err := mintCredential(b, "h.example.com", "")
	if err == nil || adapterCode(err) != ErrCodeAuth || !strings.Contains(err.Error(), "(none reported) is not in the scopes bound to host h.example.com") || helperRuns(file) != 0 {
		t.Fatalf("%v runs=%d", err, helperRuns(file))
	}
}

// S9: a plugin that echoes the credential in its error does not get it into qrtx's output.
func TestOIDCHelperRedacts(t *testing.T) {
	tok := fakeJWT(map[string]any{"aud": "A", "sub": "REDACTMARK-token"})
	gwTok := fakeJWT(map[string]any{"aud": "G", "sub": "REDACTMARK-gateway"})
	root, dir, _ := oidcRepo(t, "ok", tok, "api_key bearer gateway")
	gw, _ := helperBinding(t, "ok", gwTok, func(b *kit.OIDCBinding) { b.Audience = "G" })
	oidcPath, _ := kit.OIDCPath()
	f, err := kit.LoadOIDC(oidcPath)
	if err != nil {
		t.Fatal(err)
	}
	b := f.Hosts["kaneo.example.com"]
	b.Gateway = &gw.Mint
	if _, err := kit.BindOIDC(oidcPath, "kaneo.example.com", b); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "echo-cred"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tr, _ := OpenTracker(root)
	_, err = tr.ListIssues(IssueFilter{})
	if err == nil || !strings.Contains(err.Error(), "bad request, credential was") {
		t.Fatalf("want the plugin's error: %v", err)
	}
	for _, secret := range []string{tok, gwTok, "REDACTMARK"} {
		if secret == "REDACTMARK" {
			continue // the marker sits inside the tokens' payloads, which are base64
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("credential in the error: %v", err)
		}
	}
	if !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("nothing was redacted: %v", err)
	}
}
