package qrtx

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math/rand"
	"testing"

	"github.com/HugoSmits86/nativewebp"
)

// refEncodeWebP is EncodeWebP as it was before change webp-frame-prep: two
// draw.Draw copies per frame. The faster EncodeWebP must return its bytes.
func refEncodeWebP(a animation) ([]byte, error) {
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

// try runs an encoder and turns a panic into an error: nativewebp panics on a
// negative frame offset, which the renderer never gives it, and the new code
// must do whatever the old code did there.
func try(fn func(animation) ([]byte, error), a animation) (data []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.New("panic")
		}
	}()
	return fn(a)
}

func sameWebP(t *testing.T, name string, a animation) {
	t.Helper()
	want, werr := try(refEncodeWebP, a)
	got, gerr := try(EncodeWebP, a)
	if (werr == nil) != (gerr == nil) {
		t.Fatalf("%s: reference error %v, new error %v", name, werr, gerr)
	}
	t.Logf("%s: %d bytes, reference error %v", name, len(want), werr)
	if werr == nil && !bytes.Equal(want, got) {
		t.Fatalf("%s: WebP bytes differ from the reference (%d and %d bytes)", name, len(want), len(got))
	}
}

// handAnimation draws random pixels into frames with the given boxes. pal is
// the animation palette; framePal, when not nil, is the palette of the frames.
func handAnimation(rng *rand.Rand, w, h int, pal, framePal color.Palette, boxes []image.Rectangle) animation {
	a := animation{w: w, h: h, pal: pal}
	if framePal == nil {
		framePal = pal
	}
	for i, b := range boxes {
		img := image.NewPaletted(b, framePal)
		for k := range img.Pix {
			img.Pix[k] = uint8(rng.Intn(len(framePal)))
		}
		a.frames = append(a.frames, animFrame{img: img, delay: 10 + i})
	}
	return a
}

// S1: the fixtures; S2: boxes on odd pixels, at the edges and below zero, and a
// frame with a palette of its own; S3: a palette with a duplicate colour; S4:
// overlapping frames. Each must give the reference's bytes (or its error).
func TestEncodeWebPMatchesReference(t *testing.T) {
	for _, pct := range []int{100, 50} {
		s4, f4 := gifTestSpec(4)
		s150, f150 := gifTestSpec(150)
		for name, fn := range map[string]func() (animation, error){
			"flow4":   func() (animation, error) { return RenderFlowFrames(s4, f4, pct) },
			"flow150": func() (animation, error) { return RenderFlowFrames(s150, f150, pct) },
			"seq":     func() (animation, error) { return RenderSequenceFrames(gifSequenceSpec(), pct) },
		} {
			a, err := fn()
			if err != nil {
				t.Fatal(err)
			}
			sameWebP(t, name, a)
		}
	}

	pal := color.Palette{color.White, color.Black, color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}, color.RGBA{0, 160, 0, 255}}
	r := image.Rect
	rng := rand.New(rand.NewSource(20261216))

	// boxes on odd and even starts, at the right and bottom edges, overlapping
	boxes := []image.Rectangle{
		r(0, 0, 20, 16), r(1, 1, 8, 7), r(3, 0, 12, 5), r(0, 5, 9, 12), r(7, 7, 20, 16),
		r(5, 9, 6, 10), r(19, 15, 20, 16), r(2, 2, 15, 11), r(1, 1, 8, 7),
	}
	sameWebP(t, "odd and edge boxes", handAnimation(rng, 20, 16, pal, nil, boxes))
	sameWebP(t, "overlap", handAnimation(rng, 20, 16, pal, nil, []image.Rectangle{r(0, 0, 14, 14), r(3, 3, 9, 9), r(5, 5, 17, 11)}))

	// below zero and past the canvas: whatever the reference does, the same
	sameWebP(t, "negative origin", handAnimation(rng, 20, 16, pal, nil, []image.Rectangle{r(0, 0, 20, 16), r(-1, -1, 6, 6), r(-3, 2, 7, 9)}))
	sameWebP(t, "past the canvas", handAnimation(rng, 20, 16, pal, nil, []image.Rectangle{r(0, 0, 20, 16), r(15, 11, 26, 20)}))

	// a frame palette that is the animation palette in another order
	perm := color.Palette{pal[1], pal[0], pal[2], pal[3], pal[4]}
	sameWebP(t, "frame with its own palette", handAnimation(rng, 20, 16, pal, perm, boxes[:4]))

	// a duplicate colour in the animation palette
	dup := color.Palette{color.White, color.Black, color.RGBA{200, 0, 0, 255}, color.Black, color.RGBA{0, 160, 0, 255}}
	sameWebP(t, "duplicate colour", handAnimation(rng, 20, 16, dup, nil, boxes))
}

// BenchmarkEncodeWebP encodes the four step flow at 100%, the frames drawn once.
func BenchmarkEncodeWebP(b *testing.B) {
	s, f := gifTestSpec(4)
	a, err := RenderFlowFrames(s, f, 100)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := EncodeWebP(a); err != nil {
			b.Fatal(err)
		}
	}
}
