package kit_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// S10: list_places is optional. A provider without it answers unsupported,
// and the other ops are unchanged.
func TestPlacerOptional(t *testing.T) {
	var out bytes.Buffer
	req := `{"protocol":"sdd.adapter/v1","kind":"tracker","op":"list_places","config":{},"args":{}}`
	kit.Serve(kit.Tracker(&mem{}), strings.NewReader(req), &out)
	var resp tracker.AdapterResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error == nil || resp.Error.Code != tracker.ErrCodeUnsupported {
		t.Fatalf("want unsupported, got %+v", resp.Error)
	}
}
