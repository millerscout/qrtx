package qrtx

import (
	"bytes"
	"errors"
	"image"
	"image/draw"

	"github.com/HugoSmits86/nativewebp"
)

// An animated WebP of lossless frames (VP8L). The pure-Go encoder writes a
// frame's offset in units of two pixels, so each frame box is widened to start
// on an even pixel, with the pixels the canvas holds there after the frame is
// drawn.

func init() { animEncoders[AnimWebP] = EncodeWebP }

// rowCopyExact reports whether copying index bytes gives what draw.Draw gives
// between these paletted images. draw.Draw turns each source pixel into a
// colour and asks the destination palette for the nearest entry, so the two
// agree only when every palette colour is its own nearest entry (no colour
// twice) and each frame's palette holds the same colours in the same order as
// the animation's.
func rowCopyExact(a animation) bool {
	for k, c := range a.pal {
		if a.pal.Index(c) != k {
			return false
		}
	}
	for _, f := range a.frames {
		if len(f.img.Palette) != len(a.pal) {
			return false
		}
		for k, c := range f.img.Palette {
			r1, g1, b1, a1 := c.RGBA()
			r2, g2, b2, a2 := a.pal[k].RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}
	return true
}

// copyPaletted copies the index bytes of r from src to dst, row by row, for the
// part of r that both images hold, like draw.Draw(dst, r, src, r.Min, draw.Src)
// does when the two palettes agree (see rowCopyExact).
func copyPaletted(dst, src *image.Paletted, r image.Rectangle) {
	r = r.Intersect(dst.Rect).Intersect(src.Rect)
	if r.Empty() {
		return
	}
	n := r.Dx()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		d := dst.PixOffset(r.Min.X, y)
		s := src.PixOffset(r.Min.X, y)
		copy(dst.Pix[d:d+n], src.Pix[s:s+n])
	}
}

// EncodeWebP writes the frames as an animated WebP that loops for ever.
func EncodeWebP(a animation) ([]byte, error) {
	if len(a.frames) == 0 {
		return nil, errors.New("no frames")
	}
	canvas := image.NewPaletted(image.Rect(0, 0, a.w, a.h), a.pal)
	ani := &nativewebp.Animation{LoopCount: 0}
	rows := rowCopyExact(a)
	for _, f := range a.frames {
		if rows {
			copyPaletted(canvas, f.img, f.img.Rect)
		} else {
			draw.Draw(canvas, f.img.Rect, f.img, f.img.Rect.Min, draw.Src)
		}
		box := f.img.Rect
		box.Min.X -= box.Min.X % 2
		box.Min.Y -= box.Min.Y % 2
		sub := image.NewPaletted(box, a.pal)
		if rows {
			copyPaletted(sub, canvas, box)
		} else {
			draw.Draw(sub, box, canvas, box.Min, draw.Src)
		}
		ani.Images = append(ani.Images, sub)
		ani.Durations = append(ani.Durations, uint(f.delay*10))
		ani.Disposals = append(ani.Disposals, 0)
	}
	var buf bytes.Buffer
	if err := nativewebp.EncodeAll(&buf, ani, nil); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
