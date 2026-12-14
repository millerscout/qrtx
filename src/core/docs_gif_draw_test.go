package qrtx

import (
	"image/color"
	"testing"
)

func TestGIFDrawFirstFrameComplete(t *testing.T) {
	s, f := gifTestSpec(3)
	a, err := RenderFlowFrames(s, f, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.frames) != 4 {
		t.Fatalf("frames %d", len(a.frames))
	}
	first := a.frames[0].img
	if first.Rect.Dx() != a.w || first.Rect.Dy() != a.h {
		t.Fatalf("first frame is %v, canvas %dx%d", first.Rect, a.w, a.h)
	}
	used := map[uint8]bool{}
	for _, p := range first.Pix {
		used[p] = true
	}
	have := map[string]bool{}
	for i := range used {
		have[hexString(color.RGBAModel.Convert(a.pal[i]).(color.RGBA))] = true
	}
	// the strokes of the two groups, the page background and the dim wire
	for _, want := range []string{"#f472b6", "#34d399", "#0f172a", "#cbd5e1"} {
		if !have[want] {
			t.Errorf("first frame has no pixel of %s", want)
		}
	}
	// text is anti-aliased, so more than the flat colours are used
	if len(used) < 12 {
		t.Errorf("only %d colours in the first frame", len(used))
	}
	// the lit colour only shows in the later frames
	if have["#2dd4bf"] {
		t.Error("the first frame already has the lit colour")
	}
}
