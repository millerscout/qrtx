package qrtx

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
)

// A spec explains the ids its boxes mention (D8, OQ-17, G2) in its own terms
// map, and a box may carry a longer detail. qrtx never guesses what an id means:
// the same D8 stands for different decisions in different projects. A box that
// mentions an id with no entry gets a warning and keeps the bare id.

// Limits of the glossary of one spec.
const (
	MaxTermLen   = 200
	MaxDetailLen = 400
	MaxSpecTerms = 60
)

// termRE finds decision, question and gap ids, with an optional "(c)" part.
var termRE = regexp.MustCompile(`\b(?:D|OQ|G)-?\d+\b(?:\([a-z]\))?`)

// termIDs are the ids a box mentions, in order, each once.
func termIDs(n DocNode) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range termRE.FindAllString(n.Label+" "+n.Detail, -1) {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// termFor looks up an id as written (D30(c)), then without its part (D30).
func termFor(s DocSpec, tok string) (string, bool) {
	base := tok
	if i := strings.IndexByte(tok, '('); i > 0 {
		base = tok[:i]
	}
	for _, k := range []string{tok, base} {
		for key, v := range s.Terms { // keys are read without regard to case
			if strings.EqualFold(key, k) {
				return v, true
			}
		}
	}
	return "", false
}

// TermWarnings lists the ids a hand-written spec's boxes mention that its terms
// do not explain. It is meant for hand-written specs only.
func TermWarnings(s DocSpec) []string {
	var out []string
	seen := map[string]bool{} // one warning per id, for the first box that mentions it
	for _, n := range s.Nodes {
		for _, t := range termIDs(n) {
			if _, ok := termFor(s, t); !ok && !seen[t] {
				seen[t] = true
				out = append(out, fmt.Sprintf("diagram %s: box %q mentions %s with no entry in terms", s.ID, n.ID, t))
			}
		}
	}
	return out
}

// lintTerms checks the limits of the glossary and the details.
func lintTerms(s DocSpec, add func(string, ...any)) {
	if len(s.Terms) > MaxSpecTerms {
		add("terms: %d entries, at most %d", len(s.Terms), MaxSpecTerms)
	}
	keys := make([]string, 0, len(s.Terms))
	for k := range s.Terms {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len([]rune(s.Terms[k])) > MaxTermLen {
			add("term %q is longer than %d characters", k, MaxTermLen)
		}
	}
	for _, n := range s.Nodes {
		if len([]rune(n.Detail)) > MaxDetailLen {
			add("node %q detail is longer than %d characters", n.ID, MaxDetailLen)
		}
	}
}

// termList is "D8 — sentence" for every id of the box that has an entry.
func termList(s DocSpec, n DocNode) []string {
	var out []string
	for _, t := range termIDs(n) {
		if v, ok := termFor(s, t); ok {
			out = append(out, t+" — "+v)
		}
	}
	return out
}

// termsMarkdown is the Terms list under a diagram in the wiki; empty when the
// spec has no terms.
func termsMarkdown(s DocSpec) string {
	if len(s.Terms) == 0 {
		return ""
	}
	keys := make([]string, 0, len(s.Terms))
	for k := range s.Terms {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("\n**Terms**\n\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "- %s: %s\n", k, strings.ReplaceAll(s.Terms[k], "\n", " "))
	}
	return b.String()
}

// hasCard says a spec has anything for the card beyond what a box shows.
func hasCard(s DocSpec) bool {
	if len(s.Terms) > 0 {
		return true
	}
	for _, n := range s.Nodes {
		if n.Detail != "" {
			return true
		}
	}
	return false
}

// cardHTML is the card under the picture and one hidden block per box; the page
// script copies a block into the card when a box is hovered, focused or tapped.
func cardHTML(s DocSpec) string {
	if !hasCard(s) {
		return ""
	}
	var b strings.Builder
	b.WriteString("<div class=\"card\" aria-live=\"polite\"><p class=\"cardhint\">Hover, focus or tap a box to read what it means.</p></div>\n")
	for _, n := range s.Nodes {
		fmt.Fprintf(&b, "<div class=\"cardsrc\" hidden data-for=\"n-%s\"><strong>%s</strong>", html.EscapeString(n.ID), html.EscapeString(n.Label))
		if st := nodeStatus(n); st != "" {
			fmt.Fprintf(&b, "<p class=\"cardst\">Status: %s</p>", html.EscapeString(statusName(st)))
		}
		if n.Detail != "" {
			fmt.Fprintf(&b, "<p>%s</p>", html.EscapeString(n.Detail))
		}
		if l := termList(s, n); len(l) > 0 {
			b.WriteString("<ul>")
			for _, t := range l {
				fmt.Fprintf(&b, "<li>%s</li>", html.EscapeString(t))
			}
			b.WriteString("</ul>")
		}
		if n.Source != "" {
			fmt.Fprintf(&b, "<p class=\"cardsrcp\">Source: %s</p>", html.EscapeString(n.Source))
		}
		b.WriteString("</div>\n")
	}
	return b.String()
}

// cardScript fills the card from the hidden block of the box under the pointer,
// focused or tapped. Nothing external is loaded.
const cardScript = `<script>
(function(){
function fill(nd){var m=(nd.getAttribute('class')||'').match(/n-(\S+)/);if(!m)return;
var sec=nd.closest('.view');if(!sec)return;var c=sec.querySelector('.card');if(!c)return;
var bx=null;sec.querySelectorAll('.cardsrc').forEach(function(e){if(e.getAttribute('data-for')==='n-'+m[1])bx=e});
if(bx)c.innerHTML=bx.innerHTML}
function node(e){return e.target.closest?e.target.closest('svg.q-flow .node'):null}
['mouseover','focusin','click'].forEach(function(t){document.addEventListener(t,function(e){var n=node(e);if(n)fill(n)})});
})();
</script>
`

// htmlCardCSS styles the card and keeps the hidden blocks hidden.
const htmlCardCSS = `.card{margin:.6rem 0;padding:.7rem .9rem;border:1px solid var(--line,#8884);border-radius:8px;min-height:3.2rem}
.card p{margin:.3rem 0}.card ul{margin:.3rem 0 .3rem 1.1rem;padding:0}.cardhint,.cardst,.cardsrcp{opacity:.7;font-size:.9em}
.cardsrc{display:none}
`
