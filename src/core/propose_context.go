package qrtx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxGraphNeighborLines = 20
const maxIssueRules = 5
const maxKnownFixes = 3
const maxFixSummaryRunes = 120

// ProposeContextOpts configures propose preflight.
type ProposeContextOpts struct {
	RefreshGraph bool
	Project      string
	// WarningsOnly skips what finish-propose never prints: the backlog, the
	// issue summary, the known fixes and the components (so a failed package
	// scan gives no `components:` warning).
	WarningsOnly bool
}

// PackageOverlap is a shared package with another active change.
type PackageOverlap struct {
	OtherSlug string   `json:"other_slug"`
	Shared    []string `json:"shared_packages"`
	// GoesFirst names the change that goes first when the linked issues of
	// the two changes are related by blocks, e.g. "x (A blocks B)".
	GoesFirst string `json:"goes_first,omitempty"`
	// Unordered is set when both changes link issues, the tracker was read and
	// no blocks link joins them. Not part of the JSON output: finish-propose
	// reads it, and consumers of propose-context --json keep their shape.
	Unordered bool `json:"-"`
}

// GraphNeighbor is one contract import edge touching the draft packages.
type GraphNeighbor struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// IssuesSummary is bounded open-issue counts for meta planning.
type IssuesSummary struct {
	Total  int            `json:"total_open"`
	ByRule map[string]int `json:"by_rule"`
}

// KnownFix is a recent known pass chain for context.
type KnownFix struct {
	Method  string `json:"method"`
	Summary string `json:"change_summary"`
	Test    string `json:"test_name,omitempty"`
}

// ProposeContextReport is the stable JSON/human preflight payload.
type ProposeContextReport struct {
	Slug   string `json:"slug"`
	Score  string `json:"score"`
	Domain string `json:"domain"`
	// DomainID is the change's domain from sdd/domains.yaml; empty without one.
	DomainID string `json:"domain_id,omitempty"`
	// PRMode is .sdd.yaml pr_mode: change (one PR for every phase) or phase.
	PRMode         string           `json:"pr_mode,omitempty"`
	CodeHits       []CodeHit        `json:"code_hits,omitempty"`
	Packages       []string         `json:"packages"`
	Overlaps       []PackageOverlap `json:"overlaps"`
	GraphNeighbors []GraphNeighbor  `json:"graph_neighbors"`
	// Components are the touched Go packages with their callers, callees and a
	// diagram. It has its own line budget and leaves graph_neighbors alone.
	Components []Component    `json:"components,omitempty"`
	Issues     *IssuesSummary `json:"issues,omitempty"`
	KnownFixes []KnownFix     `json:"known_fixes,omitempty"`
	// Backlog is up to 20 open issues from the repository's tracker.
	Backlog []Issue `json:"backlog,omitempty"`
	// BacklogLinked maps a backlog issue id to the other active change that
	// links it.
	BacklogLinked map[string]string `json:"backlog_linked,omitempty"`
	Warnings      []string          `json:"warnings"`
	// ExistingBehaviour is what archived changes promised for the touched packages.
	ExistingBehaviour []ExistingBehaviour `json:"existing_behaviour,omitempty"`
	// Constitution is the project's rule files and their rules.
	Constitution []ConstitutionDoc `json:"constitution,omitempty"`
}

// ProposeContext loads domain context for an SDD change slug (reporting only).
func ProposeContext(repoRoot, slug string, opts ProposeContextOpts) (ProposeContextReport, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ProposeContextReport{}, fmt.Errorf("propose-context: empty slug")
	}
	repoRoot = strings.TrimSpace(repoRoot)
	if repoRoot == "" {
		var err error
		repoRoot, err = RepoRoot()
		if err != nil {
			return ProposeContextReport{}, err
		}
	}
	project := strings.TrimSpace(opts.Project)
	if project == "" {
		project = DefaultProject
	}
	if project == "" {
		project = filepath.Base(repoRoot)
	}

	out := ProposeContextReport{Slug: slug}

	man, err := ParseChangeFile(repoRoot, slug)
	if err != nil {
		if os.IsNotExist(err) {
			return out, fmt.Errorf("propose-context: change %q not found under sdd/changes/", slug)
		}
		return out, err
	}
	out.Packages = normalizePackageList(man.Packages)
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return out, err
	}
	text := string(raw)
	req := sectionMarkdown(text, "User request")
	bullets := groundedAcceptanceBullets(req, sectionMarkdown(text, "Acceptance"))

	allPkgs, err := activeChangePackages(repoRoot)
	if err != nil {
		return out, err
	}
	out.Overlaps, out.Warnings = computeOverlaps(slug, out.Packages, allPkgs)
	if sib, err := SiblingRequestSlug(repoRoot, slug, req); err != nil {
		return out, err
	} else if sib != "" {
		found := false
		for _, o := range out.Overlaps {
			if o.OtherSlug == sib {
				found = true
				break
			}
		}
		if !found {
			out.Overlaps = append(out.Overlaps, PackageOverlap{OtherSlug: sib})
		}
		out.Warnings = append(out.Warnings, requestOverlapWarning(sib))
		sort.Slice(out.Overlaps, func(i, j int) bool { return out.Overlaps[i].OtherSlug < out.Overlaps[j].OtherSlug })
		sort.Strings(out.Warnings)
	}

	if warn := orderOverlaps(repoRoot, slug, man.Issues, out.Overlaps); warn != "" {
		out.Warnings = append(out.Warnings, warn)
	}

	if opts.RefreshGraph {
		if _, err := WriteGraph(repoRoot); err != nil {
			return out, err
		}
	}
	g, err := loadGraph(repoRoot)
	if err != nil {
		g, err = BuildGraph(repoRoot)
		if err != nil {
			return out, err
		}
	}
	out.GraphNeighbors = graphNeighbors(g, out.Packages, maxGraphNeighborLines)
	// finish-propose reads only the warnings and the overlaps, and the scan of
	// every Go package is most of this function's time.
	if !opts.WarningsOnly {
		if comps, cerr := componentsFor(repoRoot, slug, out.Packages); cerr != nil {
			out.Warnings = append(out.Warnings, "components: "+cerr.Error())
		} else {
			out.Components = comps
		}
	}

	if !opts.WarningsOnly {
		if sum := issuesSummary(project); sum != nil {
			out.Issues = sum
		}
		if hints := knownFixes(project, maxKnownFixes); len(hints) > 0 {
			out.KnownFixes = hints
		}
		if backlog, linked, warn := proposeBacklog(repoRoot, slug); warn != "" {
			out.Warnings = append(out.Warnings, warn)
		} else if len(backlog) > 0 {
			out.Backlog, out.BacklogLinked = backlog, linked
		}
	}
	if cfg, cerr := LoadRepoConfig(repoRoot); cerr != nil {
		out.Warnings = append(out.Warnings, cerr.Error())
	} else if mode, merr := cfg.ResolvePRMode(); merr != nil {
		out.Warnings = append(out.Warnings, merr.Error())
	} else {
		out.PRMode = mode
	}
	out.Score = proposeBand(req, bullets, len(out.Overlaps) > 0)
	out.CodeHits = collectCodeHits(out.Score, project, req)
	// A text hit is a guess: it sets neither the domain nor the packages whose
	// promises are shown.
	var hitPaths []string
	for _, h := range out.CodeHits {
		if h.Source != sourceText {
			hitPaths = append(hitPaths, h.Path)
		}
	}
	out.Domain = proposeDomain(req, hitPaths, sectionMarkdown(text, "Observed"))
	domains, hasDomains, err := loadDomainsFile(repoRoot)
	if err != nil {
		return out, err
	}
	if hasDomains {
		out.DomainID = changeDomainID(domains, man, text)
	}
	dirs := behaviourPackages(repoRoot, out.Packages, text)
	for _, p := range hitPaths {
		dirs = append(dirs, behaviourPackages(repoRoot, []string{pathDir(p)}, "")...)
	}
	out.ExistingBehaviour = existingBehaviour(repoRoot, uniqueSorted(dirs))
	docs, err := LoadConstitution(repoRoot)
	if err != nil {
		return out, err
	}
	out.Constitution = docs
	return out, nil
}

func activeChangePackages(repoRoot string) (map[string][]string, error) {
	slugs, err := ListChanges(repoRoot)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(slugs))
	for _, s := range slugs {
		man, err := ParseChangeFile(repoRoot, s)
		if err != nil {
			continue
		}
		out[s] = normalizePackageList(man.Packages)
	}
	return out, nil
}

func normalizePackageList(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range in {
		p = strings.TrimSpace(filepath.ToSlash(p))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func computeOverlaps(slug string, draft []string, all map[string][]string) ([]PackageOverlap, []string) {
	if len(draft) == 0 {
		return nil, nil
	}
	draftSet := map[string]bool{}
	for _, p := range draft {
		draftSet[p] = true
	}
	var overlaps []PackageOverlap
	var warnings []string
	for other, pkgs := range all {
		if other == slug {
			continue
		}
		var shared []string
		for _, p := range pkgs {
			if draftSet[p] {
				shared = append(shared, p)
			}
		}
		if len(shared) == 0 {
			continue
		}
		sort.Strings(shared)
		overlaps = append(overlaps, PackageOverlap{OtherSlug: other, Shared: shared})
		warnings = append(warnings, fmt.Sprintf("package overlap with %q: %s", other, strings.Join(shared, ", ")))
	}
	sort.Slice(overlaps, func(i, j int) bool { return overlaps[i].OtherSlug < overlaps[j].OtherSlug })
	sort.Strings(warnings)
	return overlaps, warnings
}

func graphNeighbors(g DependencyGraph, draft []string, limit int) []GraphNeighbor {
	if limit <= 0 || len(draft) == 0 {
		return nil
	}
	want := map[string]bool{}
	for _, p := range draft {
		want[p] = true
	}
	var out []GraphNeighbor
	for _, e := range g.Edges {
		if !want[e.From] && !want[e.To] {
			continue
		}
		out = append(out, GraphNeighbor{From: e.From, To: e.To})
		if len(out) >= limit {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

func issuesSummary(project string) *IssuesSummary {
	if contextProvider == nil {
		return nil
	}
	byRule, total, ok := contextProvider.OpenIssues(project)
	if !ok || total == 0 {
		return nil
	}
	type pair struct {
		rule string
		n    int
	}
	var pairs []pair
	for r, n := range byRule {
		pairs = append(pairs, pair{r, n})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].n != pairs[j].n {
			return pairs[i].n > pairs[j].n
		}
		return pairs[i].rule < pairs[j].rule
	})
	if len(pairs) > maxIssueRules {
		pairs = pairs[:maxIssueRules]
	}
	trimmed := map[string]int{}
	for _, p := range pairs {
		trimmed[p.rule] = p.n
	}
	return &IssuesSummary{Total: total, ByRule: trimmed}
}

func knownFixes(project string, limit int) []KnownFix {
	if contextProvider == nil {
		return nil
	}
	rows := contextProvider.KnownFixes(project, limit)
	if len(rows) == 0 {
		return nil
	}
	out := make([]KnownFix, 0, len(rows))
	for _, h := range rows {
		h.Method = strings.TrimSpace(h.Method)
		h.Summary = truncateRunes(strings.TrimSpace(h.Summary), maxFixSummaryRunes)
		h.Test = strings.TrimSpace(h.Test)
		if h.Method == "" && h.Summary == "" {
			continue
		}
		out = append(out, h)
	}
	return out
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// WriteProposeContextHuman prints a propose preflight report.
func WriteProposeContextHuman(w io.Writer, rep ProposeContextReport) error {
	_, _ = fmt.Fprintf(w, "slug: %s\n", rep.Slug)
	_, _ = fmt.Fprintf(w, "score: %s\n", rep.Score)
	_, _ = fmt.Fprintf(w, "domain: %s\n", rep.Domain)
	if rep.DomainID != "" {
		_, _ = fmt.Fprintf(w, "domain_id: %s\n", rep.DomainID)
	}
	if rep.PRMode != "" {
		_, _ = fmt.Fprintf(w, "pr_mode: %s\n", rep.PRMode)
	}
	if len(rep.CodeHits) == 0 {
		_, _ = fmt.Fprintln(w, "code_hits: (none)")
	} else {
		_, _ = fmt.Fprintln(w, "code_hits:")
		for _, h := range rep.CodeHits {
			_, _ = fmt.Fprintf(w, "  %s:%d %s\n", h.Path, h.Line, h.Source)
		}
	}
	if len(rep.Packages) == 0 {
		_, _ = fmt.Fprintln(w, "packages: (none in manifest)")
	} else {
		_, _ = fmt.Fprintf(w, "packages: %s\n", strings.Join(rep.Packages, ", "))
	}
	_, _ = fmt.Fprintln(w, "\noverlap:")
	if len(rep.Overlaps) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
	} else {
		for _, o := range rep.Overlaps {
			_, _ = fmt.Fprintf(w, "  %s shares %s\n", o.OtherSlug, strings.Join(o.Shared, ", "))
			if o.GoesFirst != "" {
				_, _ = fmt.Fprintf(w, "    goes first: %s\n", o.GoesFirst)
			}
		}
	}
	_, _ = fmt.Fprintln(w, "\ngraph_neighbors:")
	if len(rep.GraphNeighbors) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
	} else {
		for _, e := range rep.GraphNeighbors {
			_, _ = fmt.Fprintf(w, "  %s -> %s\n", e.From, e.To)
		}
	}
	if len(rep.Components) > 0 {
		_, _ = fmt.Fprintln(w, "\ncomponents:")
		for _, c := range rep.Components {
			_, _ = fmt.Fprintf(w, "  %s\n", c.Package)
			_, _ = fmt.Fprintf(w, "    callers: %s\n", joinOrNone(c.Callers))
			_, _ = fmt.Fprintf(w, "    callees: %s\n", joinOrNone(c.Callees))
			if c.Truncated {
				_, _ = fmt.Fprintln(w, "    (more neighbours cut at the line limit)")
			}
		}
	}
	_, _ = fmt.Fprintln(w, "\nissues:")
	if rep.Issues == nil {
		_, _ = fmt.Fprintln(w, "  (unavailable or none)")
	} else {
		_, _ = fmt.Fprintf(w, "  total_open: %d\n", rep.Issues.Total)
		keys := sortedKeys(rep.Issues.ByRule)
		for _, k := range keys {
			_, _ = fmt.Fprintf(w, "  %s: %d\n", k, rep.Issues.ByRule[k])
		}
	}
	_, _ = fmt.Fprintln(w, "\nknown fixes:")
	if len(rep.KnownFixes) == 0 {
		_, _ = fmt.Fprintln(w, "  (unavailable or none)")
	} else {
		for _, h := range rep.KnownFixes {
			line := h.Summary
			if h.Method != "" {
				line = h.Method + ": " + line
			}
			if h.Test != "" {
				line += " (" + h.Test + ")"
			}
			_, _ = fmt.Fprintf(w, "  %s\n", line)
		}
	}
	writeBacklog(w, rep.Backlog, rep.BacklogLinked)
	writeConstitution(w, rep.Constitution)
	if len(rep.ExistingBehaviour) > 0 {
		_, _ = fmt.Fprintln(w, "\nexisting_behaviour:")
		for _, e := range rep.ExistingBehaviour {
			_, _ = fmt.Fprintf(w, "  %s:\n", e.Package)
			for _, line := range strings.Split(e.Text, "\n") {
				_, _ = fmt.Fprintf(w, "    %s\n", line)
			}
		}
	}
	return nil
}

// writeBacklog prints the open issues the JSON report carries as `backlog`,
// in the same order. An empty backlog prints nothing. The issues are already
// trimmed by proposeBacklog, so nothing is cut here.
func writeBacklog(w io.Writer, backlog []Issue, linked map[string]string) {
	if len(backlog) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "\nbacklog:")
	for _, is := range backlog {
		line := fmt.Sprintf("  %s [%s]", is.ID, is.Status.Category)
		if is.Priority != nil {
			line += fmt.Sprintf(" P%d", *is.Priority)
		}
		title := is.Title
		by := linked[is.ID]
		if by != "" {
			title += " (linked by " + by + ")"
		}
		_, _ = fmt.Fprintf(w, "%s %s\n", line, title)
		if d := strings.TrimSpace(is.Description); d != "" && by == "" {
			_, _ = fmt.Fprintf(w, "    %s\n", strings.ReplaceAll(d, "\n", " "))
		}
	}
}

func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// WriteProposeContextJSON encodes the report for agents.
func WriteProposeContextJSON(w io.Writer, rep ProposeContextReport) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

func joinOrNone(l []string) string {
	if len(l) == 0 {
		return "(none)"
	}
	return strings.Join(l, ", ")
}
