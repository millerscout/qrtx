package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/millerscout/qrtx/wiki"
)

// execWiki is a wiki.Store served by the plugin qrtx-wiki-<driver>, run once
// per op with envelope kind "wiki". Plugin errors come back as the plugin's
// *AdapterError itself.
type execWiki struct {
	driver  string
	config  json.RawMessage
	timeout time.Duration
}

var _ wiki.Store = (*execWiki)(nil)

// DefaultWikiTimeout is the per-op plugin timeout when docs.wiki.timeout is unset.
const DefaultWikiTimeout = 30 * time.Second

func newExecWiki(driver string, config map[string]any, timeout time.Duration) (*execWiki, error) {
	if !ValidBackendName(driver) {
		return nil, fmt.Errorf("%s: docs.wiki.driver %q is invalid: use fs, or lowercase letters, digits and dashes (resolved as qrtx-wiki-<name>)", RepoConfigFile, driver)
	}
	var raw json.RawMessage
	if len(config) > 0 {
		b, err := json.Marshal(config)
		if err != nil {
			return nil, fmt.Errorf("%s: docs.wiki.config: %w", RepoConfigFile, err)
		}
		raw = b
	}
	if timeout <= 0 {
		timeout = DefaultWikiTimeout
	}
	return &execWiki{driver: driver, config: raw, timeout: timeout}, nil
}

func (e *execWiki) call(op string, args, out any) error {
	bin := "qrtx-wiki-" + e.driver
	path, err := pluginPath(bin)
	if err != nil {
		var ae *AdapterError
		if errors.As(err, &ae) {
			return &AdapterError{Code: ae.Code, Message: ae.Message + "; install it with: go install github.com/millerscout/qrtx/cmd/" + bin + "@latest"}
		}
		return err
	}
	raw, err := runPlugin(path, wiki.Kind, "QRTX_WIKI_DEADLINE", op, e.config, args, e.timeout, os.Stderr)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &AdapterError{Code: ErrCodeUnavailable, Message: op + ": malformed result: " + err.Error()}
	}
	return nil
}

func (e *execWiki) GetPage(p string) (wiki.Page, error) {
	var out wiki.Page
	err := e.call(wiki.OpGetPage, map[string]any{"path": p}, &out)
	return out, err
}

func (e *execWiki) PutPage(p, body, base string) (wiki.Page, error) {
	var out wiki.Page
	err := e.call(wiki.OpPutPage, map[string]any{"path": p, "body": body, "base_version": base}, &out)
	return out, err
}

func (e *execWiki) ListPages(prefix string) ([]wiki.Info, error) {
	var out []wiki.Info
	err := e.call(wiki.OpListPages, map[string]any{"prefix": prefix}, &out)
	return out, err
}

func (e *execWiki) GetAsset(p string) (wiki.Asset, error) {
	var out wiki.Asset
	err := e.call(wiki.OpGetAsset, map[string]any{"path": p}, &out)
	return out, err
}

func (e *execWiki) PutAsset(p, mediaType string, data []byte, base string) (wiki.Asset, error) {
	var out wiki.Asset
	err := e.call(wiki.OpPutAsset, map[string]any{"path": p, "media_type": mediaType, "data": data, "base_version": base}, &out)
	return out, err
}

func (e *execWiki) ListAssets(prefix string) ([]wiki.Info, error) {
	var out []wiki.Info
	err := e.call(wiki.OpListAssets, map[string]any{"prefix": prefix}, &out)
	return out, err
}
