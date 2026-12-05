package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// handChange writes a change folder holding the given diagrams (file name to JSON).
func handChange(t *testing.T, root, slug string, diagrams map[string]string) {
	t.Helper()
	dir := filepath.Join(root, "sdd", "changes", slug)
	if err := os.MkdirAll(filepath.Join(dir, "diagrams"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: " + slug + "\nstatus: planning\npackages: []\n```\n"
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range diagrams {
		if err := os.WriteFile(filepath.Join(dir, "diagrams", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func specJSON(t *testing.T, s DocSpec) string {
	t.Helper()
	raw, err := MarshalSpec(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func handSpec(id string, nodes int) DocSpec {
	s := bigSpec(nodes)
	s.ID = id
	return s
}

func TestDocsGenHandSpecs(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	handChange(t, root, "a", map[string]string{
		"b.json": specJSON(t, handSpec("pipeline", 30)),
		"a.json": specJSON(t, handSpec("overview", 5)),
	})
	handChange(t, root, "b", map[string]string{"x.json": specJSON(t, handSpec("pipeline", 3))})
	out, err := GenerateDocs(root, []string{"b", "a"})
	if err != nil {
		t.Fatal(err)
	}
	page := out.HTML["spec-a.html"]
	if page == "" || out.HTML["spec-b.html"] == "" {
		t.Fatalf("local pages: %v", keys(out.HTML))
	}
	if strings.Index(page, "v-overview-main") > strings.Index(page, "v-pipeline-main") {
		t.Error("a.json must be listed before b.json")
	}
	for _, asset := range []string{
		"generated/a__pipeline__main.svg", "generated/b__pipeline__main.svg",
		"generated/a__overview__main.svg", "generated/a__pipeline.drawio", "generated/b__pipeline.drawio",
	} {
		if _, ok := out.Assets[asset]; !ok {
			t.Errorf("missing asset %s", asset)
		}
	}
	if string(out.Assets["generated/a__pipeline__main.svg"]) == string(out.Assets["generated/b__pipeline__main.svg"]) {
		t.Error("the two pipeline diagrams should differ")
	}
	if !strings.Contains(out.Pages["generated/spec-a.md"], "assets/generated/a__pipeline__main.svg") {
		t.Error("wiki page does not embed the svg")
	}
	again, err := GenerateDocs(root, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range out.HTML {
		if again.HTML[name] != body {
			t.Errorf("%s differs between runs", name)
		}
	}
	for name, body := range out.Assets {
		if string(again.Assets[name]) != string(body) {
			t.Errorf("asset %s differs between runs", name)
		}
	}
}

func TestDocsGenHandSpecError(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	bad := handSpec("pipe", 4)
	bad.Flows[0].Steps[2].To = "ghost"
	handChange(t, root, "c", map[string]string{"bad.json": specJSON(t, bad)})
	out, err := GenerateDocs(root, []string{"c"})
	if err == nil {
		t.Fatal("a spec naming a missing node must fail")
	}
	want := `sdd/changes/c/diagrams/bad.json: flow "main" step 3 names node "ghost"`
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not contain %q", err, want)
	}
	if len(out.Pages) != 0 || len(out.HTML) != 0 || len(out.Assets) != 0 {
		t.Error("nothing may be returned when a spec fails")
	}
}

func TestDocsGenHandSpecLimits(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	handChange(t, root, "d", map[string]string{"big.json": specJSON(t, handSpec("big", 49))})
	if _, err := GenerateDocs(root, []string{"d"}); err == nil || !strings.Contains(err.Error(), "the limit is 48") {
		t.Errorf("49 nodes: want the limit of 48, got %v", err)
	}
	// the generated views keep their 12-node limit
	if err := (&DocsOutput{Pages: map[string]string{}, Assets: map[string][]byte{}, HTML: map[string]string{}}).addView("v", "V", []DocSpec{handSpec("g", 13)}); err == nil || !strings.Contains(err.Error(), "the limit is 12") {
		t.Errorf("generated view with 13 nodes: want the limit of 12, got %v", err)
	}
}

func TestDocsGenHandSpecDuplicateID(t *testing.T) {
	root := fixtureModule(t, map[string]string{"cmd/app/main.go": pkgSrc("main")})
	handChange(t, root, "e", map[string]string{
		"one.json": specJSON(t, handSpec("same", 2)),
		"two.json": specJSON(t, handSpec("same", 2)),
	})
	if _, err := GenerateDocs(root, []string{"e"}); err == nil || !strings.Contains(err.Error(), "already used by sdd/changes/e/diagrams/one.json") {
		t.Errorf("want a duplicate id error naming the first file, got %v", err)
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
