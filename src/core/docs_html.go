package qrtx

import (
	"fmt"
	"html"
	"strings"
)

// RenderHTML writes one self-contained page for a set of specs: a tab per
// flow, previous and next buttons, and the step text in a side panel. It makes
// no network request: the CSP forbids one, nothing is linked, and the only
// script is inline.

const htmlHead = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:">
<title>{{title}}</title>
<style>
:root{--bg:#0b1220;--fg:#e2e8f0;--mut:#94a3b8;--card:#111a2e;--line:#243049;--acc:#38bdf8}
:root.light{--bg:#f8fafc;--fg:#0f172a;--mut:#475569;--card:#ffffff;--line:#cbd5e1;--acc:#0369a1}
body{margin:0;background:var(--bg);color:var(--fg);font:15px/1.5 system-ui,sans-serif}
header{display:flex;justify-content:space-between;align-items:center;padding:12px 20px;border-bottom:1px solid var(--line)}
h1{font-size:18px;margin:0}h2{font-size:16px;margin:24px 20px 8px}
button{background:var(--card);color:var(--fg);border:1px solid var(--line);border-radius:6px;padding:6px 12px;cursor:pointer;font:inherit}
button.on{border-color:var(--acc);color:var(--acc)}
.tabs{display:flex;gap:8px;flex-wrap:wrap;margin:0 20px 10px}
.view{margin:0 20px 20px;display:none}.view.show{display:block}
.stage{display:flex;gap:16px;flex-wrap:wrap;align-items:flex-start}
.vp{position:relative;overflow:hidden;flex:2;min-width:320px;height:560px;min-height:200px;max-height:560px;border:1px solid var(--line);border-radius:8px;cursor:grab;touch-action:none;user-select:none}
.vp.drag{cursor:grabbing}
.pz{position:absolute;left:0;top:0;transform-origin:0 0}
.pz svg{display:block;max-width:none}
.zoom{position:absolute;right:8px;top:8px;display:flex;gap:4px;z-index:1}
.zoom button{padding:2px 8px}
.panel{min-width:240px;flex:1;background:var(--card);border:1px solid var(--line);border-radius:8px;padding:12px}
.ctl{display:flex;gap:8px;margin-bottom:10px}
svg .cap{display:none}
svg .wire{opacity:.25}svg .wire.cur{opacity:1;stroke-width:3}svg .wire.done{opacity:.6}
svg .wire.lay{opacity:.85}svg .wire.lay.cur{opacity:1}svg .wire.lay.cur path{stroke-width:3}
.vp.tall{height:78vh}
svg .node.hot rect,svg .node.hot ellipse,svg .node.hot circle:not(.head){stroke-width:4}
svg .opens{cursor:pointer}svg .opens:hover rect,svg .opens:hover ellipse,svg .opens:hover circle:not(.head),svg .opens:focus rect,svg .opens:focus ellipse,svg .opens:focus circle:not(.head){stroke:var(--acc);stroke-width:4}svg .opens:focus{outline:2px solid var(--acc);outline-offset:2px}
.crumbs{display:flex;gap:12px;align-items:center;margin:0;padding:10px 20px;position:sticky;top:0;z-index:5;background:var(--bg);border-bottom:1px solid var(--line)}.crumbs[hidden]{display:none}
.crumbs ol{display:flex;gap:0;flex-wrap:wrap;align-items:center;list-style:none;margin:0;padding:0;color:var(--mut)}
.crumbs li{display:flex;align-items:center}
.crumbs li+li::before{content:"\2192";color:var(--mut);margin:0 8px;font-size:16px}
.crumbs a,.crumbs .cur{display:inline-block;padding:3px 12px;border:2px solid var(--line);border-radius:999px;background:var(--card);font-size:13px;line-height:1.4}
.crumbs .cur{border-color:var(--acc);color:var(--fg);font-weight:600}
.crumbs a{color:var(--acc);text-decoration:none}.crumbs a:hover,.crumbs a:focus{border-color:var(--acc)}
.hint,.note{margin:0 20px 10px;color:var(--mut);font-size:14px}
.view h2{margin:16px 0 8px}.view .hint,.view .note{margin:0 0 10px}
.sr{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
#theme{padding:2px 10px;font-size:18px;line-height:1.4}
#lblmode{padding:2px 10px;font-size:13px;margin-left:8px}html.plain svg .lbl rect.bd{fill:none;stroke:none}
html.plain svg .lbl text.bt{paint-order:stroke;stroke:var(--q-bg,#0f172a);stroke-width:4px;stroke-linejoin:round}
</style>
<noscript><style>.view{display:block}</style></noscript>
</head>
<body>
<header><h1>{{title}}</h1><button id="theme" type="button" aria-label="Switch light or dark" title="Switch light or dark">◐</button><button id="lblmode" type="button" aria-pressed="false" title="Draw the words of the arrows with or without a box">Labels: boxed</button></header>
<nav class="crumbs" id="crumbs" aria-label="Breadcrumb" hidden><ol id="trail"></ol></nav>
`

// The guidance lines under a heading. A view whose boxes open other diagrams
// gets one; a page with nothing to open gets none.
const (
	HTMLHintOpens = "Click a box to open the diagram behind it. Drag to move, scroll to zoom."
	HTMLHintFlow  = "Press Next to follow the steps, or click a box to open the diagram behind it."
)

const htmlTail = `<script>
(function(){
var st={},curId='';
var sel={};
function gid(i){return i.split('-')[1]}
function show(id){curId=id;var top=!(id in par);if(top)sel[gid(id)]=id;
document.querySelectorAll('.view').forEach(function(v){var on=v.id===id||(top&&!(v.id in par)&&sel[gid(v.id)]===v.id);v.classList.toggle('show',on);
if(on){if(!(v.id in st))st[v.id]=0;paint(v.id);var vp=v.querySelector('.vp');if(vp&&!vp._u)fit(vp)}})}
var nviews=document.querySelectorAll('.view').length;
function chain(id){var out=[id],seen={};seen[id]=1;var p=upOf(id);while(p&&!seen[p]&&out.length<nviews){seen[p]=1;out.unshift(p);p=upOf(p)}return out}
function trail(){var t=document.getElementById('trail');t.textContent='';var ids=chain(curId);ids.forEach(function(id,i){var li=document.createElement('li'),v=document.getElementById(id),name=v?v.dataset.title:id;
if(i===ids.length-1){var s=document.createElement('span');s.className='cur';s.textContent=name;li.appendChild(s);li.setAttribute('aria-current','page')}else{var a=document.createElement('a');a.href='#'+id;a.dataset.crumb=id;a.textContent=name;li.appendChild(a)}t.appendChild(li)})}
var par={};
document.querySelectorAll('.view[data-opens]').forEach(function(v){var m=JSON.parse(v.dataset.opens);Object.keys(m).forEach(function(k){var t=m[k];if(t.indexOf('.html#')<0&&t!==v.id&&!(t in par))par[t]=v.id})});
document.querySelectorAll('.view').forEach(function(v){if(!(v.id in par)&&!(gid(v.id) in sel))sel[gid(v.id)]=v.id});
function upOf(id){if(par[id])return par[id];var s=id.split('-')[1],f=s&&document.querySelector('.view[id^="v-'+s+'-"]');return f&&f.id!==id&&par[f.id]||''}
function up(){var p=upOf(curId);if(p)go(p,true)}
function land(id,push){show(id);try{if(push)history.pushState({v:id},'','#'+id);else history.replaceState({v:id},'','#'+id)}catch(e){if(push)location.hash=id}trail()}
function go(h,keep){if(h.indexOf('.html#')>0){location.href=h;return}
var vp=document.getElementById(h).querySelector('.vp');if(!keep){vp._z=null;vp._u=0}land(h,true)}
window.addEventListener('popstate',function(e){var id=(e.state&&e.state.v)||location.hash.slice(1),v=document.getElementById(id);if(v&&v.classList.contains('view')){show(id);trail()}});
function zs(vp){return vp._z||(vp._z={k:1,x:0,y:0})}
function put(vp){var z=zs(vp);vp.querySelector('.pz').style.transform='translate('+z.x+'px,'+z.y+'px) scale('+z.k+')'}
function fit(vp){if(!vp.clientWidth||!vp.clientHeight)return;var s=vp.querySelector('svg'),w=+s.getAttribute('width'),h=+s.getAttribute('height'),z=zs(vp),k=Math.min(vp.clientWidth/w,vp.clientHeight/h);
z.k=k;z.x=(vp.clientWidth-w*k)/2;z.y=(vp.clientHeight-h*k)/2;vp._u=0;put(vp)}
function zoomAt(vp,f,cx,cy){var z=zs(vp),k=Math.max(.1,Math.min(8,z.k*f)),r=k/z.k;z.x=cx-(cx-z.x)*r;z.y=cy-(cy-z.y)*r;z.k=k;vp._u=1;put(vp)}
function mid(vp){return[vp.clientWidth/2,vp.clientHeight/2]}
document.querySelectorAll('.vp').forEach(function(vp){var drag=null;
vp.addEventListener('pointerdown',function(e){if(e.button!==0||e.target.closest('.zoom')||e.target.closest('svg.q-nodes .node'))return;
var z=zs(vp);drag={x:e.clientX,y:e.clientY,ox:z.x,oy:z.y,hit:e.target.closest('.opens'),moved:0};vp.setPointerCapture(e.pointerId);vp.classList.add('drag')});
vp.addEventListener('pointermove',function(e){if(!drag)return;drag.moved=Math.max(drag.moved,Math.hypot(e.clientX-drag.x,e.clientY-drag.y));var z=zs(vp);z.x=drag.ox+e.clientX-drag.x;z.y=drag.oy+e.clientY-drag.y;if(drag.moved>4)vp._u=1;put(vp)});
function end(){drag=null;vp.classList.remove('drag')}
vp.addEventListener('pointerup',function(e){var d=drag;end();if(d&&d.hit&&Math.max(d.moved,Math.hypot(e.clientX-d.x,e.clientY-d.y))<=4)go(d.hit.dataset.go)});vp.addEventListener('pointercancel',end);
vp.addEventListener('wheel',function(e){e.preventDefault();var b=vp.getBoundingClientRect();zoomAt(vp,Math.exp(-e.deltaY*.0015),e.clientX-b.left,e.clientY-b.top)},{passive:false});
vp.addEventListener('dblclick',function(e){if(!e.target.closest('.zoom'))fit(vp)});
var sv=vp.querySelector('svg');if(sv){vp.style.height='auto';vp.style.aspectRatio=sv.getAttribute('width')+'/'+sv.getAttribute('height')}
if(window.ResizeObserver)new ResizeObserver(function(){if(!vp._u)fit(vp)}).observe(vp)});
function paint(id){var v=document.getElementById(id),n=+v.dataset.steps,k=st[id];
v.querySelectorAll('.wire').forEach(function(w){var m=w.getAttribute('class').match(/\bs(\d+)\b/);if(!m)return;var s=+m[1];w.classList.toggle('cur',s===k);w.classList.toggle('done',k>0&&s<k)});
v.querySelectorAll('.node').forEach(function(nd){nd.classList.remove('hot')});
var li=k?v.querySelector('.steps li:nth-child('+k+')'):null;v.querySelector('.say').textContent=li?li.dataset.say:'';
if(li)li.dataset.nodes.split(' ').forEach(function(x){var e=v.querySelector('.n-'+x);if(e)e.classList.add('hot')});
v.querySelector('.pos').textContent=k?'Step '+k+' of '+n:n+' steps'}
document.addEventListener('click',function(e){var t=e.target;
var cr=t.closest&&t.closest('a[data-crumb]');if(cr){e.preventDefault();go(cr.dataset.crumb,true)}
var v=t.closest&&t.closest('.view');
if(t.classList.contains('next')&&v){st[v.id]=Math.min(+v.dataset.steps,st[v.id]+1);paint(v.id)}
if(t.classList.contains('prev')&&v){st[v.id]=Math.max(0,st[v.id]-1);paint(v.id)}
var zp=t.closest&&t.closest('.zoom');
if(zp){var vp=zp.parentNode,c=mid(vp);
if(t.classList.contains('zin'))zoomAt(vp,1.25,c[0],c[1]);
if(t.classList.contains('zout'))zoomAt(vp,.8,c[0],c[1]);
if(t.classList.contains('zfit'))fit(vp)}
if(t.id==='theme')document.documentElement.classList.toggle('light');
if(t.id==='lblmode'){var p=document.documentElement.classList.toggle('plain');t.setAttribute('aria-pressed',p);t.textContent=p?'Labels: plain':'Labels: boxed'}});
document.querySelectorAll('.view[data-opens]').forEach(function(v){var m=JSON.parse(v.dataset.opens);Object.keys(m).forEach(function(k){var e=v.querySelector('.n-'+k);if(!e)return;
e.classList.add('opens');e.setAttribute('tabindex','0');e.setAttribute('role','link');e.dataset.go=m[k];var tv=document.getElementById(m[k].split('#').pop());e.setAttribute('aria-label','Open '+(tv?tv.dataset.title:m[k]))})});
document.addEventListener('qopen',function(e){go(e.detail)});
document.addEventListener('keydown',function(e){var t=e.target;if(e.altKey&&e.key==='ArrowUp'){e.preventDefault();up();return}if(e.key==='Enter'&&t.classList&&t.classList.contains('opens'))go(t.dataset.go)});
window.addEventListener('hashchange',function(){var id=location.hash.slice(1),v=document.getElementById(id);if(v&&v.classList.contains('view')&&id!==curId){show(id);trail()}});
if(document.querySelector('[data-opens]'))document.getElementById('crumbs').hidden=false;
if(!document.querySelector('svg .lbl'))document.getElementById('lblmode').hidden=true;
var first=document.getElementById(location.hash.slice(1));if(!first||!first.classList.contains('view'))first=document.getElementById(document.body.dataset.first||'')||document.querySelector('.view');
if(first)land(first.id,false)})();
</script>
` + htmlHoverScript + cardScript + `</body>
</html>
`

// themeCSS is the palette of the flow diagrams on the page: the custom
// properties for the dark page and, under .light, for the light page, so the
// Light / dark button recolours the inline diagrams with the page, and the
// rules that read them (the same rules the standalone SVG carries).
func themeCSS() string {
	return ":root{" + themeVars(false) + "}\n:root.light{" + themeVars(true) + "}\n" + themeRules()
}

// htmlHoverCSS dims every box and wire of a flow diagram except the ones the
// hover script marks, and gives a focused box a visible outline. The dimming
// is a class on the svg, so removing it restores whatever the step state shows.
const htmlHoverCSS = `svg.q-all .wire.lay{opacity:.35}
svg.q-flow.hov .node{opacity:.3}svg.q-flow.hov .wire,svg.q-flow.hov [data-from]{opacity:.12}
svg.q-flow.hov .node.hl,svg.q-flow.hov .wire.hl,svg.q-flow.hov [data-from].hl{opacity:1}
svg.q-flow .node{outline:none}svg.q-flow .node:focus-visible rect,svg.q-flow .node:focus-visible ellipse,svg.q-flow .node:focus-visible circle:not(.head){stroke:var(--acc);stroke-width:4}
`

// htmlHoverScript highlights the box under the pointer, or focused, and the
// wires and boxes it touches. It is a script of its own and never writes the
// step state of the page script.
const htmlHoverScript = `<script>
(function(){
function clear(s){s.classList.remove('hov');s.querySelectorAll('.hl').forEach(function(e){e.classList.remove('hl')})}
function light(nd){var s=nd.closest('svg.q-flow'),m=nd.getAttribute('class').match(/n-(\S+)/);if(!s||!m)return;clear(s);
var id=m[1],on={};on[id]=1;
s.querySelectorAll('[data-from]').forEach(function(w){var a=w.getAttribute('data-from'),z=w.getAttribute('data-to');if(a===id||z===id){w.classList.add('hl');on[a]=1;on[z]=1}});
Object.keys(on).forEach(function(k){var e=s.querySelector('.n-'+k);if(e)e.classList.add('hl')});
s.classList.add('hov')}
function node(e){return e.target.closest?e.target.closest('svg.q-flow .node'):null}
['mouseover','focusin'].forEach(function(t){document.addEventListener(t,function(e){var n=node(e);if(n)light(n)})});
['mouseout','focusout'].forEach(function(t){document.addEventListener(t,function(e){var n=node(e);if(!n)return;var s=n.closest('svg.q-flow');clear(s);
var a=document.activeElement;if(a&&a!==n&&a.classList&&a.classList.contains('node')&&a.closest('svg.q-flow')===s)light(a)})});
})();
</script>
`

// htmlMotion animates the arrows of the inline diagrams as running dashes. It is
// written only for --animate-local, and only plays when the reader has not asked
// for reduced motion.
const htmlMotion = `@media (prefers-reduced-motion: no-preference){
svg .wire path.base,svg .wire>path:first-of-type{stroke-dasharray:8 8;animation:qdash 1.2s linear infinite}
@keyframes qdash{to{stroke-dashoffset:-16}}
svg.q-flow .wire.cur .ah{animation:qbounce .55s ease-out}
@keyframes qbounce{0%{transform:scale(1)}30%{transform:scale(1.6)}55%{transform:scale(.88)}75%{transform:scale(1.15)}100%{transform:scale(1)}}}
`

// htmlViewport wraps an inline svg in the pan and zoom viewport.
const htmlViewportOpen = "<div class=\"vp\"><div class=\"zoom\"><button type=\"button\" class=\"zin\" aria-label=\"Zoom in\">+</button><button type=\"button\" class=\"zout\" aria-label=\"Zoom out\">−</button><button type=\"button\" class=\"zfit\">Fit</button></div><div class=\"pz\">"

// viewHint is the guidance line of a view: only a view with boxes that open
// something gets one, and the one for a flow with steps names Next.
func viewHint(attrs string, steps int) string {
	if !strings.Contains(attrs, " data-opens=") {
		return ""
	}
	h := HTMLHintOpens
	if steps > 0 {
		h = HTMLHintFlow
	}
	return "<p class=\"hint\">" + html.EscapeString(h) + "</p>\n"
}

// withAlt gives an inline svg a title and a description, the text alternative
// that assistive tools read, and returns the svg unchanged when it has no
// opening tag to put them in.
func withAlt(svg, title, desc string) string {
	i := strings.Index(svg, ">")
	if i < 0 {
		return svg
	}
	return svg[:i+1] + "<title>" + html.EscapeString(title) + "</title><desc>" + html.EscapeString(desc) + "</desc>" + svg[i+1:]
}

// stepSay is the one sentence of the panel for a step: its own label, or the
// two boxes when it has none. It does not repeat the labels of the boxes when
// the step says something.
func stepSay(from, to, label string) string {
	if label != "" {
		return label
	}
	return from + " → " + to
}

// flowAlt lists the boxes and the steps of one flow in words.
func flowAlt(s DocSpec, f DocFlow) string {
	if s.allGraph {
		return allGraphAlt(s)
	}
	label := map[string]string{}
	var boxes []string
	for _, n := range s.Nodes {
		label[n.ID] = n.Label
	}
	for _, n := range usedNodes(s, f).Nodes {
		if st := nodeStatus(n); st != "" {
			boxes = append(boxes, n.Label+" ["+statusName(st)+"]")
			continue
		}
		boxes = append(boxes, n.Label)
	}
	var steps []string
	for i, st := range f.Steps {
		line := fmt.Sprintf("%d. %s to %s", i+1, label[st.From], label[st.To])
		if st.Label != "" {
			line += ": " + st.Label
		}
		steps = append(steps, line)
	}
	out := s.Title + ". Boxes: " + strings.Join(boxes, ", ") + "."
	for _, n := range s.Nodes {
		if n.Detail != "" {
			out += " " + n.Label + ": " + n.Detail
		}
		for _, t := range termList(s, n) {
			out += " " + t + "."
		}
	}
	if len(steps) > 0 {
		out += " Steps: " + strings.Join(steps, "; ") + "."
	}
	if len(f.Steps) == 0 { // the whole picture: every link of the spec
		var links []string
		for _, e := range specEdges(s) {
			if e.from == e.to && nodeGraphSpec(s) {
				continue // a node graph draws no link from a box to itself
			}
			line := label[e.from] + " to " + label[e.to]
			if e.label != "" {
				line += ": " + e.label
			}
			links = append(links, line)
		}
		if len(links) > 0 {
			out += " Links: " + strings.Join(links, "; ") + "."
		}
	}
	return out
}

// kindAlt lists the parts and the messages of a sequence, use case or C4 spec.
func kindAlt(s DocSpec) string {
	var parts []string
	for _, n := range s.Nodes {
		parts = append(parts, n.Label)
	}
	for _, p := range s.Participants {
		parts = append(parts, p.Label)
	}
	out := s.Title + "."
	if len(parts) > 0 {
		out += " Parts: " + strings.Join(parts, ", ") + "."
	}
	var msgs []string
	for i, m := range s.Messages {
		line := fmt.Sprintf("%d. %s to %s", i+1, participantLabel(s, m.From), participantLabel(s, m.To))
		if m.Label != "" {
			line += ": " + m.Label
		}
		msgs = append(msgs, line)
	}
	if len(msgs) > 0 {
		out += " Messages: " + strings.Join(msgs, "; ") + "."
	}
	return out
}

// altBlock is the hidden text of a view: what the picture shows, for a reader
// who cannot see it.
func altBlock(text string) string {
	return "<p class=\"sr\">" + html.EscapeString(text) + "</p>"
}

// writeKindView writes the single view of a sequence or use case spec. A
// sequence steps through its messages with Next and Previous; a use case has no
// steps, so its panel is hidden. The page script is the one the flow views use.
func writeKindView(b *strings.Builder, s DocSpec, nav *htmlNav) {
	id := "v-" + s.ID + "-d"
	steps := 0
	if KindOf(s) == KindSequence {
		steps = len(s.Messages)
	}
	attrs := nav.attrs(s, s.Title)
	fmt.Fprintf(b, "<section class=\"view\" id=\"%s\" data-steps=\"%d\"%s>\n%s%s<div class=\"stage\">\n", id, steps, attrs, viewHeading(s), viewHint(attrs, steps))
	b.WriteString(htmlViewportOpen)
	alt := kindAlt(s)
	var svg string
	switch KindOf(s) {
	case KindSequence:
		svg = renderSequenceSVG(s, svgOpts{inline: true})
	case KindC4:
		svg = renderC4SVG(s, svgOpts{inline: true})
	case KindFlow:
		svg = renderFlowSVG(s, DocFlow{ID: "d", Title: s.Title}, svgOpts{inline: true, only: true, layered: true})
		alt = flowAlt(s, DocFlow{})
	default:
		svg = renderUseCaseSVG(s, svgOpts{inline: true})
	}
	b.WriteString(withAlt(svg, s.Title, alt))
	b.WriteString("</div></div>" + altBlock(alt))
	if steps == 0 {
		if KindOf(s) == KindFlow {
			b.WriteString(cardHTML(s))
		}
		b.WriteString("<div class=\"panel\" hidden><p class=\"say\"></p><span class=\"pos\"></span></div></div></section>\n")
		return
	}
	b.WriteString("<div class=\"panel\"><div class=\"ctl\"><button type=\"button\" class=\"prev\">Previous</button><button type=\"button\" class=\"next\">Next</button><span class=\"pos\"></span></div><p class=\"say\"></p><ol class=\"steps sr\">")
	for _, m := range s.Messages {
		from, to := participantLabel(s, m.From), participantLabel(s, m.To)
		line := from + " → " + to
		if m.Label != "" {
			line += ": " + m.Label
		}
		fmt.Fprintf(b, "<li data-nodes=\"%s %s\" data-say=\"%s\">%s</li>", m.From, m.To, html.EscapeString(stepSay(from, to, m.Label)), html.EscapeString(line))
	}
	b.WriteString("</ol></div></div>" + nav.animLink(s.ID) + "</section>\n")
}

// viewHeading is the heading and the note of a spec. They sit inside the
// section of the view, so a diagram that is not on screen leaves no line on the
// page.
func viewHeading(s DocSpec) string {
	out := "<h2>" + html.EscapeString(s.Title) + "</h2>\n"
	if s.Note != "" {
		out += "<p class=\"note\">" + html.EscapeString(s.Note) + "</p>\n"
	}
	if s.Evidence != "" {
		out += "<p class=\"note\">Evidence: " + html.EscapeString(s.Evidence) + "</p>\n"
	}
	return out
}

func hasFlow(flows []DocFlow, id string) bool {
	for _, f := range flows {
		if f.ID == id {
			return true
		}
	}
	return false
}

// wholeSpec says a spec is drawn as one picture of every arrow of every flow: it
// has several flows, or arrows that belong to no flow. A spec with exactly one
// flow and no edges is a walkthrough and keeps its stepped view.
func wholeSpec(s DocSpec) bool {
	return len(s.Flows) > 1 || (len(s.Flows) > 0 && len(s.Edges) > 0)
}

// wholeFlowID is the id the picture of a whole spec has among its views; it
// never equals the id of one of the flows.
func wholeFlowID(s DocSpec) string {
	id := "__all"
	for hasFlow(s.Flows, id) {
		id += "_"
	}
	return id
}

// RenderHTML renders specs into one interactive page titled title.
func RenderHTML(title string, specs []DocSpec) string {
	return RenderHTMLWith(title, specs, false)
}

// RenderHTMLWith is RenderHTML; animate adds the running-dash motion to the
// arrows of the inline diagrams.
func RenderHTMLWith(title string, specs []DocSpec, animate bool) string {
	return renderHTMLNav(title, specs, animate, nil)
}

// renderHTMLNav is RenderHTMLWith with the navigation between diagrams: nav
// says where each opens of a box leads. A nil nav leaves the boxes plain.
func renderHTMLNav(title string, specs []DocSpec, animate bool, nav *htmlNav) string {
	var b strings.Builder
	t := html.EscapeString(title)
	head := strings.Replace(htmlHead, "</style>", themeCSS()+hueCSS()+htmlHoverCSS+htmlCardCSS+"</style>", 1)
	if animate {
		head = strings.Replace(head, "</style>", htmlMotion+"</style>", 1)
	}
	// The head holds CSS full of `%`, so it is never a format string; the title
	// goes in by one pass of a replacer that does not look at its own output.
	b.WriteString(strings.NewReplacer("{{title}}", t).Replace(head))
	for _, s := range specs {
		if k := KindOf(s); k == KindSequence || k == KindUseCase || k == KindC4 || len(s.Flows) == 0 {
			writeKindView(&b, s, nav)
			continue
		}
		flows := s.Flows
		if wholeSpec(s) {
			// one picture of every arrow of every flow, in place of a view per flow
			flows = []DocFlow{{ID: wholeFlowID(s), Title: "Whole picture"}}
		}
		for _, f := range flows {
			label := map[string]string{}
			for _, n := range s.Nodes {
				label[n.ID] = n.Label
			}
			name := s.Title
			attrs := nav.attrs(s, name)
			fmt.Fprintf(&b, "<section class=\"view\" id=\"v-%s-%s\" data-steps=\"%d\"%s>\n%s%s<div class=\"stage\">\n", s.ID, f.ID, len(f.Steps), attrs, viewHeading(s), viewHint(attrs, len(f.Steps)))
			if len(f.Steps) == 0 { // the whole picture has more to read than a flow
				b.WriteString(strings.Replace(htmlViewportOpen, `class="vp"`, `class="vp tall"`, 1))
			} else {
				b.WriteString(htmlViewportOpen)
			}
			b.WriteString(withAlt(renderFlowSVG(s, f, svgOpts{inline: true, only: true, whole: len(flows) == 1, layered: true}), name, flowAlt(s, f)))
			b.WriteString("</div></div>" + altBlock(flowAlt(s, f)))
			if len(f.Steps) == 0 {
				b.WriteString(cardHTML(s))
				b.WriteString("<div class=\"panel\" hidden><p class=\"say\"></p><span class=\"pos\"></span></div></div></section>\n")
				continue
			}
			b.WriteString(cardHTML(s))
			b.WriteString("<div class=\"panel\"><div class=\"ctl\"><button type=\"button\" class=\"prev\">Previous</button><button type=\"button\" class=\"next\">Next</button><span class=\"pos\"></span></div><p class=\"say\"></p><ol class=\"steps sr\">")
			for _, st := range f.Steps {
				line := label[st.From] + " → " + label[st.To]
				if st.Label != "" {
					line += ": " + st.Label
				}
				fmt.Fprintf(&b, "<li data-nodes=\"%s %s\" data-say=\"%s\">%s</li>", st.From, st.To, html.EscapeString(stepSay(label[st.From], label[st.To], st.Label)), html.EscapeString(line))
			}
			// the link goes below the stage, which holds the diagram and the panel side by side
			b.WriteString("</ol></div></div>" + nav.animLink(s.ID+"/"+f.ID) + "</section>\n")
		}
	}
	if strings.Contains(b.String(), `class="q-flow q-nodes"`) {
		b.WriteString(nodeScript) // only a page with a node graph has the drag script
	}
	b.WriteString(htmlTail)
	return b.String()
}
