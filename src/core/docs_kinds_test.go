package qrtx

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/wiki"
)

func loadFixture(t *testing.T, name string) DocSpec {
	t.Helper()
	raw, err := os.ReadFile("testdata/docs/" + name)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseSpec(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p := LintSpecLimits(s, MaxHandSpecNodes, MaxHandSpecFlows); len(p) != 0 {
		t.Fatalf("%s does not lint: %v", name, p)
	}
	return s
}

func TestSpecLintKinds(t *testing.T) {
	seq := loadFixture(t, "ticket-sequence.json")
	// S3: an unknown participant names the diagram and the message
	bad := seq
	bad.Messages = append([]DocMessage(nil), seq.Messages...)
	bad.Messages[2].To = "ghost"
	p := LintSpecLimits(bad, MaxHandSpecNodes, MaxHandSpecFlows)
	if len(p) != 1 || !strings.Contains(p[0], `sequence "buy_tickets"`) || !strings.Contains(p[0], `message 3 names participant "ghost"`) {
		t.Errorf("want one error naming the diagram and message 3, got %v", p)
	}
	// a sequence has no nodes, and that is fine; a field of another kind is not
	stray := seq
	stray.Nodes = []DocNode{{ID: "a", Label: "A", Role: "user"}}
	if p := LintSpec(stray); len(p) != 1 || !strings.Contains(p[0], "not nodes") {
		t.Errorf("want a stray nodes error, got %v", p)
	}
	// S5: limits and fields of another kind for a use case
	uc := loadFixture(t, "ticket-usecase.json")
	many := uc
	many.UseCases = nil
	for i := 0; i <= MaxUCUseCases; i++ {
		many.UseCases = append(many.UseCases, DocUseCase{ID: "u" + string(rune('a'+i/26)) + string(rune('a'+i%26)), Label: "U"})
	}
	many.Links, many.Relations = nil, nil
	if p := LintSpec(many); len(p) == 0 || !strings.Contains(p[0], "the limit is 24") {
		t.Errorf("25 use cases: want the limit of 24, got %v", p)
	}
	withMsg := uc
	withMsg.Messages = []DocMessage{{From: "a", To: "b"}}
	if p := LintSpec(withMsg); len(p) == 0 || !strings.Contains(strings.Join(p, ";"), "not messages") {
		t.Errorf("want a stray messages error, got %v", p)
	}
	rel := uc
	rel.Relations = []DocRelation{{From: "buy_tickets", To: "make_charges", Type: "uses"}}
	if p := LintSpec(rel); len(p) == 0 || !strings.Contains(p[0], "use include or extend") {
		t.Errorf("want a relation type error, got %v", p)
	}
	// S10: an unknown kind
	if p := LintSpec(DocSpec{ID: "x", Title: "X", Kind: "state"}); len(p) != 1 || !strings.Contains(p[0], "flow, sequence, usecase or c4") {
		t.Errorf("want an unknown kind error, got %v", p)
	}
	// a flow spec is unchanged: the empty kind and flow both lint as before
	flow := goodSpec()
	flow.Kind = KindFlow
	if p := LintSpec(flow); len(p) != 0 {
		t.Errorf("flow kind: %v", p)
	}
}

func TestRenderSVGSequence(t *testing.T) {
	s := loadFixture(t, "ticket-sequence.json")
	svg := RenderSequenceSVG(s)
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Fatalf("own svg rejected: %v", err)
	}
	if again := RenderSequenceSVG(s); again != svg {
		t.Fatal("two renders differ")
	}
	// S1: three lifelines, nine numbered messages in order
	if n := strings.Count(svg, `stroke-dasharray="6 6"`); n != 3 {
		t.Errorf("want 3 lifelines, got %d", n)
	}
	rows := regexp.MustCompile(`<g class="wire s(\d+)"><path class="base" d="M(\d+) (\d+)L(\d+) (\d+)"`).FindAllStringSubmatch(svg, -1)
	if len(rows) != 9 {
		t.Fatalf("want 9 messages, got %d", len(rows))
	}
	prev := -1
	for i, r := range rows {
		if r[1] != string(rune('1'+i)) {
			t.Errorf("message %d is numbered %s", i+1, r[1])
		}
		y := atoi(t, r[3])
		if y <= prev {
			t.Errorf("message %d is not below the one before", i+1)
		}
		prev = y
	}
	// message 1 goes right from the machine, message 2 goes back left
	if atoi(t, rows[0][4]) <= atoi(t, rows[0][2]) || atoi(t, rows[1][4]) >= atoi(t, rows[1][2]) {
		t.Error("arrows do not run from sender to receiver")
	}
	// S2: the one reply is dashed, and two messages open activation bars
	if n := strings.Count(svg, `stroke-dasharray="7 5"`); n != 1 {
		t.Errorf("want 1 dashed reply, got %d", n)
	}
	if n := strings.Count(svg, `class="bar cd"`); n != 2 {
		t.Errorf("want 2 activation bars, got %d", n)
	}
	// the Box Office bar runs from message 1 to the last message back to the machine
	box := regexp.MustCompile(`<rect class="bar cd" x="(\d+)" y="(\d+)" width="12" height="(\d+)"`).FindAllStringSubmatch(svg, -1)
	if len(box) != 2 || atoi(t, box[0][2]) != seqRowY(0)-10 || atoi(t, box[0][2])+atoi(t, box[0][3]) != seqRowY(8)+10 {
		t.Errorf("box office bar: %v", box)
	}
	// S7: group colours and the legend
	if !strings.Contains(svg, groupPalette[0]) || !strings.Contains(svg, `class="legend"`) || !strings.Contains(svg, ">payments<") {
		t.Error("groups must colour the heads and fill the legend")
	}
	if !strings.Contains(svg, "<style>") || !strings.Contains(svg, "@keyframes") {
		t.Error("the wiki svg should carry the sequence motion")
	}
	for _, bad := range []string{"<script", "onload", "foreignObject", "href"} {
		if strings.Contains(svg, bad) {
			t.Errorf("svg contains %q", bad)
		}
	}
	m := RenderSequenceMermaid(s)
	if !strings.HasPrefix(m, "sequenceDiagram\n") || !strings.Contains(m, "actor ticket_machine as Ticket Vending Machine") || !strings.Contains(m, "card_service-->>box_office: 3.1.1: authorized") {
		t.Errorf("mermaid:\n%s", m)
	}
}

// TestKindsGolden holds the sequence and use case SVGs, which share legendSVG
// with the flow renderer, byte for byte: a change to the flow theme must not
// move them.
func TestKindsGolden(t *testing.T) {
	golden(t, "sequence.svg", RenderSequenceSVG(loadFixture(t, "ticket-sequence.json")))
	golden(t, "usecase.svg", RenderUseCaseSVG(loadFixture(t, "ticket-usecase.json")))
	golden(t, "c4.svg", RenderC4SVG(loadFixture(t, "c4-container.json")))
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func TestRenderSVGUseCase(t *testing.T) {
	s := loadFixture(t, "ticket-usecase.json")
	svg := RenderUseCaseSVG(s)
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Fatalf("own svg rejected: %v", err)
	}
	if again := RenderUseCaseSVG(s); again != svg {
		t.Fatal("two renders differ")
	}
	// S4: one boundary, four ovals inside it, four actors outside it
	if n := strings.Count(svg, `class="boundary"`); n != 1 {
		t.Errorf("want 1 boundary, got %d", n)
	}
	ov := regexp.MustCompile(`<ellipse class="cd" cx="(\d+)" cy="(\d+)"`).FindAllStringSubmatch(svg, -1)
	if len(ov) != 4 {
		t.Fatalf("want 4 ovals, got %d", len(ov))
	}
	for _, o := range ov {
		if x := atoi(t, o[1]); x-ucOvalRX < ucBoundX || x+ucOvalRX > ucBoundX+ucBoundW {
			t.Errorf("oval at x=%d is not inside the boundary", x)
		}
	}
	fig := regexp.MustCompile(`<g class="node"><circle class="cd" cx="(\d+)" cy="\d+" r="10"`).FindAllStringSubmatch(svg, -1)
	if len(fig) != 4 {
		t.Fatalf("want 4 actors, got %d", len(fig))
	}
	for _, f := range fig {
		if x := atoi(t, f[1]); x >= ucBoundX && x <= ucBoundX+ucBoundW {
			t.Errorf("actor at x=%d is inside the boundary", x)
		}
	}
	if n := strings.Count(svg, `class="link"`); n != 4 {
		t.Errorf("want 4 actor links, got %d", n)
	}
	if n := strings.Count(svg, "&lt;&lt;include&gt;&gt;"); n != 2 {
		t.Errorf("want 2 include labels, got %d", n)
	}
	if !strings.Contains(svg, ">Ticket Selling System<") {
		t.Error("the boundary carries the system name")
	}
	if !strings.Contains(svg, `class="legend"`) || !strings.Contains(svg, ">payments<") {
		t.Error("groups must fill the legend")
	}
	// a use case with more than 12 rows still fits the viewBox
	big := s
	big.UseCases = nil
	big.Links, big.Relations = nil, nil
	for i := 0; i < MaxUCUseCases; i++ {
		big.UseCases = append(big.UseCases, DocUseCase{ID: "u" + string(rune('a'+i)), Label: "U"})
	}
	if err := wiki.CheckSVG([]byte(RenderUseCaseSVG(big))); err != nil {
		t.Errorf("24 use cases: %v", err)
	}
}

func TestDocsGenKinds(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	seq, _ := os.ReadFile("testdata/docs/ticket-sequence.json")
	uc, _ := os.ReadFile("testdata/docs/ticket-usecase.json")
	handChange(t, root, "k", map[string]string{"a.json": string(seq), "b.json": string(uc)})
	out, err := GenerateDocs(root, []string{"k"})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"generated/k__buy_tickets.svg", "generated/k__ticket_selling.svg"} {
		if _, ok := out.Assets[a]; !ok {
			t.Errorf("missing asset %s", a)
		}
	}
	for a := range out.Assets {
		if strings.HasPrefix(a, "generated/k__") && strings.HasSuffix(a, ".drawio") {
			t.Errorf("no draw.io file for these kinds, got %s", a)
		}
	}
	page := out.Pages["generated/spec-k.md"]
	if !strings.Contains(page, "```mermaid\nsequenceDiagram") || !strings.Contains(page, "assets/generated/k__ticket_selling.svg") {
		t.Errorf("wiki page:\n%s", page)
	}
	if strings.Count(page, "```mermaid") != 1 {
		t.Error("the use case gets no mermaid block")
	}
	again, err := GenerateDocs(root, []string{"k"})
	if err != nil {
		t.Fatal(err)
	}
	for n, body := range out.Assets {
		if string(again.Assets[n]) != string(body) {
			t.Errorf("asset %s differs between runs", n)
		}
	}
	if again.HTML["spec-k.html"] != out.HTML["spec-k.html"] || again.Pages["generated/spec-k.md"] != page {
		t.Error("pages differ between runs")
	}
}

func TestRenderHTMLKinds(t *testing.T) {
	seq := loadFixture(t, "ticket-sequence.json")
	uc := loadFixture(t, "ticket-usecase.json")
	page := RenderHTML("Page", []DocSpec{seq, uc})
	// S8: the sequence steps through nine messages and pans and zooms
	if !strings.Contains(page, `id="v-buy_tickets-d" data-steps="9"`) {
		t.Error("the sequence view has nine steps")
	}
	if n := strings.Count(page, "<li data-nodes="); n != 9 {
		t.Errorf("want 9 step lines, got %d", n)
	}
	if n := strings.Count(page, `class="cap s`); n != 9 {
		t.Errorf("want 9 captions, got %d", n)
	}
	if !strings.Contains(page, `id="v-ticket_selling-d" data-steps="0"`) || !strings.Contains(page, `<div class="panel" hidden>`) {
		t.Error("the use case view has no steps and a hidden panel")
	}
	if n := strings.Count(page, `class="vp"`); n != 2 {
		t.Errorf("want a viewport per view, got %d", n)
	}
	// the default page still carries no animation
	if strings.Contains(page, "@keyframes") || strings.Contains(page, "prefers-reduced-motion") {
		t.Error("the local page carries animation")
	}
	// S6: a page of a spec with one flow has no view without steps; a spec with
	// several flows has the one "All boxes" view and no other
	one := renderSpec()
	one.Flows = one.Flows[:1]
	if flow := RenderHTML("Page", []DocSpec{one}); strings.Contains(flow, "data-steps=\"0\"") {
		t.Error("a flow page changed")
	}
	if flow := RenderHTML("Page", []DocSpec{renderSpec()}); strings.Count(flow, "data-steps=\"0\"") != 1 {
		t.Error("a spec with two flows has one view with no steps, All boxes")
	}
}

func TestRenderSVGSequenceWide(t *testing.T) {
	s := DocSpec{ID: "wide", Title: "Wide", Kind: KindSequence}
	for i := 0; i < 8; i++ {
		id := "p" + string(rune('a'+i))
		s.Participants = append(s.Participants, DocParticipant{ID: id, Label: "Participant " + id})
	}
	s.Messages = []DocMessage{{From: "pa", To: "pb", Label: "hello"}}
	svg := RenderSequenceSVG(s)
	if err := wiki.CheckSVG([]byte(svg)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(svg, `viewBox="0 0 1520 `) {
		t.Errorf("8 lifelines need a canvas of 1520, got %s", svg[:120])
	}
	if seqCol(1, 8)-seqCol(0, 8) < seqHeadW {
		t.Error("heads overlap")
	}
}

func TestRenderSVGSequenceLabelFits(t *testing.T) {
	s := DocSpec{ID: "fit", Title: "Fit", Kind: KindSequence}
	for i := 0; i < 8; i++ {
		s.Participants = append(s.Participants, DocParticipant{ID: "p" + string(rune('a'+i)), Label: "P"})
	}
	s.Messages = []DocMessage{{From: "pa", To: "pb", Label: strings.Repeat("w", 60)}}
	svg := RenderSequenceSVG(s)
	if strings.Contains(svg, strings.Repeat("w", 40)) || !strings.Contains(svg, "…") {
		t.Error("a 60 character label between neighbours must be cut to fit")
	}
}
