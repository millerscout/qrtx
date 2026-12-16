package qrtx

import "testing"

// BenchmarkFramesFromSVG draws the frames of an eight step flow at 100%: the
// cost of the drawing without the encoders (change gif-render-speed).
func BenchmarkFramesFromSVG(b *testing.B) {
	s, f := gifTestSpec(8)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := RenderFlowFrames(s, f, 100); err != nil {
			b.Fatal(err)
		}
	}
}
