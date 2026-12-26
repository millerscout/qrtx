package kaneo_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

func ensure(t *testing.T, fake *fakeapi.Server, name, parent string) (tracker.Place, *tracker.AdapterError) {
	t.Helper()
	p := &kaneo.Provider{}
	out, err := kit.TrackerHandler(p).Handle("ensure_place",
		json.RawMessage(fmt.Sprintf(`{"url":%q,"workspace":%q}`, fake.URL, parent)),
		json.RawMessage(fmt.Sprintf(`{"name":%q,"parent":%q}`, name, parent)))
	if err != nil {
		ae, ok := err.(*tracker.AdapterError)
		if !ok {
			t.Fatal(err)
		}
		return tracker.Place{}, ae
	}
	return out.(tracker.Place), nil
}

// bindScopes binds the fake's host with scopes, keyed by an env variable.
func bindScopes(t *testing.T, url string, scopes ...string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "credentials.yaml")
	body := fmt.Sprintf("hosts:\n  %q:\n    token_env: ENSURE_KEY\n    scopes: [%s]\n", strings.TrimPrefix(url, "http://"), strings.Join(scopes, ", "))
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", path)
	t.Setenv("ENSURE_KEY", "key")
}

func posts(fake *fakeapi.Server) int {
	n := 0
	for _, r := range fake.RequestLog() {
		if strings.HasPrefix(r, "POST /api/project") {
			n++
		}
	}
	return n
}

// S1, S9, S19: a live project of the name is adopted, an archived one stops
// the call, and otherwise one is created with a free key.
func TestEnsurePlace(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	bindScopes(t, fake.URL, "ws1")

	got, aerr := ensure(t, fake, "foo", "ws1")
	if aerr != nil || got.ID == "" || posts(fake) != 1 {
		t.Fatalf("create: %+v %v, posts %d", got, aerr, posts(fake))
	}
	again, aerr := ensure(t, fake, "Foo", "ws1")
	if aerr != nil || again.ID != got.ID || posts(fake) != 1 {
		t.Fatalf("adopt: %+v %v, posts %d", again, aerr, posts(fake))
	}
	// Same key as "foo": the next free one is used.
	other, aerr := ensure(t, fake, "acme/foo", "ws1")
	if aerr != nil || other.ID == got.ID || posts(fake) != 3 {
		t.Fatalf("slug retry: %+v %v, posts %d", other, aerr, posts(fake))
	}
	fake.AddProject("ws1", "Acme", "old1", "retired", true)
	if _, aerr := ensure(t, fake, "retired", "ws1"); aerr == nil || !strings.Contains(aerr.Message, "archived") || posts(fake) != 3 {
		t.Fatalf("archived: %v, posts %d", aerr, posts(fake))
	}
	if _, aerr := ensure(t, fake, "foo", "ws2"); aerr == nil || aerr.Code != tracker.ErrCodeAuth {
		t.Fatalf("unbound workspace: %v", aerr)
	}
}

// S10, S16: a binding scoped to the workspace covers its projects, and only
// those; an archived one is named.
func TestWorkspaceScope(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	bindScopes(t, fake.URL, "ws1")
	cfg := func(ws string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"url":%q,"project":"proj1","workspace":%q}`, fake.URL, ws))
	}
	list := func(c json.RawMessage) error {
		_, err := kit.TrackerHandler(&kaneo.Provider{}).Handle("list_issues", c, nil)
		return err
	}
	if err := list(cfg("ws1")); err != nil {
		t.Fatal(err)
	}
	res := serveOp(t, fake.URL, "capabilities", string(cfg("ws1")), "key")
	var caps tracker.TrackerCaps
	if err := json.Unmarshal(res.Result, &caps); err != nil || caps.CredScope != "ws1" || !strings.HasSuffix(caps.Scope, "/proj1") {
		t.Fatalf("caps %+v %v", caps, res.Error)
	}
	bindScopes(t, fake.URL, "ws2")
	if err := list(cfg("ws2")); err == nil || !strings.Contains(err.Error(), "not in workspace") {
		t.Fatalf("other workspace: %v", err)
	}
	bindScopes(t, fake.URL, "ws1")
	fake.Archive("proj1")
	err := list(cfg("ws1"))
	if ae, ok := err.(*tracker.AdapterError); !ok || ae.Code != tracker.ErrCodeNotFound || !strings.Contains(ae.Message, "archived") {
		t.Fatalf("archived: %v", err)
	}
	// A config without a workspace is checked as before: by project.
	bindScopes(t, fake.URL, "proj1")
	if err := list(json.RawMessage(fmt.Sprintf(`{"url":%q,"project":"proj1"}`, fake.URL))); err != nil {
		t.Fatal(err)
	}
}
