package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// S1, S4, S8: every box of the workflow that opens something names a diagram of
// WorkflowSpecs, the three diagrams exist and lint, and their sources exist.
// Generated specs never go through ResolveOpens, so this is the only check.
func TestWorkflowDrilldown(t *testing.T) {
	specs := WorkflowSpecs()
	ids := map[string]bool{}
	for _, s := range specs {
		if ids[s.ID] {
			t.Errorf("diagram id %q is used twice", s.ID)
		}
		ids[s.ID] = true
	}
	for _, want := range []string{"workflow", "propose_steps", "apply_steps", "archive_steps"} {
		if !ids[want] {
			t.Errorf("no diagram %q", want)
		}
	}
	opened := map[string]string{}
	for _, s := range specs {
		if p := LintSpec(s); len(p) != 0 {
			t.Errorf("%s: %v", s.ID, p)
		}
		if len(s.Nodes) > MaxSpecNodes || len(s.Flows) > MaxSpecFlows {
			t.Errorf("%s has %d nodes and %d flows", s.ID, len(s.Nodes), len(s.Flows))
		}
		for _, n := range s.Nodes {
			if n.Opens != "" {
				opened[n.ID] = n.Opens
				if !ids[n.Opens] {
					t.Errorf("%s: box %s opens %q, which is not in WorkflowSpecs", s.ID, n.ID, n.Opens)
				}
			}
			if n.Source == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join(testroot.Dir(t), n.Source)); err != nil {
				t.Errorf("%s: node %s: source %s: %v", s.ID, n.ID, n.Source, err)
			}
		}
	}
	if opened["propose"] != "propose_steps" || opened["apply"] != "apply_steps" || opened["archive"] != "archive_steps" {
		t.Errorf("the skill boxes open %v", opened)
	}
}

// S2, S3, S7, S9: the page links the boxes, lists them in the wiki, and is the
// same twice; the flows that were there keep their wiki text.
func TestDocsGenWorkflowPage(t *testing.T) {
	root := smallFixture(t)
	a, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := GenerateDocs(root, nil)
	page := a.HTML["workflow.html"]
	for _, want := range []string{
		`&#34;propose&#34;:&#34;v-propose_steps-propose&#34;`,
		`&#34;apply&#34;:&#34;v-apply_steps-apply&#34;`,
		`&#34;archive&#34;:&#34;v-archive_steps-archive&#34;`,
		`id="crumbs"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("workflow.html lacks %q", want)
		}
	}
	md := a.Pages["generated/workflow.md"]
	for _, want := range []string{
		"- /sdd-propose opens [Propose: the commands](generated/workflow.md#propose-the-commands)",
		"### Propose: the commands",
		"### Apply: the commands",
		"### Archive: the commands",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("workflow page lacks %q", want)
		}
	}
	if page != b.HTML["workflow.html"] || md != b.Pages["generated/workflow.md"] {
		t.Error("two runs differ")
	}
	for _, name := range []string{"propose_steps__propose", "apply_steps__apply", "archive_steps__archive"} {
		if _, ok := a.Assets["generated/"+name+".svg"]; !ok {
			t.Errorf("no asset %s", name)
		}
	}
}
