package qrtx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// WriteDocsSpecs writes each diagram of out as <dir>/<view>__<id>.json, the
// form `qrtx docs lint` reads, and returns the files written. Hand-written
// views (spec-<slug>) are checked against larger limits, so those files are
// linted with --hand. The view in the name keeps two changes that use the same
// diagram id apart.
func WriteDocsSpecs(out DocsOutput, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	views := make([]string, 0, len(out.ViewSpecs))
	for v := range out.ViewSpecs {
		views = append(views, v)
	}
	sort.Strings(views)
	var written []string
	for _, v := range views {
		for _, s := range out.ViewSpecs[v] {
			raw, err := json.MarshalIndent(s, "", "  ")
			if err != nil {
				return written, err
			}
			p := filepath.Join(dir, v+"__"+s.ID+".json")
			if err := os.WriteFile(p, append(raw, '\n'), 0o644); err != nil {
				return written, err
			}
			written = append(written, p)
		}
	}
	return written, nil
}

// IsHandView reports whether a view name is a hand-written view of a change.
func IsHandView(view string) bool { return strings.HasPrefix(view, "spec-") }
