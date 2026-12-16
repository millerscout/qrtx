package qrtx

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Drawing of a gifScene onto a paletted image. It uses integer arithmetic for
// every shape, so the same scene gives the same pixels on every machine; text
// is anti-aliased by the font package between its own colour and the colour of
// the shape under it, which is why the palette holds a short ramp for each such
// pair.

const (
	gifRampSteps = 6 // blended colours between a text colour and its background
	gifBG        = "#0f172a"
)

// gifState says which step is lit in a frame and where the dashes are.
type gifState struct {
	lit  int // the step lit, 0 for none
	dash int // dash offset of a flow frame, -1 for a sequence frame
}

type gifPalette struct {
	pal color.Palette
	idx map[string]uint8
}

func hexColour(s string) (color.RGBA, bool) {
	if len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}, true
}

func hexString(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// fade mixes c toward the page background by the opacity of its group.
func fade(c string, opacity int) string {
	if opacity >= 100 {
		return c
	}
	fg, ok := hexColour(c)
	bg, _ := hexColour(gifBG)
	if !ok {
		return c
	}
	mix := func(a, b uint8) uint8 { return uint8((int(a)*opacity + int(b)*(100-opacity)) / 100) }
	return hexString(color.RGBA{mix(fg.R, bg.R), mix(fg.G, bg.G), mix(fg.B, bg.B), 255})
}

// colourOf returns the literal colour of an attribute, faded by the group; ""
// for none.
func colourOf(e gifEl, name string) string {
	v := e.a(name)
	if v == "" || v == "none" {
		return ""
	}
	return fade(v, e.opacity)
}

// textColours are the colours a text of the scene can take: its own, and for a
// caption the two of the animation.
func textColours(e gifEl) []string {
	c := colourOf(e, "fill")
	if c == "" {
		c = "#e2e8f0"
	}
	out := []string{c}
	if e.class == "cap s"+strconv.Itoa(e.step) {
		out = append(out, motionDimCap, motionCapLit)
	}
	return out
}

// The caption colours of the SVG animation: dim until its step, white on it.
const (
	motionDimCap = "#94a3b8"
	motionCapLit = "#ffffff"
)

func newGIFPalette(sc gifScene) (gifPalette, error) {
	p := gifPalette{idx: map[string]uint8{}}
	add := func(hex string) error {
		if _, ok := p.idx[hex]; ok {
			return nil
		}
		c, ok := hexColour(hex)
		if !ok {
			return nil
		}
		if len(p.pal) >= 256 {
			return fmt.Errorf("more than 256 colours")
		}
		p.idx[hex] = uint8(len(p.pal))
		p.pal = append(p.pal, c)
		return nil
	}
	for _, c := range []string{gifBG, motionDim, motionLit, motionGlow, motionCapLit, motionDimCap} {
		if err := add(c); err != nil {
			return p, err
		}
	}
	for _, e := range sc.els {
		for _, a := range []string{"fill", "stroke"} {
			if c := colourOf(e, a); c != "" {
				if err := add(c); err != nil {
					return p, err
				}
			}
		}
	}
	type pair struct{ fg, bg string }
	seen := map[pair]bool{}
	for _, e := range sc.els {
		if e.tag != "text" {
			continue
		}
		bg := fade(e.bg, e.opacity)
		for _, fg := range textColours(e) {
			pr := pair{fg, bg}
			if seen[pr] {
				continue
			}
			seen[pr] = true
			a, ok1 := hexColour(fg)
			b, ok2 := hexColour(bg)
			if !ok1 || !ok2 {
				continue
			}
			for k := 1; k <= gifRampSteps; k++ {
				m := func(x, y uint8) uint8 {
					return uint8((int(y)*(gifRampSteps+1-k) + int(x)*k) / (gifRampSteps + 1))
				}
				if err := add(hexString(color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255})); err != nil {
					return p, err
				}
			}
		}
	}
	return p, nil
}

// gifDraw draws one frame.
type gifDraw struct {
	img      *image.Paletted
	pal      gifPalette
	num, den int // scale
	faces    map[string]font.Face
	memo     palMemo // per frame: see palMemo
}

func newGIFDraw(w, h int, pal gifPalette, percent int) *gifDraw {
	return &gifDraw{img: image.NewPaletted(image.Rect(0, 0, w, h), pal.pal), pal: pal, num: percent, den: 100, faces: map[string]font.Face{}}
}

var gifFonts struct {
	once          sync.Once
	reg, bold, mo *opentype.Font
	err           error
}

func loadGIFFonts() error {
	gifFonts.once.Do(func() {
		gifFonts.reg, gifFonts.err = opentype.Parse(goregular.TTF)
		if gifFonts.err != nil {
			return
		}
		gifFonts.bold, gifFonts.err = opentype.Parse(gobold.TTF)
		if gifFonts.err != nil {
			return
		}
		gifFonts.mo, gifFonts.err = opentype.Parse(gomono.TTF)
	})
	return gifFonts.err
}

func (d *gifDraw) s(v int) int {
	if v < 0 {
		return -((-v*d.num + d.den/2) / d.den)
	}
	return (v*d.num + d.den/2) / d.den
}

func (d *gifDraw) col(hex string) uint8 {
	if i, ok := d.pal.idx[hex]; ok {
		return i
	}
	if c, ok := hexColour(hex); ok {
		return uint8(d.pal.pal.Index(c))
	}
	return 0
}

func (d *gifDraw) set(x, y int, c uint8) {
	if image.Pt(x, y).In(d.img.Rect) {
		d.img.SetColorIndex(x, y, c)
	}
}

func (d *gifDraw) disc(cx, cy, r int, c uint8) {
	if r <= 0 {
		d.set(cx, cy, c)
		return
	}
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r+r/2 {
				d.set(cx+x, cy+y, c)
			}
		}
	}
}

// polyline draws a stroke of width w. A dash pattern (on, off, ...) in pixels
// starts off pixels in; nil draws a solid line.
func (d *gifDraw) polyline(pts []gifPt, w int, c uint8, dash []int, off int) {
	r := w / 2
	total := 0
	for _, v := range dash {
		total += v * 256
	}
	pos := 0 // distance walked, in 1/256 px
	for i := 0; i+1 < len(pts); i++ {
		a, b := pts[i], pts[i+1]
		dx, dy := b.x-a.x, b.y-a.y
		n := max(iabs(dx), iabs(dy))
		if n == 0 {
			continue
		}
		step := isqrt((dx*dx+dy*dy)*65536) / n
		for k := 0; k <= n; k++ {
			x, y := a.x+dx*k/n, a.y+dy*k/n
			on := true
			if total > 0 {
				ph := (pos + off*256) % total
				if ph < 0 {
					ph += total
				}
				acc := 0
				for j, v := range dash {
					acc += v * 256
					if ph < acc {
						on = j%2 == 0
						break
					}
				}
			}
			if on {
				d.disc(x, y, r, c)
			}
			pos += step
		}
	}
}

// fillPoly fills a small convex polygon.
func (d *gifDraw) fillPoly(pts []gifPt, c uint8) {
	if len(pts) < 3 {
		return
	}
	y0, y1 := pts[0].y, pts[0].y
	for _, p := range pts {
		y0, y1 = min(y0, p.y), max(y1, p.y)
	}
	for y := y0; y <= y1; y++ {
		lo, hi := 1<<30, -(1 << 30)
		for i := range pts {
			a, b := pts[i], pts[(i+1)%len(pts)]
			if (a.y <= y && b.y >= y) || (b.y <= y && a.y >= y) {
				if a.y == b.y {
					lo, hi = min(lo, min(a.x, b.x)), max(hi, max(a.x, b.x))
					continue
				}
				x := a.x + (b.x-a.x)*(y-a.y)/(b.y-a.y)
				lo, hi = min(lo, x), max(hi, x)
			}
		}
		for x := lo; x <= hi; x++ {
			d.set(x, y, c)
		}
	}
}

func inRR(px, py, x, y, w, h, r int) bool {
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

// rrSpan is the run of pixels in row py that inRR accepts for the same box:
// [lo, hi), and false when the row has none. The run is one piece: the straight
// part of the row is always inside, and in a corner row the circle of radius r
// reaches s = sqrt(r*r - dy*dy) pixels past the corner centre. A negative r
// behaves as 0, as it does in inRR.
func rrSpan(py, x, y, w, h, r int) (lo, hi int, ok bool) {
	if w <= 0 || h <= 0 || py < y || py >= y+h {
		return 0, 0, false
	}
	r = max(min(r, min(w, h)/2), 0)
	dy := 0
	switch {
	case py < y+r:
		dy = py - (y + r)
	case py >= y+h-r:
		dy = py - (y + h - r - 1)
	}
	s := isqrt(r*r - dy*dy)
	return x + r - s, x + w - r + s, true
}

// fillRow paints the pixels [lo, hi) of row py with c, clipped to the image.
func (d *gifDraw) fillRow(py, lo, hi int, c uint8) {
	b := d.img.Rect
	if py < b.Min.Y || py >= b.Max.Y {
		return
	}
	lo, hi = max(lo, b.Min.X), min(hi, b.Max.X)
	if lo >= hi {
		return
	}
	row := d.img.Pix[d.img.PixOffset(lo, py) : d.img.PixOffset(hi-1, py)+1]
	for i := range row {
		row[i] = c
	}
}

func (d *gifDraw) rect(x, y, w, h, r int, fill, stroke int, sw int) {
	e1, e2 := sw/2, sw-sw/2
	if fill >= 0 {
		for py := y; py < y+h; py++ {
			if lo, hi, ok := rrSpan(py, x, y, w, h, r); ok {
				d.fillRow(py, lo, hi, uint8(fill))
			}
		}
	}
	if stroke >= 0 && sw > 0 {
		// the ring is the outer rounded rectangle without the inner one
		for py := y - e1; py < y+h+e1; py++ {
			olo, ohi, ok := rrSpan(py, x-e1, y-e1, w+2*e1, h+2*e1, r+e1)
			if !ok {
				continue
			}
			ilo, ihi, inner := rrSpan(py, x+e2, y+e2, w-2*e2, h-2*e2, max(r-e2, 0))
			if !inner {
				d.fillRow(py, olo, ohi, uint8(stroke))
				continue
			}
			if ilo > olo {
				d.fillRow(py, olo, min(ohi, ilo), uint8(stroke))
			}
			if ihi < ohi {
				d.fillRow(py, max(olo, ihi), ohi, uint8(stroke))
			}
		}
	}
}

func (d *gifDraw) circle(cx, cy, r int, fill, stroke int, sw int) {
	e1, e2 := sw/2, sw-sw/2
	for y := -r - e1; y <= r+e1; y++ {
		for x := -r - e1; x <= r+e1; x++ {
			q := x*x + y*y
			if stroke >= 0 && sw > 0 && q <= (r+e1)*(r+e1) && q >= (r-e2)*(r-e2) {
				d.set(cx+x, cy+y, uint8(stroke))
			} else if fill >= 0 && q <= r*r {
				d.set(cx+x, cy+y, uint8(fill))
			}
		}
	}
}

func (d *gifDraw) face(family string, bold bool, size int) (font.Face, error) {
	if err := loadGIFFonts(); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s/%v/%d", family, bold, size)
	if f, ok := d.faces[key]; ok {
		return f, nil
	}
	ft := gifFonts.reg
	switch {
	case strings.Contains(family, "mono"):
		ft = gifFonts.mo
	case bold:
		ft = gifFonts.bold
	}
	f, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: float64(size) * float64(d.num) / float64(d.den), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	d.faces[key] = f
	return f, nil
}

func (d *gifDraw) text(e gifEl, fill string) error {
	size := e.num("font-size")
	if size == 0 {
		size = 12
	}
	f, err := d.face(e.a("font-family"), e.a("font-weight") == "bold", size)
	if err != nil {
		return err
	}
	x := fixed.I(d.s(e.num("x")))
	if e.a("text-anchor") == "middle" {
		x -= font.MeasureString(f, e.text) / 2
	}
	dr := font.Drawer{Dst: &memoPaletted{Paletted: d.img, memo: &d.memo}, Src: image.NewUniform(mustColour(fill)), Face: f, Dot: fixed.Point26_6{X: x, Y: fixed.I(d.s(e.num("y")))}}
	dr.DrawString(e.text)
	return nil
}

// palMemo remembers the answers of Palette.Index for one frame. Drawing text
// blends a glyph over the picture and asks the palette for the nearest colour
// of every covered pixel, a search through the whole palette each time, and
// the same few colours come back over and over. The memo is direct-mapped: a
// colour that finds another in its slot just asks the palette again, so an
// answer is always the one Palette.Index gives.
type palMemo struct {
	key [1024]color.RGBA64
	idx [1024]uint8
	set [1024]bool
}

func (m *palMemo) index(p color.Palette, c color.RGBA64) uint8 {
	k := uint64(c.R)<<48 | uint64(c.G)<<32 | uint64(c.B)<<16 | uint64(c.A)
	h := (k * 0x9E3779B97F4A7C15) >> 54 // the top 10 bits: a slot of 1024
	if m.set[h] && m.key[h] == c {
		return m.idx[h]
	}
	i := uint8(p.Index(c))
	m.key[h], m.idx[h], m.set[h] = c, i, true
	return i
}

// memoPaletted is the paletted frame with a memoizing Set, for font.Drawer. It
// keeps every other method of image.Paletted, so draw.DrawMask takes the same
// path through it as it took for the image itself.
type memoPaletted struct {
	*image.Paletted
	memo *palMemo
}

func (m *memoPaletted) SetRGBA64(x, y int, c color.RGBA64) {
	if !(image.Point{X: x, Y: y}.In(m.Rect)) {
		return
	}
	m.Pix[m.PixOffset(x, y)] = m.memo.index(m.Palette, c)
}

func (m *memoPaletted) Set(x, y int, c color.Color) {
	r, g, b, a := c.RGBA()
	m.SetRGBA64(x, y, color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(b), A: uint16(a)})
}

func mustColour(hex string) color.RGBA {
	c, _ := hexColour(hex)
	return c
}

func dashOf(s string) []int {
	var out []int
	for _, f := range strings.Fields(strings.ReplaceAll(s, ",", " ")) {
		n, _ := strconv.Atoi(f)
		out = append(out, n)
	}
	if len(out) == 1 {
		out = append(out, out[0])
	}
	return out
}

// endpoints finds, for each step, the boxes its wire starts and ends at: the
// rect.cd of a node group within 30 units of the first and last path point.
func endpoints(sc gifScene) map[int][]int {
	out := map[int][]int{}
	// in a sequence diagram a message ends on a lifeline, far below its head,
	// so the head is found by its column alone
	lifelines := false
	for _, e := range sc.els {
		lifelines = lifelines || (e.tag == "line" && e.class == "life")
	}
	for _, e := range sc.els {
		if e.tag != "path" || !strings.HasPrefix(e.group, "wire ") || e.class != "base" {
			continue
		}
		for _, p := range []gifPt{e.pts[0], e.pts[len(e.pts)-1]} {
			for i, n := range sc.els {
				if n.tag != "rect" || n.class != "cd" || n.group != "node" {
					continue
				}
				x, y, w, h := n.num("x"), n.num("y"), n.num("width"), n.num("height")
				if lifelines {
					y, h = p.y-30, 60
				}
				if p.x >= x-30 && p.x <= x+w+30 && p.y >= y-30 && p.y <= y+h+30 {
					out[e.step] = append(out[e.step], i)
					break
				}
			}
		}
	}
	return out
}

func (d *gifDraw) frame(sc gifScene, pal gifPalette, st gifState, ends map[int][]int) error {
	litIdx := d.col(motionLit)
	hot := map[int]bool{}
	for _, i := range ends[st.lit] {
		hot[i] = true
	}
	for i, e := range sc.els {
		wire := strings.HasPrefix(e.group, "wire ")
		lit := wire && st.lit > 0 && e.step == st.lit
		switch e.tag {
		case "rect":
			fill, stroke := -1, -1
			if c := colourOf(e, "fill"); c != "" {
				fill = int(d.col(c))
			}
			if c := colourOf(e, "stroke"); c != "" {
				stroke = int(d.col(c))
			}
			if e.class == "bg" {
				d.rect(0, 0, d.img.Rect.Dx(), d.img.Rect.Dy(), 0, fill, -1, 0)
				continue
			}
			sw := e.num("stroke-width")
			if stroke >= 0 && sw == 0 {
				sw = 1
			}
			d.rect(d.s(e.num("x")), d.s(e.num("y")), d.s(e.num("width")), d.s(e.num("height")), d.s(e.num("rx")), fill, stroke, max(d.s(sw), 1))
			if hot[i] {
				d.rect(d.s(e.num("x")), d.s(e.num("y")), d.s(e.num("width")), d.s(e.num("height")), d.s(e.num("rx")), -1, int(litIdx), max(d.s(sw+2), 2))
			}
		case "line":
			if c := colourOf(e, "stroke"); c != "" {
				d.polyline([]gifPt{{d.s(e.num("x1")), d.s(e.num("y1"))}, {d.s(e.num("x2")), d.s(e.num("y2"))}}, max(d.s(e.num("stroke-width")), 1), d.col(c), scaleDash(dashOf(e.a("stroke-dasharray")), d), 0)
			}
		case "path":
			if e.class == "glow" {
				continue
			}
			pts := make([]gifPt, len(e.pts))
			for k, p := range e.pts {
				pts[k] = gifPt{d.s(p.x), d.s(p.y)}
			}
			if e.closed {
				c := colourOf(e, "fill")
				if lit {
					c = motionLit
				}
				if c != "" {
					d.fillPoly(pts, d.col(c))
				}
				continue
			}
			c := colourOf(e, "stroke")
			if c == "" {
				continue
			}
			w := max(d.s(e.num("stroke-width")), 1)
			dash := scaleDash(dashOf(e.a("stroke-dasharray")), d)
			off := 0
			switch {
			case lit:
				c, w = motionLit, max(d.s(3), 1)
			case wire && st.dash >= 0 && e.class == "base":
				c, w, dash, off = motionLit, max(d.s(3), 1), scaleDash([]int{8, 6}, d), d.s(st.dash)
			}
			d.polyline(pts, w, d.col(c), dash, off)
			if strings.Contains(e.a("marker-end"), "arr") {
				d.arrow(pts, d.col(c), w)
			}
			if lit {
				m := pts[len(pts)/2]
				d.circle(m.x, m.y, max(d.s(6), 2), int(d.col(motionGlow)), -1, 0)
			}
		case "circle":
			fill, stroke := -1, -1
			if c := colourOf(e, "fill"); c != "" {
				fill = int(d.col(c))
			}
			if c := colourOf(e, "stroke"); c != "" {
				stroke = int(d.col(c))
			}
			d.circle(d.s(e.num("cx")), d.s(e.num("cy")), d.s(e.num("r")), fill, stroke, max(d.s(1), 1))
		case "text":
			fill := textColours(e)[0]
			if e.class == "cap s"+strconv.Itoa(e.step) && st.dash < 0 {
				fill = motionDimCap
				if e.step == st.lit {
					fill = motionCapLit
				}
			}
			if err := d.text(e, fill); err != nil {
				return err
			}
		}
	}
	return nil
}

func scaleDash(dash []int, d *gifDraw) []int {
	if len(dash) == 0 {
		return nil
	}
	out := make([]int, len(dash))
	for i, v := range dash {
		out[i] = max(d.s(v), 1)
	}
	return out
}

// arrow draws the head of a path that ends with a marker.
func (d *gifDraw) arrow(pts []gifPt, c uint8, w int) {
	n := len(pts)
	a, b := pts[n-2], pts[n-1]
	for k := n - 3; a == b && k >= 0; k-- {
		a = pts[k]
	}
	dx, dy := b.x-a.x, b.y-a.y
	l := isqrt(dx*dx + dy*dy)
	if l == 0 {
		return
	}
	size := max(d.s(12), 5)
	bx, by := b.x-dx*size/l, b.y-dy*size/l
	px, py := -dy*size/(2*l), dx*size/(2*l)
	d.fillPoly([]gifPt{b, {bx + px, by + py}, {bx - px, by - py}}, c)
}
