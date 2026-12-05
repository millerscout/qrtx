package kit_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
	"github.com/millerscout/qrtx/src/core/wiki"
	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

func wikiServe(t *testing.T, kinds map[string]kit.Handler, req string) (code int, resp map[string]json.RawMessage) {
	t.Helper()
	var out bytes.Buffer
	code = kit.Serve(kinds, strings.NewReader(req), &out)
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("response %q: %v", out.String(), err)
	}
	return code, resp
}

func wikiStore(t *testing.T) map[string]kit.Handler {
	s, err := wikifs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return kit.Wiki(s)
}

func TestWikiKind(t *testing.T) {
	// a wiki envelope to a tracker-only plugin, and a tracker envelope to a wiki-only plugin
	code, resp := wikiServe(t, kit.Tracker(&mem{}), `{"protocol":"sdd.adapter/v1","kind":"wiki","op":"list_pages"}`)
	if code != 1 || !strings.Contains(string(resp["error"]), `"invalid"`) {
		t.Fatalf("wiki to tracker-only: %d %s", code, resp["error"])
	}
	code, resp = wikiServe(t, wikiStore(t), `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"capabilities"}`)
	if code != 1 || !strings.Contains(string(resp["error"]), `"invalid"`) {
		t.Fatalf("tracker to wiki-only: %d %s", code, resp["error"])
	}
	code, resp = wikiServe(t, wikiStore(t), `{"protocol":"sdd.adapter/v1","kind":"wiki","op":"nope"}`)
	if code != 1 || !strings.Contains(string(resp["error"]), `"invalid"`) {
		t.Fatalf("unknown op: %d %s", code, resp["error"])
	}
}

func TestWikiAssetOverEnvelope(t *testing.T) {
	kinds := wikiStore(t)
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`
	put, _ := json.Marshal(map[string]any{"protocol": "sdd.adapter/v1", "kind": "wiki", "op": "put_asset",
		"args": map[string]any{"path": "a/b.svg", "media_type": "image/svg+xml", "data": []byte(svg)}})
	if code, resp := wikiServe(t, kinds, string(put)); code != 0 {
		t.Fatalf("put_asset: %s", resp["error"])
	}
	code, resp := wikiServe(t, kinds, `{"protocol":"sdd.adapter/v1","kind":"wiki","op":"get_asset","args":{"path":"a/b.svg"}}`)
	if code != 0 {
		t.Fatalf("get_asset: %s", resp["error"])
	}
	var got wiki.Asset
	if err := json.Unmarshal(resp["result"], &got); err != nil {
		t.Fatal(err)
	}
	if string(got.Data) != svg || got.MediaType != "image/svg+xml" {
		t.Fatalf("round trip: %+v", got)
	}
}

// TestWikiSchema keeps the JSON schemas in step with the Go constants.
func TestWikiSchema(t *testing.T) {
	read := func(name string) map[string]any {
		b, err := os.ReadFile(filepath.Join(testroot.Dir(t), "docs", "schema", "wiki", "v1", name))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return m
	}
	req := read("request.json")
	props := req["properties"].(map[string]any)
	if props["kind"].(map[string]any)["const"] != wiki.Kind {
		t.Error("request.json kind is not wiki")
	}
	want := map[string]bool{wiki.OpGetPage: true, wiki.OpPutPage: true, wiki.OpListPages: true, wiki.OpPutAsset: true, wiki.OpGetAsset: true, wiki.OpListAssets: true}
	for _, op := range props["op"].(map[string]any)["enum"].([]any) {
		delete(want, op.(string))
	}
	if len(want) != 0 {
		t.Errorf("request.json lacks ops %v", want)
	}
	read("response.json")
}
