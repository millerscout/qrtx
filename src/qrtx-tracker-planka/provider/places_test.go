package planka_test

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
	"github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider"
	"github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

func serveOp(t *testing.T, op, config, token string) tracker.AdapterResponse {
	t.Helper()
	req := fmt.Sprintf(`{"protocol":"sdd.adapter/v1","kind":"tracker","op":%q,"config":%s,"args":{},"credential":{"token":%q}}`, op, config, token)
	var out bytes.Buffer
	kit.Serve(kit.Tracker(&planka.Provider{}), strings.NewReader(req), &out)
	var resp tracker.AdapterResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("%s: %s: %v", op, out.String(), err)
	}
	return resp
}

func placesOf(t *testing.T, resp tracker.AdapterResponse) []tracker.Place {
	t.Helper()
	if resp.Error != nil {
		t.Fatal(resp.Error)
	}
	var got struct {
		Places []tracker.Place `json:"places"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatal(err)
	}
	return got.Places
}

// S10, S12, S9: list_places answers with the boards the key sees, labelled
// project / board, the key's role in the detail, ids that are not digits left
// out, and a wrong key is an auth error.
func TestListPlaces(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	beta := fake.AddProject("Beta")
	fake.AddBoard(beta, "Billing", "viewer")
	fake.AddBoard(beta, "Reports", "")
	fake.AddBoardID(beta, "12x", "Odd", "editor")
	cfg := fmt.Sprintf(`{"url":%q}`, fake.URL)
	var got []string
	for _, p := range placesOf(t, serveOp(t, "list_places", cfg, "key")) {
		got = append(got, p.Label+"|"+strings.TrimPrefix(p.Detail, p.ID+" "))
		if !strings.HasPrefix(p.Detail, p.ID+" ") {
			t.Errorf("detail %q must start with the id", p.Detail)
		}
	}
	if want := "Acme / Main|editor,Beta / Billing|viewer,Beta / Reports|no membership"; strings.Join(got, ",") != want {
		t.Fatalf("places %v, want %s", got, want)
	}
	if resp := serveOp(t, "list_places", cfg, "wrong"); resp.Error == nil || resp.Error.Code != tracker.ErrCodeAuth {
		t.Fatalf("a refused key must be an auth error: %+v", resp.Error)
	}
	n := 0
	for _, r := range fake.RequestLog() {
		if strings.HasPrefix(r, "GET /api/projects") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("want one GET /api/projects per call (2), got %d: %v", n, fake.RequestLog())
	}
}

// A key that sees no board is an empty list, not an error.
func TestListPlacesNone(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	fake.Boards = nil
	cfg := fmt.Sprintf(`{"url":%q}`, fake.URL)
	if got := placesOf(t, serveOp(t, "list_places", cfg, "key")); len(got) != 0 {
		t.Fatalf("want no places, got %v", got)
	}
}

// S11: with no board every op except capabilities and list_places is invalid
// and sends no request; capabilities reports the host.
func TestEmptyBoardRefused(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	cfg := fmt.Sprintf(`{"url":%q}`, fake.URL)
	caps := serveOp(t, "capabilities", cfg, "key")
	if caps.Error != nil || !strings.Contains(string(caps.Result), "list_places") {
		t.Fatalf("capabilities %s %+v must declare list_places", caps.Result, caps.Error)
	}
	var c tracker.TrackerCaps
	_ = json.Unmarshal(caps.Result, &c)
	if u, _ := url.Parse(fake.URL); c.Host != u.Host {
		t.Errorf("capabilities host %q, want %q", c.Host, u.Host)
	}
	for _, op := range c.Ops {
		if op == "capabilities" || op == "list_places" {
			continue
		}
		resp := serveOp(t, op, cfg, "key")
		if resp.Error == nil || resp.Error.Code != tracker.ErrCodeInvalid || !strings.Contains(resp.Error.Message, "must be a Planka board id") {
			t.Errorf("%s with no board: %+v", op, resp.Error)
		}
	}
	if got := fake.RequestLog(); len(got) != 0 {
		t.Errorf("an op with no board sent %v", got)
	}
}

// S11 with a real binding: a key bound to one board and a config with no
// board still gets the invalid error, not an auth error about scopes.
func TestEmptyBoardRefusedWithBinding(t *testing.T) {
	fake := fakeapi.New("key")
	defer fake.Close()
	u, _ := url.Parse(fake.URL)
	path := filepath.Join(t.TempDir(), "credentials.yaml")
	if _, err := kit.BindHost(path, u.Host, kit.Binding{TokenEnv: "QRTX_TEST_PLACES_KEY", Scopes: []string{fake.BoardID}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", path)
	t.Setenv("QRTX_TEST_PLACES_KEY", "key")
	req := fmt.Sprintf(`{"protocol":"sdd.adapter/v1","kind":"tracker","op":"list_issues","config":{"url":%q},"args":{"filter":{}}}`, fake.URL)
	var out bytes.Buffer
	kit.Serve(kit.Tracker(&planka.Provider{}), strings.NewReader(req), &out)
	var resp tracker.AdapterResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeInvalid {
		t.Fatalf("want invalid, got %+v", resp.Error)
	}
}
