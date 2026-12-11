package qrtx

import (
	"net/url"
	"path/filepath"
	"sort"
	"strings"
)

// DocsHTMLFile describes one page of docs/generated after a run.
type DocsHTMLFile struct {
	Name    string // file name, for example architecture.html
	Path    string // absolute path
	URL     string // file:// address of the page
	Size    int    // bytes
	Views   int    // diagrams on the page
	Written bool   // false when the file already held this page
}

// DocsHTMLReport lists each HTML page of out as it lies under docs/generated of
// repoRoot, sorted by name. written is the set of names WriteDocsHTMLNames
// wrote; the rest were already as they should be.
func DocsHTMLReport(repoRoot string, out DocsOutput, written map[string]bool) []DocsHTMLFile {
	var files []DocsHTMLFile
	for name, page := range out.HTML {
		p := filepath.Join(repoRoot, "docs", "generated", name)
		u := url.URL{Scheme: "file", Path: filepath.ToSlash(p)}
		if !strings.HasPrefix(u.Path, "/") {
			u.Path = "/" + u.Path // a Windows drive path
		}
		files = append(files, DocsHTMLFile{
			Name: name, Path: p, URL: u.String(), Size: len(page),
			Views: strings.Count(page, `<section class="view"`), Written: written[name],
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files
}

// OpenInBrowser opens u in the system browser. Tests replace the launcher with
// SetLoginHooks.
func OpenInBrowser(u string) error { return openBrowser(u) }
