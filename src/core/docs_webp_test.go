package qrtx

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/HugoSmits86/nativewebp"
)

// S18: RIFF/WEBP with an ANIM chunk and one ANMF per frame, every frame box
// starts on an even pixel, and the delays add up to the loop.
func TestEncodeWebP(t *testing.T) {
	skipUnderRace(t)
	s, f := gifTestSpec(4)
	a, err := RenderFlowFrames(s, f, 100)
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeWebP(a)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("RIFF")) || string(data[8:12]) != "WEBP" {
		t.Fatalf("not a RIFF WEBP: %q", data[:12])
	}
	if got := int(binary.LittleEndian.Uint32(data[4:])); got != len(data)-8 {
		t.Fatalf("RIFF size %d, file %d", got, len(data))
	}
	if !bytes.Contains(data, []byte("ANIM")) || !bytes.Contains(data, []byte("VP8X")) {
		t.Fatal("no ANIM or VP8X chunk")
	}
	var anmf, delay int
	for p := 12; p+8 <= len(data); {
		kind, n := string(data[p:p+4]), int(binary.LittleEndian.Uint32(data[p+4:]))
		if kind == "ANMF" {
			anmf++
			body := data[p+8:]
			delay += int(body[12]) | int(body[13])<<8 | int(body[14])<<16
		}
		p += 8 + n + n%2
	}
	_, loop := motionTiming(4)
	if anmf != len(a.frames) || delay != loop*10 {
		t.Fatalf("%d ANMF for %d frames, delays %d ms, want %d", anmf, len(a.frames), delay, loop*10)
	}
	again, _ := EncodeWebP(a)
	if !bytes.Equal(again, data) {
		t.Error("two encodings differ")
	}
	// the first frame is the whole picture, and the canvas size is the SVG's
	cfg, err := nativewebp.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if cfg.Width != a.w || cfg.Height != a.h {
		t.Errorf("config %dx%d, canvas %dx%d", cfg.Width, cfg.Height, a.w, a.h)
	}
}
