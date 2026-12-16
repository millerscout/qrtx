package qrtx

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	mmNodeRE    = regexp.MustCompile(`^  [a-z][a-z0-9_]*\["[^"]*"\]$`)
	mmPlainRE   = regexp.MustCompile(`^  [a-z][a-z0-9_]* -->\|[^|]*\| [a-z][a-z0-9_]*$`)
	mmEdgeRE    = regexp.MustCompile(`^  [a-z][a-z0-9_]* (E\d+)@-->\|[^|]*\| [a-z][a-z0-9_]*$`)
	mmAnimateRE = regexp.MustCompile(`^  (E\d+)@\{ animate: true \}$`)
)

// S1, S2: with the animation each step is `a E<n>@-->|n label| b` and has an
// `E<n>@{ animate: true }` line, one per step, with unique ids; without it the
// text is the one it always was, with no edge id and no `@`. A node named `e1`
// does not collide with the edge id `E1`.
func TestRenderFlowMermaid(t *testing.T) {
	s := DocSpec{ID: "t", Title: "T",
		Nodes: []DocNode{{ID: "e1", Label: "One", Role: "user"}, {ID: "e2", Label: "Two", Role: "compute"}, {ID: "e3", Label: "Three", Role: "ext"}},
		Flows: []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "e1", To: "e2", Label: "go"}, {From: "e2", To: "e3"}, {From: "e3", To: "e1", Label: "back"}}}}}
	f := s.Flows[0]

	plain := RenderFlowMermaid(s, f)
	if plain != RenderFlowMermaidWith(s, f, false) || strings.Contains(plain, "@") {
		t.Errorf("the text without the animation changed:\n%s", plain)
	}
	if !strings.Contains(plain, "  e1 -->|1 go| e2\n") {
		t.Errorf("plain edge missing:\n%s", plain)
	}

	anim := RenderFlowMermaidWith(s, f, true)
	ids, animated := map[string]int{}, map[string]bool{}
	for i, line := range strings.Split(strings.TrimSuffix(anim, "\n"), "\n") {
		switch {
		case i == 0 && line == "flowchart LR":
		case mmNodeRE.MatchString(line):
		case mmEdgeRE.MatchString(line):
			ids[mmEdgeRE.FindStringSubmatch(line)[1]]++
		case mmAnimateRE.MatchString(line):
			animated[mmAnimateRE.FindStringSubmatch(line)[1]] = true
		default:
			t.Errorf("line %d does not match the Mermaid 11 grammar of the test: %q", i+1, line)
		}
	}
	if len(ids) != len(f.Steps) || len(animated) != len(f.Steps) {
		t.Errorf("want %d edges and animate lines, got %v and %v\n%s", len(f.Steps), ids, animated, anim)
	}
	for id, n := range ids {
		if n != 1 || !animated[id] {
			t.Errorf("edge id %s used %d times, animated=%v", id, n, animated[id])
		}
	}
	for _, want := range []string{"  e1 E1@-->|1 go| e2\n", "  e2 E2@-->|2| e3\n", "  E3@{ animate: true }\n", "  e1[\"One\"]\n"} {
		if !strings.Contains(anim, want) {
			t.Errorf("missing %q in:\n%s", want, anim)
		}
	}
}

// S7: a node whose id is a Mermaid keyword is written with a prefix in its node
// line and in every edge, with the animation off and on, and its label is kept.
// A prefix another node already has is not reused.
func TestRenderFlowMermaidKeywordID(t *testing.T) {
	s := DocSpec{ID: "t", Title: "T",
		Nodes: []DocNode{{ID: "start", Label: "Start", Role: "user"}, {ID: "end", Label: "The end", Role: "ext"}, {ID: "n_end", Label: "Other", Role: "compute"}},
		Flows: []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "start", To: "end", Label: "finish"}, {From: "n_end", To: "end"}}}}}
	for _, animate := range []bool{false, true} {
		got := RenderFlowMermaidWith(s, s.Flows[0], animate)
		for _, line := range strings.Split(got, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "end") {
				t.Errorf("animate=%v: a line starts with the keyword end: %q\n%s", animate, line, got)
			}
		}
		for _, want := range []string{`  nn_end["The end"]`, `start`, `| nn_end`, `  n_end["Other"]`} {
			if !strings.Contains(got, want) {
				t.Errorf("animate=%v: missing %q in:\n%s", animate, want, got)
			}
		}
	}
}

// S5, S6, S8, S2: with the animation on, the flow blocks of every page animate
// and a sequence diagram keeps its text; without it nothing animates, and the
// run after one with the animation is the same as before.
func TestDocsAnimateWikiPages(t *testing.T) {
	skipUnderRace(t)
	root := smallFixture(t)
	seq, err := os.ReadFile(filepath.Join("testdata", "docs", "ticket-sequence.json"))
	if err != nil {
		t.Fatal(err)
	}
	handChange(t, root, "demo", map[string]string{"seq.json": string(seq)})
	gen := func(opts ...DocsOption) DocsOutput {
		out, err := GenerateDocsWith(root, []string{"demo"}, SyntacticFinder, append(opts, WithoutLLM())...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	off, on, again := gen(), gen(WithAnimateWiki()), gen()
	for p, body := range off.Pages {
		if strings.Contains(body, "animate: true") || strings.Contains(body, "@-->") {
			t.Errorf("%s animates without the flag", p)
		}
		if body != again.Pages[p] {
			t.Errorf("%s differs after a run with the flag", p)
		}
	}
	for _, p := range []string{"generated/architecture.md", "generated/workflow.md"} {
		if !strings.Contains(on.Pages[p], "E1@{ animate: true }") {
			t.Errorf("%s has no animated flow with the flag", p)
		}
		if strings.Count(on.Pages[p], "```mermaid") != strings.Count(off.Pages[p], "```mermaid") {
			t.Errorf("%s: the flag changed the number of Mermaid blocks", p)
		}
	}
	seqPage := "generated/spec-demo.md"
	if !strings.Contains(off.Pages[seqPage], "sequenceDiagram") {
		t.Fatalf("%s has no sequence diagram", seqPage)
	}
	if on.Pages[seqPage] != off.Pages[seqPage] {
		t.Errorf("the flag changed a page that has only a sequence diagram")
	}
}

func mmFlow(label, nodeLabel string) (DocSpec, DocFlow) {
	spec := DocSpec{ID: "m", Nodes: []DocNode{{ID: "a", Label: nodeLabel}, {ID: "b", Label: "B"}}}
	flow := DocFlow{ID: "f", Steps: []DocStep{{From: "a", To: "b", Label: label}}}
	return spec, flow
}

// S8: backticks, parentheses, quotes and pipes never reach Mermaid as written.
func TestMermaidLabelEscapes(t *testing.T) {
	spec, flow := mmFlow("WHEN `docs/x.md` is read (hard bounce, \"complaint\") | done", "`docs/x.md` is read")
	out := RenderFlowMermaid(spec, flow)
	if strings.Contains(out, "`") {
		t.Errorf("a backtick is left:\n%s", out)
	}
	if strings.Contains(out, `["'`) == false && !strings.Contains(out, `["'docs/x.md' is read"]`) {
		t.Errorf("node label not escaped:\n%s", out)
	}
	if !strings.Contains(out, `-->|"1 WHEN 'docs/x.md' is read (hard bounce, 'complaint') / done"| b`) {
		t.Errorf("edge label with parentheses is not quoted:\n%s", out)
	}
}

// S10: a label with nothing to escape keeps its text, and its edge stays unquoted.
func TestMermaidPlainLabelsUnchanged(t *testing.T) {
	spec, flow := mmFlow("the reader opens a page", "plain label")
	out := RenderFlowMermaid(spec, flow)
	want := "flowchart LR\n  a[\"plain label\"]\n  b[\"B\"]\n  a -->|1 the reader opens a page| b\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

// S21: the sequence Mermaid, written by the same escape, loses its backticks
// and keeps plain text as it was.
func TestMermaidSharedCallers(t *testing.T) {
	spec := DocSpec{ID: "s", Participants: []DocParticipant{{ID: "u", Label: "User `x`"}, {ID: "v", Label: "Plain"}}, Messages: []DocMessage{{From: "u", To: "v", Label: "call `f` (now)"}, {From: "v", To: "u", Label: "ok", Reply: true}}}
	out := RenderSequenceMermaid(spec)
	if strings.Contains(out, "`") {
		t.Errorf("a backtick is left:\n%s", out)
	}
	if !strings.Contains(out, "participant v as Plain\n") || !strings.Contains(out, "v-->>u: ok\n") {
		t.Errorf("plain text changed:\n%s", out)
	}
	if got := mermaidText("plain (text)"); got != "plain (text)" {
		t.Errorf("mermaidText changed plain text: %q", got)
	}
}

// S9: a long text is cut at a word, and a backtick the cut leaves open goes too.
func TestBDDTruncWords(t *testing.T) {
	long := "WHEN the reader loads `architecture.html#code` from a link and goes on"
	got := truncWords(long, 40)
	if strings.Count(got, "`")%2 != 0 || !strings.HasSuffix(got, "…") {
		t.Errorf("half escape or no ellipsis: %q", got)
	}
	if got != "WHEN the reader loads…" {
		t.Errorf("got %q", got)
	}
	if got := truncWords("a short one", 40); got != "a short one" {
		t.Errorf("short text changed: %q", got)
	}
	if got := truncWords("alpha beta gamma delta", 12); got != "alpha beta…" {
		t.Errorf("not cut at a word: %q", got)
	}
	// a space early in the text is still a word boundary; a text with none is cut where it is
	if got := truncWords("ab "+strings.Repeat("x", 40), 20); got != "ab…" {
		t.Errorf("early space not used: %q", got)
	}
	if got := truncWords(strings.Repeat("x", 40), 20); got != strings.Repeat("x", 19)+"…" {
		t.Errorf("no-space text: %q", got)
	}
}
