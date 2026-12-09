package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func opensPages(t *testing.T) DocsOutput {
	t.Helper()
	out, err := GenerateDocs(opensChanges(t), []string{"shop", "billing"})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// S1, S4: no Back, Up or Diagram button and no 100% button; no spec has a tab
// row, a spec with several flows is one picture.
func TestRenderHTMLNoBackUpButtons(t *testing.T) {
	page := opensPages(t).HTML["spec-shop.html"]
	for _, bad := range []string{`id="back"`, `id="up"`, `>Diagram<`, `class="z100"`, `← Back`, `↑ Up`} {
		if strings.Contains(page, bad) {
			t.Errorf("page still has %q", bad)
		}
	}
	for _, want := range []string{`id="crumbs"`, `id="trail"`, `id="theme"`, `aria-label="Switch light or dark"`, `class="zfit"`} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	i := strings.Index(page, `id="v-overview-d"`)
	if i < 0 {
		t.Fatal("no view for the flowless spec")
	}
	if strings.Contains(page[:i], `data-view="v-overview-d"`) {
		t.Error("a spec with one picture has a tab")
	}
	two := RenderHTML("Page", []DocSpec{renderSpec()})
	if n := strings.Count(two, `class="tab"`); n != 0 {
		t.Errorf("a spec with two flows has %d tabs, want none (one picture)", n)
	}
	one := renderSpec()
	one.Flows = one.Flows[:1]
	if strings.Contains(RenderHTML("Page", []DocSpec{one}), `class="tab"`) {
		t.Error("a spec with one flow has a tab row")
	}
}

// S5: a view whose boxes open something has the guidance line, and a page with
// nothing to open has none.
func TestRenderHTMLHint(t *testing.T) {
	out := opensPages(t)
	shop := out.HTML["spec-shop.html"]
	if !strings.Contains(shop, `<p class="hint">`+HTMLHintFlow+`</p>`) || !strings.Contains(shop, `<p class="hint">`+HTMLHintOpens+`</p>`) {
		t.Errorf("the page lacks the guidance lines")
	}
	if n := strings.Count(shop, `class="hint"`); n != strings.Count(shop, ` data-opens=`) {
		t.Errorf("%d hints for %d views with opens", n, strings.Count(shop, ` data-opens=`))
	}
	if strings.Contains(out.HTML["spec-billing.html"], `class="hint"`) {
		t.Error("a page with no opens has a hint")
	}
}

// S11: each picture has a title and a description and each view has hidden text.
func TestRenderHTMLTextAlternative(t *testing.T) {
	page := opensPages(t).HTML["spec-shop.html"]
	views := strings.Count(page, `<section class="view"`)
	if views == 0 {
		t.Fatal("no views")
	}
	for _, tag := range []string{`<title>`, `<desc>`, `class="sr"`} {
		if n := strings.Count(page, tag); n < views {
			t.Errorf("%d of %s for %d views", n, tag, views)
		}
	}
	if !strings.Contains(page, "Boxes: ") {
		t.Error("the description lists no boxes")
	}
}

// S3, S13: opening a diagram pushes a history entry, the browser's Back lands
// without pushing, and a hashchange for the view already shown does nothing.
func TestRenderHTMLPushState(t *testing.T) {
	page := opensPages(t).HTML["spec-shop.html"]
	for _, want := range []string{
		`history.pushState({v:id},'','#'+id)`, `catch(e){if(push)location.hash=id}`,
		`window.addEventListener('popstate'`, `id!==curId`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "history.replaceState(null") {
		t.Error("the old replaceState of the trail is still there")
	}
}

func scriptsOf(page string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllStringSubmatch(page, -1) {
		out = append(out, m[1])
	}
	return out
}

func needNode(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on the path")
	}
	return node
}

// The page script must parse.
func TestRenderHTMLScriptParses(t *testing.T) {
	node := needNode(t)
	scripts := scriptsOf(opensPages(t).HTML["spec-shop.html"])
	if len(scripts) == 0 {
		t.Fatal("no script")
	}
	for i, s := range scripts {
		p := filepath.Join(t.TempDir(), "s.js")
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(node, "--check", p).CombinedOutput(); err != nil {
			t.Errorf("script %d does not parse: %v\n%s", i, err, out)
		}
	}
}

// S2, S16: the breadcrumb lists the parent chain once each, also when two
// diagrams open each other. The functions are taken out of the page and run.
func TestRenderHTMLBreadcrumbChain(t *testing.T) {
	node := needNode(t)
	page := opensPages(t).HTML["spec-shop.html"]
	fns := regexp.MustCompile(`(?m)^function (upOf|chain)\(id\)\{.*\}$`).FindAllString(page, -1)
	if len(fns) != 2 {
		t.Fatalf("found %d of upOf and chain", len(fns))
	}
	js := "var document={querySelector:function(){return null}};var nviews=3;\n" + strings.Join(fns, "\n") + `
var out=[];
var par={c:'b',b:'a'};out.push(chain('c').join('>'));
par={a:'b',b:'a'};out.push(chain('a').join('>'));
par={};out.push(chain('a').join('>'));
console.log(out.join('|'));
`
	p := filepath.Join(t.TempDir(), "chain.js")
	if err := os.WriteFile(p, []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command(node, p).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, got)
	}
	if want := "a>b>c|b>a|a"; strings.TrimSpace(string(got)) != want {
		t.Errorf("chains %q, want %q", got, want)
	}
}

// S12: the trail is a strip of linked nodes, the current one marked, shown
// whenever the page has a diagram to open.
func TestTrailStrip(t *testing.T) {
	page := RenderHTML("T", []DocSpec{nodeSpecWithOpens()})
	for _, want := range []string{`s.className='cur'`, `.crumbs a,.crumbs .cur`, `border-radius:999px`, `position:sticky`, `a.dataset.crumb=id`} {
		if !strings.Contains(page, want) {
			t.Errorf("the trail strip lacks %q", want)
		}
	}
	if !strings.Contains(page, `document.getElementById('crumbs').hidden=false`) {
		t.Error("the trail is not shown for a page with a diagram to open")
	}
}

// S13: the heading and the note of a diagram are inside its view, so a diagram
// that is not on screen leaves no line on the page.
func TestHeadingsInsideViews(t *testing.T) {
	s := nodeSpec()
	s.Title, s.Note = "Heading of N", "a note of N"
	page := RenderHTML("T", []DocSpec{s})
	i := strings.Index(page, `<section class="view" id="v-n-d"`)
	h := strings.Index(page, "<h2>Heading of N</h2>")
	n := strings.Index(page, `<p class="note">a note of N</p>`)
	if i < 0 || h < i || n < i {
		t.Errorf("heading at %d and note at %d are not after the section start %d", h, n, i)
	}
	if end := strings.Index(page[i:], "</section>"); h-i > end || n-i > end {
		t.Error("the heading or the note is outside its section")
	}
	// a flow spec: the heading is in the section too
	f := filterSpec(2)
	fp := RenderHTML("T", []DocSpec{f})
	if k := strings.Index(fp, "<h2>"+f.Title+"</h2>"); k < strings.Index(fp, `<section class="view"`) {
		t.Error("a flow spec's heading is before its section")
	}
}

func nodeSpecWithOpens() DocSpec {
	s := nodeSpec()
	s.Nodes[0].Opens = "other"
	return s
}
