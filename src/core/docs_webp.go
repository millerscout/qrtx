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

// EncodeWebP writes the frames as an animated WebP that loops for ever.
func EncodeWebP(a animation) ([]byte, error) {
	if len(a.frames) == 0 {
		return nil, errors.New("no frames")
	}
	canvas := image.NewPaletted(image.Rect(0, 0, a.w, a.h), a.pal)
	ani := &nativewebp.Animation{LoopCount: 0}
	for _, f := range a.frames {
		draw.Draw(canvas, f.img.Rect, f.img, f.img.Rect.Min, draw.Src)
		box := f.img.Rect
		box.Min.X -= box.Min.X % 2
		box.Min.Y -= box.Min.Y % 2
		sub := image.NewPaletted(box, a.pal)
		draw.Draw(sub, box, canvas, box.Min, draw.Src)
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
