package qrtx

import (
	"fmt"
	"html"
	"sort"
	"strings"
)

// The node graph: a picture in the style of a node editor. Each box is a card
// with one port per link, input ports on its left and output ports on its
// right, named by the box at the other end; a link is a curve from an output
// port to an input port, with no words on the line (the words are in the
// tooltip and the port text). Links are drawn behind the cards. Integer
// arithmetic only, so the same spec gives the same bytes.

const (
	nodeCardW   = 330
	nodeMargin  = 50 // left and right of the cards, where a back link bows out
	nodeHeadH   = 30
	nodePortH   = 20
	nodePadB    = 8
	nodeGapX    = 140 // between two columns of cards, where the links run
	nodeStackY  = 24  // between two cards of one column
	nodePortTxt = 23  // runes of a port name
)

// View values of a spec.
const (
	ViewLayered = "layered"
	ViewNodes   = "nodes"
)

// nodeGraphSpec says the HTML page draws s as a node graph.
func nodeGraphSpec(s DocSpec) bool { return s.View == ViewNodes || s.nodeView }

// nodeCard is where a card stands and where its ports are.
type nodeCard struct {
	x, y, h  int
	ins, out []int // index into links, in port order
}

// nodeBack is how far a link that goes back (to a card at or before its own
// column) bows below its ends, so it is drawn as a loop and not as a straight
// line behind the cards.
const nodeBack = 60

// nodePath is the curve of a link from (sx,sy) to (ex,ey). A link that goes
// forward leaves and enters horizontally; one that goes back loops below.
func nodePath(sx, sy, ex, ey int) string {
	if ex <= sx+20 {
		return fmt.Sprintf("M%d %dC%d %d %d %d %d %d", sx, sy, sx+nodeGapX, sy+nodeBack, ex-nodeGapX, ey+nodeBack, ex, ey)
	}
	k := max(40, (ex-sx)/2)
	return fmt.Sprintf("M%d %dC%d %d %d %d %d %d", sx, sy, sx+k, sy, ex-k, ey, ex, ey)
}

// renderNodes draws the boxes of full as cards and every link between them.
func renderNodes(full DocSpec, flow DocFlow, o svgOpts) string {
	var links []layEdge
	for _, e := range specEdges(full) {
		if e.from != e.to {
			links = append(links, e)
		}
	}
	ids := make([]string, len(full.Nodes))
	byID := map[string]DocNode{}
	for i, n := range full.Nodes {
		ids[i] = n.ID
		byID[n.ID] = n
	}
	layers := layerLayout(ids, links)
	layerOf, slotOf := map[string]int{}, map[string]int{}
	for k, l := range layers {
		for j, id := range l {
			layerOf[id], slotOf[id] = k, j
		}
	}
	card := map[string]*nodeCard{}
	for _, id := range ids {
		card[id] = &nodeCard{}
	}
	for i, e := range links {
		card[e.from].out = append(card[e.from].out, i)
		card[e.to].ins = append(card[e.to].ins, i)
	}
	// ports are ordered by where the box at the other end stands, so a link that
	// goes up leaves from an upper port
	other := func(id string, i int, out bool) int {
		t := links[i].from
		if out {
			t = links[i].to
		}
		return layerOf[t]*1000 + slotOf[t]
	}
	for id, c := range card {
		id := id
		sort.SliceStable(c.out, func(a, b int) bool { return other(id, c.out[a], true) < other(id, c.out[b], true) })
		sort.SliceStable(c.ins, func(a, b int) bool { return other(id, c.ins[a], false) < other(id, c.ins[b], false) })
		c.h = nodeHeadH + max(len(c.ins), len(c.out), 1)*nodePortH + nodePadB
	}
	colH := make([]int, len(layers))
	for k, l := range layers {
		for _, id := range l {
			colH[k] += card[id].h
		}
		colH[k] += max(len(l)-1, 0) * nodeStackY
	}
	tallest := 0
	for _, h := range colH {
		tallest = max(tallest, h)
	}
	for k, l := range layers {
		y := layTop + (tallest-colH[k])/2
		for _, id := range l {
			c := card[id]
			c.x, c.y = nodeMargin+k*(nodeCardW+nodeGapX), y
			y += c.h + nodeStackY
		}
	}
	w := 2*nodeMargin + max(len(layers), 1)*nodeCardW + max(len(layers)-1, 0)*nodeGapX
	legend := legendHeight(full)
	sts := statusesIn(full)
	statusH := 0
	if len(sts) > 0 {
		statusH = 28
	}
	h := layTop + tallest + nodeBack + 24 + legend + statusH + 40 // a back link bows below the cards
	shown := displayLabels(full)
	var b strings.Builder
	cls := "q-flow q-nodes"
	ns := ""
	if !o.inline {
		ns = " xmlns=\"http://www.w3.org/2000/svg\""
		cls = "q-flow"
	}
	fmt.Fprintf(&b, "<svg class=\"%s\"%s data-cw=\"%d\" data-gap=\"%d\" viewBox=\"0 0 %d %d\" width=\"%d\" height=\"%d\" role=\"img\" aria-label=\"%s\">\n", cls, ns, nodeCardW, nodeGapX, w, h, w, h, html.EscapeString(flow.Title))
	fmt.Fprintf(&b, "<rect class=\"bg\" width=\"%d\" height=\"%d\" fill=\"#0f172a\"/>\n", w, h)
	fmt.Fprintf(&b, "<text class=\"ti\" x=\"20\" y=\"28\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"18\" font-weight=\"bold\">%s</text>\n", html.EscapeString(truncRunes(flow.Title, 90)))
	// the port of link i on each of its two cards, as an offset from the card top
	outOff, inOff := make([]int, len(links)), make([]int, len(links))
	for _, id := range ids {
		c := card[id]
		for j, i := range c.out {
			outOff[i] = nodeHeadH + j*nodePortH + nodePortH/2
		}
		for j, i := range c.ins {
			inOff[i] = nodeHeadH + j*nodePortH + nodePortH/2
		}
	}
	for i, e := range links {
		a, c := card[e.from], card[e.to]
		say := shown[e.from] + " → " + shown[e.to]
		if e.label != "" {
			say += ": " + e.label
		}
		fmt.Fprintf(&b, "<g class=\"wire lay\"%s data-fo=\"%d\" data-ti=\"%d\"><title>%s</title><path d=\"%s\" fill=\"none\" stroke=\"#cbd5e1\" stroke-width=\"2\"/></g>\n",
			wireEnds(svgOpts{inline: true}, e.from, e.to), outOff[i], inOff[i], html.EscapeString(say),
			nodePath(a.x+nodeCardW, a.y+outOff[i], c.x, c.y+inOff[i]))
	}
	for _, n := range full.Nodes {
		c := card[n.ID]
		tip := n.Label
		if n.Source != "" {
			tip += " (" + n.Source + ")"
		}
		st, dash := nodeStatus(n), ""
		if st != "" {
			tip += " — " + statusName(st)
		}
		if st == StatusProposed {
			dash = " stroke-dasharray=\"7 4\""
		}
		fmt.Fprintf(&b, "<g class=\"node n-%s\" opacity=\"1\"%s data-x=\"%d\" data-y=\"%d\"><title>%s</title><rect class=\"cd\" x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\" rx=\"8\" fill=\"#1e293b\" stroke=\"%s\" stroke-width=\"2\"%s/>",
			n.ID, nodeFocus(o)+nodeName(o, n.Label), c.x, c.y, html.EscapeString(tip), c.x, c.y, nodeCardW, c.h, nodeColour(full, n), dash)
		fmt.Fprintf(&b, "<line x1=\"%d\" y1=\"%d\" x2=\"%d\" y2=\"%d\" stroke=\"#cbd5e1\" stroke-opacity=\".25\"/>", c.x+1, c.y+nodeHeadH, c.x+nodeCardW-1, c.y+nodeHeadH)
		head := nodePortTxt + 7
		if st != "" {
			head -= 3 // the badge takes the right end of the header
			fmt.Fprintf(&b, "<g class=\"st st-%s\"><title>%s</title>%s</g>", st, html.EscapeString(statusName(st)), statusIcon(st, c.x+nodeCardW-16, c.y+nodeHeadH/2))
		}
		fmt.Fprintf(&b, "<text class=\"nl\" x=\"%d\" y=\"%d\" fill=\"#f1f5f9\" font-family=\"sans-serif\" font-size=\"13\" font-weight=\"bold\">%s</text>", c.x+12, c.y+20, html.EscapeString(truncRunes(shown[n.ID], head)))
		// the words of the link come first in the room there is: a long name is
		// cut so the words stay, and the tooltip has both whole
		portText := func(id string, i int) string {
			name, words := shown[id], ""
			if links[i].label != "" {
				words = " (" + links[i].label + ")"
				if l := len([]rune(words)); len([]rune(name))+l > nodePortTxt {
					name = truncRunes(name, max(6, nodePortTxt-l))
				}
			}
			return truncRunes(name+words, nodePortTxt)
		}
		for _, i := range c.ins {
			y := c.y + inOff[i]
			fmt.Fprintf(&b, "<circle class=\"ar head\" cx=\"%d\" cy=\"%d\" r=\"4\" fill=\"#cbd5e1\"/><text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"sans-serif\" font-size=\"11\">%s</text>", c.x, y, c.x+10, y+4, html.EscapeString(portText(links[i].from, i)))
		}
		for _, i := range c.out {
			y := c.y + outOff[i]
			fmt.Fprintf(&b, "<circle class=\"ar head\" cx=\"%d\" cy=\"%d\" r=\"4\" fill=\"#cbd5e1\"/><text class=\"ns\" x=\"%d\" y=\"%d\" fill=\"#94a3b8\" font-family=\"sans-serif\" font-size=\"11\" text-anchor=\"end\">%s</text>", c.x+nodeCardW, y, c.x+nodeCardW-10, y+4, html.EscapeString(portText(links[i].to, i)))
		}
		b.WriteString("</g>\n")
	}
	b.WriteString(legendSVGFor(full, full, layTop+tallest+nodeBack+24))
	b.WriteString(statusLegendSVG(sts, layTop+tallest+nodeBack+24+legend+4))
	b.WriteString("</svg>\n")
	return b.String()
}

// nodeScript drags a card of a node graph and redraws the links that start or
// end at it. A press that moves no more than a few pixels is a click, which
// opens a linked diagram. It is written only into a page that has a node graph.
const nodeScript = `<script>
(function(){
function at(n){return[+n.dataset.x+(+n.dataset.dx||0),+n.dataset.y+(+n.dataset.dy||0)]}
function redraw(svg,l){var a=svg.querySelector('.n-'+l.dataset.from),b=svg.querySelector('.n-'+l.dataset.to);if(!a||!b)return;
var cw=+svg.dataset.cw,A=at(a),B=at(b),sx=A[0]+cw,sy=A[1]+ +l.dataset.fo,ex=B[0],ey=B[1]+ +l.dataset.ti,g=+svg.dataset.gap,k=Math.max(40,(ex-sx)/2),d;
if(ex<=sx+20)d='M'+sx+' '+sy+'C'+(sx+g)+' '+(sy+60)+' '+(ex-g)+' '+(ey+60)+' '+ex+' '+ey;
else d='M'+sx+' '+sy+'C'+(sx+k)+' '+sy+' '+(ex-k)+' '+ey+' '+ex+' '+ey;
l.querySelector('path').setAttribute('d',d)}
var d=null;
document.addEventListener('pointerdown',function(e){if(d)return;var n=e.target.closest&&e.target.closest('svg.q-nodes .node');if(!n||e.button!==0)return;
var s=n.ownerSVGElement,m=s.getScreenCTM();d={n:n,s:s,id:e.pointerId,x:e.clientX,y:e.clientY,ox:+n.dataset.dx||0,oy:+n.dataset.dy||0,k:m?m.a||1:1,moved:0};
try{n.setPointerCapture(e.pointerId)}catch(x){}});
document.addEventListener('pointermove',function(e){if(!d||e.pointerId!==d.id)return;var dx=(e.clientX-d.x)/d.k,dy=(e.clientY-d.y)/d.k;d.moved=Math.max(d.moved,Math.hypot(e.clientX-d.x,e.clientY-d.y));
if(d.moved<=4)return;var n=d.n;n.dataset.dx=Math.round(d.ox+dx);n.dataset.dy=Math.round(d.oy+dy);n.setAttribute('transform','translate('+n.dataset.dx+' '+n.dataset.dy+')');
var id=(n.getAttribute('class').match(/n-(\S+)/)||[])[1];d.s.querySelectorAll('.wire[data-from]').forEach(function(l){if(l.dataset.from===id||l.dataset.to===id)redraw(d.s,l)})});
function end(e){if(!d||e.pointerId!==d.id)return;var x=d;d=null;if(x.moved<=4&&x.n.classList.contains('opens'))document.dispatchEvent(new CustomEvent('qopen',{detail:x.n.dataset.go}))}
document.addEventListener('pointerup',end);document.addEventListener('pointercancel',function(e){if(d&&e.pointerId===d.id)d=null});
})();
</script>
`
