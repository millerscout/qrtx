package qrtx

import (
	"fmt"
	"strings"
	"unicode"
)

// The state of a box: whether the thing it names exists yet. A box says it with
// its Status, or, when that is empty, with a tag word in parentheses in its
// label, such as "(built, OBSERVED)". The picture draws a badge for it; the
// label text is not changed.
const (
	StatusBuilt    = "built"
	StatusProposed = "proposed"
	StatusGap      = "gap"
	StatusAsk      = "ask"
)

var specStatuses = []string{StatusBuilt, StatusProposed, StatusGap, StatusAsk}

func validStatus(s string) bool {
	for _, v := range specStatuses {
		if s == v {
			return true
		}
	}
	return false
}

// statusWords maps the tag words a label may carry to a status.
var statusWords = map[string]string{
	"built": StatusBuilt, "existing": StatusBuilt, "OBSERVED": StatusBuilt,
	"PROPOSED": StatusProposed, "GAP": StatusGap, "ASK": StatusAsk,
}

// statusRank orders the statuses a label may hold at once: a gap or a question
// matters more than a proposal, which matters more than "built".
var statusRank = map[string]int{StatusGap: 4, StatusAsk: 3, StatusProposed: 2, StatusBuilt: 1}

func isNegation(w string) bool { return w == "not" || w == "no" || w == "non" }

// nodeStatus is the status of n: its Status, else the strongest tag word found
// inside parentheses of its label (a group left open at the end counts), else "".
func nodeStatus(n DocNode) string {
	if n.Status != "" {
		return n.Status
	}
	best := ""
	depth, word, prev := 0, "", ""
	flush := func() {
		if word == "" {
			return
		}
		w := word
		// "not built" and "no GAP" say the opposite of the tag word
		if st, ok := statusWords[w]; ok && statusRank[st] > statusRank[best] && !isNegation(prev) {
			best = st
		}
		prev, word = strings.ToLower(w), ""
	}
	for _, r := range n.Label {
		switch {
		case r == '(':
			depth++
			prev = ""
			flush()
		case r == ')':
			flush()
			prev = ""
			if depth > 0 {
				depth--
			}
		case depth > 0 && (unicode.IsLetter(r) || r == '-'): // "built-in" is one word
			word += string(r)
		default:
			flush()
		}
	}
	flush()
	return best
}

// statusIcon is the badge of a status centred at (cx, cy), 18 pixels across.
func statusIcon(st string, cx, cy int) string {
	switch st {
	case StatusBuilt:
		return fmt.Sprintf("<circle cx=\"%d\" cy=\"%d\" r=\"9\" fill=\"#10b981\"/><path d=\"M%d %dL%d %dL%d %d\" fill=\"none\" stroke=\"#fff\" stroke-width=\"2.2\" stroke-linecap=\"round\" stroke-linejoin=\"round\"/>", cx, cy, cx-4, cy, cx-1, cy+3, cx+4, cy-3)
	case StatusProposed:
		return fmt.Sprintf("<circle cx=\"%d\" cy=\"%d\" r=\"8\" fill=\"none\" stroke=\"#94a3b8\" stroke-width=\"2\" stroke-dasharray=\"3 2.2\"/>", cx, cy)
	case StatusGap:
		return fmt.Sprintf("<path d=\"M%d %dL%d %dL%d %dz\" fill=\"#f59e0b\" stroke=\"#f59e0b\" stroke-width=\"2\" stroke-linejoin=\"round\"/><text x=\"%d\" y=\"%d\" fill=\"#1e293b\" font-family=\"sans-serif\" font-size=\"11\" font-weight=\"bold\" text-anchor=\"middle\">!</text>", cx, cy-8, cx+8, cy+7, cx-8, cy+7, cx, cy+5)
	case StatusAsk:
		return fmt.Sprintf("<circle cx=\"%d\" cy=\"%d\" r=\"9\" fill=\"#3b82f6\"/><text x=\"%d\" y=\"%d\" fill=\"#fff\" font-family=\"sans-serif\" font-size=\"12\" font-weight=\"bold\" text-anchor=\"middle\">?</text>", cx, cy, cx, cy+4)
	}
	return ""
}

// statusName is how a status reads in a tooltip, a legend and the text alternative.
func statusName(st string) string {
	switch st {
	case StatusBuilt:
		return "built"
	case StatusProposed:
		return "proposed, not built yet"
	case StatusGap:
		return "a gap: nobody owns it"
	case StatusAsk:
		return "an open question"
	}
	return ""
}

// statusesIn lists the statuses the boxes of s carry, in the fixed order.
func statusesIn(s DocSpec) []string {
	seen := map[string]bool{}
	for _, n := range s.Nodes {
		seen[nodeStatus(n)] = true
	}
	var out []string
	for _, st := range specStatuses {
		if seen[st] {
			out = append(out, st)
		}
	}
	return out
}

// statusLegendSVG is one row of badges with their names, drawn at y.
func statusLegendSVG(sts []string, y int) string {
	var b strings.Builder
	x := 20
	for _, st := range sts {
		name := statusName(st)
		fmt.Fprintf(&b, "<g class=\"legend\">%s<text x=\"%d\" y=\"%d\" fill=\"#e2e8f0\" font-family=\"sans-serif\" font-size=\"13\">%s</text></g>\n", statusIcon(st, x+9, y+9), x+24, y+14, name)
		x += 24 + len(name)*7 + 28
	}
	return b.String()
}
