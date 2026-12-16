package qrtx

import (
	"bytes"
	"image"
	"image/draw"
	"image/gif"
	"testing"
)

func TestRenderFlowGIF(t *testing.T) {
	skipUnderRace(t)
	s, f := gifTestSpec(4)
	res, err := RenderFlowAnimation(s, f, AnimGIF, 0)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 5 || res.Frames != 5 || res.Percent != animScales[0] {
		t.Fatalf("frames %d/%d at %d%%", len(g.Image), res.Frames, res.Percent)
	}
	step, loop := motionTiming(4)
	sum := 0
	for _, d := range g.Delay {
		sum += d
	}
	if sum != loop || g.Delay[0] != motionPauseCS || g.Delay[1] != step {
		t.Fatalf("delays %v, want sum %d", g.Delay, loop)
	}
	if g.LoopCount != 0 {
		t.Fatalf("loop count %d", g.LoopCount)
	}
	// each later frame is a box, smaller than the canvas, around step k
	full := g.Image[0].Rect
	for k := 1; k < len(g.Image); k++ {
		r := g.Image[k].Rect
		if r.Dx()*r.Dy() >= full.Dx()*full.Dy()*3/4 {
			t.Errorf("frame %d is %v on a %v canvas", k, r, full)
		}
	}
	// compositing the frames gives the picture drawn whole for each step
	sc, err := readGIFScene(RenderFlowSVG(s, f), 4)
	if err != nil {
		t.Fatal(err)
	}
	pal, _ := newGIFPalette(sc)
	canvas := image.NewPaletted(full, g.Image[0].Palette)
	for k, img := range g.Image {
		draw.Draw(canvas, img.Rect, img, img.Rect.Min, draw.Src)
		st := gifState{lit: k, dash: -1}
		want := newGIFDraw(full.Dx(), full.Dy(), pal, res.Percent)
		if err := want.frame(sc, pal, st, endpoints(sc)); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(canvas.Pix, want.img.Pix) {
			t.Fatalf("composite of frame %d differs from the picture drawn whole", k)
		}
	}
}

func TestRenderFlowGIFDash(t *testing.T) {
	skipUnderRace(t)
	s, f := gifTestSpec(150)
	long, err := RenderFlowAnimation(s, f, AnimGIF, 0)
	if err != nil {
		t.Fatal(err)
	}
	if long.Frames != 4 {
		t.Fatalf("a 150 step flow has %d frames, want 4", long.Frames)
	}
	s2, f2 := gifTestSpec(5)
	f2.Motion = MotionFlow
	short, err := RenderFlowAnimation(s2, f2, AnimGIF, 0)
	if err != nil {
		t.Fatal(err)
	}
	if short.Frames != 4 {
		t.Fatalf("a flow in motion has %d frames, want 4", short.Frames)
	}
	g, _ := gif.DecodeAll(bytes.NewReader(short.Data))
	sum := 0
	for _, d := range g.Delay {
		sum += d
	}
	if sum != 120 {
		t.Fatalf("dash loop %d cs, want 120", sum)
	}
}

func TestRenderFlowGIFDeterministic(t *testing.T) {
	skipUnderRace(t)
	s, f := gifTestSpec(6)
	a, err := RenderFlowAnimation(s, f, AnimGIF, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := RenderFlowAnimation(s, f, AnimGIF, 0)
	if !bytes.Equal(a.Data, b.Data) {
		t.Fatal("two runs gave different bytes")
	}
}

func TestRenderFlowGIFShrink(t *testing.T) {
	skipUnderRace(t)
	s, f := gifTestSpec(8)
	size := map[int]int{}
	for _, p := range animScales {
		a, err := RenderFlowFrames(s, f, p)
		if err != nil {
			t.Fatal(err)
		}
		d, _ := EncodeGIF(a)
		size[p] = len(d)
	}
	if !(size[100] > size[75] && size[75] > size[50]) {
		t.Fatalf("sizes do not shrink: %v", size)
	}
	if r, err := RenderFlowAnimation(s, f, AnimGIF, size[100]); err != nil || r.Percent != 100 {
		t.Fatalf("just under the limit: %v at %d%%", err, r.Percent)
	}
	if r, err := RenderFlowAnimation(s, f, AnimGIF, size[75]); err != nil || r.Percent != 75 {
		t.Fatalf("over at 100%%: %v at %d%%", err, r.Percent)
	}
	// over the limit at 50% the flow plays as four dash frames when those fit
	dash, err := framesFromSVG(RenderFlowSVG(s, f), len(f.Steps), MotionFlow, 50)
	if err != nil {
		t.Fatal(err)
	}
	dd, _ := EncodeGIF(dash)
	if len(dd) >= size[50] {
		t.Fatalf("dash frames (%d bytes) are not smaller than the step frames (%d)", len(dd), size[50])
	}
	if r, err := RenderFlowAnimation(s, f, AnimGIF, len(dd)); err != nil || r.Frames != 4 {
		t.Fatalf("dash fallback: %v, %d frames", err, r.Frames)
	}
	if _, err := RenderFlowAnimation(s, f, AnimGIF, 1); err == nil {
		t.Fatal("over the limit even as dashes must fail")
	}
	if _, err := RenderFlowAnimation(s, DocFlow{ID: "e"}, AnimGIF, 0); err == nil {
		t.Fatal("a flow with no steps must fail")
	}
}
