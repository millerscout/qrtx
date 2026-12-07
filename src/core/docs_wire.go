package qrtx

import (
	"fmt"
	"math"
)

// The arrows of the step diagram. An arrow keeps a clear gap to the box it
// leaves and the box it meets, runs as a straight line when nothing stands in
// its way and bends only to go round a box, and ends in a head of its own, so
// the head can bounce when its step plays. Integer arithmetic for the layout;
// the head's corners are rounded to whole pixels, so the bytes are stable.

const (
	wireGap    = 15 // the clear space between an arrow and each box it joins
	wireHeadL  = 14 // the length of the arrowhead
	wireHeadW  = 7  // half the width of the arrowhead
	wireMinLen = 30 // the least visible length of an arrow: its head and a little line
)

// wireInset moves both ends of the segment toward each other by wireGap, or by
// less when the boxes are so close that the arrow would shrink below wireMinLen.
func wireInset(sx, sy, ex, ey int) (int, int, int, int) {
	dx, dy := ex-sx, ey-sy
	l := isqrt(dx*dx + dy*dy)
	if l == 0 {
		return sx, sy, ex, ey
	}
	g := min(wireGap, max(0, (l-wireMinLen)/2))
	ox, oy := dx*g/l, dy*g/l
	return sx + ox, sy + oy, ex - ox, ey - oy
}

// wireStraightClear reports whether the segment keeps off every box in others,
// with routePad to spare.
func wireStraightClear(sx, sy, ex, ey int, others []slot) bool {
	dx, dy := ex-sx, ey-sy
	n := max(1, isqrt(dx*dx+dy*dy)/routeStep)
	for i := 0; i <= n; i++ {
		x, y := sx+dx*i/n, sy+dy*i/n
		for _, o := range others {
			if x > o.x-routePad && x < o.x+svgBoxW+routePad && y > o.y-routePad && y < o.y+svgBoxH+routePad {
				return false
			}
		}
	}
	return true
}

// wireHead is the path of the arrowhead whose tip is (tx,ty), pointing away
// from (fx,fy).
func wireHead(tx, ty, fx, fy int) string {
	dx, dy := float64(tx-fx), float64(ty-fy)
	l := math.Hypot(dx, dy)
	if l == 0 {
		dx, dy, l = 1, 0, 1
	}
	ux, uy := dx/l, dy/l
	bx, by := float64(tx)-ux*wireHeadL, float64(ty)-uy*wireHeadL
	px, py := -uy*wireHeadW, ux*wireHeadW
	return fmt.Sprintf("M%d %dL%d %dL%d %dz", tx, ty, int(math.Round(bx+px)), int(math.Round(by+py)), int(math.Round(bx-px)), int(math.Round(by-py)))
}

// wireHeadStyle makes the head scale about its tip.
func wireHeadStyle(tx, ty int) string {
	return fmt.Sprintf("transform-box:view-box;transform-origin:%dpx %dpx", tx, ty)
}

// bounceFrames is the keyframes of an arrowhead that stays still, bounces for
// the window of a step starting at a and lasting step, and stays still again.
func bounceFrames(a, step, loop int) string {
	at := func(f int) string { return pct(a+step*f/100, loop) }
	first := ""
	if a > 0 {
		first = "0%{transform:scale(1)}"
	}
	return fmt.Sprintf("%s%s{transform:scale(1)}%s{transform:scale(1.6)}%s{transform:scale(.88)}%s{transform:scale(1.15)}%s{transform:scale(1)}100%%{transform:scale(1)}",
		first, pct(a, loop), at(18), at(36), at(52), at(66))
}
