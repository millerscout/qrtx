package qrtx

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

// S17: the first frame is the ordinary image and equals the GIF's, the acTL
// chunk counts the frames, the fcTL delays add up to the loop, and the sequence
// numbers run 0, 1, 2 … across fcTL and fdAT.
func TestEncodeAPNG(t *testing.T) {
	skipUnderRace(t)
	s, f := gifTestSpec(4)
	a, err := RenderFlowFrames(s, f, 100)
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeAPNG(a)
	if err != nil {
		t.Fatal(err)
	}
	chunks, err := splitPNG(data)
	if err != nil {
		t.Fatal(err)
	}
	var frames, delay, next int
	var ac []byte
	for _, c := range chunks {
		switch c.kind {
		case "acTL":
			ac = c.data
		case "fcTL", "fdAT":
			if got := int(binary.BigEndian.Uint32(c.data)); got != next {
				t.Fatalf("%s has sequence %d, want %d", c.kind, got, next)
			}
			next++
			if c.kind == "fcTL" {
				frames++
				delay += int(binary.BigEndian.Uint16(c.data[20:])) * 100 / int(binary.BigEndian.Uint16(c.data[22:]))
			}
		}
	}
	if ac == nil || int(binary.BigEndian.Uint32(ac)) != len(a.frames) || frames != len(a.frames) {
		t.Fatalf("acTL %v, %d fcTL for %d frames", ac, frames, len(a.frames))
	}
	if binary.BigEndian.Uint32(ac[4:]) != 0 {
		t.Error("the animation does not loop for ever")
	}
	_, loop := motionTiming(4)
	if delay != loop {
		t.Fatalf("delays add up to %d cs, want %d", delay, loop)
	}
	// a viewer that knows no animation chunks shows the first frame
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	g, err := EncodeGIF(a)
	if err != nil {
		t.Fatal(err)
	}
	gf, err := gif.DecodeAll(bytes.NewReader(g))
	if err != nil {
		t.Fatal(err)
	}
	r := gf.Image[0].Rect
	for y := r.Min.Y; y < r.Max.Y; y += 7 {
		for x := r.Min.X; x < r.Max.X; x += 7 {
			if sameColour(img.At(x, y), gf.Image[0].At(x, y)) {
				continue
			}
			t.Fatalf("pixel %d,%d differs: apng %v, gif %v", x, y, img.At(x, y), gf.Image[0].At(x, y))
		}
	}
	again, _ := EncodeAPNG(a)
	if !bytes.Equal(again, data) {
		t.Error("two encodings differ")
	}
}

func sameColour(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}
