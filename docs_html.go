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
.stage svg{max-width:100%%;height:auto;border:1px solid var(--line);border-radius:8px}
.panel{min-width:240px;flex:1;background:var(--card);border:1px solid var(--line);border-radius:8px;padding:12px}
.ctl{display:flex;gap:8px;margin-bottom:10px}
svg .cap{display:none}
svg .wire{opacity:.25}svg .wire.cur{opacity:1;stroke-width:3}svg .wire.done{opacity:.6}
svg .node.hot rect{stroke-width:4}
</style>
</head>
<body>
<header><h1>%s</h1><button id="theme" type="button">Light / dark</button></header>
`

const htmlTail = `<script>
(function(){
var st={};
function show(id){document.querySelectorAll('.view').forEach(function(v){v.classList.toggle('show',v.id===id)});
document.querySelectorAll('.tab').forEach(function(t){t.classList.toggle('on',t.dataset.view===id)});
if(!(id in st))st[id]=0;paint(id)}
function paint(id){var v=document.getElementById(id),n=+v.dataset.steps,k=st[id];
v.querySelectorAll('.wire').forEach(function(w){var s=+w.getAttribute('class').match(/s(\d+)/)[1];w.classList.toggle('cur',s===k);w.classList.toggle('done',k>0&&s<k)});
v.querySelectorAll('.node').forEach(function(nd){nd.classList.remove('hot')});
var cap=v.querySelector('.cap.s'+k);v.querySelector('.say').textContent=k?cap.textContent:'Press Next to step through the flow.';
if(k){var info=v.querySelector('.steps li:nth-child('+k+')');info.dataset.nodes.split(' ').forEach(function(x){var e=v.querySelector('.n-'+x);if(e)e.classList.add('hot')})}
v.querySelector('.pos').textContent=k+' / '+n}
document.addEventListener('click',function(e){var t=e.target;
if(t.classList.contains('tab'))show(t.dataset.view);
var v=t.closest&&t.closest('.view');
if(t.classList.contains('next')&&v){st[v.id]=Math.min(+v.dataset.steps,st[v.id]+1);paint(v.id)}
if(t.classList.contains('prev')&&v){st[v.id]=Math.max(0,st[v.id]-1);paint(v.id)}
if(t.id==='theme')document.documentElement.classList.toggle('light')});
var first=document.querySelector('.view');if(first)show(first.id)})();
</script>
</body>
</html>
`

// RenderHTML renders specs into one interactive page titled title.
func RenderHTML(title string, specs []DocSpec) string {
	var b strings.Builder
	t := html.EscapeString(title)
	fmt.Fprintf(&b, htmlHead, t, t)
	for _, s := range specs {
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
			fmt.Fprintf(&b, "<section class=\"view\" id=\"v-%s-%s\" data-steps=\"%d\"><div class=\"stage\">\n", s.ID, f.ID, len(f.Steps))
			b.WriteString(renderFlowSVG(s, f, svgOpts{inline: true}))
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
