package qrtx

import "sort"

// Arrows that keep off the boxes. An arrow is drawn as a curve between its two
// boxes. When the curve would cross a box in between, the arrow is drawn as a
// polyline through the free space instead: the vertical corridors between the
// columns of a row and the horizontal channels between rows. Boxes never stand
// in a corridor or a channel, so such a line meets no box. Integer arithmetic
// only, so the same spec gives the same bytes.

const (
	routePad  = 4  // clearance a curve keeps from a box that is not its own
	routeStep = 8  // the curve is checked every this many pixels
	routeLane = 20 // widest distance between two lines that share a corridor
	// routeMinLane is the least distance kept between two lines that share a
	// corridor; more lines than fit at this distance crowd at the edges of the gap
	routeMinLane = 10
)

// layGeom is where the boxes of a picture stand.
type layGeom struct {
	boxH, cols, rows int
	pos              map[string]layerBox
	colOf, rowOf     map[string]int
	rowY, rowH       []int
	width, bottom    int // the picture width, and the bottom of the last row
}

// layRoute is the drawing of one arrow: a quadratic curve (sx..ey), or, when
// the curve is not clear of the boxes, the points of a polyline.
type layRoute struct {
	ok             bool
	curve          bool
	sx, sy, cx, cy int
	ex, ey         int
	pts            [][2]int
}

// corridorX is the middle and half width of vertical corridor k, the gap left
// of column k (k = cols is the margin on the right).
func (g layGeom) corridorX(k int) (int, int) {
	switch {
	case k <= 0:
		return layMargin / 2, layMargin / 2
	case k >= g.cols:
		return g.width - layMargin/2, layMargin / 2
	}
	return layMargin + k*(layBoxW+layGapX) - layGapX/2, layGapX / 2
}

// channelY is the middle and half height of horizontal channel r, the gap above
// row r (r = rows is the space under the last row).
func (g layGeom) channelY(r int) (int, int) {
	switch {
	case r <= 0:
		return layTop - 14, 6
	case r >= g.rows:
		return g.bottom + 14, 6
	}
	return g.rowY[r] - layRowGap/2, layRowGap / 2
}

// curveBends is the control point of the curve from (sx,sy) to (ex,ey): the
// middle of the line, pushed aside when the arrow does not go to the next layer.
func curveBends(sx, sy, ex, ey int, bend bool) (int, int) {
	cx, cy := (sx+ex)/2, (sy+ey)/2
	if bend {
		cx, cy = cx-(ey-sy)/6, cy+(ex-sx)/6
	}
	return cx, cy
}

// curveClear says the curve keeps off every box: a box of its own ends may be
// touched at the border, any other box is kept routePad away.
func (g layGeom) curveClear(from, to string, sx, sy, cx, cy, ex, ey int) bool {
	n := min((iabs(ex-sx)+iabs(ey-sy))/routeStep+2, 400)
	for k := 0; k <= n; k++ {
		a, b, c := (n-k)*(n-k), 2*k*(n-k), k*k
		px, py := (a*sx+b*cx+c*ex)/(n*n), (a*sy+b*cy+c*ey)/(n*n)
		for id, q := range g.pos {
			pad := routePad
			if id == from || id == to {
				pad = -2
			}
			if px > q.x-pad && px < q.x+layBoxW+pad && py > q.y-pad && py < q.y+g.boxH+pad {
				return false
			}
		}
	}
	return true
}

// laneOffset is where the idx-th of n lines that share a gap of half width
// `half` runs, from the middle; it never leaves the gap.
func laneOffset(idx, n, half int) int {
	if n <= 1 {
		return 0
	}
	s := min(routeLane, max(routeMinLane, (2*half-12)/(n-1)))
	off := (2*idx - (n - 1)) * s / 2
	lim := max(0, half-3)
	return max(-lim, min(lim, off))
}

// sideOffset is how far from the middle of a side the next rerouted arrow
// leaves or enters: above, below, further above, further below, and so on,
// kept inside the box.
func (g layGeom) sideOffset(slots map[string]int, key string) int {
	n := slots[key]
	slots[key] = n + 1
	d := 14 + 12*((n%4)/2)
	if n%2 == 1 {
		d = -d
	}
	lim := max(0, g.boxH/2-6)
	return max(-lim, min(lim, -d))
}

// routeEdges draws every arrow: its curve when that is clear of the boxes, and
// otherwise a polyline through corridors and channels. The result runs along
// edges; an arrow with a missing box or from a box to itself has ok == false.
func routeEdges(g layGeom, edges []layEdge, layerOf map[string]int) []layRoute {
	routes := make([]layRoute, len(edges))
	type plan struct {
		xa, ya, xb, yb int
		kA, kB, ch     int // corridors at the two ends, and the channel (-1: none)
	}
	plans := map[int]plan{}
	corr := map[int][]int{} // corridor -> arrows that use it, in order
	chan_ := map[int][]int{}
	slots := map[string]int{} // rerouted arrows met so far on each side of each box
	for i, e := range edges {
		a, okA := g.pos[e.from]
		c, okC := g.pos[e.to]
		if !okA || !okC || e.from == e.to {
			continue
		}
		x1, y1, x2, y2 := a.x+layBoxW/2, a.y+g.boxH/2, c.x+layBoxW/2, c.y+g.boxH/2
		dx, dy := x2-x1, y2-y1
		t := 1 << 30
		if dx != 0 {
			t = min(t, layBoxW/2*1000/iabs(dx))
		}
		if dy != 0 {
			t = min(t, g.boxH/2*1000/iabs(dy))
		}
		sx, sy := x1+dx*t/1000, y1+dy*t/1000
		ex, ey := x2-dx*t/1000, y2-dy*t/1000
		cx, cy := curveBends(sx, sy, ex, ey, iabs(layerOf[e.to]-layerOf[e.from]) != 1)
		if g.curveClear(e.from, e.to, sx, sy, cx, cy, ex, ey) {
			routes[i] = layRoute{ok: true, curve: true, sx: sx, sy: sy, cx: cx, cy: cy, ex: ex, ey: ey}
			continue
		}
		p := plan{ya: y1, yb: y2, ch: -1}
		cA, cB := g.colOf[e.from], g.colOf[e.to]
		if cB == cA && cA == g.cols-1 && cA > 0 {
			// two boxes of the last column: by the corridor on their left, the
			// margin on the right is too narrow for the words of the arrow
			p.xa, p.kA = a.x, cA
			p.xb, p.kB = c.x, cB
		} else if cB > cA || cB == cA {
			p.xa, p.kA = a.x+layBoxW, cA+1
			if cB == cA {
				p.xb, p.kB = c.x+layBoxW, cB+1
			} else {
				p.xb, p.kB = c.x, cB
			}
		} else {
			p.xa, p.kA = a.x, cA
			p.xb, p.kB = c.x+layBoxW, cB+1
		}
		// leave and enter a little off the middle of the side, so a rerouted
		// arrow does not start where the straight arrow of its box does
		sideA, sideB := "R", "R"
		if p.xa == a.x {
			sideA = "L"
		}
		if p.xb == c.x {
			sideB = "L"
		}
		p.ya += g.sideOffset(slots, e.from+sideA)
		p.yb += g.sideOffset(slots, e.to+sideB)
		rA, rB := g.rowOf[e.from], g.rowOf[e.to]
		if p.kA != p.kB {
			switch {
			case rB > rA:
				p.ch = rA + 1
			case rB < rA:
				p.ch = rA
			case (y1+y2)/2 < g.rowY[rA]+g.rowH[rA]/2:
				p.ch = rA
			default:
				p.ch = rA + 1
			}
			chan_[p.ch] = append(chan_[p.ch], i)
		}
		corr[p.kA] = append(corr[p.kA], i)
		if p.kB != p.kA {
			corr[p.kB] = append(corr[p.kB], i)
		}
		plans[i] = p
	}
	lane := func(users []int, i, half int) int {
		return laneOffset(sort.SearchInts(users, i), len(users), half)
	}
	for i, p := range plans {
		lx := func(k int) int {
			x, half := g.corridorX(k)
			return x + lane(corr[k], i, half)
		}
		var pts [][2]int
		pts = append(pts, [2]int{p.xa, p.ya}, [2]int{lx(p.kA), p.ya})
		if p.ch >= 0 {
			cy, half := g.channelY(p.ch)
			cy += lane(chan_[p.ch], i, half)
			pts = append(pts, [2]int{lx(p.kA), cy}, [2]int{lx(p.kB), cy})
		}
		pts = append(pts, [2]int{lx(p.kB), p.yb}, [2]int{p.xb, p.yb})
		routes[i] = layRoute{ok: true, pts: tidyPoints(pts)}
	}
	return routes
}

// labelSpots are the places on an arrow where its words may go, best first: for
// a curve the middle and then points either side of it, for a polyline the
// middle of each straight stretch, the long horizontal ones first (a label is
// wider than a corridor).
func labelSpots(rt layRoute) [][2]int {
	var out [][2]int
	if rt.curve {
		for _, k := range [...]int{8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13} {
			a, b, c := (16-k)*(16-k), 2*k*(16-k), k*k
			out = append(out, [2]int{(a*rt.sx + b*rt.cx + c*rt.ex) / 256, (a*rt.sy + b*rt.cy + c*rt.ey) / 256})
		}
		return out
	}
	type stretch struct {
		x, y, n int
		horiz   bool
	}
	var ss []stretch
	for i := 1; i < len(rt.pts); i++ {
		p, q := rt.pts[i-1], rt.pts[i]
		ss = append(ss, stretch{(p[0] + q[0]) / 2, (p[1] + q[1]) / 2, iabs(p[0]-q[0]) + iabs(p[1]-q[1]), p[1] == q[1]})
	}
	sort.SliceStable(ss, func(i, j int) bool {
		if ss[i].horiz != ss[j].horiz {
			return ss[i].horiz
		}
		return ss[i].n > ss[j].n
	})
	for _, s := range ss {
		out = append(out, [2]int{s.x, s.y})
	}
	return out
}

// tidyPoints drops a point that repeats the one before it or lies on the
// straight line between its neighbours.
func tidyPoints(pts [][2]int) [][2]int {
	var out [][2]int
	for _, p := range pts {
		if n := len(out); n > 0 && out[n-1] == p {
			continue
		}
		for len(out) >= 2 {
			a, b := out[len(out)-2], out[len(out)-1]
			if (a[0] == b[0] && b[0] == p[0]) || (a[1] == b[1] && b[1] == p[1]) {
				out = out[:len(out)-1]
				continue
			}
			break
		}
		out = append(out, p)
	}
	return out
}

// routePoints are points along an arrow, about every 6 pixels, for checking
// that words stay off the lines of other arrows.
func routePoints(rt layRoute) [][2]int {
	var out [][2]int
	if rt.curve {
		n := min((iabs(rt.ex-rt.sx)+iabs(rt.ey-rt.sy))/6+2, 400)
		for k := 0; k <= n; k++ {
			a, b, c := (n-k)*(n-k), 2*k*(n-k), k*k
			out = append(out, [2]int{(a*rt.sx + b*rt.cx + c*rt.ex) / (n * n), (a*rt.sy + b*rt.cy + c*rt.ey) / (n * n)})
		}
		return out
	}
	for i := 1; i < len(rt.pts); i++ {
		p, q := rt.pts[i-1], rt.pts[i]
		n := max(iabs(q[0]-p[0])+iabs(q[1]-p[1]), 1) / 6
		for k := 0; k <= n; k++ {
			out = append(out, [2]int{p[0] + (q[0]-p[0])*k/max(n, 1), p[1] + (q[1]-p[1])*k/max(n, 1)})
		}
	}
	return out
}
