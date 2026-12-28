package qrtx

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/core/wiki"
)

// DocsOutput is everything `qrtx docs gen` produces. Nothing in it carries a
// time, a commit id or an absolute path, so a second run is byte-identical.
type DocsOutput struct {
	// Pages maps a wiki page path to the body of its generated chunk. The chunk
	// id is the page's base name without ".md".
	Pages map[string]string
	// Assets maps a wiki asset path to its bytes: an SVG per flow and a
	// draw.io file per spec.
	Assets map[string][]byte
	// HTML maps a file name under docs/generated to a self-contained page. It
	// stays local and is never published to the wiki.
	HTML map[string]string
	// Arch is the architecture view; ArchErr is ErrNoComponents when empty.
	Arch    ArchView
	ArchErr error
	// Unmapped counts scenarios with no package between their ends.
	Unmapped int
	// Scenarios counts all scenarios drawn.
	Scenarios int
	// Prose maps a page path to the body of its "<id>-prose" chunk, made by the
	// optional LLM command. A page with no entry keeps the chunk it has. It is
	// wiki-only: the local HTML never carries it.
	Prose map[string]string
	// LLMWarnings say what the LLM command could not do.
	LLMWarnings []string
	// Warnings are problems of the specs that do not stop the run, such as a
	// box that mentions an id the spec's terms do not explain.
	Warnings []string

	// ViewSpecs maps a view name (the page's base name: architecture, workflow,
	// bdd-<slug>, spec-<slug>) to the specs it was drawn from. `docs preview`
	// reads it to find one diagram; nothing else does.
	ViewSpecs map[string][]DocSpec

	// animateLocal is set by WithAnimateLocal: the local pages animate their arrows.
	animateLocal bool
	// animateWiki is set by WithAnimateWiki: the Mermaid block of each flow
	// animates its edges, which needs Mermaid 11 or later.
	animateWiki bool
	// animFormats and animMaxKB are set by WithAnimation.
	animFormats []string
	animMaxKB   int

	// Animations maps the wiki asset path of each animated image drawn to the
	// image; it is empty unless WithAnimation was given. The images are also in
	// Assets, so PublishDocs writes them like the SVGs.
	Animations map[string]AnimFile
	// AnimRows says, for the report, what became of each image asked for.
	AnimRows []AnimRow
	// relLinks is set when the wiki driver is fs: its pages are files under
	// pages/generated and its assets under assets/generated, so a link is
	// relative to the page. Other drivers resolve links from the wiki root.
	relLinks bool
}

// GenerateDocs builds the architecture view, the workflow view and a BDD view
// for each slug. A spec that fails lint is an error and nothing is returned.
func GenerateDocs(repoRoot string, slugs []string) (DocsOutput, error) {
	return GenerateDocsWith(repoRoot, slugs, SyntacticFinder)
}

// GenerateDocsWith is GenerateDocs with the given call finder.
func GenerateDocsWith(repoRoot string, slugs []string, finder CallFinder, opts ...DocsOption) (DocsOutput, error) {
	var o docsOpts
	for _, f := range opts {
		f(&o)
	}
	defer shareGoScan()()
	handBy, err := loadAllHandSpecs(repoRoot, slugs)
	if err != nil {
		return DocsOutput{}, err
	}
	targets := map[string]navTarget{}
	for _, slug := range slugs { // only pages written in this run can be linked to
		hs := handBy[slug]
		pageSpecs := make([]DocSpec, len(hs))
		for i, h := range hs {
			pageSpecs[i] = h.Spec
		}
		anchors := pageAnchors(pageSpecs)
		for _, h := range hs {
			targets[slug+"/"+h.Spec.ID] = navTarget{"spec-" + slug, firstView(h.Spec), h.Spec.Title, anchors[h.Spec.ID]}
		}
	}
	var views []llmView
	out := DocsOutput{Pages: map[string]string{}, Assets: map[string][]byte{}, HTML: map[string]string{}, Prose: map[string]string{}, animateLocal: o.animateLocal, animateWiki: o.animateWiki, animFormats: o.anim, animMaxKB: cmp.Or(o.animMaxKB, DefaultAnimMaxKB), relLinks: wikiIsFS(repoRoot)}
	arch, aerr := BuildArchViewWith(repoRoot, finder)
	if aerr != nil && !errors.Is(aerr, ErrNoComponents) {
		return DocsOutput{}, aerr
	}
	out.Arch, out.ArchErr = arch, aerr
	if aerr == nil {
		specs := append(append(append([]DocSpec(nil), arch.Overviews...), arch.Specs...), arch.Code...)
		archTargets := map[string]navTarget{}
		anchors := pageAnchors(specs)
		for _, s := range specs {
			archTargets["/"+s.ID] = navTarget{"architecture", firstView(s), s.Title, anchors[s.ID]}
		}
		lim := viewLimits{nodes: MaxSpecNodes, flows: MaxSpecFlows, targets: archTargets}
		if arch.All.ID != "" {
			// the page opens on the graph of every package; the overviews stay in
			// the wiki and are not drawn on the page
			archTargets["/"+arch.All.ID] = navTarget{"architecture", firstView(arch.All), arch.All.Title, ""}
			lim.html = append(append([]DocSpec{arch.All}, arch.Specs...), arch.Code...)
		}
		if err := out.addViewWith("architecture", "Architecture", specs, lim); err != nil {
			return DocsOutput{}, err
		}
		out.Pages["generated/architecture.md"] = "Call finder: " + arch.Finder + "\n\n" + out.Pages["generated/architecture.md"]
		views = append(views, llmView{page: "generated/architecture.md", name: "architecture", specs: arch.Specs})
	}
	wfSpecs := ResolveWorkflowSources(repoRoot, WorkflowSpecs())
	wfTargets := map[string]navTarget{}
	wfAnchors := pageAnchors(wfSpecs)
	for _, s := range wfSpecs {
		wfTargets["/"+s.ID] = navTarget{"workflow", firstView(s), s.Title, wfAnchors[s.ID]}
	}
	if err := out.addViewWith("workflow", "Change workflow", wfSpecs, viewLimits{nodes: MaxSpecNodes, flows: MaxSpecFlows, targets: wfTargets}); err != nil {
		return DocsOutput{}, err
	}
	views = append(views, llmView{page: "generated/workflow.md", name: "workflow", specs: wfSpecs[:1]})
	sorted := append([]string(nil), slugs...)
	sort.Strings(sorted)
	for _, slug := range sorted {
		v, err := BuildBDDView(repoRoot, slug)
		if errors.Is(err, errNoManifest) { // a folder with no plan has no scenarios to draw
			out.Warnings = append(out.Warnings, fmt.Sprintf("bdd view of %s skipped: %v; add a change.sdd.md with `- S1 (Q1) WHEN … THEN …` scenarios to draw it", slug, err))
			continue
		}
		if err != nil {
			return DocsOutput{}, fmt.Errorf("bdd view of %s: %w", slug, err)
		}
		if len(v.Specs) == 0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("bdd view of %s skipped: no scenarios; add `- S1 (Q1) WHEN … THEN …` lines to its change.sdd.md to draw it", slug))
			continue
		}
		evidence, notes := evidenceOf(repoRoot, slug)
		out.Warnings = append(out.Warnings, notes...)
		for i, id := range v.IDs {
			v.Specs[i].Evidence = evidenceLine(evidence[id]) // a missing id reads as none
		}
		out.Unmapped += v.Unmapped
		out.Scenarios += len(v.Specs)
		if err := out.addView("bdd-"+slug, "Scenarios of "+slug, v.Specs); err != nil {
			return DocsOutput{}, err
		}
		views = append(views, llmView{page: "generated/bdd-" + slug + ".md", name: "bdd-" + slug, specs: v.Specs, unmapped: v.UnmappedScenarios})
	}
	for _, slug := range sorted {
		hand := handBy[slug]
		if len(hand) == 0 {
			continue
		}
		specs := make([]DocSpec, len(hand))
		for i, h := range hand {
			specs[i] = h.Spec
			out.Warnings = append(out.Warnings, TermWarnings(h.Spec)...)
		}
		lim := viewLimits{prefix: slug + "__", nodes: MaxHandSpecNodes, flows: MaxHandSpecFlows, self: slug, targets: targets}
		if err := out.addViewWith("spec-"+slug, "Diagrams of "+slug, specs, lim); err != nil {
			return DocsOutput{}, err
		}
	}
	if !o.noLLM {
		if err := enrichLLM(repoRoot, &out, views); err != nil {
			return DocsOutput{}, err
		}
	}
	return out, nil
}

func (o *DocsOutput) addView(view, title string, specs []DocSpec) error {
	return o.addViewWith(view, title, specs, viewLimits{prefix: "", nodes: MaxSpecNodes, flows: MaxSpecFlows})
}

// viewLimits says how a view names its assets and which limits its specs obey.
type viewLimits struct {
	// prefix starts every asset name after "generated/": a hand-written view
	// uses "<slug>__" so two changes with the same spec id never collide.
	prefix       string
	nodes, flows int
	// self and targets let a box of a hand-written spec open another diagram:
	// self is the change of the page, targets maps "<slug>/<id>" to the page
	// and view of every hand-written diagram.
	self    string
	targets map[string]navTarget
	// html, when set, is what the HTML page draws in place of the specs the
	// wiki pages are made from.
	html []DocSpec
}

func (o *DocsOutput) addViewWith(view, title string, specs []DocSpec, lim viewLimits) error {
	if o.ViewSpecs == nil {
		o.ViewSpecs = map[string][]DocSpec{}
	}
	o.ViewSpecs[view] = specs
	var nav *htmlNav
	if lim.targets != nil {
		nav = &htmlNav{self: lim.self, page: view, targets: lim.targets}
	}
	var body strings.Builder
	pl := pageLinks{rel: o.relLinks}
	_, flowAnchor := pageHeadingAnchors(specs)
	links := "" // the links under the previous diagram, written once it is
	for _, s := range specs {
		if p := LintSpecLimits(s, lim.nodes, lim.flows); len(p) != 0 {
			return fmt.Errorf("spec %s: %s", s.ID, strings.Join(p, "; "))
		}
		body.WriteString(links)
		links = nav.wikiLinks(s, pl)
		body.WriteString(RenderSpecMarkdown(s))
		switch KindOf(s) {
		case KindSequence:
			asset := "generated/" + lim.prefix + s.ID + ".svg"
			o.Assets[asset] = []byte(RenderSequenceSVG(s))
			alt := strings.NewReplacer("[", "(", "]", ")").Replace(s.Title)
			pic := fmt.Sprintf("![%s](%s)", alt, pl.asset(asset))
			if img := o.animateSequence(s, asset, alt, pl); img != "" {
				pic = img
			}
			fmt.Fprintf(&body, "\n%s\n\n```mermaid\n%s```\n\n", pic, RenderSequenceMermaid(s))
			continue
		case KindUseCase:
			asset := "generated/" + lim.prefix + s.ID + ".svg"
			o.Assets[asset] = []byte(RenderUseCaseSVG(s))
			fmt.Fprintf(&body, "\n![%s](%s)\n\n", strings.NewReplacer("[", "(", "]", ")").Replace(s.Title), pl.asset(asset))
			continue
		case KindC4:
			asset := "generated/" + lim.prefix + s.ID + ".svg"
			o.Assets[asset] = []byte(RenderC4SVG(s))
			fmt.Fprintf(&body, "\n![%s](%s)\n\n", strings.NewReplacer("[", "(", "]", ")").Replace(s.Title), pl.asset(asset))
			continue
		}
		if len(s.Flows) == 0 { // one picture of the boxes, with no steps
			asset := "generated/" + lim.prefix + s.ID + ".svg"
			o.Assets[asset] = []byte(RenderFlowSVG(s, DocFlow{ID: "d", Title: s.Title}))
			fmt.Fprintf(&body, "\n![%s](%s)\n\n", strings.NewReplacer("[", "(", "]", ")").Replace(s.Title), pl.asset(asset))
			continue
		}
		for _, f := range s.Flows {
			asset := "generated/" + lim.prefix + s.ID + "__" + f.ID + ".svg"
			svgFlow := f
			if svgFlow.Motion == "" {
				svgFlow.Motion = viewMotion(view)
			}
			o.Assets[asset] = []byte(RenderFlowSVG(s, svgFlow))
			alt := strings.NewReplacer("[", "(", "]", ")").Replace(f.Title)
			pic := fmt.Sprintf("![%s](%s)", alt, pl.asset(asset))
			if img := o.animate(s, svgFlow, asset, alt, pl); img != "" {
				pic = img
			}
			fmt.Fprintf(&body, "\n%s\n\n```mermaid\n%s```\n", pic, RenderFlowMermaidWith(s, f, o.animateWiki))
			body.WriteString(nav.outsideFlowLinks(view, s, f, flowAnchor, pl))
		}
		if len(s.Flows) > 0 {
			asset := "generated/" + lim.prefix + s.ID + ".drawio"
			o.Assets[asset] = []byte(RenderDrawio(s))
			fmt.Fprintf(&body, "\n[Edit in draw.io](%s)\n", pl.asset(asset))
		}
		body.WriteString("\n")
	}
	body.WriteString(links)
	o.Pages["generated/"+view+".md"] = strings.TrimRight(body.String(), "\n") + "\n"
	htmlSpecs := specs
	if lim.html != nil {
		htmlSpecs = lim.html
	}
	if links := o.animLinks(lim.prefix, htmlSpecs); len(links) > 0 {
		if nav == nil {
			nav = &htmlNav{self: lim.self, page: view}
		}
		nav.animLinks = links
	}
	o.HTML[view+".html"] = renderHTMLNav(title, htmlSpecs, o.animateLocal, nav)
	return nil
}

// PublishReport says what PublishDocs did.
type PublishReport struct {
	Pages, Assets int // written
	Unchanged     int
}

// PublishDocs writes the chunks and assets of out to s. Every page is checked
// first: a page whose markers do not pair up refuses the whole publish and
// nothing is written. Content that already matches is not written again.
func PublishDocs(s wiki.Store, out DocsOutput) (PublishReport, error) {
	var rep PublishReport
	type pageWrite struct{ path, body, base string }
	var pages []pageWrite
	paths := make([]string, 0, len(out.Pages))
	for p := range out.Pages {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		cur, base := "", ""
		got, err := s.GetPage(p)
		switch {
		case err == nil:
			cur, base = got.Body, got.Version
		case isNotFound(err):
		default:
			return rep, err
		}
		id := strings.TrimSuffix(filepath.Base(p), ".md")
		next, err := ReplaceChunk(cur, id, out.Pages[p])
		if err == nil {
			if prose, ok := out.Prose[p]; ok {
				next, err = ReplaceChunk(next, id+"-prose", prose)
			}
		}
		if err != nil {
			return rep, fmt.Errorf("page %s: %w", p, err)
		}
		if next == cur {
			rep.Unchanged++
			continue
		}
		pages = append(pages, pageWrite{p, next, base})
	}
	assets := make([]string, 0, len(out.Assets))
	for a := range out.Assets {
		assets = append(assets, a)
	}
	sort.Strings(assets)
	for _, a := range assets {
		base := ""
		got, err := s.GetAsset(a)
		switch {
		case err == nil:
			if string(got.Data) == string(out.Assets[a]) {
				rep.Unchanged++
				continue
			}
			base = got.Version
		case isNotFound(err):
		default:
			return rep, err
		}
		if _, err := s.PutAsset(a, "", out.Assets[a], base); err != nil {
			return rep, fmt.Errorf("asset %s: %w", a, err)
		}
		rep.Assets++
	}
	for _, w := range pages {
		if _, err := s.PutPage(w.path, w.body, w.base); err != nil {
			return rep, fmt.Errorf("page %s: %w", w.path, err)
		}
		rep.Pages++
	}
	return rep, nil
}

func isNotFound(err error) bool {
	var ae *tracker.AdapterError
	return errors.As(err, &ae) && ae.Code == tracker.ErrCodeNotFound
}

// WriteDocsHTML writes the local HTML pages under repoRoot/docs/generated. It
// leaves a file alone when its content already matches.
func WriteDocsHTML(repoRoot string, out DocsOutput) (int, error) {
	names, err := WriteDocsHTMLNames(repoRoot, out)
	return len(names), err
}

// WriteDocsHTMLNames is WriteDocsHTML, and says which file names it wrote.
func WriteDocsHTMLNames(repoRoot string, out DocsOutput) (map[string]bool, error) {
	dir := filepath.Join(repoRoot, "docs", "generated")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	written := map[string]bool{}
	for name, page := range out.HTML {
		path := filepath.Join(dir, name)
		if cur, err := os.ReadFile(path); err == nil && string(cur) == page {
			continue
		}
		if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
			return written, err
		}
		written[name] = true
	}
	return written, nil
}

// viewMotion is the default motion of a view's wiki SVGs: the architecture
// view, with many arrows and no order that matters, gets flowing dashes; the
// BDD and workflow views, which tell a story in order, play in sequence.
func viewMotion(view string) string {
	if view == "architecture" {
		return MotionFlow
	}
	return MotionSequence
}
