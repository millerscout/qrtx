package qrtx

import (
	"encoding/json"
	"html"
	"regexp"
	"sort"
	"strings"
)

// DocsMaxChoices is the most diagrams the question "which one does the page
// open on" lists.
const DocsMaxChoices = 12

// ViewChoice is a diagram a generated HTML page can open on.
type ViewChoice struct{ ID, Title string }

var (
	viewTagRE  = regexp.MustCompile(`<section class="view" id="([^"]+)"([^>]*)>`)
	viewAttrRE = func(name string) *regexp.Regexp { return regexp.MustCompile(name + `="([^"]*)"`) }
	titleAttr  = viewAttrRE("data-title")
	opensAttr  = viewAttrRE("data-opens")
)

// HTMLViewChoices lists the diagrams a page can open on: the first view of each
// spec that no other diagram of the page opens, so the drill-down views of an
// architecture page, which open from the overview, are not offered. It lists
// nothing for a page with fewer than two, and at most DocsMaxChoices.
func HTMLViewChoices(page string) []ViewChoice {
	opened := map[string]bool{}
	type view struct{ id, title string }
	var views []view
	for _, m := range viewTagRE.FindAllStringSubmatch(page, -1) {
		v := view{id: m[1], title: m[1]}
		if t := titleAttr.FindStringSubmatch(m[2]); t != nil {
			v.title = html.UnescapeString(t[1])
		}
		if o := opensAttr.FindStringSubmatch(m[2]); o != nil {
			var targets map[string]string
			if json.Unmarshal([]byte(html.UnescapeString(o[1])), &targets) == nil {
				for _, t := range targets {
					opened[t[strings.LastIndex(t, "#")+1:]] = true
				}
			}
		}
		views = append(views, v)
	}
	var out []ViewChoice
	seen := map[string]bool{}
	for _, v := range views {
		if opened[v.id] {
			continue
		}
		spec := ""
		if p := strings.SplitN(v.id, "-", 3); len(p) > 1 {
			spec = p[1]
		}
		if seen[spec] {
			continue
		}
		seen[spec] = true
		out = append(out, ViewChoice{ID: v.id, Title: v.title})
	}
	if len(out) < 2 || len(out) > DocsMaxChoices {
		return nil
	}
	return out
}

// DocsViewChoices maps the name of each page of out (without .html) that has a
// choice to its diagrams.
func DocsViewChoices(out DocsOutput) map[string][]ViewChoice {
	m := map[string][]ViewChoice{}
	for name, page := range out.HTML {
		if c := HTMLViewChoices(page); len(c) > 0 {
			m[strings.TrimSuffix(name, ".html")] = c
		}
	}
	return m
}

// ApplyDefaultViews makes each page of out open on the view named for it in
// defaults (page name to view id). A name whose view the page does not offer is
// left out of the result and listed in stale, sorted.
func ApplyDefaultViews(out DocsOutput, defaults map[string]string) (applied map[string]string, stale []string) {
	applied = map[string]string{}
	for page, id := range defaults {
		file := page + ".html"
		body, ok := out.HTML[file]
		if !ok {
			continue
		}
		found := false
		for _, c := range HTMLViewChoices(body) {
			found = found || c.ID == id
		}
		if !found {
			stale = append(stale, page)
			continue
		}
		out.HTML[file] = strings.Replace(body, "<body>", `<body data-first="`+html.EscapeString(id)+`">`, 1)
		applied[page] = id
	}
	sort.Strings(stale)
	return applied, stale
}
