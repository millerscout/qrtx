package qrtx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image/png"
)

// An animated PNG is a PNG whose first frame is the ordinary image and whose
// acTL, fcTL and fdAT chunks carry the animation, so a viewer that does not
// know them shows the first frame. It is written here over image/png: the
// standard encoder makes each frame, and its IDAT chunks are re-labelled fdAT
// for the frames after the first.

func init() { animEncoders[AnimAPNG] = EncodeAPNG }

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

type pngChunk struct {
	kind string
	data []byte
}

// splitPNG reads the chunks of a PNG file.
func splitPNG(b []byte) ([]pngChunk, error) {
	if !bytes.HasPrefix(b, pngSignature) {
		return nil, errors.New("not a png")
	}
	b = b[len(pngSignature):]
	var out []pngChunk
	for len(b) >= 12 {
		n := int(binary.BigEndian.Uint32(b))
		if len(b) < 12+n {
			return nil, errors.New("truncated png chunk")
		}
		out = append(out, pngChunk{string(b[4:8]), b[8 : 8+n]})
		b = b[12+n:]
	}
	return out, nil
}

func writePNGChunk(buf *bytes.Buffer, kind string, data []byte) {
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(data)))
	buf.Write(n[:])
	buf.WriteString(kind)
	buf.Write(data)
	crc := crc32.NewIEEE()
	crc.Write([]byte(kind))
	crc.Write(data)
	binary.BigEndian.PutUint32(n[:], crc.Sum32())
	buf.Write(n[:])
}

// EncodeAPNG writes the frames as an animated PNG that loops for ever. A frame
// after the first is the box that changed, which the viewer draws over the
// canvas without blending.
func EncodeAPNG(a animation) ([]byte, error) {
	if len(a.frames) == 0 {
		return nil, errors.New("no frames")
	}
	var out bytes.Buffer
	out.Write(pngSignature)
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	var seq uint32
	for i, f := range a.frames {
		var one bytes.Buffer
		if err := enc.Encode(&one, f.img); err != nil {
			return nil, err
		}
		chunks, err := splitPNG(one.Bytes())
		if err != nil {
			return nil, err
		}
		if i == 0 {
			for _, c := range chunks {
				if c.kind == "IHDR" || c.kind == "PLTE" {
					writePNGChunk(&out, c.kind, c.data)
				}
			}
			var ac [8]byte
			binary.BigEndian.PutUint32(ac[0:], uint32(len(a.frames)))
			writePNGChunk(&out, "acTL", ac[:]) // plays: 0 is for ever
		}
		var fc [26]byte
		binary.BigEndian.PutUint32(fc[0:], seq)
		seq++
		r := f.img.Rect
		binary.BigEndian.PutUint32(fc[4:], uint32(r.Dx()))
		binary.BigEndian.PutUint32(fc[8:], uint32(r.Dy()))
		binary.BigEndian.PutUint32(fc[12:], uint32(r.Min.X))
		binary.BigEndian.PutUint32(fc[16:], uint32(r.Min.Y))
		binary.BigEndian.PutUint16(fc[20:], uint16(f.delay))
		binary.BigEndian.PutUint16(fc[22:], 100) // the delay is in 1/100 s
		// dispose none, blend source: both bytes stay 0
		writePNGChunk(&out, "fcTL", fc[:])
		for _, c := range chunks {
			if c.kind != "IDAT" {
				continue
			}
			if i == 0 {
				writePNGChunk(&out, "IDAT", c.data)
				continue
			}
			var s [4]byte
			binary.BigEndian.PutUint32(s[:], seq)
			seq++
			writePNGChunk(&out, "fdAT", append(s[:], c.data...))
		}
	}
	writePNGChunk(&out, "IEND", nil)
	return out.Bytes(), nil
}
