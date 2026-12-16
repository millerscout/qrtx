package qrtx

import (
	"bytes"
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// refInRR and refRect are the per-pixel rounded rectangle the renderer used
// before change gif-render-speed. The test compares the faster rect with them.
func refInRR(px, py, x, y, w, h, r int) bool {
	if px < x || py < y || px >= x+w || py >= y+h {
		return false
	}
	r = min(r, min(w, h)/2)
	cx, cy := px, py
	switch {
	case px < x+r:
		cx = x + r
	case px >= x+w-r:
		cx = x + w - r - 1
	}
	switch {
	case py < y+r:
		cy = y + r
	case py >= y+h-r:
		cy = y + h - r - 1
	}
	return (px-cx)*(px-cx)+(py-cy)*(py-cy) <= r*r
}

func refRect(d *gifDraw, x, y, w, h, r int, fill, stroke int, sw int) {
	e1, e2 := sw/2, sw-sw/2
	if fill >= 0 {
		for py := y; py < y+h; py++ {
			for px := x; px < x+w; px++ {
				if refInRR(px, py, x, y, w, h, r) {
					d.set(px, py, uint8(fill))
				}
			}
		}
	}
	if stroke >= 0 && sw > 0 {
		for py := y - e1; py < y+h+e1; py++ {
			for px := x - e1; px < x+w+e1; px++ {
				if refInRR(px, py, x-e1, y-e1, w+2*e1, h+2*e1, r+e1) && !refInRR(px, py, x+e2, y+e2, w-2*e2, h-2*e2, max(r-e2, 0)) {
					d.set(px, py, uint8(stroke))
				}
			}
		}
	}
}

func rectTestDraw(w, h int) *gifDraw {
	pal := color.Palette{color.White, color.Black, color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}}
	return &gifDraw{img: image.NewPaletted(image.Rect(0, 0, w, h), pal), num: 100, den: 100}
}

// S2, S3: rect writes the pixels the per-pixel loop wrote, for seeded random
// rectangles and for the awkward ones (empty, negative radius, radius larger
// than a side, stroke wider than the rectangle, hanging off every edge).
func TestGIFRectMatchesReference(t *testing.T) {
	const W, H = 60, 50
	type rc struct{ x, y, w, h, r, fill, stroke, sw int }
	cases := []rc{
		{10, 10, 0, 10, 3, 1, 2, 2}, {10, 10, 10, 0, 3, 1, 2, 2}, {10, 10, -5, 8, 2, 1, 2, 2},
		{10, 10, 0, 0, 0, 1, 2, 4}, {10, 10, 0, 0, 0, 1, 2, 1}, {10, 10, 1, 1, 5, 1, 2, 3},
		{10, 10, 20, 12, -3, 1, 2, 2}, {10, 10, 20, 12, 40, 1, 2, 2}, {10, 10, 6, 6, 2, 1, 2, 9},
		{-8, -6, 30, 20, 6, 1, 2, 3}, {40, 30, 40, 40, 6, 1, 2, 3}, {-100, -100, 400, 400, 8, 1, 2, 4},
		{0, 0, W, H, 0, 1, -1, 0}, {5, 5, 11, 7, 3, -1, 2, 1}, {5, 5, 11, 7, 3, 1, -1, 5}, {5, 5, 12, 8, 4, 3, 2, 0},
	}
	rng := rand.New(rand.NewSource(20261216))
	for i := 0; i < 4000; i++ {
		c := rc{rng.Intn(W+40) - 20, rng.Intn(H+40) - 20, rng.Intn(50) - 4, rng.Intn(40) - 4, rng.Intn(30) - 3, rng.Intn(4) - 1, rng.Intn(4) - 1, rng.Intn(10)}
		cases = append(cases, c)
	}
	for i, c := range cases {
		want, got := rectTestDraw(W, H), rectTestDraw(W, H)
		// something under the rectangle, so an overwrite and a skip both show
		for k := range want.img.Pix {
			want.img.Pix[k] = uint8(k % 3)
			got.img.Pix[k] = uint8(k % 3)
		}
		refRect(want, c.x, c.y, c.w, c.h, c.r, c.fill, c.stroke, c.sw)
		got.rect(c.x, c.y, c.w, c.h, c.r, c.fill, c.stroke, c.sw)
		if !bytes.Equal(want.img.Pix, got.img.Pix) {
			t.Fatalf("case %d %+v: rect differs from the per-pixel loop", i, c)
		}
	}
}
