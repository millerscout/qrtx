package qrtx

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/wiki"
)

func renderSpec() DocSpec {
	s := goodSpec()
	s.Nodes[0].Source = "cli/docs.go"
	s.Nodes[1].Source = "docs_svg.go:12"
	s.Flows = append(s.Flows, DocFlow{ID: "g", Title: "G <&>", Steps: []DocStep{{From: "c", To: "a", Label: "back \"q\""}}})
	return s
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "docs", name)
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with UPDATE_GOLDEN=1)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from the golden file (UPDATE_GOLDEN=1 to refresh)", name)
	}
}

func TestRenderSVG(t *testing.T) {
	s := renderSpec()
	svg := RenderFlowSVG(s, s.Flows[0])
	if again := RenderFlowSVG(s, s.Flows[0]); again != svg {
		t.Fatal("two renders differ")
	}
	golden(t, "flow.svg", svg)
	// our own output passes the wiki's check, and escapes text
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Fatalf("own svg rejected: %v", err)
	}
	other := RenderFlowSVG(s, s.Flows[1])
	if err := wiki.CheckSVG([]byte(other)); err != nil {
		t.Fatalf("own svg with special characters rejected: %v", err)
	}
	if strings.Contains(other, "G <&>") {
		t.Error("title not escaped")
	}
	for _, bad := range []string{"<script", "onload", "foreignObject", "href"} {
		if strings.Contains(svg, bad) {
			t.Errorf("svg contains %q", bad)
		}
	}
}

func TestRender(t *testing.T) {
	s := renderSpec()
	m1, m2 := RenderFlowMermaid(s, s.Flows[0]), RenderFlowMermaid(s, s.Flows[0])
	d1, d2 := RenderSpecMarkdown(s), RenderSpecMarkdown(s)
	if m1 != m2 || d1 != d2 {
		t.Fatal("renders differ between runs")
	}
	golden(t, "flow.mmd", m1)
	golden(t, "spec.md", d1)
	if strings.Contains(RenderFlowMermaid(s, s.Flows[1]), `"q"`) {
		t.Error("mermaid label keeps a double quote")
	}
}

var linkTargetRE = regexp.MustCompile(`(?i)(?:href|src)\s*=\s*["']\s*https?:|url\(\s*["']?\s*https?:|@import|<link\b|<script[^>]*\ssrc=`)

func TestRenderHTML(t *testing.T) {
	s := renderSpec()
	page := RenderHTML("Docs", []DocSpec{s})
	if again := RenderHTML("Docs", []DocSpec{s}); again != page {
		t.Fatal("two renders differ")
	}
	if m := linkTargetRE.FindString(page); m != "" {
		t.Errorf("page makes or allows a network request: %q", m)
	}
	// no http URL at all in the inline SVG (the namespace is dropped), and only
	// the CSP names no host
	if strings.Contains(page, "http://") || strings.Contains(page, "https://") {
		t.Error("page contains an http URL")
	}
	if !strings.Contains(page, "default-src 'none'") {
		t.Error("page has no CSP that blocks the network")
	}
	if strings.Count(page, `class="view"`) != 1 {
		t.Errorf("want one view, the whole picture, got %d", strings.Count(page, `class="view"`))
	}
	if strings.Contains(page, "G <&>") {
		t.Error("title not escaped")
	}
}

// S5, S6, S7: the page carries the palette for both themes, the inline diagram
// carries the hooks hover needs, and the hover script leaves the step state alone.
func TestHoverMarkup(t *testing.T) {
	s := renderSpec()
	page := RenderHTML("Page", []DocSpec{s})
	// S5: the same palette as the standalone SVG, for the dark and the light page
	if !strings.Contains(page, ":root{"+themeVars(false)+"}") || !strings.Contains(page, ":root.light{"+themeVars(true)+"}") {
		t.Error("the page does not define the palette for :root and :root.light")
	}
	if !strings.Contains(page, "svg.q-flow .bg{fill:var(--q-bg,#0f172a)}") {
		t.Error("the page lacks the theme rules")
	}
	for _, svg := range regexp.MustCompile(`(?s)<svg.*?</svg>`).FindAllString(page, -1) {
		if strings.Contains(svg, "<style") {
			t.Error("an inline diagram has a style of its own")
		}
	}
	// S6: wires name their ends, nodes take focus, and the standalone file has neither
	wires := len(specEdges(s)) // a spec with several flows is one picture of every edge
	if !wholeSpec(s) {
		wires = 0
		for _, f := range s.Flows {
			wires += len(f.Steps)
		}
	}
	// the words of a layered arrow are a group of their own (class "lbl") over the arrows, with the same ends
	lbl := len(regexp.MustCompile(`<g class="wire[^"]* lbl" data-from="`).FindAllString(page, -1))
	if n := strings.Count(page, ` data-from="`) - lbl; n != wires || strings.Count(page, ` data-to="`)-lbl != wires {
		t.Errorf("want data-from and data-to on the %d wires, got %d", wires, n)
	}
	if n := strings.Count(page, `<g class="node n-`); n == 0 || len(regexp.MustCompile(` tabindex="0"( role="img" aria-label="[^"]*")?>`).FindAllString(page, -1)) != n {
		t.Errorf("every inline node must be focusable, nodes %d", n)
	}
	standalone := RenderFlowSVG(s, s.Flows[0])
	for _, bad := range []string{"data-from", "data-to", "tabindex"} {
		if strings.Contains(standalone, bad) {
			t.Errorf("the wiki svg must not carry %s", bad)
		}
	}
	for _, want := range []string{"svg.q-flow.hov .node{opacity:.3}", "svg.q-flow.hov .node.hl,svg.q-flow.hov .wire.hl,svg.q-flow.hov [data-from].hl{opacity:1}", ":focus-visible rect"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks the hover rule %q", want)
		}
	}
	// S7: the hover script reacts to the pointer and to focus, and never touches the step state
	i := strings.Index(page, "function clear(s)")
	if i < 0 {
		t.Fatal("no hover script")
	}
	hover := page[i:]
	hover = hover[:strings.Index(hover, "</script>")]
	for _, want := range []string{"'mouseover'", "'focusin'", "'mouseout'", "'focusout'"} {
		if !strings.Contains(hover, want) {
			t.Errorf("the hover script does not listen for %s", want)
		}
	}
	// leaving a box with the pointer must not drop the highlight of a box that still has focus
	if !strings.Contains(hover, "document.activeElement") {
		t.Error("the hover script does not restore the focused box")
	}
	for _, bad := range []string{"st[", "paint(", ".pos", ".cur", ".done", ".hot", "textContent"} {
		if strings.Contains(hover, bad) {
			t.Errorf("the hover script touches the step state through %q", bad)
		}
	}
}

// The local page is not animated: its inline SVGs must stay as they were
// before docs-gen-animated, byte for byte.
func TestHTMLPageUnchangedByAnimation(t *testing.T) {
	s := renderSpec()
	page := RenderHTML("Page", []DocSpec{s})
	if strings.Contains(page, "@keyframes") || strings.Contains(page, "prefers-reduced-motion") {
		t.Error("the local page's inline svgs carry the animation")
	}
	golden(t, "page.html", page)
}

var (
	opacityAttrRE = regexp.MustCompile(`opacity="([0-9.]+)"`)
	opacityCSSRE  = regexp.MustCompile(`opacity:\s*([0-9.]+)`)
	durationRE    = regexp.MustCompile(`animation:\w+ (\d+)\.(\d\d)s `)
)

func motionSpec(n int) (DocSpec, DocFlow) {
	s := DocSpec{ID: "m", Title: "M"}
	f := DocFlow{ID: "f", Title: "F"}
	for i := 0; i <= n; i++ {
		s.Nodes = append(s.Nodes, DocNode{ID: "n" + string(rune('a'+i%12)) + string(rune('a'+i/12)), Label: "N", Role: "compute"})
	}
	for i := 0; i < n; i++ {
		f.Steps = append(f.Steps, DocStep{From: s.Nodes[i].ID, To: s.Nodes[i+1].ID, Label: "go"})
	}
	s.Flows = []DocFlow{f}
	return s, f
}

func TestMotionBothModes(t *testing.T) {
	s := renderSpec()
	seq := RenderFlowSVG(s, s.Flows[0])
	fl := s.Flows[0]
	fl.Motion = MotionFlow
	flow := RenderFlowSVG(s, fl)
	golden(t, "flow-motion.svg", flow)
	for name, svg := range map[string]string{"sequence": seq, "flow": flow} {
		if err := wiki.CheckSVG([]byte(svg)); err != nil {
			t.Errorf("%s: own svg rejected: %v", name, err)
		}
		if !strings.Contains(svg, "<style>") || !strings.Contains(svg, "@keyframes") {
			t.Errorf("%s: no style with keyframes", name)
		}
		for _, bad := range []string{"<animate", "<set", "<script", "display:none", "visibility:hidden", "display: none", "visibility: hidden"} {
			if strings.Contains(svg, bad) {
				t.Errorf("%s: contains %q", name, bad)
			}
		}
		// reduced motion turns every animated class off
		if !strings.Contains(svg, "@media (prefers-reduced-motion: reduce){.base,.glow,.cap,.ah{animation:none!important}}") {
			t.Errorf("%s: no reduced-motion rule", name)
		}
		// nothing is dimmed below 0.35, in attributes or in CSS
		for _, re := range []*regexp.Regexp{opacityAttrRE, opacityCSSRE} {
			for _, m := range re.FindAllStringSubmatch(svg, -1) {
				if m[1] < "0.35" && m[1] != "1" {
					t.Errorf("%s: opacity %s below 0.35", name, m[1])
				}
			}
		}
		// the captions stay text in the file
		if !strings.Contains(svg, "class=\"cap s1\"") {
			t.Errorf("%s: caption lost", name)
		}
	}
	if !strings.Contains(seq, `class="glow"`) || strings.Contains(flow, `class="glow"`) {
		t.Error("the glow path belongs to the sequence mode only")
	}
	if strings.Contains(seq[strings.Index(seq, `class="glow"`):strings.Index(seq, `class="glow"`)+300], "marker-end") {
		t.Error("the glow path copies the arrowhead")
	}
	if !strings.Contains(flow, "@keyframes dash") || strings.Contains(seq, "@keyframes dash") {
		t.Error("modes mixed up")
	}
}

func TestMotionBounded(t *testing.T) {
	for _, n := range []int{1, 6, 30, 100, 101, 2000} {
		s, f := motionSpec(n)
		svg := RenderFlowSVG(s, f)
		ms := durationRE.FindAllStringSubmatch(svg, -1)
		if len(ms) == 0 {
			t.Fatalf("n=%d: no durations found", n)
		}
		for _, m := range ms {
			secs := 0
			for _, c := range m[1] {
				secs = secs*10 + int(c-'0')
			}
			if secs > 12 || (secs == 12 && m[2] != "00") {
				t.Errorf("n=%d: duration %s.%ss is over 12 s", n, m[1], m[2])
			}
		}
		if strings.Contains(svg, "animation-delay") {
			t.Errorf("n=%d: an animation has a delay", n)
		}
	}
}

func TestMotionDefaultsByView(t *testing.T) {
	root := smallFixture(t)
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var arch, wf int
	for p, b := range out.Assets {
		if !strings.HasSuffix(p, ".svg") {
			continue // the draw.io files are not SVG
		}
		svg := string(b)
		switch {
		case strings.HasPrefix(p, "generated/arch_"): // not archive_steps__…, a workflow diagram
			arch++
			if !strings.Contains(svg, "@keyframes dash") {
				t.Errorf("%s: architecture should use flowing dashes", p)
			}
		case strings.HasPrefix(p, "generated/workflow"):
			wf++
			if !strings.Contains(svg, "@keyframes b1") {
				t.Errorf("%s: workflow should play in sequence", p)
			}
		}
		if err := wiki.CheckSVG(b); err != nil {
			t.Errorf("%s: wiki would refuse it: %v", p, err)
		}
	}
	if arch == 0 || wf == 0 {
		t.Fatalf("assets: arch=%d workflow=%d", arch, wf)
	}
	again, _ := GenerateDocs(root, nil)
	for p, b := range out.Assets {
		if string(again.Assets[p]) != string(b) {
			t.Errorf("%s differs between runs", p)
		}
	}
}

func TestMotionOverrideAndLint(t *testing.T) {
	s := renderSpec()
	s.Flows[0].Motion = "flow"
	if p := LintSpec(s); len(p) != 0 {
		t.Fatalf("flow motion rejected: %v", p)
	}
	raw, err := MarshalSpec(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseSpec(raw); err != nil {
		t.Fatalf("parser rejects motion: %v", err)
	}
	s.Flows[0].Motion = "spin"
	p := LintSpec(s)
	if len(p) != 1 || !strings.Contains(p[0], `flow "`+s.Flows[0].ID+`" has motion "spin"`) {
		t.Fatalf("lint = %v", p)
	}
	// existing specs marshal without the field
	s.Flows[0].Motion = ""
	raw, _ = MarshalSpec(s)
	if strings.Contains(string(raw), "motion") {
		t.Error("an empty motion is written")
	}
}
