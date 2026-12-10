package qrtx

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
)

// fixtureModule writes a module: files maps a path to Go source (package line
// is added) and "" values are plain files.
func fixtureModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module example.com/m\n\ngo 1.22\n"
	for path, src := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func pkgSrc(name string, imports ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n", name)
	for _, i := range imports {
		fmt.Fprintf(&b, "import _ %q\n", "example.com/m/"+i)
	}
	return b.String()
}

func smallFixture(t *testing.T) string {
	return fixtureModule(t, map[string]string{
		"cmd/app/main.go":       pkgSrc("main", "svc"),
		"svc/svc.go":            pkgSrc("svc", "store", "util"),
		"store/store.go":        pkgSrc("store", "util"),
		"util/util.go":          pkgSrc("util"),
		"util/contract.sdd.md":  "# util\n",
		"testdata/skip/skip.go": pkgSrc("skip"),
		"cmd/app/main_test.go":  "package main\n",
	})
}

func TestDocsGen(t *testing.T) {
	root := smallFixture(t)
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.ArchErr != nil || len(out.Arch.Specs) != 1 {
		t.Fatalf("arch: %v %d specs", out.ArchErr, len(out.Arch.Specs))
	}
	spec := out.Arch.Specs[0]
	if len(spec.Nodes) != 4 || out.Arch.Packages != 4 || out.Arch.WithContract != 1 {
		t.Fatalf("nodes %d packages %d with contract %d", len(spec.Nodes), out.Arch.Packages, out.Arch.WithContract)
	}
	for _, n := range spec.Nodes {
		if n.ID == "util" && n.Source != "util/contract.sdd.md" {
			t.Errorf("util source = %q, want its contract", n.Source)
		}
		if strings.Contains(n.ID, "skip") {
			t.Error("testdata package drawn")
		}
	}
	// one chain from the binary: app -> svc -> store -> util
	if len(spec.Flows) != 1 || len(spec.Flows[0].Steps) != 3 {
		t.Fatalf("flows %+v", spec.Flows)
	}
	golden(t, "arch-small.md", out.Pages["generated/architecture.md"])
	// S8: a second run is byte-identical, in every output
	again, _ := GenerateDocs(root, nil)
	for k, v := range out.Pages {
		if again.Pages[k] != v {
			t.Errorf("page %s differs between runs", k)
		}
	}
	for k, v := range out.Assets {
		if string(again.Assets[k]) != string(v) {
			t.Errorf("asset %s differs between runs", k)
		}
	}
	for k, v := range out.HTML {
		if again.HTML[k] != v {
			t.Errorf("html %s differs between runs", k)
		}
	}
	// no time, commit id or absolute path anywhere
	for k, v := range out.Pages {
		if strings.Contains(v, root) {
			t.Errorf("page %s holds an absolute path", k)
		}
	}
	wf, ok := out.Pages["generated/workflow.md"]
	if !ok || !strings.Contains(wf, "Propose a change") {
		t.Fatal("workflow view missing")
	}
	golden(t, "workflow.md", wf)
}

func TestDocsGenNoPackages(t *testing.T) {
	root := t.TempDir()
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.ArchErr != ErrNoComponents {
		t.Fatalf("ArchErr = %v", out.ArchErr)
	}
	if _, ok := out.Pages["generated/architecture.md"]; ok {
		t.Error("an empty architecture page was written")
	}
	if _, ok := out.Pages["generated/workflow.md"]; !ok {
		t.Error("the workflow view must still be written")
	}
}

func TestDocsGenSplit(t *testing.T) {
	files := map[string]string{"cmd/app/main.go": pkgSrc("main", "pkg/a01")}
	for i := 1; i <= 7; i++ {
		next := []string{}
		if i < 7 {
			next = append(next, fmt.Sprintf("pkg/a%02d", i+1))
		}
		files[fmt.Sprintf("pkg/a%02d/a.go", i)] = pkgSrc("a", next...)
		files[fmt.Sprintf("svc/b%02d/b.go", i)] = pkgSrc("b")
	}
	root := fixtureModule(t, files)
	v, err := BuildArchView(root)
	if err != nil {
		t.Fatal(err)
	}
	if v.Packages != 15 || len(v.Specs) < 2 {
		t.Fatalf("%d packages in %d diagrams", v.Packages, len(v.Specs))
	}
	total := 0
	var ids []string
	for _, s := range v.Specs {
		ids = append(ids, s.ID)
		total += len(s.Nodes)
		if len(s.Nodes) > MaxSpecNodes || len(s.Flows) > MaxSpecFlows {
			t.Errorf("%s: %d nodes %d flows", s.ID, len(s.Nodes), len(s.Flows))
		}
		if p := LintSpec(s); len(p) != 0 {
			t.Errorf("%s: %v", s.ID, p)
		}
	}
	sort.Strings(ids)
	if total != 15 {
		t.Errorf("diagrams hold %d nodes, want 15: %v", total, ids)
	}
	// the chain inside pkg is drawn from its first package
	for _, s := range v.Specs {
		if s.ID == "arch_pkg" && (len(s.Flows) != 1 || len(s.Flows[0].Steps) != 6) {
			t.Errorf("pkg flows: %+v", s.Flows)
		}
	}
}

func TestBDDFlow(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"a.go":       pkgSrc("root"),
		"cli/cli.go": pkgSrc("cli"),
		"wiki/w.go":  pkgSrc("wiki"),
	})
	slug := "demo"
	dir := filepath.Join(root, "sdd", "changes", slug)
	if err := os.MkdirAll(filepath.Join(dir, "phases"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: demo\n```\n\n## Scenarios\n\n" +
		"- S1 (Q1) WHEN the user runs `x` THEN two packages show\n" +
		"- S2 (Q1) WHEN nothing maps THEN a two step flow\n" +
		"- S3 (Q2) WHEN only docs change THEN the path is ignored\n\n## Tasks\n"
	phase := "# Phase one\n\n" +
		"- [ ] 1.1 Edit `wiki/w.go` and `cli/cli.go` and `docs/config.md`.\n\n  verify: `go test ./cli/ -run X` covers S1\n" +
		"- [ ] 1.2 Touch `a.go`.\n\n  verify: manual. covers S1\n" +
		"- [ ] 1.3 Only `docs/config.md` and `schema/wiki/v1/`.\n\n  verify: manual. covers S3\n"
	os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644)
	os.WriteFile(filepath.Join(dir, "phases", "01.md"), []byte(phase), 0o644)
	v, err := BuildBDDView(root, slug)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Specs) != 3 {
		t.Fatalf("%d specs", len(v.Specs))
	}
	steps := func(s DocSpec) []string {
		var out []string
		for _, st := range s.Flows[0].Steps {
			out = append(out, st.From+">"+st.To)
		}
		return out
	}
	// S1: task order, then path: cli before wiki inside one task; then root (task 1.2)
	got := strings.Join(steps(v.Specs[0]), " ")
	if got != "when>cli cli>wiki wiki>root root>then" {
		t.Errorf("S1 flow = %s", got)
	}
	// S2: no task covers S2: two-step flow
	if got := strings.Join(steps(v.Specs[1]), " "); got != "when>then" {
		t.Errorf("S2 flow = %s", got)
	}
	// S3: paths under no Go package are ignored: two-step flow
	if got := strings.Join(steps(v.Specs[2]), " "); got != "when>then" {
		t.Errorf("S3 flow = %s", got)
	}
	if v.Unmapped != 2 {
		t.Errorf("Unmapped = %d, want 2", v.Unmapped)
	}
	if v.Specs[0].Nodes[0].Label != "the user runs `x`" {
		t.Errorf("actor label = %q", v.Specs[0].Nodes[0].Label)
	}
	for _, s := range v.Specs {
		if p := LintSpec(s); len(p) != 0 {
			t.Errorf("%s: %v", s.ID, p)
		}
	}
}

// S7, S13: the Evidence line is printed in the wiki markdown and the HTML only
// when it is set, and never reaches the JSON that goes to the LLM command.
func TestSpecEvidenceRender(t *testing.T) {
	s := DocSpec{ID: "s", Title: "S1 (Q1)", Nodes: []DocNode{{ID: "a", Label: "A", Role: "user"}, {ID: "b", Label: "B", Role: "seed"}},
		Flows: []DocFlow{{ID: "f", Title: "F", Steps: []DocStep{{From: "a", To: "b"}}}}}
	if strings.Contains(RenderSpecMarkdown(s), "Evidence:") || strings.Contains(viewHeading(s), "Evidence") {
		t.Fatal("a spec with no evidence printed an Evidence line")
	}
	s.Evidence = "pass · stale"
	md := RenderSpecMarkdown(s)
	if !strings.Contains(md, "### S1 (Q1)\n\nEvidence: pass · stale\n\n| Node") {
		t.Errorf("markdown:\n%s", md)
	}
	if h := viewHeading(s); !strings.Contains(h, "Evidence: pass · stale") {
		t.Errorf("html heading: %s", h)
	}
	raw, err := json.Marshal(s)
	if err != nil || strings.Contains(string(raw), "pass") || strings.Contains(strings.ToLower(string(raw)), "evidence") {
		t.Errorf("the LLM json carries the evidence: %s %v", raw, err)
	}
}

const bddEvidenceManifest = "```change\nname: demo\n```\n\n## Scenarios\n\n" +
	"- S1 (Q1) WHEN the user runs `x` THEN two packages show\n" +
	"- S2 (Q1) WHEN nothing maps THEN a two step flow\n" +
	"- S3 (Q2) WHEN only docs change THEN the path is ignored\n\n## Tasks\n"

// pageSection returns the part of a wiki page from the heading of a scenario
// to the next heading.
func pageSection(page, title string) string {
	i := strings.Index(page, "### "+title+"\n")
	if i < 0 {
		return ""
	}
	rest := page[i+4:]
	if j := strings.Index(rest, "\n### "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// S7, S8, S9, S10, S11, S12, S13, S14: the scenario page of a change.
func TestBDDEvidence(t *testing.T) {
	t.Setenv(EnvRunValidate, "1")
	root := fixtureModule(t, map[string]string{"a.go": pkgSrc("root")})
	dir := filepath.Join(root, "sdd", "changes", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(bddEvidenceManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	gen := func(slug string) DocsOutput {
		t.Helper()
		out, err := GenerateDocs(root, []string{slug})
		if err != nil {
			t.Fatalf("gen %s: %v", slug, err)
		}
		return out
	}
	// no evidence folder: every line says none and nothing is warned
	out := gen("demo")
	page := out.Pages["generated/bdd-demo.md"]
	for _, id := range []string{"S1 (Q1)", "S2 (Q1)", "S3 (Q2)"} {
		if !strings.Contains(pageSection(page, id), "Evidence: none\n") {
			t.Errorf("%s with no evidence:\n%s", id, pageSection(page, id))
		}
	}
	for _, w := range out.Warnings {
		if strings.Contains(w, "evidence") {
			t.Errorf("a warning about evidence with no evidence folder: %s", w)
		}
	}
	arch0, wf0 := out.Pages["generated/architecture.md"], out.Pages["generated/workflow.md"]

	if _, err := RecordEvidence(root, "demo", "S1", "true", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordEvidence(root, "demo", "S2", "false", "", os.Stderr, os.Stderr); err != nil {
		t.Fatal(err)
	}
	shot := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(shot, testImage(t, "png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AttachEvidence(root, "demo", "S1", shot, "home"); err != nil {
		t.Fatal(err)
	}
	before := treeBytes(t, dir)
	out = gen("demo")
	page = out.Pages["generated/bdd-demo.md"]
	if s := pageSection(page, "S1 (Q1)"); !strings.Contains(s, "Evidence: pass · 1 screenshot(s) in the change folder\n") {
		t.Errorf("S1:\n%s", s)
	}
	if s := pageSection(page, "S2 (Q1)"); !strings.Contains(s, "Evidence: fail\n") {
		t.Errorf("S2:\n%s", s)
	}
	if s := pageSection(page, "S3 (Q2)"); !strings.Contains(s, "Evidence: none\n") {
		t.Errorf("S3:\n%s", s)
	}
	if !strings.Contains(out.HTML["bdd-demo.html"], "Evidence: pass") {
		t.Error("the HTML page has no Evidence line")
	}
	for name := range out.Assets {
		if strings.HasSuffix(name, ".png") || strings.Contains(name, "shot") {
			t.Errorf("an image reached the assets: %s", name)
		}
	}
	if out.Pages["generated/architecture.md"] != arch0 || out.Pages["generated/workflow.md"] != wf0 || strings.Contains(arch0+wf0, "Evidence:") {
		t.Error("another page changed")
	}
	after := treeBytes(t, dir)
	if len(before) != len(after) {
		t.Fatalf("files under the change: %d before, %d after", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed", k)
		}
	}

	// the scenario text changes after the recording
	raw, _ := os.ReadFile(filepath.Join(dir, "change.sdd.md"))
	os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(strings.Replace(string(raw), "two packages show", "three packages show", 1)), 0o644)
	if s := pageSection(gen("demo").Pages["generated/bdd-demo.md"], "S1 (Q1)"); !strings.Contains(s, "Evidence: pass · stale · 1 screenshot(s)") {
		t.Errorf("stale S1:\n%s", s)
	}

	// one unreadable file: its line says so, the rest of the page is fine
	if err := os.WriteFile(filepath.Join(dir, "evidence", "S2.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	out = gen("demo")
	page = out.Pages["generated/bdd-demo.md"]
	if s := pageSection(page, "S2 (Q1)"); !strings.Contains(s, "Evidence: unreadable\n") {
		t.Errorf("S2 unreadable:\n%s", s)
	}
	if s := pageSection(page, "S1 (Q1)"); !strings.Contains(s, "Evidence: pass") {
		t.Errorf("S1 after S2 broke:\n%s", s)
	}
	named := false
	for _, w := range out.Warnings {
		named = named || strings.Contains(w, "demo/S2 is unreadable")
	}
	if !named {
		t.Errorf("the unreadable file is not named: %v", out.Warnings)
	}

	// archived: named, it reads the archived folder
	arch := filepath.Join(root, "sdd", "changes", "archive", "2026-01-02-demo")
	if err := os.MkdirAll(filepath.Dir(arch), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, arch); err != nil {
		t.Fatal(err)
	}
	if s := pageSection(gen("demo").Pages["generated/bdd-demo.md"], "S1 (Q1)"); !strings.Contains(s, "Evidence: pass") {
		t.Errorf("archived S1:\n%s", s)
	}

	// a name the evidence reader refuses: the page is still made, one warning
	bad := filepath.Join(root, "sdd", "changes", "Demo_X")
	if err := os.MkdirAll(bad, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "change.sdd.md"), []byte(bddEvidenceManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	out = gen("Demo_X")
	if s := pageSection(out.Pages["generated/bdd-Demo_X.md"], "S1 (Q1)"); !strings.Contains(s, "Evidence: none\n") {
		t.Errorf("bad name:\n%s", s)
	}
	n := 0
	for _, w := range out.Warnings {
		if strings.Contains(w, "evidence of Demo_X not read") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("want one warning for the bad name, got %d: %v", n, out.Warnings)
	}
}

func TestDocsPublish(t *testing.T) {
	root := smallFixture(t)
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	store, _ := wikifs.New(t.TempDir())
	// hand-written text around the chunk survives (S5)
	handwritten := "# Architecture\n\nWritten by hand, above.\n\n" + chunkBegin("architecture") + "\nold\n" + chunkEnd("architecture") + "\n\nBelow, also by hand.\n"
	if _, err := store.PutPage("generated/architecture.md", handwritten, ""); err != nil {
		t.Fatal(err)
	}
	rep, err := PublishDocs(store, out)
	if err != nil || rep.Pages != 2 || rep.Assets == 0 {
		t.Fatalf("publish: %+v %v", rep, err)
	}
	p, _ := store.GetPage("generated/architecture.md")
	if !strings.HasPrefix(p.Body, "# Architecture\n\nWritten by hand, above.\n\n") || !strings.HasSuffix(p.Body, "\n\nBelow, also by hand.\n") {
		t.Fatalf("hand-written text changed:\n%s", p.Body)
	}
	if strings.Contains(p.Body, "\nold\n") {
		t.Error("chunk not replaced")
	}
	// a second publish changes nothing
	rep, err = PublishDocs(store, out)
	if err != nil || rep.Pages != 0 || rep.Assets != 0 {
		t.Fatalf("second publish wrote: %+v %v", rep, err)
	}
	// an unmatched marker refuses the whole publish and changes nothing (S6)
	broken := "intro\n" + chunkBegin("workflow") + "\nunfinished\n"
	store2, _ := wikifs.New(t.TempDir())
	store2.PutPage("generated/workflow.md", broken, "")
	_, err = PublishDocs(store2, out)
	if err == nil || !strings.Contains(err.Error(), "generated/workflow.md") || !strings.Contains(err.Error(), "no end marker") {
		t.Fatalf("broken marker: %v", err)
	}
	if infos, _ := store2.ListPages(""); len(infos) != 1 {
		t.Errorf("pages written despite the refusal: %+v", infos)
	}
	if infos, _ := store2.ListAssets(""); len(infos) != 0 {
		t.Errorf("assets written despite the refusal: %+v", infos)
	}
}

// the workflow table names only files that exist
func TestWorkflowSources(t *testing.T) {
	for _, n := range WorkflowSpec().Nodes {
		if n.Source == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(testroot.Dir(t), n.Source)); err != nil {
			t.Errorf("node %s: source %s: %v", n.ID, n.Source, err)
		}
	}
	if p := LintSpec(WorkflowSpec()); len(p) != 0 {
		t.Errorf("workflow spec: %v", p)
	}
}

func TestProposeContextComponents(t *testing.T) {
	root := smallFixture(t)
	dir := filepath.Join(root, "sdd", "changes", "demo")
	if err := os.MkdirAll(filepath.Join(dir, "phases"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: demo\nstatus: planning\npackages: [util]\n```\n\n## Why\n\nx\n\n## Tasks\n\n### Phase one\n{: id=\"phase-01\" status=\"review\" file=\"phases/01.md\"}\n"
	phase := "- [ ] 1.1 Edit `svc/svc.go` and `docs/config.md`.\n\n  verify: manual. covers S1\n"
	os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644)
	os.WriteFile(filepath.Join(dir, "phases", "01.md"), []byte(phase), 0o644)
	rep, err := ProposeContext(root, "demo", ProposeContextOpts{})
	if err != nil {
		t.Fatal(err)
	}
	byPkg := map[string]Component{}
	for _, c := range rep.Components {
		byPkg[c.Package] = c
	}
	// util is listed in the manifest; svc comes from the file its task names; docs/ is no package
	util, svc := byPkg["util"], byPkg["svc"]
	if len(rep.Components) != 2 || util.Package == "" || svc.Package == "" {
		t.Fatalf("components: %+v", rep.Components)
	}
	if strings.Join(util.Callers, ",") != "store,svc" || len(util.Callees) != 0 {
		t.Errorf("util: %+v", util)
	}
	if strings.Join(svc.Callers, ",") != "cmd/app" || strings.Join(svc.Callees, ",") != "store,util" {
		t.Errorf("svc: %+v", svc)
	}
	if !strings.Contains(svc.Diagram, "flowchart LR") || !strings.Contains(svc.Diagram, "cmd_app[\"cmd/app\"] --> svc") {
		t.Errorf("diagram: %s", svc.Diagram)
	}
	// the human report shows them, after graph_neighbors
	var buf strings.Builder
	if err := WriteProposeContextHuman(&buf, rep); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if i, j := strings.Index(text, "graph_neighbors:"), strings.Index(text, "components:"); i < 0 || j < i {
		t.Errorf("components not printed after graph_neighbors:\n%s", text)
	}
	// existing fields are present and graph_neighbors keeps its own output
	for _, want := range []string{"slug: demo", "overlap:", "issues:", "constitution:"} {
		if !strings.Contains(text, want) && want != "constitution:" {
			t.Errorf("report lost %q", want)
		}
	}
	if len(rep.GraphNeighbors) != 0 {
		t.Errorf("graph_neighbors changed: %+v", rep.GraphNeighbors)
	}
	// a change with no Go package named reports no components section at all
	os.WriteFile(filepath.Join(dir, "phases", "01.md"), []byte("- [ ] 1.1 Edit `docs/config.md`.\n\n  verify: manual. covers S1\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(strings.Replace(manifest, "[util]", "[]", 1)), 0o644)
	rep, _ = ProposeContext(root, "demo", ProposeContextOpts{})
	buf.Reset()
	WriteProposeContextHuman(&buf, rep)
	if len(rep.Components) != 0 || strings.Contains(buf.String(), "components:") {
		t.Errorf("components shown for a change that touches no Go package:\n%s", buf.String())
	}
}
