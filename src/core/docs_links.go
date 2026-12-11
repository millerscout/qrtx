package qrtx

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// opensRE is the form of a target: a spec id of the same change, or
// <slug>/<id> for a spec of another change.
var opensRE = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9-]*/)?[a-z][a-z0-9_]*$`)

// openRef is one box that names another diagram.
type openRef struct {
	what, id, target string
}

// specOpens lists the boxes of s that carry an opens, in spec order.
func specOpens(s DocSpec) []openRef {
	var out []openRef
	add := func(what, id, t string) {
		if t != "" {
			out = append(out, openRef{what, id, t})
		}
	}
	for _, n := range s.Nodes {
		add("node", n.ID, n.Opens)
	}
	for _, p := range s.Participants {
		add("participant", p.ID, p.Opens)
	}
	for _, a := range s.Actors {
		add("actor", a.ID, a.Opens)
	}
	for _, u := range s.UseCases {
		add("usecase", u.ID, u.Opens)
	}
	for _, e := range s.Elements {
		add("element", e.ID, e.Opens)
	}
	return out
}

// lintOpens checks the form of every opens of s. A c4 element drawn as a
// frame is not a box, so it cannot open anything.
func lintOpens(s DocSpec) []string {
	var out []string
	frame := map[string]bool{}
	for _, e := range s.Elements {
		if e.Boundary != "" {
			frame[e.Boundary] = true
		}
	}
	for _, r := range specOpens(s) {
		switch {
		case r.what == "element" && frame[r.id]:
			out = append(out, fmt.Sprintf("element %q is drawn as a frame, so it cannot open a diagram", r.id))
		case !opensRE.MatchString(r.target):
			out = append(out, fmt.Sprintf("%s %q has opens %q; use a diagram id or <change>/<id>", r.what, r.id, r.target))
		}
	}
	return out
}

// ResolveOpens checks every opens of the hand-written specs against the
// diagrams that exist. byChange maps a change slug to its specs and must hold
// every change, not only those being generated, so a target in a change that
// was not named is found. Each problem names the file, the diagram and the box.
func ResolveOpens(byChange map[string][]HandSpec) []string {
	ids := map[string]map[string]bool{}
	for slug, hs := range byChange {
		ids[slug] = map[string]bool{}
		for _, h := range hs {
			ids[slug][h.Spec.ID] = true
		}
	}
	slugs := make([]string, 0, len(byChange))
	for slug := range byChange {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)
	var out []string
	for _, slug := range slugs {
		for _, h := range byChange[slug] {
			for _, p := range unresolvedOpens(ids, slug, h.Spec) {
				out = append(out, h.File+": "+p)
			}
		}
	}
	return out
}

// unresolvedOpens lists the boxes of s, a diagram of change slug, whose opens
// names no diagram in ids (the diagram ids of every change). A problem names
// the diagram and the box, and not the file, which the caller knows.
func unresolvedOpens(ids map[string]map[string]bool, slug string, s DocSpec) []string {
	var out []string
	for _, r := range specOpens(s) {
		if !opensRE.MatchString(r.target) {
			continue // reported by lint
		}
		target, id := slug, r.target
		if i := strings.IndexByte(r.target, '/'); i >= 0 {
			target, id = r.target[:i], r.target[i+1:]
		}
		if _, ok := ids[target]; !ok {
			out = append(out, fmt.Sprintf("diagram %q: %s %q opens %q, but there is no change %q", s.ID, r.what, r.id, r.target, target))
		} else if !ids[target][id] {
			out = append(out, fmt.Sprintf("diagram %q: %s %q opens %q, which does not exist", s.ID, r.what, r.id, r.target))
		}
	}
	return out
}

// ResolveFileOpens checks the opens of one spec file inside
// sdd/changes/<slug>/diagrams/ (or an archived copy of a change) against the
// diagrams of that change and of every active change, as `docs gen` does. A
// sibling file that does not parse is skipped, so its error is never reported
// here. It returns nothing for a file outside a change's diagrams folder, where
// there is no repository to resolve against. Each problem names the diagram and
// the box; the caller adds the file.
func ResolveFileOpens(path string, spec DocSpec) []string {
	diagrams := filepath.Dir(path)
	changeDirPath := filepath.Dir(diagrams)
	if filepath.Base(diagrams) != handSpecDir {
		return nil
	}
	parent := filepath.Dir(changeDirPath)
	archived := filepath.Base(parent) == archiveDirName
	if archived {
		parent = filepath.Dir(parent)
	}
	suffix := string(filepath.Separator) + filepath.FromSlash(changesDirName)
	if !strings.HasSuffix(parent, suffix) {
		return nil
	}
	repoRoot := strings.TrimSuffix(parent, suffix)
	slug := filepath.Base(changeDirPath)
	if archived {
		slug = archivedNameRE.ReplaceAllString(slug, "")
	}
	ids := map[string]map[string]bool{}
	names, _ := ListChanges(repoRoot)
	for _, name := range append(names, slug) {
		if _, done := ids[name]; !done {
			ids[name] = looseSpecIDs(changeDirPath, repoRoot, name, slug)
		}
	}
	ids[slug][spec.ID] = true
	return unresolvedOpens(ids, slug, spec)
}

// looseSpecIDs is the ids of the diagrams of a change that parse; a file that
// does not parse is left out and not reported.
func looseSpecIDs(ownDir, repoRoot, name, own string) map[string]bool {
	dir := changeDir(repoRoot, name)
	if name == own {
		dir = ownDir
	}
	ids := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(dir, handSpecDir, "*.json"))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if s, err := ParseSpec(raw); err == nil {
			ids[s.ID] = true
		}
	}
	return ids
}

// loadAllHandSpecs loads the hand-written specs of the named changes and of
// every active change, so an opens into a change that was not named resolves,
// and checks every opens of the named changes. Nothing is written when one
// is wrong.
func loadAllHandSpecs(repoRoot string, slugs []string) (map[string][]HandSpec, error) {
	all := map[string][]HandSpec{}
	names, _ := ListChanges(repoRoot)
	for _, slug := range append(append([]string(nil), names...), slugs...) {
		if _, done := all[slug]; done {
			continue
		}
		hand, err := LoadHandSpecs(repoRoot, slug)
		if err != nil && slices.Contains(slugs, slug) {
			return nil, fmt.Errorf("hand-written specs of %s: %w", slug, err)
		}
		all[slug] = hand // a change that was not named and does not load only offers no targets
	}
	named := map[string]bool{}
	for _, s := range slugs {
		named[s] = true
	}
	var problems []string
	for _, p := range ResolveOpens(all) {
		for slug := range named {
			for _, h := range all[slug] {
				if strings.HasPrefix(p, h.File+":") {
					problems = append(problems, p)
				}
			}
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(dedupe(problems), "; "))
	}
	return all, nil
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// navTarget is a hand-written diagram that a box can open.
type navTarget struct {
	page, view, title string // page is the page name without extension
	// anchor is the fragment of the heading of the diagram on its wiki page,
	// numbered when an earlier heading of the page has the same one; "" falls
	// back to the anchor of the title.
	anchor string
}

// pageAnchors gives each spec of one page the anchor its heading gets: the
// anchor of its title, then -1, -2 and so on for a heading whose anchor is
// already taken by an earlier one, as GitHub-style markdown numbers repeats.
func pageAnchors(specs []DocSpec) map[string]string {
	out, _ := pageHeadingAnchors(specs)
	return out
}

// pageHeadingAnchors is pageAnchors plus the anchor of each flow heading, keyed
// "<spec id>/<flow id>". The headings are numbered in the order they stand on
// the page: a spec's title, then the title of each of its flows (only a flow
// diagram writes those).
func pageHeadingAnchors(specs []DocSpec) (specAnchor, flowAnchor map[string]string) {
	used := map[string]bool{}
	next := func(title string) string {
		base := mdAnchor(title)
		a := base
		for n := 1; used[a]; n++ {
			a = fmt.Sprintf("%s-%d", base, n)
		}
		used[a] = true
		return a
	}
	specAnchor = make(map[string]string, len(specs))
	flowAnchor = map[string]string{}
	for _, s := range specs {
		specAnchor[s.ID] = next(s.Title)
		if KindOf(s) != KindFlow {
			continue
		}
		for _, f := range s.Flows {
			flowAnchor[s.ID+"/"+f.ID] = next(f.Title)
		}
	}
	return specAnchor, flowAnchor
}

// htmlNav says where the opens of a box lead. A target on the page being
// written is a view id; a target on another page is "<page>#<view>".
type htmlNav struct {
	self    string               // slug of the change this page belongs to; "" for the architecture page
	page    string               // name of this page, without extension
	targets map[string]navTarget // "<slug>/<id>" of every diagram that can be opened
	// animLinks names the animated image written for a view: the key is the spec
	// id and the flow id joined by a slash, or the spec id alone for a sequence;
	// the value is the file name under anim/.
	animLinks map[string]string
}

// animLink is the "Animated copy" link of the view key, or "" when no image was
// written for it. It is a plain link: the page loads nothing from the file.
func (n *htmlNav) animLink(key string) string {
	if n == nil || n.animLinks[key] == "" {
		return ""
	}
	return `<p class="animcopy" style="margin:.4rem 0;font-size:.85rem"><a style="color:var(--acc)" href="anim/` +
		html.EscapeString(n.animLinks[key]) + `">Animated copy</a></p>`
}

// firstView is the view a link to s lands on: the picture of a spec drawn
// whole, else its first flow, or the one view of a spec that has none.
func firstView(s DocSpec) string {
	if KindOf(s) == KindFlow && wholeSpec(s) {
		return "v-" + s.ID + "-" + wholeFlowID(s)
	}
	if KindOf(s) == KindFlow && len(s.Flows) > 0 {
		return "v-" + s.ID + "-" + s.Flows[0].ID
	}
	return "v-" + s.ID + "-d"
}

func (n *htmlNav) find(target string) (navTarget, bool) {
	if n == nil {
		return navTarget{}, false
	}
	if !strings.Contains(target, "/") {
		target = n.self + "/" + target
	}
	t, ok := n.targets[target]
	return t, ok
}

// href resolves one opens of this page; "" when it leads nowhere known.
func (n *htmlNav) href(target string) string {
	t, ok := n.find(target)
	switch {
	case !ok:
		return ""
	case t.page == n.page:
		return t.view
	}
	return t.page + ".html#" + t.view
}

// attrs are the data attributes of a view section: its title for the
// breadcrumb and the boxes that open something.
func (n *htmlNav) attrs(s DocSpec, title string) string {
	out := fmt.Sprintf(" data-title=\"%s\"", html.EscapeString(title))
	if n == nil {
		return out
	}
	m := map[string]string{}
	for _, r := range specOpens(s) {
		if h := n.href(r.target); h != "" {
			m[r.id] = h
		}
	}
	if len(m) == 0 {
		return out
	}
	raw, _ := json.Marshal(m)
	return out + fmt.Sprintf(" data-opens=\"%s\"", html.EscapeString(string(raw)))
}

// mdAnchor is the fragment a markdown heading gets: lower case, spaces as
// hyphens, anything but letters, digits, hyphens and underscores dropped.
func mdAnchor(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r == ' ' || r == '-':
			b.WriteByte('-')
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// pageLinks writes the links of a generated wiki page. With the fs driver the
// page is a file at pages/generated/<name>.md and an asset is a file at
// assets/generated/<name>, so a link is relative to the page: a neighbour page
// is `<name>.md#anchor` and an asset is `../../assets/generated/<name>`. Other
// drivers resolve a link from the wiki root (`generated/<name>.md`,
// `assets/generated/<name>`).
type pageLinks struct{ rel bool }

// page is the link to an anchor of a generated page.
func (l pageLinks) page(name, anchor string) string {
	if l.rel {
		return fmt.Sprintf("%s.md#%s", name, anchor)
	}
	return fmt.Sprintf("generated/%s.md#%s", name, anchor)
}

// asset is the link to a wiki asset such as generated/arch.svg.
func (l pageLinks) asset(asset string) string {
	if l.rel {
		return "../../assets/" + asset
	}
	return "assets/" + asset
}

// wikiIsFS reports whether the docs wiki is the built-in fs engine, the one
// whose pages are files that a link resolves against.
func wikiIsFS(repoRoot string) bool {
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return true
	}
	d := strings.TrimSpace(cfg.Docs.Wiki.Driver)
	return d == "" || d == "fs"
}

// wikiLinks is the list a wiki page shows under a diagram, because an SVG
// there cannot hold a link: one line per box that opens a diagram.
func (n *htmlNav) wikiLinks(s DocSpec, pl pageLinks) string {
	var b strings.Builder
	for _, r := range specOpens(s) {
		t, ok := n.find(r.target)
		if !ok {
			continue
		}
		anchor := t.anchor
		if anchor == "" {
			anchor = mdAnchor(t.title)
		}
		fmt.Fprintf(&b, "- %s opens [%s](%s)\n", boxLabel(s, r), strings.NewReplacer("[", "(", "]", ")").Replace(t.title), pl.page(t.page, anchor))
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n**Opens**\n\n" + b.String() + "\n"
}

// outsideFlowLinks is the line under a flow's picture for the boxes the picture
// dims. An image on a wiki page cannot be clicked, so each box is a link: to the
// diagram it opens, else to the first flow of this diagram that uses it; a box no
// flow uses is named without a link.
func (n *htmlNav) outsideFlowLinks(page string, s DocSpec, f DocFlow, flowAnchor map[string]string, pl pageLinks) string {
	uses := func(g DocFlow, id string) bool {
		for _, st := range g.Steps {
			if st.From == id || st.To == id {
				return true
			}
		}
		return false
	}
	var parts []string
	for _, nd := range s.Nodes {
		if uses(f, nd.ID) {
			continue
		}
		text := strings.NewReplacer("[", "(", "]", ")", "|", "/").Replace(nd.Label)
		href := ""
		if t, ok := n.find(nd.Opens); nd.Opens != "" && ok {
			a := t.anchor
			if a == "" {
				a = mdAnchor(t.title)
			}
			href = pl.page(t.page, a)
		}
		for _, g := range s.Flows {
			if href == "" && uses(g, nd.ID) {
				href = pl.page(page, flowAnchor[s.ID+"/"+g.ID])
			}
		}
		if href == "" {
			parts = append(parts, text)
			continue
		}
		parts = append(parts, fmt.Sprintf("[%s](%s)", text, href))
	}
	if len(parts) == 0 {
		return ""
	}
	return "\n_Not in this flow:_ " + strings.Join(parts, " · ") + "\n"
}

// boxLabel is the name a reader sees on the box of r in s.
func boxLabel(s DocSpec, r openRef) string {
	switch r.what {
	case "node":
		for _, n := range s.Nodes {
			if n.ID == r.id {
				return n.Label
			}
		}
	case "participant":
		return participantLabel(s, r.id)
	case "actor":
		for _, a := range s.Actors {
			if a.ID == r.id {
				return a.Label
			}
		}
	case "usecase":
		for _, u := range s.UseCases {
			if u.ID == r.id {
				return u.Label
			}
		}
	case "element":
		for _, e := range s.Elements {
			if e.ID == r.id {
				return e.Name
			}
		}
	}
	return r.id
}
