package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const previewFlowJSON = `{"id":"flow","title":"Flow","nodes":[{"id":"a","label":"A","role":"user"},{"id":"b","label":"B","role":"compute"}],"flows":[{"id":"go","title":"Go","steps":[{"from":"a","to":"b","label":"x"}]}]}`

func previewOutput(t *testing.T) (DocsOutput, string) {
	t.Helper()
	root := smallFixture(t)
	seq, err := os.ReadFile(filepath.Join("testdata", "docs", "ticket-sequence.json"))
	if err != nil {
		t.Fatal(err)
	}
	handChange(t, root, "a", map[string]string{"flow.json": previewFlowJSON, "seq.json": string(seq)})
	handChange(t, root, "b", map[string]string{"flow.json": previewFlowJSON})
	out, err := GenerateDocsWith(root, []string{"a", "b"}, SyntacticFinder, WithoutLLM())
	if err != nil {
		t.Fatal(err)
	}
	return out, root
}

// S2, S3: the index lists the pages with their spec ids, and a page printed in
// full is the page `GenerateDocs` writes.
func TestDocsPreviewIndexAndPage(t *testing.T) {
	out, root := previewOutput(t)
	byPage := map[string]PreviewEntry{}
	for _, e := range PreviewIndex(out) {
		byPage[e.Page] = e
	}
	for _, want := range []string{"architecture", "workflow", "spec-a", "spec-b"} {
		if e, ok := byPage[want]; !ok || e.Size == 0 || len(e.SpecIDs) == 0 {
			t.Errorf("page %s: %+v", want, e)
		}
	}
	if ids := strings.Join(byPage["spec-a"].SpecIDs, ","); ids != "flow,ticket_sequence" && !strings.HasPrefix(ids, "flow,") {
		t.Errorf("spec-a ids %q", ids)
	}
	full, err := PreviewPage(out, "workflow", true)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := GenerateDocsWith(root, []string{"a", "b"}, SyntacticFinder, WithoutLLM())
	if err != nil {
		t.Fatal(err)
	}
	if full != ref.Pages["generated/workflow.md"] {
		t.Error("the page printed in full differs from the page docs gen builds")
	}
	if _, err := PreviewPage(out, "nope", false); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Errorf("unknown page error %v", err)
	}
}

// S4: a Mermaid block over 40 lines is cut, with a note that says how many
// lines were left out; a shorter block and the text around it are kept.
func TestDocsPreviewCapsMermaidBlocks(t *testing.T) {
	var long strings.Builder
	for i := 0; i < 55; i++ {
		long.WriteString("  a --> b\n")
	}
	md := "intro\n\n```mermaid\nflowchart LR\n" + long.String() + "```\n\n```mermaid\nflowchart LR\n  a --> b\n```\n\nafter\n"
	got := capMermaidBlocks(md, MaxPreviewBlockLines)
	if !strings.Contains(got, "... 16 more Mermaid lines left out; pass --full to print them\n```\n") {
		t.Errorf("no cut note:\n%s", got)
	}
	// the 40 kept lines of the long block are `flowchart LR` and 39 edges
	if strings.Count(got, "  a --> b\n") != 39+1 {
		t.Errorf("block lines kept: %d", strings.Count(got, "  a --> b\n"))
	}
	if !strings.HasPrefix(got, "intro\n") || !strings.HasSuffix(got, "after\n") {
		t.Errorf("text around the blocks changed:\n%s", got)
	}
	if capMermaidBlocks("```mermaid\nflowchart LR\n  a --> b\n```\n", 40) != "```mermaid\nflowchart LR\n  a --> b\n```\n" {
		t.Error("a short block changed")
	}
}

// S5, S6: a diagram is found by id, an id on two pages is ambiguous and the
// page-qualified form picks one; the Mermaid is the renderer's own.
func TestDocsPreviewFindDiagram(t *testing.T) {
	out, _ := previewOutput(t)
	page, spec, err := FindDiagram(out, "propose_steps")
	if err != nil || page != "workflow" {
		t.Fatalf("propose_steps: %q %v", page, err)
	}
	if got := DiagramMermaid(spec); !strings.Contains(got, RenderFlowMermaid(spec, spec.Flows[0])) {
		t.Errorf("diagram text lacks the flow Mermaid:\n%s", got)
	}
	if _, _, err := FindDiagram(out, "flow"); err == nil || !strings.Contains(err.Error(), "spec-a/flow") || !strings.Contains(err.Error(), "spec-b/flow") {
		t.Errorf("ambiguous id error %v", err)
	}
	if page, _, err := FindDiagram(out, "spec-a/flow"); err != nil || page != "spec-a" {
		t.Errorf("spec-a/flow: %q %v", page, err)
	}
	if _, _, err := FindDiagram(out, "nope"); err == nil || !strings.Contains(err.Error(), "workflow/workflow") {
		t.Errorf("unknown id error %v", err)
	}
}

// S7: a sequence spec prints its sequence diagram, and a use case or C4 spec
// says it has no Mermaid.
func TestDocsPreviewDiagramKinds(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "docs", "ticket-sequence.json"))
	if err != nil {
		t.Fatal(err)
	}
	seq, err := ParseSpec(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := DiagramMermaid(seq); !strings.Contains(got, "sequenceDiagram") {
		t.Errorf("sequence text:\n%s", got)
	}
	if got := DiagramMermaid(DocSpec{ID: "u", Title: "U", Kind: KindUseCase}); !strings.Contains(got, "no Mermaid") {
		t.Errorf("use case text:\n%s", got)
	}
}
