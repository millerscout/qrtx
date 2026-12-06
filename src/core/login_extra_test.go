package qrtx

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// D3: the variable named by client_secret_env never reaches a plugin, even in
// the one case where a plugin gets the full environment.
func TestLoginMintSecretEnvNotInPluginEnv(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	b := iss.binding()
	b.ClientSecretEnv = "IDP_SECRET_FOR_TEST"
	if _, err := kit.BindLogin(os.Getenv("QRTX_LOGIN"), testHost, b); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IDP_SECRET_FOR_TEST", "client-secret-value")
	t.Setenv("SOME_OTHER_VAR_FOR_TEST", "kept")
	creds := os.Getenv("QRTX_CREDENTIALS")
	if _, err := kit.BindHost(creds, "other.example.com", kit.Binding{TokenCommand: "printf x", Scopes: []string{"*"}}); err != nil {
		t.Fatal(err)
	}
	env := strings.Join(pluginEnviron("tracker", "other.example.com", false), "\n")
	if !strings.Contains(env, "SOME_OTHER_VAR_FOR_TEST") {
		t.Fatal("the token_command host did not get the full environment; the check proves nothing")
	}
	if strings.Contains(env, "IDP_SECRET_FOR_TEST") || strings.Contains(env, "client-secret-value") {
		t.Fatal("the client secret reached the plugin environment")
	}
}

// S16: a keychain that refuses the cached token as too large still holds the
// login; login succeeds and the next operation refreshes.
func TestLoginFlowTooBigStillLogsIn(t *testing.T) {
	_, store := loginEnv(t)
	iss := newFakeIssuer(t)
	store.maxSize = 400 // an ID token plus the entry's endpoints does not fit; the refresh token alone does
	openBrowser = browserVisit(t, nil)
	var out bytes.Buffer
	if err := RunLogin(testHost, iss.binding(), &out); err != nil {
		t.Fatalf("login: %v", err)
	}
	if !strings.Contains(out.String(), "logged in to "+testHost) {
		t.Fatalf("stdout %q", out.String())
	}
	e, err := vaultGet(testHost)
	if err != nil || e.RefreshToken == "" || e.Token != "" {
		t.Fatalf("entry %+v %v", e, err)
	}
	cred, _, err := mintLogin(testHost, iss.binding(), false)
	if err != nil || cred.Token == "" || iss.refreshCount() != 1 {
		t.Fatalf("next operation: %v, %d refreshes", err, iss.refreshCount())
	}
}

// S9: an issuer error text that holds the refresh token is scrubbed before it
// reaches an outbox LastError.
func TestLoginMintOutboxScrubsIssuerText(t *testing.T) {
	root, _, iss, _ := loginRepo(t, "api_key bearer")
	iss.refreshErr = "server_error"
	iss.errDesc = "internal failure for token rt-OUTBOXMARK-1"
	iss.currentRT = "rt-OUTBOXMARK-1"
	seedLogin(t, iss, "rt-OUTBOXMARK-1", -time.Minute)
	e, err := queueEntry(root, "k1", OpCreateIssue, "fake", "", "", CreateIssueInput{Title: "queued"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(root, []OutboxEntry{e}); err != nil {
		t.Fatal(err)
	}
	tr, _ := OpenTracker(root)
	if rep := DrainOutbox(root, tr); rep.Pending != 1 {
		t.Fatalf("report %+v", rep)
	}
	list, _ := ListOutbox(root)
	if len(list) != 1 || strings.Contains(list[0].LastError, "rt-OUTBOXMARK-1") || !strings.Contains(list[0].LastError, "[redacted]") {
		t.Fatalf("LastError %q", list[0].LastError)
	}
	raw, _ := os.ReadFile(outboxPath(root))
	if strings.Contains(string(raw), "rt-OUTBOXMARK-1") {
		t.Fatal("the refresh token is in the outbox file")
	}
}
