package qrtx

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
)

func openSpec(id, opens string) DocSpec {
	return DocSpec{ID: id, Title: id, Nodes: []DocNode{
		{ID: "gateway", Label: "Gateway", Role: "orch", Opens: opens},
		{ID: "api", Label: "API", Role: "orch"},
	}, Flows: []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "gateway", To: "api", Label: "call"}}}}}
}

// S1: opens takes a diagram id or <change>/<id>; any other form is refused.
func TestSpecLintOpens(t *testing.T) {
	for _, ok := range []string{"payments", "billing/main", "a-b/c_d"} {
		if p := LintSpec(openSpec("main", ok)); len(p) != 0 {
			t.Errorf("opens %q: %v", ok, p)
		}
	}
	for _, bad := range []string{"Payments", "a/b/c", "billing/", "/x", "with space"} {
		p := LintSpec(openSpec("main", bad))
		if len(p) != 1 || !strings.Contains(p[0], `node "gateway" has opens `) {
			t.Errorf("opens %q: want one form error, got %v", bad, p)
		}
	}
}

// A c4 element drawn as a frame is not a box.
func TestSpecLintOpensFrame(t *testing.T) {
	s := c4Copy(loadFixture(t, "c4-container.json"))
	for i := range s.Elements {
		if s.Elements[i].ID == "qrtx" {
			s.Elements[i].Opens = "other"
		}
	}
	p := LintSpec(s)
	if len(p) != 1 || !strings.Contains(p[0], `element "qrtx" is drawn as a frame`) {
		t.Errorf("got %v", p)
	}
}

// S1, S2: a target is resolved in the same change and in another; a missing
// one names the file, the diagram and the box, and nothing is written.
func TestDocsGenOpens(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	handChange(t, root, "shop", map[string]string{
		"a.json": specJSON(t, openSpec("main", "payments")),
		"b.json": specJSON(t, openSpec("payments", "billing/ledger")),
	})
	handChange(t, root, "billing", map[string]string{"c.json": specJSON(t, openSpec("ledger", ""))})
	if _, err := GenerateDocs(root, []string{"shop", "billing"}); err != nil {
		t.Fatal(err)
	}

	handChange(t, root, "shop", map[string]string{"a.json": specJSON(t, openSpec("main", "ghost"))})
	out, err := GenerateDocs(root, []string{"shop", "billing"})
	if err == nil {
		t.Fatal("a missing target must stop generation")
	}
	for _, want := range []string{"a.json", `diagram "main"`, `node "gateway" opens "ghost", which does not exist`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
	if len(out.Assets) != 0 || len(out.Pages) != 0 {
		t.Error("nothing is written when a target is missing")
	}

	handChange(t, root, "shop", map[string]string{"a.json": specJSON(t, openSpec("main", "nochange/x"))})
	if _, err := GenerateDocs(root, []string{"shop", "billing"}); err == nil || !strings.Contains(err.Error(), `no change "nochange"`) {
		t.Errorf("unknown change: %v", err)
	}
}

func opensChanges(t *testing.T) string {
	t.Helper()
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	two := openSpec("main", "payments")
	two.Nodes[1].Opens = "billing/ledger"
	flowless := DocSpec{ID: "overview", Title: "Overview", Nodes: []DocNode{
		{ID: "pay", Label: "Pay", Role: "orch", Opens: "payments"},
		{ID: "bill", Label: "Bill", Role: "orch"},
	}}
	handChange(t, root, "shop", map[string]string{
		"a.json": specJSON(t, two),
		"b.json": specJSON(t, openSpec("payments", "overview")),
		"c.json": specJSON(t, flowless),
	})
	handChange(t, root, "billing", map[string]string{"d.json": specJSON(t, openSpec("ledger", ""))})
	return root
}

// S3, S4, S5, S10: a page marks the boxes that open something and carries the
// script that opens them, tells a click from a pan, keeps a trail and reads the
// address; a spec with no opens gets none of it on its boxes.
func TestRenderHTMLOpens(t *testing.T) {
	root := opensChanges(t)
	out, err := GenerateDocs(root, []string{"shop", "billing"})
	if err != nil {
		t.Fatal(err)
	}
	page := out.HTML["spec-shop.html"]
	for _, want := range []string{
		`data-opens="{&#34;api&#34;:&#34;spec-billing.html#v-ledger-f&#34;,&#34;gateway&#34;:&#34;v-payments-f&#34;}"`,
		`data-title="payments"`,
		`id="crumbs"`, `id="trail"`,
		`function upOf(id)`, `function up()`, `function chain(id)`, `t.indexOf('.html#')<0`, `e.altKey&&e.key==='ArrowUp'`,
		`Math.max(d.moved,Math.hypot(e.clientX-d.x,e.clientY-d.y))<=4`, // a pan is not a click, even one that ends where it began
		`e.key==='Enter'`, `hashchange`, `history.pushState`, `popstate`,
		`svg .opens{cursor:pointer}`, `outline:2px solid`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if n := strings.Count(page, ` data-opens=`); n != 3 {
		t.Errorf("want data-opens on 3 views, got %d", n)
	}
	other := out.HTML["spec-billing.html"]
	if strings.Contains(other, ` data-opens=`) {
		t.Error("a page with no opens has none")
	}
	if !strings.Contains(other, `id="crumbs" aria-label="Breadcrumb" hidden>`) {
		t.Error("a page with no opens keeps its bar hidden")
	}
	again, _ := GenerateDocs(root, []string{"shop", "billing"})
	if again.HTML["spec-shop.html"] != page {
		t.Error("the page differs between runs")
	}
}

// S9: the SVG assets carry no link, script or mark of the page.
func TestDocsGenOpensSVGPlain(t *testing.T) {
	out, err := GenerateDocs(opensChanges(t), []string{"shop", "billing"})
	if err != nil {
		t.Fatal(err)
	}
	for name, svg := range out.Assets {
		if !strings.HasSuffix(name, ".svg") || !strings.HasPrefix(name, "generated/shop__") {
			continue
		}
		s := string(svg)
		if strings.Contains(s, "href") || strings.Contains(s, "<script") || strings.Contains(s, "opens") {
			t.Errorf("%s has a link, script or mark", name)
		}
	}
}

// S12: a spec with no flow still gets an SVG asset and one view with no steps.
func TestRenderHTMLFlowless(t *testing.T) {
	out, err := GenerateDocs(opensChanges(t), []string{"shop", "billing"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out.Assets["generated/shop__overview.svg"]; !ok {
		t.Error("no asset for a spec with no flow")
	}
	page := out.HTML["spec-shop.html"]
	i := strings.Index(page, `id="v-overview-d"`)
	if i < 0 {
		t.Fatal("no view for a spec with no flow")
	}
	view := page[i:]
	view = view[:strings.Index(view, "</section>")]
	if !strings.Contains(view, `data-steps="0"`) || strings.Contains(view, `class="next"`) {
		t.Error("a view with no steps has no Next button")
	}
	if strings.Contains(view, `opacity="0.35"`) {
		t.Error("no box is dimmed when there are no steps")
	}
	if !strings.Contains(page, `&#34;pay&#34;:&#34;v-payments-f&#34;`) {
		t.Error("a box of the flowless view opens a diagram")
	}
}

// S7: the wiki lists a link under the diagram for each box that opens one.
func TestDocsGenOpensWikiLinks(t *testing.T) {
	out, err := GenerateDocs(opensChanges(t), []string{"shop", "billing"})
	if err != nil {
		t.Fatal(err)
	}
	md := out.Pages["generated/spec-shop.md"]
	for _, want := range []string{
		"- Gateway opens [payments](generated/spec-shop.md#payments)",
		"- API opens [ledger](generated/spec-billing.md#ledger)",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("page lacks %q:\n%s", want, md)
		}
	}
	if n := strings.Count(md, "**Opens**"); n != 3 {
		t.Errorf("want 3 lists, got %d", n)
	}
	// S1: publish to a file wiki store and check that every link line names a
	// page the store lists and an anchor that is a heading of that page.
	store, err := wikifs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PublishDocs(store, out); err != nil {
		t.Fatal(err)
	}
	linkRE := regexp.MustCompile(`\]\((generated/[^)#]+\.md)#([^)]+)\)`)
	links := 0
	for _, page := range []string{"generated/spec-shop.md", "generated/spec-billing.md"} {
		src, err := store.GetPage(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range linkRE.FindAllStringSubmatch(src.Body, -1) {
			links++
			target, err := store.GetPage(m[1])
			if err != nil {
				t.Errorf("%s links to %s, which the store does not hold: %v", page, m[1], err)
				continue
			}
			if !headingAnchors(target.Body)[m[2]] {
				t.Errorf("%s links to %s#%s, which is not a heading there", page, m[1], m[2])
			}
		}
	}
	if links < 3 {
		t.Errorf("want at least 3 link lines in the store, got %d", links)
	}
}

// headingAnchors are the anchors of the headings of a markdown page, numbered
// as GitHub numbers a heading whose anchor an earlier one took.
func headingAnchors(md string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(md, "\n") {
		if !strings.HasPrefix(line, "#") {
			continue
		}
		base := mdAnchor(strings.TrimSpace(strings.TrimLeft(line, "#")))
		a := base
		for n := 1; out[a]; n++ {
			a = fmt.Sprintf("%s-%d", base, n)
		}
		out[a] = true
	}
	return out
}

// S2: two diagrams of one page with the same title each get their own anchor,
// and a link reaches the diagram it names.
func TestWikiLinks(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	p1, p2 := openSpec("p1", ""), openSpec("p2", "")
	p1.Title, p2.Title = "Payments", "Payments"
	main := openSpec("main", "p1")
	main.Nodes[1].Opens = "p2"
	handChange(t, root, "dup", map[string]string{
		"a.json": specJSON(t, main),
		"b.json": specJSON(t, p1),
		"c.json": specJSON(t, p2),
	})
	out, err := GenerateDocs(root, []string{"dup"})
	if err != nil {
		t.Fatal(err)
	}
	md := out.Pages["generated/spec-dup.md"]
	for _, want := range []string{
		"- Gateway opens [Payments](generated/spec-dup.md#payments)\n",
		"- API opens [Payments](generated/spec-dup.md#payments-1)\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("page lacks %q:\n%s", want, md)
		}
	}
	if n := strings.Count(md, "### Payments\n"); n != 2 {
		t.Errorf("want 2 headings titled Payments, got %d", n)
	}
	if a := headingAnchors(md); !a["payments"] || !a["payments-1"] {
		t.Errorf("the page lacks the headings the links name: %v", a)
	}
}

// Naming one change checks its targets in the others, but writes links only
// to pages of this run, and a broken change that was not named stops nothing.
func TestDocsGenOpensUnnamedChange(t *testing.T) {
	root := opensChanges(t)
	handChange(t, root, "broken", map[string]string{"x.json": "{not json"})
	out, err := GenerateDocs(root, []string{"shop"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.HTML["spec-shop.html"], "spec-billing.html") || strings.Contains(out.Pages["generated/spec-shop.md"], "spec-billing.md") {
		t.Error("a link to a page that is not written in this run")
	}
	if _, err := GenerateDocs(root, []string{"shop", "broken"}); err == nil {
		t.Error("a named change that does not load must stop the run")
	}
}

// Every box of the workflow page is reachable from the page text, because its
// pictures are images and cannot be clicked: each box that a flow's picture dims
// is linked under that picture, and every link lands on a heading of the page,
// numbered the way GitHub numbers repeats.
func TestWorkflowPageLinksEveryBox(t *testing.T) {
	out, err := GenerateDocs(opensChanges(t), []string{"shop", "billing"})
	if err != nil {
		t.Fatal(err)
	}
	md := out.Pages["generated/workflow.md"]
	seen := map[string]int{}
	heads := map[string]bool{}
	for _, line := range strings.Split(md, "\n") {
		if !strings.HasPrefix(line, "#") {
			continue
		}
		a := mdAnchor(strings.TrimSpace(strings.TrimLeft(line, "#")))
		if n := seen[a]; n > 0 {
			heads[fmt.Sprintf("%s-%d", a, n)] = true
		} else {
			heads[a] = true
		}
		seen[a]++
	}
	linkRE := regexp.MustCompile(`\[([^\]]+)\]\(generated/workflow\.md#([^)]+)\)`)
	linked := map[string]bool{}
	for _, m := range linkRE.FindAllStringSubmatch(md, -1) {
		linked[m[1]] = true
		if !heads[m[2]] {
			t.Errorf("link %q lands on #%s, which is no heading of the page", m[1], m[2])
		}
	}
	for _, n := range WorkflowSpec().Nodes {
		in := false
		for _, f := range WorkflowSpec().Flows {
			for _, s := range f.Steps {
				in = in || s.From == n.ID || s.To == n.ID
			}
		}
		if in && !linked[n.Label] {
			t.Errorf("box %q is in a flow but no link on the page leads to it", n.Label)
		}
	}
}
