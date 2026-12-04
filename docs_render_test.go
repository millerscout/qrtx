package qrtx

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/wiki"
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
	if strings.Count(page, `class="view"`) != 2 {
		t.Errorf("want one view per flow, got %d", strings.Count(page, `class="view"`))
	}
	if strings.Contains(page, "G <&>") {
		t.Error("title not escaped")
	}
}
