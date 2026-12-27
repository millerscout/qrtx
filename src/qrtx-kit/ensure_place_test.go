package kit_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

type ensurer struct{ mem }

func (e *ensurer) Ready() error { return errors.New("no project") }

func (e *ensurer) EnsurePlace(name, parent string) (tracker.Place, error) {
	return tracker.Place{ID: parent + "-" + name, Label: name}, nil
}

func serveEnsure(t *testing.T, p kit.Provider, args string) tracker.AdapterResponse {
	t.Helper()
	var out bytes.Buffer
	req := `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"ensure_place","config":{},"args":` + args + `}`
	kit.Serve(kit.Tracker(p), strings.NewReader(req), &out)
	var resp tracker.AdapterResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

// S14: ensure_place is optional, and runs before the provider is Ready.
func TestEnsurePlaceOptional(t *testing.T) {
	if r := serveEnsure(t, &mem{}, `{"name":"a","parent":"w"}`); r.Error == nil || r.Error.Code != tracker.ErrCodeUnsupported {
		t.Fatalf("want unsupported, got %+v", r.Error)
	}
	r := serveEnsure(t, &ensurer{}, `{"name":"a","parent":"w"}`)
	if r.Error != nil || !strings.Contains(string(r.Result), `"w-a"`) {
		t.Fatalf("result %s error %+v", r.Result, r.Error)
	}
	if r := serveEnsure(t, &ensurer{}, `{"name":"a"}`); r.Error == nil || r.Error.Code != tracker.ErrCodeInvalid {
		t.Fatalf("want invalid, got %+v", r.Error)
	}
}
