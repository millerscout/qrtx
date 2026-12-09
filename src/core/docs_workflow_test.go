package qrtx

import (
	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
	"os"
	"path/filepath"
	"regexp"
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

// S9: the archive flow says what skills/sdd-archive/SKILL.md says: archive
// comments or closes the issue, moves it to In Review when
// tracker.review_status is set, and `tracker land` completes it after the merge.
func TestWorkflowArchiveMatchesSkill(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(testroot.Dir(t), "src/core/skills/sdd-archive/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	skill := string(raw)
	for _, want := range []string{"tracker.review_status", "qrtx tracker land", "qrtx tracker outbox", "qrtx change run-validate", "qrtx constitution show"} {
		if !strings.Contains(skill, want) {
			t.Fatalf("the skill no longer says %q; update this test and the workflow together", want)
		}
	}
	var closeFlow, archiveFlow string
	labels := map[string]string{}
	specs := WorkflowSpecs()
	for _, s := range specs {
		for _, n := range s.Nodes {
			labels[s.ID+"/"+n.ID] = n.Label
		}
		for _, f := range s.Flows {
			var b strings.Builder
			for _, st := range f.Steps {
				b.WriteString(st.From + ">" + st.To + ": " + st.Label + "\n")
			}
			if s.ID == "workflow" && f.ID == "close" {
				closeFlow = b.String()
			}
			if s.ID == "workflow" && f.ID == "archive" {
				archiveFlow = b.String()
			}
		}
	}
	for _, want := range []string{"archive>tracker", "In Review", "tracker.review_status", "tracker>land", "after the merge"} {
		if !strings.Contains(closeFlow, want) {
			t.Errorf("the close flow lacks %q:\n%s", want, closeFlow)
		}
	}
	if strings.Contains(archiveFlow, "wiki>tracker") || strings.Contains(archiveFlow, "closed and commented") {
		t.Errorf("the archive flow still has the wiki closing the issue:\n%s", archiveFlow)
	}
	for _, want := range []string{"archive_steps/validate", "archive_steps/constitution", "archive_steps/outbox", "archive_steps/land"} {
		if labels[want] == "" {
			t.Errorf("the archive commands diagram has no box %s", want)
		}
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
		"- /sdd-propose opens [Propose: the commands](workflow.md#propose-the-commands)",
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

// S7: every relative link of the generated pages lands on a file the fs wiki
// holds and, for a page link, on a heading of that page; no heading of the
// workflow page repeats.
func TestWorkflowLinksResolve(t *testing.T) {
	out, err := GenerateDocs(smallFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	wikiRoot := t.TempDir()
	store, err := wikifs.New(wikiRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PublishDocs(store, out); err != nil {
		t.Fatal(err)
	}
	linkRE := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	checked := 0
	for _, name := range []string{"architecture", "workflow"} {
		page := filepath.Join(wikiRoot, "pages", "generated", name+".md")
		raw, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		seen := map[string]int{}
		for _, line := range strings.Split(body, "\n") {
			if h := strings.TrimLeft(line, "#"); h != line && strings.HasPrefix(h, " ") {
				seen[strings.TrimSpace(h)]++
			}
		}
		for h, n := range seen {
			if n > 1 {
				t.Errorf("%s: the heading %q appears %d times", name, h, n)
			}
		}
		for _, m := range linkRE.FindAllStringSubmatch(body, -1) {
			target, anchor, _ := strings.Cut(m[1], "#")
			full := filepath.Join(filepath.Dir(page), filepath.FromSlash(target))
			data, err := os.ReadFile(full)
			if err != nil {
				t.Errorf("%s: link %q does not resolve: %v", name, m[1], err)
				continue
			}
			checked++
			if anchor != "" && !headingAnchors(string(data))[anchor] {
				t.Errorf("%s: link %q lands on no heading of %s", name, m[1], target)
			}
		}
	}
	if checked < 10 {
		t.Errorf("only %d links were checked", checked)
	}
}

// S8: a Source names a file of the repository the page is written for: a skill
// at .claude/skills, nothing for a file of qrtx's own code.
func TestWorkflowSourcesInRepo(t *testing.T) {
	root := treeOf(t, map[string]string{
		"go.mod":                              modFile("x.io/one"),
		"main.go":                             "package main\n",
		".claude/skills/sdd-propose/SKILL.md": "---\nname: sdd-propose\n---\n",
	})
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	src := map[string]string{}
	for _, n := range out.ViewSpecs["workflow"][0].Nodes {
		src[n.ID] = n.Source
	}
	if src["propose"] != ".claude/skills/sdd-propose/SKILL.md" {
		t.Errorf("the propose skill source is %q", src["propose"])
	}
	for _, id := range []string{"apply", "archive", "plan", "finish", "wiki"} {
		if src[id] != "" {
			t.Errorf("node %s names %q, which is not in the repository", id, src[id])
		}
	}
	for v, specs := range out.ViewSpecs {
		for _, s := range specs {
			for _, n := range s.Nodes {
				if v == "workflow" || strings.HasSuffix(v, "_steps") {
					if n.Source != "" {
						if _, err := os.Stat(filepath.Join(root, n.Source)); err != nil {
							t.Errorf("%s/%s: source %s: %v", v, n.ID, n.Source, err)
						}
					}
				}
			}
		}
	}
}
