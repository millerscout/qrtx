package qrtx

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/wiki"
	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
	"github.com/millerscout/qrtx/src/core/wiki/objstore"
)

type drawioFile struct {
	Diagrams []struct {
		ID    string `xml:"id,attr"`
		Name  string `xml:"name,attr"`
		Model struct {
			Background string `xml:"background,attr"`
			Cells      []struct {
				ID     string `xml:"id,attr"`
				Parent string `xml:"parent,attr"`
				Value  string `xml:"value,attr"`
				Style  string `xml:"style,attr"`
				Edge   string `xml:"edge,attr"`
				Source string `xml:"source,attr"`
				Target string `xml:"target,attr"`
			} `xml:"root>mxCell"`
			Objects []struct {
				ID      string `xml:"id,attr"`
				Label   string `xml:"label,attr"`
				Tooltip string `xml:"tooltip,attr"`
				Cell    struct {
					Style    string `xml:"style,attr"`
					Vertex   string `xml:"vertex,attr"`
					Geometry struct {
						X, Y, W, H int
					} `xml:"-"`
				} `xml:"mxCell"`
			} `xml:"root>object"`
		} `xml:"mxGraphModel"`
	} `xml:"diagram"`
}

func parseDrawio(t *testing.T, s string) drawioFile {
	t.Helper()
	var f drawioFile
	if err := xml.Unmarshal([]byte(s), &f); err != nil {
		t.Fatalf("not XML: %v\n%s", err, s)
	}
	return f
}

// S1, S2: one page per flow, nodes on the SVG grid, numbered edges between the right ids.
func TestDrawioStructure(t *testing.T) {
	spec := renderSpec()
	f := parseDrawio(t, RenderDrawio(spec))
	if len(f.Diagrams) != len(spec.Flows) {
		t.Fatalf("%d pages for %d flows", len(f.Diagrams), len(spec.Flows))
	}
	seen := map[string]bool{}
	for i, d := range f.Diagrams {
		if d.Name != spec.Flows[i].Title || seen[d.ID] || d.Model.Background != "#0f172a" {
			t.Errorf("page %d: %+v", i, d.ID)
		}
		seen[d.ID] = true
		if len(d.Model.Objects) != len(spec.Nodes) {
			t.Errorf("page %d has %d node cells", i, len(d.Model.Objects))
		}
		ids := map[string]bool{}
		edges := 0
		for _, c := range d.Model.Cells {
			if ids[c.ID] {
				t.Errorf("page %d: duplicate cell id %s", i, c.ID)
			}
			ids[c.ID] = true
			if c.Edge == "1" {
				st := spec.Flows[i].Steps[edges]
				want := string(rune('1' + edges))
				if st.Label != "" {
					want += ". " + st.Label
				}
				if c.Value != want || c.Source != "n_"+st.From || c.Target != "n_"+st.To || c.Parent != "1" {
					t.Errorf("page %d edge %d: %+v want %q", i, edges, c, want)
				}
				edges++
			}
		}
		if !ids["0"] || !ids["1"] || edges != len(spec.Flows[i].Steps) {
			t.Errorf("page %d: root cells or edge count: %v %d", i, ids, edges)
		}
		for _, o := range d.Model.Objects {
			if ids[o.ID] {
				t.Errorf("object id %s clashes with a cell", o.ID)
			}
		}
	}
	// the first flow's unused node is faded, a used one is not
	on := map[string]bool{}
	for _, st := range spec.Flows[0].Steps {
		on[st.From], on[st.To] = true, true
	}
	for i, o := range f.Diagrams[0].Model.Objects {
		n := spec.Nodes[i]
		faded := strings.Contains(o.Cell.Style, "opacity=35")
		if faded == on[n.ID] || !strings.Contains(o.Cell.Style, "strokeColor="+roleColour[n.Role]) || !strings.Contains(o.Cell.Style, "fontColor=#f1f5f9") {
			t.Errorf("node %s style %q (on=%v)", n.ID, o.Cell.Style, on[n.ID])
		}
	}
}

// S4: hostile text stays text, in full, and no style asks draw.io to parse HTML.
func TestDrawioEscaping(t *testing.T) {
	long := `a<b> & "c" ` + strings.Repeat("long ", 10)
	spec := DocSpec{ID: "s", Title: "t", Nodes: []DocNode{
		{ID: "a", Label: long, Role: "user", Source: "x&y.go"},
		{ID: "b", Label: "B\nline2", Role: "ext"},
	}, Flows: []DocFlow{{ID: "f", Title: `T <&> "q"`, Steps: []DocStep{{From: "a", To: "b", Label: `<script>alert(1)</script>`}}}}}
	out := RenderDrawio(spec)
	f := parseDrawio(t, out)
	d := f.Diagrams[0]
	if d.Name != `T <&> "q"` || d.Model.Objects[0].Label != long || d.Model.Objects[0].Tooltip != "x&y.go" || d.Model.Objects[1].Label != "B\nline2" {
		t.Errorf("text did not round trip: %+v", d.Model.Objects)
	}
	if strings.Contains(out, "html=1") || strings.Contains(out, "<script") {
		t.Errorf("html or script in the file:\n%s", out)
	}
	if d.Model.Cells[len(d.Model.Cells)-1].Value != "1. <script>alert(1)</script>" {
		t.Errorf("edge label: %q", d.Model.Cells[len(d.Model.Cells)-1].Value)
	}
}

// S5: the generated structure holds no link, script or app header attributes.
func TestDrawioNoLinks(t *testing.T) {
	out := RenderDrawio(renderSpec())
	for _, bad := range []string{"href", "link=", "<script", "javascript:", "host=", "agent=", "etag=", "http"} {
		if strings.Contains(out, bad) {
			t.Errorf("file contains %q", bad)
		}
	}
}

// S3: byte-identical on every run, and a golden file.
func TestDrawioGolden(t *testing.T) {
	a, b := RenderDrawio(renderSpec()), RenderDrawio(renderSpec())
	if a != b {
		t.Fatal("two renders differ")
	}
	golden(t, "flow.drawio", a)
}

// S7: a spec with no flows has no file.
func TestDrawioNoFlowsNoAsset(t *testing.T) {
	out := DocsOutput{Pages: map[string]string{}, Assets: map[string][]byte{}, HTML: map[string]string{}}
	if err := out.addView("v", "V", []DocSpec{{ID: "s", Title: "S", Nodes: []DocNode{{ID: "a", Label: "A", Role: "user"}}}}); err != nil {
		t.Fatal(err)
	}
	for p := range out.Assets {
		if strings.HasSuffix(p, ".drawio") {
			t.Errorf("asset %s for a spec with no flows", p)
		}
	}
	if strings.Contains(out.Pages["generated/v.md"], "draw.io") {
		t.Error("link line for a spec with no flows")
	}
}

// S6, S8: the page links the file, both built-in stores accept it with the media type,
// and generating twice changes nothing.
func TestDrawioPublish(t *testing.T) {
	root := smallFixture(t)
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Pages["generated/architecture.md"], "[Edit in draw.io](../../assets/generated/arch.drawio)") {
		t.Errorf("no link line:\n%s", out.Pages["generated/architecture.md"])
	}
	raw, ok := out.Assets["generated/arch.drawio"]
	if !ok {
		t.Fatal("no arch.drawio asset")
	}
	again, _ := GenerateDocs(root, nil)
	if string(again.Assets["generated/arch.drawio"]) != string(raw) {
		t.Error("asset differs between runs")
	}
	fsStore, err := wikifs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]wiki.Store{"fs": fsStore, "objstore": &objstore.Store{Bucket: &objstore.MemBucket{}}} {
		a, err := s.PutAsset("generated/arch.drawio", "application/vnd.jgraph.mxfile", raw, "")
		if err != nil || a.MediaType != "application/vnd.jgraph.mxfile" {
			t.Fatalf("%s: %+v %v", name, a, err)
		}
		if g, err := s.GetAsset("generated/arch.drawio"); err != nil || string(g.Data) != string(raw) {
			t.Fatalf("%s round trip: %v", name, err)
		}
		if rep, err := PublishDocs(s, out); err != nil || rep.Assets == 0 {
			t.Fatalf("%s publish: %+v %v", name, rep, err)
		}
		if rep, err := PublishDocs(s, again); err != nil || rep.Pages+rep.Assets != 0 {
			t.Fatalf("%s second publish changed something: %+v %v", name, rep, err)
		}
	}
}

// S8: the other renderers do not see the draw.io file.
func TestDrawioLeavesOtherRenderers(t *testing.T) {
	spec := renderSpec()
	if strings.Contains(RenderSpecMarkdown(spec), "draw.io") || strings.Contains(RenderHTML("t", []DocSpec{spec}), "drawio") {
		t.Error("the markdown or HTML renderer mentions draw.io")
	}
}

// A label with characters XML cannot hold still gives a parseable file; tab and
// carriage return survive.
func TestDrawioControlCharacters(t *testing.T) {
	spec := DocSpec{ID: "s", Title: "t", Nodes: []DocNode{
		{ID: "a", Label: "nul\x00x ctl\x01x bad\xffutf \ufffe end", Role: "user"},
		{ID: "b", Label: "tab\there cr\rx", Role: "ext"},
	}, Flows: []DocFlow{{ID: "f", Title: "F\x01", Steps: []DocStep{{From: "a", To: "b"}}}}}
	f := parseDrawio(t, RenderDrawio(spec))
	o := f.Diagrams[0].Model.Objects
	if o[0].Label != "nulx ctlx badutf  end" || o[1].Label != "tab\there cr\rx" || f.Diagrams[0].Name != "F" {
		t.Errorf("labels: %q %q %q", o[0].Label, o[1].Label, f.Diagrams[0].Name)
	}
}
