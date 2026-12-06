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
<title>%s</title>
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
.vp{position:relative;overflow:hidden;flex:2;min-width:320px;height:560px;border:1px solid var(--line);border-radius:8px;cursor:grab;touch-action:none;user-select:none}
.vp.drag{cursor:grabbing}
.pz{position:absolute;left:0;top:0;transform-origin:0 0}
.pz svg{display:block;max-width:none}
.zoom{position:absolute;right:8px;top:8px;display:flex;gap:4px;z-index:1}
.zoom button{padding:2px 8px}
.panel{min-width:240px;flex:1;background:var(--card);border:1px solid var(--line);border-radius:8px;padding:12px}
.ctl{display:flex;gap:8px;margin-bottom:10px}
svg .cap{display:none}
svg .wire{opacity:.25}svg .wire.cur{opacity:1;stroke-width:3}svg .wire.done{opacity:.6}
svg .node.hot rect,svg .node.hot ellipse,svg .node.hot circle:not(.head){stroke-width:4}
svg .opens{cursor:pointer}svg .opens:hover rect,svg .opens:hover ellipse,svg .opens:hover circle:not(.head),svg .opens:focus rect,svg .opens:focus ellipse,svg .opens:focus circle:not(.head){stroke:var(--acc);stroke-width:4}svg .opens:focus{outline:2px solid var(--acc);outline-offset:2px}
.crumbs{display:flex;gap:12px;align-items:center;margin:10px 20px}.crumbs[hidden]{display:none}
.crumbs ol{display:flex;gap:6px;flex-wrap:wrap;list-style:none;margin:0;padding:0;color:var(--mut)}
.crumbs li+li::before{content:"›";margin-right:6px}.crumbs li[aria-current]{color:var(--fg);font-weight:600}
</style>
</head>
<body>
<header><h1>%s</h1><button id="theme" type="button">Light / dark</button></header>
<nav class="crumbs" id="crumbs" aria-label="Diagrams opened" hidden><button type="button" id="back" disabled>← Back</button><button type="button" id="up" disabled title="Open the diagram that opens this one (Alt+↑)">↑ Up</button><ol id="trail"></ol></nav>
`

const htmlTail = `<script>
(function(){
var st={};
function show(id){document.querySelectorAll('.view').forEach(function(v){v.classList.toggle('show',v.id===id)});
document.querySelectorAll('.tab').forEach(function(t){t.classList.toggle('on',t.dataset.view===id)});
if(!(id in st))st[id]=0;paint(id);var vp=document.getElementById(id).querySelector('.vp');if(vp&&!vp._z)fit(vp)}
var crumbs=[];
function trail(){var t=document.getElementById('trail');t.textContent='';crumbs.forEach(function(c,i){var li=document.createElement('li'),v=document.getElementById(c.id);li.textContent=v?v.dataset.title:c.id;if(i===crumbs.length-1)li.setAttribute('aria-current','page');t.appendChild(li)});document.getElementById('back').disabled=crumbs.length<2;document.getElementById('up').disabled=!upOf(crumbs[crumbs.length-1].id)}
var par={};
document.querySelectorAll('.view[data-opens]').forEach(function(v){var m=JSON.parse(v.dataset.opens);Object.keys(m).forEach(function(k){var t=m[k];if(t.indexOf('.html#')<0&&t!==v.id&&!(t in par))par[t]=v.id})});
function upOf(id){if(par[id])return par[id];var s=id.split('-')[1],f=s&&document.querySelector('.view[id^="v-'+s+'-"]');return f&&f.id!==id&&par[f.id]||''}
function up(){if(!crumbs.length)return;var p=upOf(crumbs[crumbs.length-1].id);if(!p)return;if(crumbs.length>1&&crumbs[crumbs.length-2].id===p)back();else go(p)}
function land(id){show(id);history.replaceState(null,'','#'+id);trail()}
function go(h){if(h.indexOf('.html#')>0){location.href=h;return}
var cur=crumbs[crumbs.length-1];cur.z=Object.assign({},zs(document.getElementById(cur.id).querySelector('.vp')));
crumbs.push({id:h});document.getElementById(h).querySelector('.vp')._z=null;land(h)}
function back(){if(crumbs.length<2)return;crumbs.pop();var c=crumbs[crumbs.length-1];land(c.id);if(c.z){var vp=document.getElementById(c.id).querySelector('.vp');vp._z=Object.assign({},c.z);put(vp)}}
function zs(vp){return vp._z||(vp._z={k:1,x:0,y:0})}
function put(vp){var z=zs(vp);vp.querySelector('.pz').style.transform='translate('+z.x+'px,'+z.y+'px) scale('+z.k+')'}
function fit(vp){var s=vp.querySelector('svg'),w=+s.getAttribute('width'),h=+s.getAttribute('height'),z=zs(vp),k=Math.min(vp.clientWidth/w,vp.clientHeight/h);
z.k=k;z.x=(vp.clientWidth-w*k)/2;z.y=(vp.clientHeight-h*k)/2;put(vp)}
function zoomAt(vp,f,cx,cy){var z=zs(vp),k=Math.max(.1,Math.min(8,z.k*f)),r=k/z.k;z.x=cx-(cx-z.x)*r;z.y=cy-(cy-z.y)*r;z.k=k;put(vp)}
function mid(vp){return[vp.clientWidth/2,vp.clientHeight/2]}
document.querySelectorAll('.vp').forEach(function(vp){var drag=null;
vp.addEventListener('pointerdown',function(e){if(e.button!==0||e.target.closest('.zoom'))return;
var z=zs(vp);drag={x:e.clientX,y:e.clientY,ox:z.x,oy:z.y,hit:e.target.closest('.opens'),moved:0};vp.setPointerCapture(e.pointerId);vp.classList.add('drag')});
vp.addEventListener('pointermove',function(e){if(!drag)return;drag.moved=Math.max(drag.moved,Math.hypot(e.clientX-drag.x,e.clientY-drag.y));var z=zs(vp);z.x=drag.ox+e.clientX-drag.x;z.y=drag.oy+e.clientY-drag.y;put(vp)});
function end(){drag=null;vp.classList.remove('drag')}
vp.addEventListener('pointerup',function(e){var d=drag;end();if(d&&d.hit&&Math.max(d.moved,Math.hypot(e.clientX-d.x,e.clientY-d.y))<=4)go(d.hit.dataset.go)});vp.addEventListener('pointercancel',end);
vp.addEventListener('wheel',function(e){e.preventDefault();var b=vp.getBoundingClientRect();zoomAt(vp,Math.exp(-e.deltaY*.0015),e.clientX-b.left,e.clientY-b.top)},{passive:false});
vp.addEventListener('dblclick',function(e){if(!e.target.closest('.zoom'))fit(vp)})});
function paint(id){var v=document.getElementById(id),n=+v.dataset.steps,k=st[id];
v.querySelectorAll('.wire').forEach(function(w){var s=+w.getAttribute('class').match(/s(\d+)/)[1];w.classList.toggle('cur',s===k);w.classList.toggle('done',k>0&&s<k)});
v.querySelectorAll('.node').forEach(function(nd){nd.classList.remove('hot')});
var cap=v.querySelector('.cap.s'+k);v.querySelector('.say').textContent=k?cap.textContent:'Press Next to step through the flow.';
if(k){var info=v.querySelector('.steps li:nth-child('+k+')');info.dataset.nodes.split(' ').forEach(function(x){var e=v.querySelector('.n-'+x);if(e)e.classList.add('hot')})}
v.querySelector('.pos').textContent=k+' / '+n}
document.addEventListener('click',function(e){var t=e.target;
if(t.classList.contains('tab')){crumbs=[{id:t.dataset.view}];land(t.dataset.view)}
if(t.id==='back')back();
if(t.id==='up')up();
var v=t.closest&&t.closest('.view');
if(t.classList.contains('next')&&v){st[v.id]=Math.min(+v.dataset.steps,st[v.id]+1);paint(v.id)}
if(t.classList.contains('prev')&&v){st[v.id]=Math.max(0,st[v.id]-1);paint(v.id)}
var zp=t.closest&&t.closest('.zoom');
if(zp){var vp=zp.parentNode,c=mid(vp);
if(t.classList.contains('zin'))zoomAt(vp,1.25,c[0],c[1]);
if(t.classList.contains('zout'))zoomAt(vp,.8,c[0],c[1]);
if(t.classList.contains('zfit'))fit(vp);
if(t.classList.contains('z100')){var z=zs(vp);zoomAt(vp,1/z.k,c[0],c[1])}}
if(t.id==='theme')document.documentElement.classList.toggle('light')});
document.querySelectorAll('.view[data-opens]').forEach(function(v){var m=JSON.parse(v.dataset.opens);Object.keys(m).forEach(function(k){var e=v.querySelector('.n-'+k);if(!e)return;
e.classList.add('opens');e.setAttribute('tabindex','0');e.setAttribute('role','link');e.dataset.go=m[k];var tv=document.getElementById(m[k].split('#').pop());e.setAttribute('aria-label','Open '+(tv?tv.dataset.title:m[k]))})});
document.addEventListener('keydown',function(e){var t=e.target;if(e.altKey&&e.key==='ArrowUp'){e.preventDefault();up();return}if(e.key==='Enter'&&t.classList&&t.classList.contains('opens'))go(t.dataset.go)});
window.addEventListener('hashchange',function(){var id=location.hash.slice(1),v=document.getElementById(id);if(v&&v.classList.contains('view')&&(!crumbs.length||crumbs[crumbs.length-1].id!==id)){crumbs=[{id:id}];show(id);trail()}});
if(document.querySelector('[data-opens]'))document.getElementById('crumbs').hidden=false;
var first=document.getElementById(location.hash.slice(1));if(!first||!first.classList.contains('view'))first=document.querySelector('.view');
if(first){crumbs=[{id:first.id}];show(first.id);trail()}})();
</script>
` + htmlHoverScript + `</body>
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
const htmlHoverCSS = `svg.q-flow.hov .node{opacity:.3}svg.q-flow.hov .wire,svg.q-flow.hov [data-from]{opacity:.12}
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
@keyframes qdash{to{stroke-dashoffset:-16}}}
`

// htmlViewport wraps an inline svg in the pan and zoom viewport.
const htmlViewportOpen = "<div class=\"vp\"><div class=\"zoom\"><button type=\"button\" class=\"zin\" aria-label=\"Zoom in\">+</button><button type=\"button\" class=\"zout\" aria-label=\"Zoom out\">−</button><button type=\"button\" class=\"zfit\">Fit</button><button type=\"button\" class=\"z100\">100%</button></div><div class=\"pz\">"

// writeKindView writes the single view of a sequence or use case spec. A
// sequence steps through its messages with Next and Previous; a use case has no
// steps, so its panel is hidden. The page script is the one the flow views use.
func writeKindView(b *strings.Builder, s DocSpec, nav *htmlNav) {
	id := "v-" + s.ID + "-d"
	steps := 0
	if KindOf(s) == KindSequence {
		steps = len(s.Messages)
	}
	fmt.Fprintf(b, "<h2>%s</h2>\n<div class=\"tabs\"><button type=\"button\" class=\"tab\" data-view=\"%s\">Diagram</button></div>\n", html.EscapeString(s.Title), id)
	fmt.Fprintf(b, "<section class=\"view\" id=\"%s\" data-steps=\"%d\"%s><div class=\"stage\">\n", id, steps, nav.attrs(s, s.Title))
	b.WriteString(htmlViewportOpen)
	switch KindOf(s) {
	case KindSequence:
		b.WriteString(renderSequenceSVG(s, svgOpts{inline: true}))
	case KindC4:
		b.WriteString(renderC4SVG(s, svgOpts{inline: true}))
	case KindFlow:
		b.WriteString(renderFlowSVG(s, DocFlow{ID: "d", Title: s.Title}, svgOpts{inline: true}))
	default:
		b.WriteString(renderUseCaseSVG(s, svgOpts{inline: true}))
	}
	b.WriteString("</div></div>")
	if steps == 0 {
		b.WriteString("<div class=\"panel\" hidden><p class=\"say\"></p><span class=\"pos\"></span></div></div></section>\n")
		return
	}
	b.WriteString("<div class=\"panel\"><div class=\"ctl\"><button type=\"button\" class=\"prev\">Previous</button><button type=\"button\" class=\"next\">Next</button><span class=\"pos\"></span></div><p class=\"say\"></p><ol class=\"steps\">")
	for _, m := range s.Messages {
		line := participantLabel(s, m.From) + " → " + participantLabel(s, m.To)
		if m.Label != "" {
			line += ": " + m.Label
		}
		fmt.Fprintf(b, "<li data-nodes=\"%s %s\">%s</li>", m.From, m.To, html.EscapeString(line))
	}
	b.WriteString("</ol></div></div></section>\n")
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
	head := strings.Replace(htmlHead, "</style>", themeCSS()+htmlHoverCSS+"</style>", 1)
	if animate {
		head = strings.Replace(head, "</style>", htmlMotion+"</style>", 1)
	}
	fmt.Fprintf(&b, head, t, t)
	for _, s := range specs {
		if k := KindOf(s); k == KindSequence || k == KindUseCase || k == KindC4 || len(s.Flows) == 0 {
			writeKindView(&b, s, nav)
			continue
		}
		fmt.Fprintf(&b, "<h2>%s</h2>\n<div class=\"tabs\">", html.EscapeString(s.Title))
		for _, f := range s.Flows {
			fmt.Fprintf(&b, "<button type=\"button\" class=\"tab\" data-view=\"v-%s-%s\">%s</button>", s.ID, f.ID, html.EscapeString(f.Title))
		}
		b.WriteString("</div>\n")
		for _, f := range s.Flows {
			label := map[string]string{}
			for _, n := range s.Nodes {
				label[n.ID] = n.Label
			}
			name := s.Title
			if len(s.Flows) > 1 {
				name += " · " + f.Title
			}
			fmt.Fprintf(&b, "<section class=\"view\" id=\"v-%s-%s\" data-steps=\"%d\"%s><div class=\"stage\">\n", s.ID, f.ID, len(f.Steps), nav.attrs(s, name))
			b.WriteString("<div class=\"vp\"><div class=\"zoom\"><button type=\"button\" class=\"zin\" aria-label=\"Zoom in\">+</button><button type=\"button\" class=\"zout\" aria-label=\"Zoom out\">−</button><button type=\"button\" class=\"zfit\">Fit</button><button type=\"button\" class=\"z100\">100%</button></div><div class=\"pz\">")
			b.WriteString(renderFlowSVG(s, f, svgOpts{inline: true}))
			b.WriteString("</div></div>")
			b.WriteString("<div class=\"panel\"><div class=\"ctl\"><button type=\"button\" class=\"prev\">Previous</button><button type=\"button\" class=\"next\">Next</button><span class=\"pos\"></span></div><p class=\"say\"></p><ol class=\"steps\">")
			for _, st := range f.Steps {
				line := label[st.From] + " → " + label[st.To]
				if st.Label != "" {
					line += ": " + st.Label
				}
				fmt.Fprintf(&b, "<li data-nodes=\"%s %s\">%s</li>", st.From, st.To, html.EscapeString(line))
			}
			b.WriteString("</ol></div></div></section>\n")
		}
	}
	b.WriteString(htmlTail)
	return b.String()
}
