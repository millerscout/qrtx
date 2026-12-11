package qrtx

import (
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The animated images are drawn from the SVG that RenderFlowSVG and
// RenderSequenceSVG write, not from the spec: both layout engines then stay as
// they are and the SVG bytes cannot change. The reader below turns that
// markup into a list of shapes in paint order. It knows only the elements those
// two renderers emit (rect, line, path, circle, text), reads literal
// attributes and the class of the enclosing group, and returns an error that
// names the first part it cannot find, so a later edit of the markup shows up
// as a warning and a test failure, not as a wrong picture.

// gifPt is a point of a path, in SVG units.
type gifPt struct{ x, y int }

// gifEl is one shape of the picture.
type gifEl struct {
	tag     string // rect, line, path, circle, text
	class   string // class of the element
	group   string // class of the enclosing g, "" at the top level
	opacity int    // opacity of the enclosing g in percent
	step    int    // the N of "wire sN" or "cap sN" on the element or its group, else 0
	attr    map[string]string
	pts     []gifPt // path points, curves flattened
	closed  bool    // the path ends with z
	text    string
	bg      string // for text: the colour of the shape under it
}

func (e gifEl) a(name string) string { return e.attr[name] }

func (e gifEl) num(name string) int {
	n, _ := strconv.Atoi(e.attr[name])
	return n
}

// gifScene is the picture: its size and its shapes in paint order.
type gifScene struct {
	w, h  int
	els   []gifEl
	title string
	wires int // number of wire sN groups
}

// readGIFScene reads svg. steps is the number of steps the caller expects; a
// picture with a different number of wires is an error.
func readGIFScene(svg string, steps int) (gifScene, error) {
	dec := xml.NewDecoder(strings.NewReader(svg))
	var sc gifScene
	var groups []gifEl // open g elements, innermost last
	skip := 0          // depth inside defs or style
	sawRoot := false
	var cur *gifEl // the text element being read
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return sc, fmt.Errorf("svg is not well-formed: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			at := map[string]string{}
			for _, a := range t.Attr {
				at[a.Name.Local] = a.Value
			}
			if skip > 0 {
				skip++
				continue
			}
			switch name {
			case "svg":
				sawRoot = true
				sc.w, sc.h = atoiAttr(at["width"]), atoiAttr(at["height"])
				if sc.w <= 0 || sc.h <= 0 {
					return sc, fmt.Errorf("svg has no width and height")
				}
				continue
			case "defs", "style", "title", "desc":
				skip = 1
				continue
			case "g":
				g := gifEl{tag: "g", class: at["class"], opacity: 100, attr: at}
				if o, ok := at["opacity"]; ok {
					if f, err := strconv.ParseFloat(o, 64); err == nil {
						g.opacity = int(f*100 + 0.5)
					}
				}
				groups = append(groups, g)
				if strings.HasPrefix(g.class, "wire ") {
					sc.wires++
				}
				continue
			case "rect", "line", "path", "circle", "text":
			default:
				continue
			}
			e := gifEl{tag: name, class: at["class"], opacity: 100, attr: at}
			if len(groups) > 0 {
				g := groups[len(groups)-1]
				e.group, e.opacity = g.class, g.opacity
			}
			e.step = stepOf(e.class)
			if e.step == 0 && len(groups) > 0 {
				e.step = stepOf(e.group)
			}
			switch name {
			case "path":
				pts, closed, err := flattenPath(at["d"])
				if err != nil {
					return sc, fmt.Errorf("path %q: %w", at["d"], err)
				}
				e.pts, e.closed = pts, closed
			case "text":
				e.bg = underColour(sc.els, atoiAttr(at["x"]), atoiAttr(at["y"]))
				sc.els = append(sc.els, e)
				cur = &sc.els[len(sc.els)-1]
				continue
			}
			sc.els = append(sc.els, e)
		case xml.CharData:
			if cur != nil && skip == 0 {
				cur.text += string(t)
			}
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			switch t.Name.Local {
			case "g":
				if len(groups) > 0 {
					groups = groups[:len(groups)-1]
				}
			case "text":
				cur = nil
			}
		}
	}
	if !sawRoot {
		return sc, fmt.Errorf("no svg element")
	}
	var bg, nodes bool
	for _, e := range sc.els {
		if e.tag == "rect" && e.class == "bg" {
			bg = true
		}
		if (e.tag == "rect" || e.tag == "circle") && hasClass(e.class, "cd") {
			nodes = true // a box, or the head of an actor in a sequence diagram
		}
		if e.tag == "text" && e.class == "ti" && sc.title == "" {
			sc.title = e.text
		}
	}
	if !bg {
		return sc, fmt.Errorf("no background rect")
	}
	if !nodes {
		return sc, fmt.Errorf("no box (rect.cd)")
	}
	if sc.wires != steps {
		return sc, fmt.Errorf("found %d wires for %d steps", sc.wires, steps)
	}
	return sc, nil
}

func atoiAttr(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// stepOf returns N of a class list holding "sN" next to wire or cap.
func stepOf(class string) int {
	f := strings.Fields(class)
	if len(f) < 2 || (f[0] != "wire" && f[0] != "cap") {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(f[1], "s"))
	if err != nil || !strings.HasPrefix(f[1], "s") {
		return 0
	}
	return n
}

// underColour is the fill of the last rect or circle drawn so far that holds
// (x,y); the page background when none does. A text is anti-aliased between
// its own colour and this one.
func underColour(els []gifEl, x, y int) string {
	for i := len(els) - 1; i >= 0; i-- {
		e := els[i]
		switch e.tag {
		case "rect":
			rx, ry, w, h := e.num("x"), e.num("y"), e.num("width"), e.num("height")
			if x >= rx && x <= rx+w && y >= ry && y <= ry+h {
				if f := e.a("fill"); f != "" && f != "none" {
					return f
				}
			}
		case "circle":
			cx, cy, r := e.num("cx"), e.num("cy"), e.num("r")
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r {
				return e.a("fill")
			}
		}
	}
	return "#0f172a"
}

// flattenPath reads the commands M, L, Q and z of a path into points; a curve
// becomes 16 straight pieces, by integer arithmetic.
func flattenPath(d string) (pts []gifPt, closed bool, err error) {
	i := 0
	num := func() (int, bool) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		j := i
		if j < len(d) && (d[j] == '-' || d[j] == '+') {
			j++
		}
		for j < len(d) && ((d[j] >= '0' && d[j] <= '9') || d[j] == '.') {
			j++
		}
		if j == i {
			return 0, false
		}
		f, e := strconv.ParseFloat(d[i:j], 64)
		if e != nil {
			return 0, false
		}
		i = j
		if f < 0 {
			return int(f - 0.5), true
		}
		return int(f + 0.5), true
	}
	var last gifPt
	for i < len(d) {
		c := d[i]
		i++
		switch c {
		case ' ', ',':
		case 'M', 'L':
			x, ok1 := num()
			y, ok2 := num()
			if !ok1 || !ok2 {
				return nil, false, fmt.Errorf("bad %c", c)
			}
			last = gifPt{x, y}
			pts = append(pts, last)
		case 'Q':
			cx, ok1 := num()
			cy, ok2 := num()
			x, ok3 := num()
			y, ok4 := num()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				return nil, false, fmt.Errorf("bad Q")
			}
			for k := 1; k <= 16; k++ {
				u := 16 - k
				pts = append(pts, gifPt{
					(u*u*last.x + 2*u*k*cx + k*k*x) / 256,
					(u*u*last.y + 2*u*k*cy + k*k*y) / 256,
				})
			}
			last = gifPt{x, y}
		case 'z', 'Z':
			closed = true
		default:
			return nil, false, fmt.Errorf("unknown command %q", c)
		}
	}
	if len(pts) < 2 {
		return nil, false, fmt.Errorf("path has fewer than 2 points")
	}
	return pts, closed, nil
}

func hasClass(class, want string) bool {
	for _, c := range strings.Fields(class) {
		if c == want {
			return true
		}
	}
	return false
}
