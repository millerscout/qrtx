package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// animateRepo is a repository with one change whose diagrams have steps and
// docs.animate set to list (no .sdd.yaml key when list is "").
func animateRepo(t *testing.T, list string) string {
	t.Helper()
	root := docsFixture(t)
	demoChange(t, root)
	yaml := "docs:\n  wiki:\n    root: docs/wiki\n"
	if list != "" {
		yaml += "  animate: " + list + "\n"
	}
	writeFile(t, filepath.Join(root, ".sdd.yaml"), yaml)
	return root
}

func globAll(t *testing.T, pattern ...string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(pattern...))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func readAll(t *testing.T, files []string) string {
	t.Helper()
	var b strings.Builder
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
	}
	return b.String()
}

func wikiText(t *testing.T, root string) string {
	t.Helper()
	return readAll(t, globAll(t, root, "docs", "wiki", "pages", "generated", "*.md"))
}

func htmlText(t *testing.T, root string) string {
	t.Helper()
	return readAll(t, globAll(t, root, "docs", "generated", "*.html"))
}

const localMotion = "prefers-reduced-motion: no-preference"

func TestDocsAnimateConfigGen(t *testing.T) {
	if testing.Short() {
		t.Skip("renders animated images; skipped with -short")
	}
	// S1: the setting alone turns on all three
	root := animateRepo(t, "[local, wiki, gif]")
	out, err := genOut(t)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(htmlText(t, root), localMotion) {
		t.Error("the local pages do not move")
	}
	wiki := wikiText(t, root)
	if !strings.Contains(wiki, "animate: true") || !strings.Contains(wiki, ".gif ") {
		t.Errorf("the wiki has no animated mermaid or gif:\n%s", wiki)
	}
	if len(globAll(t, root, "docs", "generated", "anim", "*.gif")) == 0 {
		t.Errorf("no gif written:\n%s", out)
	}
	if !strings.Contains(out, "docs.animate wiki animates the Mermaid edges") {
		t.Errorf("no Mermaid version warning:\n%s", out)
	}

	// S2: no key, or an empty list, is today's output
	for _, list := range []string{"", "[]"} {
		root = animateRepo(t, list)
		out, err = genOut(t)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if _, err := os.Stat(filepath.Join(root, "docs", "generated", "anim")); !os.IsNotExist(err) {
			t.Errorf("%q: an anim folder", list)
		}
		if strings.Contains(htmlText(t, root), localMotion) || strings.Contains(wikiText(t, root), "animate: true") || strings.Contains(out, "Mermaid") {
			t.Errorf("%q: something is animated:\n%s", list, out)
		}
	}

	// S4: a flag adds a format, and the flag's format is the embedded one
	root = animateRepo(t, "[gif]")
	if out, err = genOut(t, "--webp"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, ext := range []string{"gif", "webp"} {
		if len(globAll(t, root, "docs", "generated", "anim", "*."+ext)) == 0 {
			t.Errorf("no .%s written:\n%s", ext, out)
		}
	}
	wiki = wikiText(t, root)
	if !strings.Contains(wiki, ".webp ") || strings.Contains(wiki, ".gif ") {
		t.Errorf("the wiki does not embed the webp:\n%s", wiki)
	}

	// S5: --no-animate leaves the list out and keeps the flags
	root = animateRepo(t, "[local, wiki, gif]")
	if out, err = genOut(t, "--no-animate", "--webp"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(globAll(t, root, "docs", "generated", "anim", "*.gif")) != 0 || len(globAll(t, root, "docs", "generated", "anim", "*.webp")) == 0 {
		t.Errorf("--no-animate --webp should write webp only:\n%s", out)
	}
	if strings.Contains(htmlText(t, root), localMotion) || strings.Contains(wikiText(t, root), "animate: true") {
		t.Error("--no-animate still animates")
	}

	// S6: the size limit of the flag applies to a configured format
	root = animateRepo(t, "[gif]")
	out, err = genOut(t, "--anim-max-kb", "1")
	if err != nil {
		t.Fatalf("a skipped image failed the run: %v\n%s", err, out)
	}
	if len(globAll(t, root, "docs", "generated", "anim", "*.gif")) != 0 || !strings.Contains(out, "gif image of") || !strings.Contains(out, "skipped:") {
		t.Errorf("the limit was not applied:\n%s", out)
	}

	// S7: a bad value stops gen before it writes, and nothing else
	root = animateRepo(t, "[mp4]")
	out, err = genOut(t)
	if err == nil || !strings.Contains(err.Error(), "docs.animate") {
		t.Fatalf("bad value: %v\n%s", err, out)
	}
	for _, dir := range []string{"wiki", "generated"} {
		if _, err := os.Stat(filepath.Join(root, "docs", dir)); !os.IsNotExist(err) {
			t.Errorf("docs/%s was written", dir)
		}
	}
	mustRun(t, "change", "list")
	if out, err = genOut(t, "--no-animate"); err == nil || !strings.Contains(err.Error(), "docs.animate") {
		t.Errorf("--no-animate hides a bad value: %v\n%s", err, out)
	}

	// S5: --no-animate does not send a queued publish, which would animate it
	root = animateRepo(t, "[gif]")
	if err := qrtx.QueueDocsPublish(root, "demo"); err != nil {
		t.Fatal(err)
	}
	if out, err = genOut(t, "--no-animate"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if q, _ := qrtx.ListDocsQueue(root); len(q) != 1 || !strings.Contains(out, "publish queue is left alone") {
		t.Errorf("queue: %+v\n%s", q, out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "generated", "anim")); !os.IsNotExist(err) {
		t.Errorf("--no-animate wrote images:\n%s", out)
	}
}

// bigSequence is a sequence diagram whose animated image is over the default
// size limit: as a GIF it is over it even at the smallest size.
func bigSequence() string {
	var parts, msgs []string
	for i := 0; i < 16; i++ {
		parts = append(parts, fmt.Sprintf(`{"id":"p%d","label":"participant number %d"}`, i, i))
	}
	for i := 0; i < 48; i++ {
		msgs = append(msgs, fmt.Sprintf(`{"from":"p%d","to":"p%d","label":"message number %d of the run"}`, i%16, (i+7)%16, i))
	}
	return `{"id":"big","title":"Big","kind":"sequence","participants":[` + strings.Join(parts, ",") +
		`],"messages":[` + strings.Join(msgs, ",") + `]}`
}

func TestDocsAnimateConfigPublish(t *testing.T) {
	if testing.Short() {
		t.Skip("renders animated images; skipped with -short")
	}
	// a publish names an image it leaves out, as docs gen does
	root := animateRepo(t, "[gif]")
	writeFile(t, filepath.Join(root, "sdd", "changes", "demo", "diagrams", "big.json"), bigSequence())
	if err := qrtx.QueueDocsPublish(root, "demo"); err != nil {
		t.Fatal(err)
	}
	if out, _, err := run(t, "docs", "publish", "--retry"); err != nil || !strings.Contains(out, "demo__big.gif skipped:") {
		t.Fatalf("oversize: %v\n%s", err, out)
	}

	// S8: a bad value keeps the publish queued and names the key
	root = animateRepo(t, "gif")
	if err := qrtx.QueueDocsPublish(root, "demo"); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "docs", "publish", "--retry")
	if err == nil || !strings.Contains(out, "docs.animate") {
		t.Fatalf("bad value: %v\n%s", err, out)
	}
	if q, _ := qrtx.ListDocsQueue(root); len(q) != 1 {
		t.Fatalf("queue: %+v", q)
	}

	// S3: the queued publish is animated like a gen run
	writeFile(t, filepath.Join(root, ".sdd.yaml"), "docs:\n  wiki:\n    root: docs/wiki\n  animate: [local, wiki, gif, apng]\n")
	if out, _, err = run(t, "docs", "publish", "--retry"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wiki := wikiText(t, root)
	if !strings.Contains(wiki, "animate: true") || !strings.Contains(wiki, ".gif ") {
		t.Errorf("the wiki is not animated:\n%s", wiki)
	}
	if len(globAll(t, root, "docs", "generated", "anim", "*.apng")) == 0 {
		t.Errorf("no apng written:\n%s", out)
	}
	html := htmlText(t, root)
	if !strings.Contains(html, localMotion) {
		t.Error("the local pages do not move")
	}
	links := regexp.MustCompile(`href="anim/([^"]+)"`).FindAllStringSubmatch(html, -1)
	if len(links) == 0 {
		t.Fatal("no Animated copy link")
	}
	for _, l := range links {
		if _, err := os.Stat(filepath.Join(root, "docs", "generated", "anim", l[1])); err != nil {
			t.Errorf("the link %s names no file: %v", l[1], err)
		}
	}
}
