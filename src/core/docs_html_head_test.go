package qrtx

import (
	"regexp"
	"strings"
	"testing"
)

func headSpec() []DocSpec {
	return []DocSpec{{
		ID: "a", Title: "A",
		Nodes: []DocNode{{ID: "x", Label: "X"}, {ID: "y", Label: "Y"}},
		Flows: []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "x", To: "y", Label: "go"}}}},
	}}
}

// S1, S2: the heading is the title, with and without animation, and no text of
// a failed format verb is left in the page.
func TestRenderHTMLHeadNoFormat(t *testing.T) {
	for _, animate := range []bool{false, true} {
		page := RenderHTMLWith("My Title", headSpec(), animate)
		if strings.Contains(page, "MISSING") || strings.Contains(page, "%!") {
			t.Errorf("animate=%v: page holds a format error", animate)
		}
		if !strings.Contains(page, "<h1>My Title</h1>") {
			t.Errorf("animate=%v: heading is not the title", animate)
		}
		if n := strings.Count(page, "<title>My Title</title>"); n != 1 {
			t.Errorf("animate=%v: %d titles in the head, want 1", animate, n)
		}
	}
}

// A title that holds a percent sign or a placeholder comes out as written.
func TestRenderHTMLHeadTitleVerbatim(t *testing.T) {
	page := RenderHTMLWith("100% {{title}} %s <b>", headSpec(), true)
	if !strings.Contains(page, "<h1>100% {{title}} %s &lt;b&gt;</h1>") {
		t.Errorf("title was changed: %q", page[strings.Index(page, "<h1>"):strings.Index(page, "</h1>")])
	}
}

var keyframesRE = regexp.MustCompile(`@keyframes [A-Za-z0-9_-]+\{`)

// S3: every keyframes rule of an animated page has balanced braces and `%`
// selectors, and the page holds no damaged verb.
func TestRenderHTMLKeyframesValid(t *testing.T) {
	page := RenderHTMLWith("T", headSpec(), true)
	if strings.Contains(page, "%!") {
		t.Fatal("page holds %!")
	}
	style := page[strings.Index(page, "<style>"):strings.Index(page, "</style>")]
	locs := keyframesRE.FindAllStringIndex(style, -1)
	if len(locs) == 0 {
		t.Fatal("no keyframes in an animated page")
	}
	for _, l := range locs {
		depth, end := 1, l[1]
		for end < len(style) && depth > 0 {
			switch style[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
			end++
		}
		body := style[l[1] : end-1]
		if depth != 0 {
			t.Errorf("unbalanced braces in %q", style[l[0]:l[1]])
		}
		if !strings.Contains(body, "%{") && !strings.Contains(body, "from{") && !strings.Contains(body, "to{") {
			t.Errorf("no percent selector in %q: %q", style[l[0]:l[1]], body)
		}
	}
	if !strings.Contains(style, "30%{transform:scale(1.6)}") {
		t.Error("the qbounce keyframes lost their percent signs")
	}
}
