// Package wiki is the wiki@v1 contract: pages as text, assets as bytes, every
// write conditional on the version the caller last read. The built-in engine
// is wiki/fs. See docs/wiki-protocol.md.
package wiki

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/millerscout/qrtx/src/core/tracker"
)

// Kind is the envelope kind a wiki plugin serves.
const Kind = "wiki"

// Wiki ops.
const (
	OpGetPage    = "get_page"
	OpPutPage    = "put_page"
	OpListPages  = "list_pages"
	OpPutAsset   = "put_asset"
	OpGetAsset   = "get_asset"
	OpListAssets = "list_assets"
)

// ErrCodeConflict is returned when a write names a stale base version.
const ErrCodeConflict = "conflict"

// Page is one text page. Version changes whenever Body does.
type Page struct {
	Path    string `json:"path"`
	Body    string `json:"body"`
	Version string `json:"version"`
}

// Asset is one binary file, for example a generated SVG.
type Asset struct {
	Path      string `json:"path"`
	MediaType string `json:"media_type"`
	Data      []byte `json:"data"`
	Version   string `json:"version"`
}

// Info names one stored page or asset without its content.
type Info struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

// Store is a wiki engine. A write with BaseVersion "" creates the file and
// fails with conflict when it exists; any other BaseVersion must equal the
// current version.
type Store interface {
	GetPage(p string) (Page, error)
	PutPage(p, body, baseVersion string) (Page, error)
	ListPages(prefix string) ([]Info, error)
	GetAsset(p string) (Asset, error)
	PutAsset(p, mediaType string, data []byte, baseVersion string) (Asset, error)
	ListAssets(prefix string) ([]Info, error)
}

var segmentRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CleanPath checks and normalises a page or asset path: relative, slash
// separated, no "." or ".." segment, each segment starting with a letter or digit.
func CleanPath(p string) (string, error) {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, `\`) {
		return "", Invalidf("path %q must be relative and use /", p)
	}
	if path.Clean(p) != p {
		return "", Invalidf("path %q is not clean", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if !segmentRE.MatchString(seg) || seg == ".." {
			return "", Invalidf("path %q has an invalid segment %q", p, seg)
		}
	}
	return p, nil
}

// Invalidf is an invalid adapter error.
func Invalidf(format string, a ...any) error {
	return &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: fmt.Sprintf(format, a...)}
}

// NotFoundf is a not_found adapter error.
func NotFoundf(format string, a ...any) error {
	return &tracker.AdapterError{Code: tracker.ErrCodeNotFound, Message: fmt.Sprintf(format, a...)}
}

// Conflictf is a conflict adapter error that names the current version.
func Conflictf(current, format string, a ...any) error {
	return &tracker.AdapterError{Code: ErrCodeConflict, Message: fmt.Sprintf(format, a...) + "; current version is " + current}
}

// MediaTypeFor returns the media type stored for an asset path by extension.
func MediaTypeFor(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".apng":
		return "image/apng"
	case ".webp":
		return "image/webp"
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".mmd":
		return "text/plain; charset=utf-8"
	case ".drawio":
		return "application/vnd.jgraph.mxfile"
	}
	return "application/octet-stream"
}
