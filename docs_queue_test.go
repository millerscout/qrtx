package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocsQueue(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("docs:\n  wiki:\n    root: blocked/wiki\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// a change that exists in the archive, with a ## Wiki box
	dir := filepath.Join(root, "sdd", "changes", "archive", "2026-01-01-demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: demo\n```\n\n## Wiki\n\n- [ ] publish\n- [x] already\n\n## Notes\n\n- [ ] not a wiki task\n"
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := QueueDocsPublish(root, "../evil"); err == nil {
		t.Fatal("a bad slug was queued")
	}
	for i := 0; i < 2; i++ { // queueing twice keeps one entry
		if err := QueueDocsPublish(root, "demo"); err != nil {
			t.Fatal(err)
		}
	}
	if q, _ := ListDocsQueue(root); len(q) != 1 {
		t.Fatalf("queue: %+v", q)
	}
	// the wiki is unreachable: the entry is kept, and nothing is ticked
	if err := os.WriteFile(filepath.Join(root, "blocked"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	res, err := RetryDocsQueue(root, &out)
	if err != nil || res.Sent != 0 || res.Remaining != 1 {
		t.Fatalf("unavailable: %+v %v", res, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "change.sdd.md")); strings.Contains(string(raw), "[x] publish") {
		t.Error("ticked although the publish failed")
	}
	// the wiki comes back: sent once, removed, only the ## Wiki box ticked
	os.Remove(filepath.Join(root, "blocked"))
	if res, err = RetryDocsQueue(root, &out); err != nil || res.Sent != 1 || res.Remaining != 0 {
		t.Fatalf("available: %+v %v\n%s", res, err, out.String())
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "change.sdd.md"))
	if !strings.Contains(string(raw), "- [x] publish") || !strings.Contains(string(raw), "- [ ] not a wiki task") {
		t.Errorf("manifest after tick:\n%s", raw)
	}
	if res, _ = RetryDocsQueue(root, &out); res.Sent != 0 || res.Remaining != 0 {
		t.Errorf("third run: %+v", res)
	}
	// no ## Wiki section: found is false and the file is untouched
	if _, found, _ := TickWikiTask(root, "missing"); found {
		t.Error("found a section in a change that does not exist")
	}
}
