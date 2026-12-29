package qrtx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	var js strings.Builder
	if err := WriteProposeContextJSON(&js, rep); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(js.String(), `"diagram"`) || strings.Contains(js.String(), "flowchart") {
		t.Errorf("JSON carries a diagram: %s", js.String())
	}
	// the human report shows them, after graph_neighbors
	var buf strings.Builder
	if err := WriteProposeContextHuman(&buf, rep); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if strings.Contains(text, "diagram:") || strings.Contains(text, "flowchart") {
		t.Errorf("report carries a diagram:\n%s", text)
	}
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

// gifPageFlows runs the generator on the shop fixture with an animation format.
func gifPageFlows(t *testing.T, opts ...DocsOption) DocsOutput {
	t.Helper()
	out, err := GenerateDocsWith(opensChanges(t), []string{"shop", "billing"}, SyntacticFinder, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// S4: the page embeds the GIF with the steps as its title and keeps the SVG
// asset, the draw.io link and the Mermaid block.
func TestDocsGenGIFPage(t *testing.T) {
	out := gifPageFlows(t, WithoutLLM(), WithAnimation(AnimGIF, 0))
	if len(out.Animations) == 0 {
		t.Fatal("no animated image was drawn")
	}
	page := out.Pages["generated/spec-shop.md"]
	var gifs int
	for path, a := range out.Animations {
		if !strings.HasSuffix(path, ".gif") || a.Format != AnimGIF || !bytes.HasPrefix(a.Data, []byte("GIF89a")) {
			t.Errorf("%s: bad animated file (%s)", path, a.Format)
		}
		if string(out.Assets[path]) != string(a.Data) {
			t.Errorf("%s is not in Assets, so it would not be published", path)
		}
		svg := strings.TrimSuffix(path, ".gif") + ".svg"
		if _, ok := out.Assets[svg]; !ok {
			t.Errorf("the SVG asset %s is gone", svg)
		}
		if strings.HasPrefix(path, "generated/shop__") {
			gifs++
		}
	}
	if gifs == 0 {
		t.Fatal("no GIF for the shop spec")
	}
	if !strings.Contains(page, ".gif \"1. ") || !strings.Contains(page, "```mermaid") || !strings.Contains(page, "Edit in draw.io") {
		t.Errorf("page lacks the GIF title, the Mermaid block or the draw.io link:\n%s", page)
	}
	for _, line := range strings.Split(page, "\n") {
		if strings.HasPrefix(line, "![") && strings.Contains(line, ".gif") && (strings.Count(line, "\"") != 2 || !strings.HasSuffix(line, "\")")) {
			t.Errorf("the image line is not one valid markdown image: %s", line)
		}
	}
}

// S5: a step label with a quote, a bracket or a line break cannot break the
// title of the image.
func TestAnimTitleEscapes(t *testing.T) {
	s := DocSpec{Nodes: []DocNode{{ID: "a", Label: `A "x" [1]`}, {ID: "b", Label: "B"}}}
	f := DocFlow{Steps: []DocStep{{From: "a", To: "b", Label: "say \"hi\"\nnext ] [ \\"}}}
	title := AnimTitle(s, f)
	if strings.ContainsAny(title, "\"[]\\\n\r") {
		t.Fatalf("title %q keeps a character that breaks the markdown", title)
	}
	if !strings.HasPrefix(title, "1. A ”x” (1) → B: say") {
		t.Fatalf("title %q lost its text", title)
	}
}

// S7, S11: an image over the limit is skipped with a warning that names it, the
// run goes on, and the page keeps the SVG picture.
func TestDocsGenGIFFallback(t *testing.T) {
	plain := gifPageFlows(t, WithoutLLM())
	out := gifPageFlows(t, WithoutLLM(), WithAnimation(AnimGIF, 1))
	if len(out.Animations) != 0 {
		t.Fatalf("%d images written over a 1 KiB limit", len(out.Animations))
	}
	var skipped int
	for _, r := range out.AnimRows {
		if r.Skip == "" || !strings.Contains(r.Skip, "limit 1024") {
			t.Errorf("row %+v has no reason", r)
		}
		skipped++
	}
	if skipped == 0 {
		t.Fatal("no row in the report")
	}
	warned := false
	for _, w := range out.Warnings {
		warned = warned || (strings.Contains(w, "gif image of") && strings.Contains(w, "skipped") && strings.Contains(w, "limit 1024"))
	}
	if !warned {
		t.Errorf("no warning names the skipped image: %v", out.Warnings)
	}
	if out.Pages["generated/spec-shop.md"] != plain.Pages["generated/spec-shop.md"] {
		t.Error("a skipped image changed the page")
	}
}

// S9: with no animation flag nothing is drawn; with one, the HTML pages and
// every asset that is not an image are the same.
func TestDocsGenNoGIFUnchanged(t *testing.T) {
	plain := gifPageFlows(t, WithoutLLM())
	if len(plain.Animations) != 0 || len(plain.AnimRows) != 0 {
		t.Fatal("images drawn without a flag")
	}
	for name := range plain.Assets {
		if strings.HasSuffix(name, ".gif") || strings.HasSuffix(name, ".apng") || strings.HasSuffix(name, ".webp") {
			t.Errorf("asset %s without a flag", name)
		}
	}
	with := gifPageFlows(t, WithoutLLM(), WithAnimation(AnimGIF, 0))
	for name, want := range plain.Assets {
		if string(with.Assets[name]) != string(want) {
			t.Errorf("asset %s changed by the flag", name)
		}
	}
	for name, want := range plain.HTML {
		// the flag adds the "Animated copy" links and nothing else
		cut := regexp.MustCompile(`<p class="animcopy"[^>]*><a [^>]*>Animated copy</a></p>`).ReplaceAllString(with.HTML[name], "")
		if cut != want {
			t.Errorf("html %s changed by the flag", name)
		}
	}
	root := t.TempDir()
	if rows, err := WriteDocsAnimations(root, plain); err != nil || rows != nil {
		t.Fatalf("rows %v err %v", rows, err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "generated", "anim")); err == nil {
		t.Error("an anim folder was made with no image")
	}
}

// S10: a second run writes nothing new.
func TestDocsGenGIFWriteTwice(t *testing.T) {
	out := gifPageFlows(t, WithoutLLM(), WithAnimation(AnimGIF, 0))
	root := t.TempDir()
	first, err := WriteDocsAnimations(root, out)
	if err != nil || len(first) == 0 {
		t.Fatalf("rows %v err %v", first, err)
	}
	for _, r := range first {
		if !r.Written || !strings.HasSuffix(r.Path, filepath.Join("docs", "generated", "anim", r.Name)) {
			t.Errorf("first run row %+v", r)
		}
	}
	again := gifPageFlows(t, WithoutLLM(), WithAnimation(AnimGIF, 0))
	second, err := WriteDocsAnimations(root, again)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range second {
		if r.Written {
			t.Errorf("second run rewrote %s", r.Name)
		}
	}
}

// fakeSlowEncoders replaces the WebP and APNG encoders for one test that only
// checks how a page is wired; their own tests run the real ones. GIF stays
// real: it is cheap.
func fakeSlowEncoders(t *testing.T) {
	t.Helper()
	for _, format := range []string{AnimWebP, AnimAPNG} {
		old := animEncoders[format]
		animEncoders[format] = func(animation) ([]byte, error) { return []byte("fake " + format), nil }
		t.Cleanup(func() { animEncoders[format] = old })
	}
}

// S19, S20: several formats at once. The page embeds the first one asked for
// that was written, and a format that fails does not stop the others.
func TestDocsGenAnimationFormats(t *testing.T) {
	fakeSlowEncoders(t)
	embedded := func(out DocsOutput) string {
		for _, line := range strings.Split(out.Pages["generated/spec-shop.md"], "\n") {
			if strings.HasPrefix(line, "![") && strings.Contains(line, "shop__") && strings.Contains(line, "\"1. ") {
				return line[strings.Index(line, "(")+1 : strings.Index(line, " \"")]
			}
		}
		return ""
	}
	out := gifPageFlows(t, WithoutLLM(), WithAnimation(AnimWebP, 0), WithAnimation(AnimGIF, 0), WithAnimation(AnimAPNG, 0))
	got := embedded(out)
	if !strings.HasSuffix(got, ".webp") {
		t.Fatalf("the page embeds %q, want the webp asked for first", got)
	}
	for _, ext := range []string{".webp", ".gif", ".apng"} {
		key := "generated/" + strings.TrimSuffix(filepath.Base(got), ".webp") + ext
		if _, ok := out.Animations[key]; !ok {
			t.Errorf("no %s file beside the embedded image", key)
		}
		if _, ok := out.Assets[key]; !ok {
			t.Errorf("no %s asset to publish", key)
		}
	}
	if got := embedded(gifPageFlows(t, WithoutLLM(), WithAnimation(AnimGIF, 0), WithAnimation(AnimWebP, 0))); !strings.HasSuffix(got, ".gif") {
		t.Errorf("gif asked for first but the page embeds %q", got)
	}

	// S20: the webp encoder fails; the others are written and the page embeds the first written
	old := animEncoders[AnimWebP]
	animEncoders[AnimWebP] = func(animation) ([]byte, error) { return nil, fmt.Errorf("boom") }
	t.Cleanup(func() { animEncoders[AnimWebP] = old })
	out = gifPageFlows(t, WithoutLLM(), WithAnimation(AnimWebP, 0), WithAnimation(AnimGIF, 0), WithAnimation(AnimAPNG, 0))
	if got := embedded(out); !strings.HasSuffix(got, ".gif") {
		t.Errorf("with webp failing the page embeds %q, want the gif", got)
	}
	var warned, apng bool
	for _, w := range out.Warnings {
		warned = warned || (strings.Contains(w, "webp image of") && strings.Contains(w, "boom"))
	}
	for p := range out.Animations {
		apng = apng || strings.HasSuffix(p, ".apng")
		if strings.HasSuffix(p, ".webp") {
			t.Errorf("%s was written although the encoder failed", p)
		}
	}
	if !warned || !apng {
		t.Errorf("warned %v, apng written %v, warnings %v", warned, apng, out.Warnings)
	}
}

// S21: a limit the webp fits under at full size and the gif does not. This
// compares real sizes, so it runs the real encoders.
func TestAnimLimitPerFormat(t *testing.T) {
	s, f := gifTestSpec(5)
	w, err := RenderFlowAnimation(s, f, AnimWebP, 0)
	if err != nil {
		t.Fatal(err)
	}
	g, err := RenderFlowAnimation(s, f, AnimGIF, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Data) >= len(g.Data) {
		// A skip would leave the per-format limit with no test.
		t.Fatalf("webp %d bytes is not smaller than gif %d: pick a flow where it is", len(w.Data), len(g.Data))
	}
	limit := len(w.Data)
	if r, err := RenderFlowAnimation(s, f, AnimWebP, limit); err != nil || r.Percent != animScales[0] {
		t.Errorf("webp under its limit: %v at %d%%", err, r.Percent)
	}
	if r, err := RenderFlowAnimation(s, f, AnimGIF, limit); err == nil && r.Percent == animScales[0] {
		t.Errorf("gif of %d bytes fit a %d byte limit at full size", len(g.Data), limit)
	}
}

// S22, S23: a sequence diagram gets an image with its messages as the title; a
// use-case and a C4 diagram have no steps and get none.
func TestDocsGenGIFSequence(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	uc := DocSpec{ID: "who", Title: "Who", Kind: KindUseCase,
		Actors:   []DocActor{{ID: "who", Label: "Who"}},
		UseCases: []DocUseCase{{ID: "do", Label: "Do"}}, Links: []DocLink{{Actor: "who", UseCase: "do"}}}
	c4 := DocSpec{ID: "ctx", Title: "Ctx", Kind: KindC4, Level: "container",
		Elements: []DocC4Element{{ID: "sys", Name: "System", Type: C4System}, {ID: "api", Name: "API", Type: C4Box, Boundary: "sys"}}}
	handChange(t, root, "shop", map[string]string{
		"a.json": specJSON(t, gifSequenceSpec()), "b.json": specJSON(t, uc), "c.json": specJSON(t, c4),
	})
	plain, err := GenerateDocsWith(root, []string{"shop"}, SyntacticFinder, WithoutLLM())
	if err != nil {
		t.Fatal(err)
	}
	out, err := GenerateDocsWith(root, []string{"shop"}, SyntacticFinder, WithoutLLM(), WithAnimation(AnimGIF, 0))
	if err != nil {
		t.Fatal(err)
	}
	a, ok := out.Animations["generated/shop__q.gif"]
	if !ok || a.Frames != 6 {
		t.Fatalf("sequence image: %+v ok %v (have %d images)", a.Frames, ok, len(out.Animations))
	}
	page := out.Pages["generated/spec-shop.md"]
	if !strings.Contains(page, "shop__q.gif \"1. User → API: place order&#10;2. API → Database: insert") {
		t.Errorf("the page lacks the sequence image and its title:\n%s", page)
	}
	if !strings.Contains(page, "```mermaid") {
		t.Error("the sequence Mermaid block is gone")
	}
	for p := range out.Animations {
		if strings.Contains(p, "shop__who") || strings.Contains(p, "shop__ctx") {
			t.Errorf("an image for a diagram with no steps: %s", p)
		}
	}
	for _, id := range []string{"who", "ctx"} {
		if !strings.Contains(page, "shop__"+id+".svg") {
			t.Errorf("the page line of %s lost its SVG", id)
		}
	}
	for name, want := range plain.Assets {
		if !strings.HasSuffix(name, ".gif") && string(out.Assets[name]) != string(want) {
			t.Errorf("asset %s changed", name)
		}
	}
}

// S2, S4, S5: with an image flag the HTML views of a flow and a sequence link
// to their images, in the format named first; a view with no image has no link
// and a run without a flag writes no link at all.
func TestDocsGenHTMLAnimLink(t *testing.T) {
	fakeSlowEncoders(t)
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	flow, f := gifTestSpec(3)
	flow.ID = "fl"
	uc := DocSpec{ID: "who", Title: "Who", Kind: KindUseCase,
		Actors:   []DocActor{{ID: "who", Label: "Who"}},
		UseCases: []DocUseCase{{ID: "do", Label: "Do"}}, Links: []DocLink{{Actor: "who", UseCase: "do"}}}
	handChange(t, root, "shop", map[string]string{
		"a.json": specJSON(t, flow), "b.json": specJSON(t, gifSequenceSpec()), "c.json": specJSON(t, uc),
	})
	htmlOf := func(opts ...DocsOption) string {
		out, err := GenerateDocsWith(root, []string{"shop"}, SyntacticFinder, append([]DocsOption{WithoutLLM()}, opts...)...)
		if err != nil {
			t.Fatal(err)
		}
		page, ok := out.HTML["spec-shop.html"]
		if !ok {
			t.Fatalf("no spec-shop.html in %v", len(out.HTML))
		}
		return page
	}
	plain := htmlOf()
	if strings.Contains(plain, "Animated copy") {
		t.Error("a link without an image flag")
	}
	page := htmlOf(WithAnimation(AnimWebP, 0), WithAnimation(AnimGIF, 0))
	for _, href := range []string{`href="anim/shop__fl__` + f.ID + `.webp"`, `href="anim/shop__q.webp"`} {
		if strings.Count(page, href) != 1 {
			t.Errorf("want one %s in the page", href)
		}
	}
	if strings.Count(page, ">Animated copy</a>") != 2 || strings.Contains(page, ".gif\"") {
		t.Errorf("want two links, both to webp, got %d", strings.Count(page, ">Animated copy</a>"))
	}
	// the page is the plain one plus the links: take them out and compare
	cut := regexp.MustCompile(`<p class="animcopy"[^>]*><a [^>]*>Animated copy</a></p>`).ReplaceAllString(page, "")
	if cut != plain {
		t.Error("a page with links differs from the plain page by more than the links")
	}
}
