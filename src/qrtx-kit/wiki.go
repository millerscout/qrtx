package kit

import (
	"encoding/json"

	"github.com/millerscout/qrtx/src/core/wiki"
)

// Wiki serves s as the "wiki" kind.
func Wiki(s wiki.Store) map[string]Handler {
	return map[string]Handler{wiki.Kind: WikiHandler(s)}
}

// WikiHandler maps wiki@v1 ops, in the argument shapes qrtx sends, to s.
func WikiHandler(s wiki.Store) Handler {
	return HandlerFunc(func(op string, _, args json.RawMessage) (any, error) {
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		var a struct {
			Path        string `json:"path"`
			Body        string `json:"body"`
			Prefix      string `json:"prefix"`
			MediaType   string `json:"media_type"`
			Data        []byte `json:"data"`
			BaseVersion string `json:"base_version"`
		}
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, invalidf("%s args: %v", op, err)
		}
		switch op {
		case wiki.OpGetPage:
			return s.GetPage(a.Path)
		case wiki.OpPutPage:
			return s.PutPage(a.Path, a.Body, a.BaseVersion)
		case wiki.OpListPages:
			return s.ListPages(a.Prefix)
		case wiki.OpGetAsset:
			return s.GetAsset(a.Path)
		case wiki.OpPutAsset:
			return s.PutAsset(a.Path, a.MediaType, a.Data, a.BaseVersion)
		case wiki.OpListAssets:
			return s.ListAssets(a.Prefix)
		}
		return nil, invalidf("op %q is not part of wiki@v1", op)
	})
}
