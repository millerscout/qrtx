package kaneo_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

func serveOp(t *testing.T, base, op, config, token string) tracker.AdapterResponse {
	t.Helper()
	req := fmt.Sprintf(`{"protocol":"sdd.adapter/v1","kind":"tracker","op":%q,"config":%s,"args":{},"credential":{"token":%q}}`, op, config, token)
	var out bytes.Buffer
	kit.Serve(kit.Tracker(&kaneo.Provider{}), strings.NewReader(req), &out)
	var resp tracker.AdapterResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("%s: %s: %v", op, out.String(), err)
	}
	return resp
}

// S11: list_places answers with the workspaces and projects the key reads,
// archived projects left out, with no project in the config.
func TestListPlaces(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	fake.AddProject("ws2", "Beta", "proj2", "Billing", false)
	fake.AddProject("ws2", "Beta", "proj3", "Old stuff", true)
	cfg := fmt.Sprintf(`{"url":%q}`, fake.URL)
	resp := serveOp(t, fake.URL, "list_places", cfg, "key")
	if resp.Error != nil {
		t.Fatal(resp.Error)
	}
	var got struct {
		Places []tracker.Place `json:"places"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, p := range got.Places {
		labels = append(labels, p.Label+"="+p.ID)
	}
	if want := "Acme / fake=proj1,Beta / Billing=proj2"; strings.Join(labels, ",") != want {
		t.Fatalf("places %v, want %s", labels, want)
	}
	if resp := serveOp(t, fake.URL, "list_places", cfg, "wrong"); resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth {
		t.Fatalf("a refused key must be an auth error: %+v", resp.Error)
	}
}

// S23, S29: list_parents names every workspace, an empty one too, and
// list_places keeps to a configured workspace.
func TestListParentsAndListPlacesOfWorkspace(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	fake.AddProject("ws2", "Beta", "proj2", "Billing", false)
	fake.AddWorkspace("ws3", "Empty")
	list := func(op, cfg string) string {
		t.Helper()
		resp := serveOp(t, fake.URL, op, cfg, "key")
		if resp.Error != nil {
			t.Fatal(resp.Error)
		}
		var got struct {
			Places []tracker.Place `json:"places"`
		}
		if err := json.Unmarshal(resp.Result, &got); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range got.Places {
			out = append(out, p.Name+"="+p.ID)
		}
		return strings.Join(out, ",")
	}
	if got, want := list("list_parents", fmt.Sprintf(`{"url":%q}`, fake.URL)), "Acme=ws1,Beta=ws2,Empty=ws3"; got != want {
		t.Errorf("parents %s, want %s", got, want)
	}
	if got, want := list("list_places", fmt.Sprintf(`{"url":%q,"workspace":"ws2"}`, fake.URL)), "Billing=proj2"; got != want {
		t.Errorf("places %s, want %s", got, want)
	}
}

// D8: with no project every op except capabilities and list_places is invalid.
func TestEmptyProjectRefused(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	cfg := fmt.Sprintf(`{"url":%q}`, fake.URL)
	caps := serveOp(t, fake.URL, "capabilities", cfg, "key")
	if caps.Error != nil || !strings.Contains(string(caps.Result), "list_places") {
		t.Fatalf("capabilities %s %+v must declare list_places", caps.Result, caps.Error)
	}
	var c tracker.TrackerCaps
	_ = json.Unmarshal(caps.Result, &c)
	for _, op := range c.Ops {
		if op == "capabilities" || op == "list_places" || op == "list_parents" {
			continue
		}
		resp := serveOp(t, fake.URL, op, cfg, "key")
		if resp.Error == nil || resp.Error.Code != tracker.ErrCodeInvalid {
			t.Errorf("%s with no project: %+v", op, resp.Error)
		}
	}
	for _, r := range fake.RequestLog() {
		if strings.Contains(r, "/api/project/") || strings.Contains(r, "/api/task") {
			t.Errorf("an op with no project reached %s", r)
		}
	}
}

// D8 with a real binding: a key bound to one project and a config with no
// project still gets the invalid error, not an auth error about scopes.
func TestEmptyProjectRefusedWithBinding(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	u, _ := url.Parse(fake.URL)
	path := filepath.Join(t.TempDir(), "credentials.yaml")
	if _, err := kit.BindHost(path, u.Host, kit.Binding{TokenEnv: "QRTX_TEST_PLACES_KEY", Scopes: []string{"proj1"}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", path)
	t.Setenv("QRTX_TEST_PLACES_KEY", "key")
	req := fmt.Sprintf(`{"protocol":"sdd.adapter/v1","kind":"tracker","op":"list_issues","config":{"url":%q},"args":{"filter":{}}}`, fake.URL)
	var out bytes.Buffer
	kit.Serve(kit.Tracker(&kaneo.Provider{}), strings.NewReader(req), &out)
	var resp tracker.AdapterResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeInvalid {
		t.Fatalf("want invalid, got %+v", resp.Error)
	}
}
