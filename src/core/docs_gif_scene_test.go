package qrtx

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
)

// gifTestSpec is a spec of three boxes in two groups with a flow of n steps
// that goes round them.
func gifTestSpec(n int) (DocSpec, DocFlow) {
	s := DocSpec{ID: "x", Title: "T", Nodes: []DocNode{
		{ID: "a", Label: "Alpha", Role: "user", Group: "g1", Source: "a/b.go:1"},
		{ID: "b", Label: "Beta service", Role: "orch", Group: "g2"},
		{ID: "c", Label: "Gamma", Role: "ext", Group: "g1"},
	}}
	ids := []string{"a", "b", "c"}
	f := DocFlow{ID: "f", Title: "Flow one"}
	for i := 0; i < n; i++ {
		f.Steps = append(f.Steps, DocStep{From: ids[i%3], To: ids[(i+1)%3], Label: fmt.Sprintf("step %d", i+1)})
	}
	s.Flows = []DocFlow{f}
	return s, f
}

func TestGIFSceneReadsFlow(t *testing.T) {
	s, f := gifTestSpec(4)
	svg := RenderFlowSVG(s, f)
	sc, err := readGIFScene(svg, 4)
	if err != nil {
		t.Fatal(err)
	}
	if sc.w != 1110 || sc.h <= 0 || sc.wires != 4 {
		t.Fatalf("scene %dx%d wires %d", sc.w, sc.h, sc.wires)
	}
	var boxes, caps, texts int
	for _, e := range sc.els {
		switch {
		case e.tag == "rect" && e.class == "cd":
			boxes++
		case e.tag == "text" && strings.HasPrefix(e.class, "cap s"):
			caps++
		case e.tag == "text":
			texts++
		}
		if e.tag == "path" && e.group == "wire s1" && len(e.pts) < 2 {
			t.Fatalf("wire path without points: %+v", e)
		}
	}
	if boxes != 3 || caps != 4 || texts == 0 {
		t.Fatalf("boxes %d caps %d texts %d", boxes, caps, texts)
	}
	if _, err := readGIFScene(svg, 3); err == nil || !strings.Contains(err.Error(), "wires") {
		t.Fatalf("a wrong step count must name the wires, got %v", err)
	}
	if _, err := readGIFScene("<svg", 1); err == nil {
		t.Fatal("broken svg must fail")
	}
	if _, err := readGIFScene(`<svg width="10" height="10"></svg>`, 0); err == nil || !strings.Contains(err.Error(), "background") {
		t.Fatalf("a picture with no background must name it, got %v", err)
	}
}

func TestGIFSceneReadsCurve(t *testing.T) {
	pts, _, err := flattenPath("M0 0Q16 -16 32 0")
	if err != nil || len(pts) != 17 {
		t.Fatalf("got %d points, %v", len(pts), err)
	}
	if pts[8].x != 16 || pts[8].y != -8 {
		t.Fatalf("mid point %+v", pts[8])
	}
}

// gifSequenceSpec is a sequence of 5 messages between a person and two systems,
// with a reply, a message to itself and an activation bar.
func gifSequenceSpec() DocSpec {
	return DocSpec{ID: "q", Title: "Order", Kind: KindSequence,
		Participants: []DocParticipant{{ID: "u", Label: "User", Actor: true}, {ID: "api", Label: "API", Group: "svc"}, {ID: "db", Label: "Database", Group: "svc"}},
		Messages: []DocMessage{
			{From: "u", To: "api", Label: "place order", Activate: true},
			{From: "api", To: "db", Label: "insert"},
			{From: "db", To: "db", Label: "index"},
			{From: "db", To: "api", Label: "id", Reply: true},
			{From: "api", To: "u", Label: "done", Reply: true},
		}}
}

func TestGIFSceneReadsSequence(t *testing.T) {
	s := gifSequenceSpec()
	sc, err := readGIFScene(RenderSequenceSVG(s), 5)
	if err != nil {
		t.Fatal(err)
	}
	var life, bars int
	for _, e := range sc.els {
		if e.tag == "line" && e.class == "life" {
			life++
		}
		if e.tag == "rect" && hasClass(e.class, "bar") {
			bars++
		}
	}
	if life != 3 || bars == 0 || sc.wires != 5 {
		t.Fatalf("lifelines %d, bars %d, wires %d", life, bars, sc.wires)
	}
	a, err := RenderSequenceFrames(s, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.frames) != 6 {
		t.Fatalf("%d frames for 5 messages, want 6", len(a.frames))
	}
	// the lifelines are in the first frame
	first := a.frames[0].img
	have := map[string]bool{}
	for _, p := range first.Pix {
		have[hexString(rgbaOf(a.pal[p]))] = true
	}
	if !have["#64748b"] {
		t.Errorf("first frame has no lifeline colour")
	}
	// frame k lights message k: its box is where message k is
	for k := 1; k < len(a.frames); k++ {
		r := a.frames[k].img.Rect
		y := seqRowY(k - 1)
		if r.Min.Y > y+12 || r.Max.Y < y-12 {
			t.Errorf("frame %d box %v does not hold message row y=%d", k, r, y)
		}
	}
	if _, err := RenderSequenceFrames(DocSpec{Kind: KindSequence}, 100); err == nil {
		t.Error("a sequence with no message must fail")
	}
}

func rgbaOf(c color.Color) color.RGBA { return color.RGBAModel.Convert(c).(color.RGBA) }
