package qrtx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const memfakeScript = `#!/bin/sh
cat > "$QRTX_FAKE_LOG/req-$1"
case "$1" in
  get_page) echo '{"result":{"path":"a.md","body":"hi","version":"v1"}}' ;;
  list_pages) echo '{"result":[{"path":"a.md","version":"v1"}]}' ;;
  put_page) echo '{"result":{"path":"a.md","body":"new","version":"v2"}}' ;;
  put_asset) echo '{"result":{"path":"a.svg","media_type":"image/svg+xml","data":"PHN2Zy8+","version":"v3"}}' ;;
  *) echo '{"error":{"code":"invalid","message":"no"}}'; exit 1 ;;
esac
`

const conflictScript = `#!/bin/sh
cat > /dev/null
echo '{"error":{"code":"conflict","message":"base version \"x\" is stale; current version is y"}}'
exit 1
`

func withPluginDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := pluginDirs
	pluginDirs = func() []string { return []string{dir} }
	t.Cleanup(func() { pluginDirs = old })
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
	return dir
}

func repoWithDriver(t *testing.T, yaml string) string {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// S1: ops reach the plugin as kind wiki with the config block, and the result comes back.
func TestWikiExecRoundTrip(t *testing.T) {
	log := t.TempDir()
	t.Setenv("QRTX_FAKE_LOG", log) // QRTX_ variables pass the plugin environment allowlist
	withPluginDir(t, map[string]string{"qrtx-wiki-memfake": memfakeScript})
	root := repoWithDriver(t, "docs:\n  wiki:\n    driver: memfake\n    config:\n      bucket: b1\n")
	s, loc, err := OpenDocsWiki(root)
	if err != nil || loc != "memfake://b1/" {
		t.Fatalf("open: %q %v", loc, err)
	}
	p, err := s.GetPage("a.md")
	if err != nil || p.Body != "hi" || p.Version != "v1" {
		t.Fatalf("get: %+v %v", p, err)
	}
	raw, _ := os.ReadFile(filepath.Join(log, "req-get_page"))
	for _, want := range []string{`"kind":"wiki"`, `"op":"get_page"`, `"bucket":"b1"`, `"path":"a.md"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("request lacks %s: %s", want, raw)
		}
	}
	if entries, _ := os.ReadDir(log); len(entries) != 1 {
		t.Errorf("a capabilities request was sent first: %v", entries)
	}
	if _, err := s.PutPage("a.md", "new", "v1"); err != nil {
		t.Fatal(err)
	}
	a, err := s.PutAsset("a.svg", "", []byte("<svg/>"), "")
	if err != nil || string(a.Data) != "<svg/>" {
		t.Fatalf("asset: %+v %v", a, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(log, "req-put_asset")); !strings.Contains(string(raw), `"data":"PHN2Zy8+"`) {
		t.Errorf("asset not base64: %s", raw)
	}
	if l, err := s.ListPages("g/"); err != nil || len(l) != 1 {
		t.Fatalf("list: %+v %v", l, err)
	}
}

// S2: a plugin's adapter error comes back as itself.
func TestWikiExecAdapterError(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-wiki-conflictfake": conflictScript})
	s, _, err := OpenDocsWiki(repoWithDriver(t, "docs:\n  wiki:\n    driver: conflictfake\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PutPage("a.md", "x", "x")
	var ae *AdapterError
	if !errors.As(err, &ae) || ae.Code != "conflict" || !strings.Contains(ae.Message, "current version is y") || strings.Contains(err.Error(), "tracker") {
		t.Fatalf("%T %v", err, err)
	}
	if err != error(ae) {
		t.Errorf("the error is wrapped: %v", err)
	}
	out := DocsOutput{Pages: map[string]string{"generated/x.md": "v"}}
	if _, err := PublishDocs(s, out); err == nil {
		t.Error("PublishDocs hid the failure")
	}
}

// S3: a missing plugin is unavailable, names the places, gives the install line, and keeps the queue entry.
func TestWikiExecMissingPlugin(t *testing.T) {
	withPluginDir(t, nil)
	root := repoWithDriver(t, "docs:\n  wiki:\n    driver: s3\n")
	s, _, err := OpenDocsWiki(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.GetPage("a.md")
	var ae *AdapterError
	if !errors.As(err, &ae) || ae.Code != ErrCodeUnavailable ||
		!strings.Contains(ae.Message, "qrtx-wiki-s3 not found in") ||
		!strings.Contains(ae.Message, "qrtx plugin install wiki-s3") || strings.Contains(ae.Message, "go install") {
		t.Fatalf("%v", err)
	}
	archiveDemo(t, root)
	if err := QueueDocsPublish(root, "demo"); err != nil {
		t.Fatal(err)
	}
	res, err := RetryDocsQueue(root, &strings.Builder{})
	if err != nil || res.Remaining != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if q, _ := ListDocsQueue(root); len(q) != 1 {
		t.Errorf("queue: %+v", q)
	}
}
