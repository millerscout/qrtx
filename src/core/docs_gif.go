package qrtx

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"strings"
)

// Animated images of a flow or a sequence diagram. The frames are drawn once
// (RenderFlowFrames) and each format is an encoder over the same frames, so the
// timing, the size shrinking and the fallback are the same for all of them.

// The formats of an animated image, which are also the file extensions.
const (
	AnimGIF  = "gif"
	AnimAPNG = "apng"
	AnimWebP = "webp"
)

// ErrAnimTooBig says an image is over the size limit even at the smallest scale.
var ErrAnimTooBig = errors.New("animated image is over the size limit")

// ErrAnimNoSteps says a flow has no step to play.
var ErrAnimNoSteps = errors.New("diagram has no steps")

// animFrame is one frame: the pixels of the box that changed since the frame
// before, where the box sits on the canvas, and how long it shows.
type animFrame struct {
	img   *image.Paletted // its Rect is the box on the canvas
	delay int             // centiseconds
}

type animation struct {
	w, h   int
	pal    color.Palette
	frames []animFrame
}

// animScales are the sizes tried, in percent of the SVG, largest first.
var animScales = []int{200, 150, 100, 75, 50}

// animDashOffsets are the dash offsets of the four frames of a flow in motion:
// a quarter of the 14 px period each, 30 cs apiece for the 1.2 s loop.
var animDashOffsets = [4]int{0, 3, 7, 10}

// RenderFlowFrames draws the frames of flow at percent of the size of its SVG.
func RenderFlowFrames(spec DocSpec, flow DocFlow, percent int) (animation, error) {
	if len(flow.Steps) == 0 {
		return animation{}, ErrAnimNoSteps
	}
	src := flowSource(spec, flow)
	return framesFromSVG(src.svg, src.steps, src.motion, percent)
}

// RenderSequenceFrames draws the frames of a sequence diagram.
func RenderSequenceFrames(spec DocSpec, percent int) (animation, error) {
	if len(spec.Messages) == 0 {
		return animation{}, ErrAnimNoSteps
	}
	src := sequenceSource(spec)
	return framesFromSVG(src.svg, src.steps, src.motion, percent)
}

// framesFromSVG reads svg and draws its frames: one dim picture that holds for
// the pause, then one frame per step, or four dash frames for a flow in motion
// or too long for per-step frames.
func framesFromSVG(svg string, steps int, motion string, percent int) (animation, error) {
	sc, err := readGIFScene(svg, steps)
	if err != nil {
		return animation{}, err
	}
	pal, err := newGIFPalette(sc)
	if err != nil {
		return animation{}, err
	}
	if motion == MotionSequence && steps > motionSeqMaxSteps {
		motion = MotionFlow
	}
	w, h := (sc.w*percent+50)/100, (sc.h*percent+50)/100
	ends := endpoints(sc)
	draw := func(st gifState) (*image.Paletted, error) {
		d := newGIFDraw(w, h, pal, percent)
		return d.img, d.frame(sc, pal, st, ends)
	}
	a := animation{w: w, h: h, pal: pal.pal}
	var prev *image.Paletted
	// add appends a frame as the box that differs from the one before it; a
	// frame that equals the one before only lengthens it.
	add := func(st gifState, delay int) error {
		img, err := draw(st)
		if err != nil {
			return err
		}
		switch {
		case prev == nil:
			a.frames = append(a.frames, animFrame{img: img, delay: delay})
		default:
			box := diffBox(prev, img)
			if box.Empty() {
				a.frames[len(a.frames)-1].delay += delay
				break
			}
			sub := image.NewPaletted(box, pal.pal)
			for y := box.Min.Y; y < box.Max.Y; y++ {
				copy(sub.Pix[(y-box.Min.Y)*sub.Stride:], img.Pix[y*img.Stride+box.Min.X:y*img.Stride+box.Max.X])
			}
			a.frames = append(a.frames, animFrame{img: sub, delay: delay})
		}
		prev = img
		return nil
	}
	if motion == MotionFlow {
		for _, off := range animDashOffsets {
			if err := add(gifState{dash: off}, motionDashCS); err != nil {
				return animation{}, err
			}
		}
		return a, nil
	}
	step, _ := motionTiming(steps)
	if err := add(gifState{dash: -1}, motionPauseCS); err != nil {
		return animation{}, err
	}
	for i := 1; i <= steps; i++ {
		if err := add(gifState{lit: i, dash: -1}, step); err != nil {
			return animation{}, err
		}
	}
	return a, nil
}

// motionDashCS is the time of one dash frame: a quarter of the 1.2 s dash loop.
const motionDashCS = 30

// diffBox returns the smallest rectangle in which a and b differ; the empty
// rectangle when they are equal.
func diffBox(a, b *image.Paletted) image.Rectangle {
	r := a.Rect
	minX, minY, maxX, maxY := r.Max.X, r.Max.Y, r.Min.X, r.Min.Y
	for y := r.Min.Y; y < r.Max.Y; y++ {
		ra := a.Pix[(y-r.Min.Y)*a.Stride : (y-r.Min.Y)*a.Stride+r.Dx()]
		rb := b.Pix[(y-r.Min.Y)*b.Stride : (y-r.Min.Y)*b.Stride+r.Dx()]
		if bytes.Equal(ra, rb) {
			continue
		}
		minY, maxY = min(minY, y), max(maxY, y+1)
		for x := 0; x < r.Dx(); x++ {
			if ra[x] != rb[x] {
				minX, maxX = min(minX, r.Min.X+x), max(maxX, r.Min.X+x+1)
			}
		}
	}
	if maxX <= minX || maxY <= minY {
		return image.Rectangle{}
	}
	return image.Rect(minX, minY, maxX, maxY)
}

// EncodeGIF writes the frames as a GIF that loops for ever.
func EncodeGIF(a animation) ([]byte, error) {
	g := &gif.GIF{LoopCount: 0, Config: image.Config{ColorModel: a.pal, Width: a.w, Height: a.h}}
	for _, f := range a.frames {
		g.Image = append(g.Image, f.img)
		g.Delay = append(g.Delay, f.delay)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// AnimResult is an encoded image and what it took to make it.
type AnimResult struct {
	Data    []byte
	Frames  int
	Percent int // the size drawn, in percent of the SVG
}

// animEncoders maps a format to its encoder.
var animEncoders = map[string]func(animation) ([]byte, error){
	AnimGIF: EncodeGIF,
}

// animSource is a picture to animate: its SVG, the number of steps it plays
// and its motion mode.
type animSource struct {
	svg    string
	steps  int
	motion string
}

func flowSource(spec DocSpec, flow DocFlow) animSource {
	motion := flow.Motion
	if motion == "" {
		motion = MotionSequence
	}
	return animSource{RenderFlowSVG(spec, flow), len(flow.Steps), motion}
}

// sequenceSource is the source of a sequence diagram: its messages are the steps.
func sequenceSource(spec DocSpec) animSource {
	return animSource{RenderSequenceSVG(spec), len(spec.Messages), MotionSequence}
}

// RenderFlowAnimation draws flow and encodes it in format. When the file is
// over maxBytes it draws again at 75% and 50%; past that it returns
// ErrAnimTooBig. maxBytes of 0 means no limit.
func RenderFlowAnimation(spec DocSpec, flow DocFlow, format string, maxBytes int) (AnimResult, error) {
	src := flowSource(spec, flow)
	r, err := renderAnimation(src, format, maxBytes)
	if errors.Is(err, ErrAnimTooBig) && src.motion == MotionSequence {
		// per-step frames are over the limit even at the smallest size: the flow
		// plays as four running-dash frames, whatever the number of steps
		src.motion = MotionFlow
		if d, derr := renderAnimation(src, format, maxBytes); derr == nil {
			return d, nil
		}
	}
	return r, err
}

// RenderSequenceAnimation is RenderFlowAnimation for a sequence diagram: message
// i lights in frame i.
func RenderSequenceAnimation(spec DocSpec, format string, maxBytes int) (AnimResult, error) {
	return renderAnimation(sequenceSource(spec), format, maxBytes)
}

func renderAnimation(src animSource, format string, maxBytes int) (AnimResult, error) {
	enc, ok := animEncoders[format]
	if !ok {
		return AnimResult{}, fmt.Errorf("unknown animation format %q", format)
	}
	if src.steps == 0 {
		return AnimResult{}, ErrAnimNoSteps
	}
	var last AnimResult
	for _, pct := range animScales {
		a, err := framesFromSVG(src.svg, src.steps, src.motion, pct)
		if err != nil {
			return AnimResult{}, err
		}
		data, err := enc(a)
		if err != nil {
			return AnimResult{}, err
		}
		last = AnimResult{Data: data, Frames: len(a.frames), Percent: pct}
		if maxBytes <= 0 || len(data) <= maxBytes {
			return last, nil
		}
	}
	return last, fmt.Errorf("%w: %d bytes at %d%%, limit %d", ErrAnimTooBig, len(last.Data), last.Percent, maxBytes)
}

// AnimSequenceTitle is the hover text of a sequence diagram: its numbered messages.
func AnimSequenceTitle(spec DocSpec) string {
	var lines []string
	for i, m := range spec.Messages {
		l := fmt.Sprintf("%d. %s → %s", i+1, participantLabel(spec, m.From), participantLabel(spec, m.To))
		if m.Label != "" {
			l += ": " + m.Label
		}
		lines = append(lines, l)
	}
	return titleText(strings.Join(lines, "\n"))
}

// AnimTitle is the hover text of an image: the numbered steps of flow, one per
// line, with the characters a markdown title cannot hold replaced.
func AnimTitle(spec DocSpec, flow DocFlow) string {
	label := map[string]string{}
	for _, n := range spec.Nodes {
		label[n.ID] = n.Label
	}
	var lines []string
	for i, st := range flow.Steps {
		l := fmt.Sprintf("%d. %s → %s", i+1, orID(label, st.From), orID(label, st.To))
		if st.Label != "" {
			l += ": " + st.Label
		}
		lines = append(lines, l)
	}
	return titleText(strings.Join(lines, "\n"))
}

func orID(m map[string]string, id string) string {
	if v := m[id]; v != "" {
		return v
	}
	return id
}

// titleText makes s safe inside a double-quoted markdown image title: a quote
// or backslash is dropped to a typographic one, a bracket to a parenthesis, and
// a line break is kept as the character reference the title attribute shows as a
// line break.
func titleText(s string) string {
	r := strings.NewReplacer("\"", "”", "\\", "/", "[", "(", "]", ")", "<", "‹", ">", "›", "\r\n", "&#10;", "\n", "&#10;", "\r", "&#10;")
	return r.Replace(s)
}
