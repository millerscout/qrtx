package qrtx

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// animDigest hashes everything a frame set holds: the canvas, the palette and,
// for each frame, its rectangle, delay and pixels.
func animDigest(a animation) string {
	h := sha256.New()
	put := func(v int) {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], uint64(int64(v)))
		h.Write(b[:])
	}
	put(a.w)
	put(a.h)
	put(len(a.pal))
	for _, c := range a.pal {
		r, g, b, al := c.RGBA()
		put(int(r))
		put(int(g))
		put(int(b))
		put(int(al))
	}
	put(len(a.frames))
	for _, f := range a.frames {
		r := f.img.Rect
		put(r.Min.X)
		put(r.Min.Y)
		put(r.Max.X)
		put(r.Max.Y)
		put(f.delay)
		put(f.img.Stride)
		h.Write(f.img.Pix)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func bytesDigest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// pinnedFrames holds the digests taken from the renderer before the speedup of
// change gif-render-speed. A speedup that changes one pixel, delay or palette
// entry changes a digest. A digest that changes after a Go or library upgrade
// with no change to the renderer is a reason to look, not to repin blindly.
var pinnedFrames = map[string]string{
	"flow4@100":   "ec66d953ec596d4d6e9ce6d0cb67b9ea635f6d3e3f2a93b9b72416c10cf5580e",
	"flow4@50":    "646b29ca951de0e7a4d83d2158582c3867a576302368e8bdb8da2beb5d8bf4ae",
	"flow150@100": "5617a03df1d64b6c6184c0ad62b282e84fedd689dae6370977e66eda71d1a283",
	"flow150@50":  "c5ed30aaff37ac88dba72b9f6a7c7a71820af61916e29e7d86a889a996aaa7f0",
	"seq@100":     "8cf007dbb21b2ba88394f9248c19576e292f6c598bedb1da33aeb88fe1d3ab88",
	"seq@50":      "d138d32f23be844a91fdcabeb2b8d9e15d1058023ab3714c8d009bf95515f486",
}

// pinnedEncoded holds the digests of the GIF and WebP encoded from the four step flow at 100%.
var pinnedEncoded = map[string]string{
	"gif":  "42a0eeb9f8f7dd8fea365f83f4bac9545a476f2e839aeabff6094bd8a010a163",
	"webp": "fb6e4f4e64f82b205505998e19322b2372c2d0ed78d886b4c1722387d00eff78",
}

// S1, S5: the frames and the encoded files equal what the code drew before the
// speedup, and a render with one palette is not changed by renders with others
// (A, B, A).
func TestGIFFramesPinned(t *testing.T) {
	flow4s, flow4 := gifTestSpec(4)
	flow150s, flow150 := gifTestSpec(150)
	seq := gifSequenceSpec()

	type draw struct {
		name string
		fn   func(pct int) (animation, error)
	}
	draws := []draw{
		{"flow4", func(p int) (animation, error) { return RenderFlowFrames(flow4s, flow4, p) }},
		{"flow150", func(p int) (animation, error) { return RenderFlowFrames(flow150s, flow150, p) }},
		{"seq", func(p int) (animation, error) { return RenderSequenceFrames(seq, p) }},
	}
	// A, B, A: the first draw is repeated at the end.
	order := append(append([]draw{}, draws...), draws[0])
	first := ""
	for i, d := range order {
		for _, pct := range []int{100, 50} {
			a, err := d.fn(pct)
			if err != nil {
				t.Fatalf("%s at %d%%: %v", d.name, pct, err)
			}
			got := animDigest(a)
			key := d.name + "@" + map[int]string{100: "100", 50: "50"}[pct]
			if i == len(order)-1 && pct == 100 && got != first {
				t.Errorf("%s drawn again after the others differs from its first draw", d.name)
			}
			if i == 0 && pct == 100 {
				first = got
			}
			if i == len(order)-1 {
				continue // the repeat has no pin of its own
			}
			if want := pinnedFrames[key]; want == "" {
				t.Errorf("no pin for %s: got %s", key, got)
			} else if got != want {
				t.Errorf("%s frames changed: got %s, want %s", key, got, want)
			}
		}
	}

	a, err := RenderFlowFrames(flow4s, flow4, 100)
	if err != nil {
		t.Fatal(err)
	}
	// No APNG hash: image/png deflates through compress/flate, whose output
	// differs between Go versions (the Go 1.24 jobs and the latest Go write
	// different bytes for the same frames), so a pinned file would fail on one
	// of them with no change to the renderer. The frames pinned above are what
	// the APNG encoder is given; TestEncodeAPNG checks its structure.
	enc := map[string]func(animation) ([]byte, error){"gif": EncodeGIF, "webp": EncodeWebP}
	for name, fn := range enc {
		data, err := fn(a)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := bytesDigest(data)
		if want := pinnedEncoded[name]; want == "" {
			t.Errorf("no pin for %s: got %s", name, got)
		} else if got != want {
			t.Errorf("%s bytes changed: got %s, want %s", name, got, want)
		}
	}
}
